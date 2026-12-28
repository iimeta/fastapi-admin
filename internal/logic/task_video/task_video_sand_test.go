//go:build integration

package task_video

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 只有 moov/mvhd 的最小视频文件
func testMp4(seconds float64) []byte {

	mvhd := make([]byte, 108)
	binary.BigEndian.PutUint32(mvhd, 108)
	copy(mvhd[4:], "mvhd")
	binary.BigEndian.PutUint32(mvhd[20:], 1000)
	binary.BigEndian.PutUint32(mvhd[24:], uint32(seconds*1000))

	moov := binary.BigEndian.AppendUint32(nil, 116)

	return append(append(moov, "moov"...), mvhd...)
}

func sandTask(parts bool) *entity.TaskVideo {
	data := map[string]any{"model": "m", "content": []any{}, "duration": -1}
	if parts {
		data = map[string]any{"model": "m", "parts": []any{}, "duration": -1}
	}
	return &entity.TaskVideo{JobId: "987", RequestData: data, ProviderCode: "Sand", Format: consts.VIDEO_FORMAT_OFFICIAL, SubmittedAt: gtime.TimestampMilli(), Key: "sk-up"}
}

func TestSandNeverFree(t *testing.T) {

	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write(testMp4(12.04))
	}))
	defer media.Close()

	ark := `{"id":"987","model":"magi-2","status":"succeeded","created_at":1,"updated_at":2,"content":{"video_url":"` + media.URL + `%s"}%s}`

	for name, tt := range map[string]struct {
		parts       bool
		response    string
		request     int
		seconds     int
		isEstimated bool
	}{
		"原生接口按上游时长": {true, `{"id":"987","status":"succeeded","output":{"videoUrl":"` + media.URL + `/a.mp4","urlExpiresAt":"2036-01-01T00:00:00.000Z","duration":12,"mediaDuration":12.04},"error":null,"createdAt":"2026-01-01T00:00:00.000Z"}`, 0, 12, false},
		"上游时长优先于请求": {false, fmt.Sprintf(ark, "/a.mp4", `,"duration":7`), 5, 7, false},
		"没有返回时长按请求": {false, fmt.Sprintf(ark, "/a.mp4", ""), 5, 5, false},
		"都没有时按视频文件": {false, fmt.Sprintf(ark, "/a.mp4", ""), 0, 12, false},
		"文件也无法读取":   {false, fmt.Sprintf(ark, "/bad", ""), 0, 4, true},
	} {
		t.Run(name, func(t *testing.T) {

			up := newFakeUpstream(t)
			up.query = reply(200, tt.response)

			task := sandTask(tt.parts)
			task.Seconds = tt.request
			s, id := prepareTask(t, "Sand", up.URL, task, nil)
			ctx := context.Background()

			if err := dao.LogVideo.UpdateOne(ctx, bson.M{"trace_id": task.TraceId}, bson.M{"spend": common.Spend{BillingItems: []string{"video_generation"},
				VideoGeneration: &common.VideoGenerationSpend{Pricing: &common.VideoGenerationPricing{OnceRatio: 0.08}}}}); err != nil {
				t.Fatal(err)
			}

			userId := int(time.Now().UnixNano() % 1e9)
			_, userErr := insertDoc(ctx, dao.User.MongoDB, bson.M{"user_id": userId, "quota": 1000000000})
			_, appErr := insertDoc(ctx, dao.App.MongoDB, bson.M{"app_id": userId, "user_id": userId})
			_, keyErr := insertDoc(ctx, dao.AppKey.MongoDB, bson.M{"key": task.TraceId, "app_id": userId})
			logErr := dao.LogVideo.UpdateOne(ctx, bson.M{"trace_id": task.TraceId}, bson.M{"user_id": userId, "app_id": userId, "creator": task.TraceId})
			if userErr != nil || appErr != nil || keyErr != nil || logErr != nil {
				t.Fatal(userErr, appErr, keyErr, logErr)
			}

			if task = runTask(t, s, id, 1); task.Status != "completed" || task.Seconds != tt.seconds {
				t.Fatalf("status: %s, seconds: %d, error: %s", task.Status, task.Seconds, errorCode(task))
			}

			logVideo, _ := dao.LogVideo.FindOne(ctx, bson.M{"trace_id": task.TraceId})
			if want := float64(tt.seconds) * 80000; logVideo.Spend.TotalSpendTokens != want || logVideo.Spend.VideoGeneration.IsEstimated != tt.isEstimated || (logVideo.ErrMsg != "") != tt.isEstimated {
				t.Fatalf("total: %f, want: %f, estimated: %t, err_msg: %s", logVideo.Spend.TotalSpendTokens, want, logVideo.Spend.VideoGeneration.IsEstimated, logVideo.ErrMsg)
			}
		})
	}
}

// 同一任务按间隔查询, 任务再多也不超过渠道的查询上限
func TestSandPollLimit(t *testing.T) {

	up := newFakeUpstream(t)
	up.query = reply(200, `{"id":"987","status":"processing","output":null,"error":null,"createdAt":"2026-01-01T00:00:00.000Z"}`)

	s, id := prepareTask(t, "Sand", up.URL, sandTask(true), nil)

	if task := runTask(t, s, id, 5); task.Status != "in_progress" || len(up.polls) != 1 {
		t.Fatalf("status: %s, polls: %d, want 1", task.Status, len(up.polls))
	}

	ctx := context.Background()
	task, _ := dao.TaskVideo.FindById(ctx, id)

	allowed := 1
	for i := 0; i < 40; i++ {
		other := *task
		other.Id = fmt.Sprintf("%s-%d", id, i)
		if s.acquireSandPoll(ctx, &other) {
			allowed++
		}
	}

	if allowed != 15 {
		t.Fatalf("allowed = %d, want 15", allowed)
	}
}

func TestSandPollInterval(t *testing.T) {
	for _, tt := range []struct {
		age    time.Duration
		active int
		want   time.Duration
	}{
		{time.Minute, 1, 15 * time.Second},
		{time.Minute, 30, 115 * time.Second},
		{time.Hour, 1, time.Minute},
		{3 * time.Hour, 1, 5 * time.Minute},
	} {
		if got := sandPollInterval(tt.age, tt.active, 15); got != tt.want {
			t.Errorf("sandPollInterval(%v, %d) = %v, want %v", tt.age, tt.active, got, tt.want)
		}
	}
}

// 上游限流后退避, 不重复提交, 也不消耗重试次数
func TestSandSubmitRateLimited(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(429, `{"error":{"code":"RateLimitExceeded","type":"TooManyRequests","message":"slow down"}}`)

	s, id := prepareTask(t, "Sand", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "prompt": "a cat", "seconds": "5"}, ProviderCode: "Sand", Format: "openai", Key: "sk-up", CreatedAt: gtime.TimestampMilli()}, nil)

	task := runTask(t, s, id, 4)
	if task.Status != "in_progress" || task.Retry != 0 || len(up.submits) != 1 {
		t.Fatalf("status: %s, retry: %d, submits: %d", task.Status, task.Retry, len(up.submits))
	}

	// 退避结束后提交成功
	up.create = reply(200, `{"id":"987"}`)
	if _, err := redis.Del(context.Background(), fmt.Sprintf(consts.SAND_LIMIT_BLOCK_KEY, task.ModelAgentId, sandLimitCreate)); err != nil {
		t.Fatal(err)
	}

	if task = runTask(t, s, id, 1); task.JobId != "987" || len(up.submits) != 2 {
		t.Fatalf("job_id: %s, submits: %d", task.JobId, len(up.submits))
	}
}

// 上游返回错误但带有任务号时继续查询该任务
func TestSandCreatedWithError(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(500, `{"code":"internal_error","message":"x","details":{"generation_id":"987"}}`)
	up.query = reply(200, `{"id":"987","status":"processing","output":null,"error":null,"createdAt":"2026-01-01T00:00:00.000Z"}`)

	task := sandTask(true)
	task.JobId, task.SubmittedAt = "", 0
	s, id := prepareTask(t, "Sand", up.URL, task, nil)

	if task = runTask(t, s, id, 2); task.JobId != "987" || task.Status != "in_progress" || len(up.submits) != 1 || len(up.polls) != 1 {
		t.Fatalf("job_id: %s, status: %s, submits: %d, polls: %d", task.JobId, task.Status, len(up.submits), len(up.polls))
	}
}

// 转存直接下载查询响应中的链接, 不再查询一次上游; 已没有链接的任务照常完成并结算
func TestSandStorage(t *testing.T) {

	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(testMp4(5.04)) }))
	defer media.Close()

	for videoUrl, isStored := range map[string]bool{`"` + media.URL + `/a.mp4"`: true, "null": false} {

		up := newFakeUpstream(t)
		up.query = reply(200, `{"id":"987","status":"succeeded","output":{"videoUrl":`+videoUrl+`,"urlExpiresAt":null,"duration":5},"error":null,"createdAt":"2026-01-01T00:00:00.000Z"}`)

		s, id := prepareTask(t, "Sand", up.URL, sandTask(true), nil)
		config.Cfg.VideoTask.IsEnableStorage = true
		config.Cfg.VideoTask.StorageDir = t.TempDir()

		task := runTask(t, s, id, 1)
		if task.Status != "completed" || (task.FilePath != "") != isStored || len(up.polls) != 1 || task.Seconds != 5 {
			t.Errorf("status: %s, file_path: %s, polls: %d, seconds: %d", task.Status, task.FilePath, len(up.polls), task.Seconds)
		}
	}
}

func TestSandAssetNotRegenerated(t *testing.T) {

	for body, want := range map[string]bool{
		`{"parts":[{"image":{"assetId":"1"}}]}`:             true,
		`{"content":[{"image_url":{"url":"asset://1"}}]}`:   true,
		`{"content":[{"image_url":{"url":"https://a/b"}}]}`: false,
	} {

		up := newFakeUpstream(t)
		task := sandTask(true)
		task.RequestData = util.ConvToMap([]byte(body))
		s, id := prepareTask(t, "Sand", up.URL, task, nil)

		if err := s.Regenerate(context.Background(), id); (err != nil) != want {
			t.Errorf("%s: err = %v", body, err)
		}
	}
}
