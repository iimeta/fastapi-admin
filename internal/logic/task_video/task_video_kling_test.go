//go:build integration

package task_video

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 假可灵上游: 只处理 GET /tasks 和文件下载
func newFakeKling(t *testing.T, task string) *httptest.Server {

	var up *httptest.Server

	up = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if strings.HasPrefix(r.URL.Path, "/media/") {
			_, _ = w.Write([]byte("video" + r.URL.Path))
			return
		}

		if r.URL.Path != "/tasks" || r.URL.Query().Get("task_ids") != "up-1" || r.Header.Get("Authorization") != "Bearer sk-up" {
			t.Errorf("unexpected request: %s", r.URL)
		}

		reply(200, `{"code":0,"message":"SUCCEED","request_id":"up-req","data":[{"id":"up-1","external_id":"gw-1","create_time":1722769557708,"update_time":1722769567708,`+strings.ReplaceAll(task, "UP", up.URL)+`}]}`)(w)
	}))

	t.Cleanup(up.Close)

	return up
}

func prepareKling(t *testing.T, baseUrl string, extra bson.M) (*sTaskVideo, string) {

	fields := bson.M{"format": "official", "provider_code": "Kling", "submitted_at": gtime.TimestampMilli(), "status": "queued", "external_task_id": "mine"}
	for k, v := range extra {
		fields[k] = v
	}

	return prepareTask(t, "Kling", baseUrl, &entity.TaskVideo{JobId: "up-1", Key: "sk-up", RequestData: map[string]any{"settings": map[string]any{"resolution": "1080p"}}}, fields)
}

func TestKlingStatusFollowsUpstream(t *testing.T) {
	for upstream, want := range map[string]string{"submitted": "queued", "processing": "in_progress", "failed": "failed"} {

		up := newFakeKling(t, `"status":"`+upstream+`","message":"content blocked"`)
		s, id := prepareKling(t, up.URL, nil)

		task := runTask(t, s, id, 1)
		if task.Status != want {
			t.Fatalf("%s => %s, want: %s", upstream, task.Status, want)
		}

		if want == "failed" && task.Error.Message != "content blocked" {
			t.Fatalf("error = %+v", task.Error)
		}
	}
}

// 水印视频和多个输出一并转存, 清理时一并删除
func TestKlingStoresAllFiles(t *testing.T) {

	up := newFakeKling(t, `"status":"succeeded","outputs":[{"type":"video","url":"UP/media/a","watermark_url":"UP/media/aw","duration":"5.04"},{"type":"video","url":"UP/media/b"}],"usage":{"input_duration":"0","output_duration":"5"},"billing":[{"amount":"8"}]`)

	s, id := prepareKling(t, up.URL, nil)
	config.Cfg.VideoTask.IsEnableStorage = true
	config.Cfg.VideoTask.StorageDir = t.TempDir()

	task := runTask(t, s, id, 1)
	if task.Status != "completed" || task.FilePath == "" || len(task.ExtraFiles) != 2 {
		t.Fatalf("task = %+v", task)
	}

	if data, _ := os.ReadFile(task.ExtraFiles[0].FilePath); string(data) != "video/media/aw" {
		t.Fatalf("watermark file = %s", data)
	}

	raw, _ := json.Marshal(klingCallbackBody(task))
	for _, leaked := range []string{"billing", "up-1", "gw-1", up.URL, "usage"} {
		if strings.Contains(string(raw), leaked) {
			t.Errorf("%s leaked in callback: %s", leaked, raw)
		}
	}
	for _, want := range []string{`"id":"` + task.VideoId, `"external_id":"mine"`, `"status":"succeeded"`, "_extra_1.mp4", "_extra_2.mp4"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in callback: %s", want, raw)
		}
	}

	config.Cfg.VideoTask.StorageExpiredDelete = true
	if err := dao.TaskVideo.UpdateById(context.Background(), id, bson.M{"expires_at": 1}); err != nil {
		t.Fatal(err)
	}

	s.cleanExpiredAndFiles(context.Background(), gtime.TimestampMilli())

	for _, file := range task.ExtraFiles {
		if _, err := os.Stat(file.FilePath); !os.IsNotExist(err) {
			t.Fatalf("%s is not removed", file.FilePath)
		}
	}

	if task, _ = dao.TaskVideo.FindById(context.Background(), id); len(task.ExtraFiles) != 0 || task.Status != "completed" {
		t.Fatalf("task = %+v", task)
	}
}

func TestKlingRegenerateRejected(t *testing.T) {

	s, id := prepareKling(t, "http://127.0.0.1:1", bson.M{"status": "failed"})

	if err := s.Regenerate(context.Background(), id); err == nil {
		t.Fatal("regenerate would lose the path and media and be charged again")
	}

	if task, _ := dao.TaskVideo.FindById(context.Background(), id); task.Status != "failed" || task.JobId != "up-1" || taskVideoResolution(task) != "1080p" {
		t.Fatalf("task = %+v", task)
	}
}

func TestKlingBilling(t *testing.T) {

	pricings := []*common.VideoGenerationPricing{
		{Mode: "resolution", Resolution: "720p", VideoInput: "no_video_input", OnceRatio: 1, IsExactSeconds: true},
		{Mode: "resolution", Resolution: "720p", VideoInput: "has_video_input", OnceRatio: 0.6, InputRatio: 0.6, IsExactSeconds: true, IsInputMinOutput: true},
		{Mode: "resolution", Resolution: "1080p", OnceRatio: 1.5, IsExactSeconds: true},
		{Mode: "resolution", Resolution: "4k", DynamicRange: "hdr", VideoInput: "has_video_input", OnceRatio: 2.6, InputRatio: 2.1, IsExactSeconds: true, IsInputMinOutput: true},
	}

	usage := func(in, out string) string {
		return `"usage":{"input_duration":"` + in + `","output_duration":"` + out + `"},`
	}

	for _, tt := range []struct {
		name      string
		query     common.VideoPricingQuery
		seconds   int
		usage     string
		want      float64
		estimated bool
	}{
		{"1080p 按用量计费", common.VideoPricingQuery{Resolution: "1080p", Mode: "no_video_input"}, 0, usage("0", "10"), 15_000_000, false},
		{"输入不足输出", common.VideoPricingQuery{Resolution: "720p", Mode: "has_video_input"}, 0, usage("3.00", "5"), 6_000_000, false},
		{"4K HDR 输入超过输出", common.VideoPricingQuery{Resolution: "4k", DynamicRange: "hdr", Mode: "has_video_input"}, 5, usage("6.00", "5"), 25_600_000, false},
		{"没有用量按请求时长", common.VideoPricingQuery{Resolution: "720p", Mode: "no_video_input"}, 8, "", 8_000_000, false},
		{"没有用量也没有请求时长, 按文件时长四舍五入", common.VideoPricingQuery{Resolution: "720p", Mode: "no_video_input"}, 0, "", 5_000_000, true},
		{"没有用量且有输入视频, 按最低时长计输入", common.VideoPricingQuery{Resolution: "720p", Mode: "has_video_input"}, 5, "", 6_000_000, true},
	} {
		t.Run(tt.name, func(t *testing.T) {

			up := newFakeKling(t, `"status":"succeeded",`+tt.usage+`"outputs":[{"type":"video","url":"UP/media/a","duration":"5.04"}]`)

			extra := bson.M{"video_mode": tt.query.Mode, "pricing": &common.VideoPricingSnapshot{Pricings: pricings, Query: tt.query}}
			if tt.seconds > 0 {
				extra["seconds"] = tt.seconds
			}

			s, id := prepareKling(t, up.URL, extra)

			ctx := context.Background()
			userId := int(time.Now().UnixNano() % 1e9)
			creator := fmt.Sprintf("sk-%d", userId)

			task, _ := dao.TaskVideo.FindById(ctx, id)

			_, userErr := insertDoc(ctx, dao.User.MongoDB, bson.M{"user_id": userId, "quota": 1000000000})
			_, appErr := insertDoc(ctx, dao.App.MongoDB, bson.M{"app_id": userId, "user_id": userId})
			_, keyErr := insertDoc(ctx, dao.AppKey.MongoDB, bson.M{"key": creator, "app_id": userId})
			logErr := dao.LogVideo.UpdateOne(ctx, bson.M{"trace_id": task.TraceId}, bson.M{"user_id": userId, "app_id": userId, "creator": creator,
				"spend": common.Spend{BillingItems: []string{"video_generation"}, VideoGeneration: &common.VideoGenerationSpend{Pricing: pricings[0]}}})
			if userErr != nil || appErr != nil || keyErr != nil || logErr != nil {
				t.Fatal(userErr, appErr, keyErr, logErr)
			}

			if task = runTask(t, s, id, 1); task.Status != "completed" {
				t.Fatalf("status: %s, error: %s", task.Status, errorCode(task))
			}

			logVideo, _ := dao.LogVideo.FindOne(ctx, bson.M{"trace_id": task.TraceId})
			if logVideo.Spend.TotalSpendTokens != tt.want || logVideo.Spend.VideoGeneration.IsEstimated != tt.estimated {
				t.Fatalf("total: %f, want: %f, estimated: %v", logVideo.Spend.TotalSpendTokens, tt.want, logVideo.Spend.VideoGeneration.IsEstimated)
			}
		})
	}
}
