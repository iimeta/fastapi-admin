//go:build integration

// 数据库连接在包初始化时建立, 运行前需要准备 MongoDB 和 Redis, 并用环境变量指定配置文件目录:
// GF_GCFG_PATH=/path/to/config go test -tags integration ./internal/logic/task_video

package task_video

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	_ "github.com/iimeta/fastapi-admin/v2/internal/logic/session"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 假上游: 记录提交次数和请求体, 按用例返回
type fakeUpstream struct {
	*httptest.Server
	submits []string
	polls   []string
	create  func(w http.ResponseWriter)
	query   func(w http.ResponseWriter)
}

func newFakeUpstream(t *testing.T) *fakeUpstream {

	f := &fakeUpstream{}

	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			f.submits = append(f.submits, string(body))
			f.create(w)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/media/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		f.polls = append(f.polls, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		f.query(w)
	}))

	t.Cleanup(f.Close)

	return f
}

func insertDoc[T any](ctx context.Context, m *dao.MongoDB[T], doc any) (string, error) {
	id := util.GenerateId()
	return id, m.UpdateById(ctx, id, doc, true)
}

func reply(status int, body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func dropConnection(w http.ResponseWriter) {
	conn, _, _ := w.(http.Hijacker).Hijack()
	_ = conn.Close()
}

// 重启前后 redis 都不参与, 只验证单个任务的处理过程
func prepareTask(t *testing.T, provider, baseUrl string, task *entity.TaskVideo, extra bson.M) (*sTaskVideo, string) {

	ctx := context.Background()

	config.Cfg = &config.Config{SysConfig: &entity.SysConfig{
		Core:              &common.Core{},
		Http:              &common.Http{Timeout: 5},
		Base:              &common.Base{LongTimeout: 5},
		VideoTask:         &common.VideoTask{RetryCount: 1, Timeout: 500},
		VideoUrl:          &common.VideoUrl{},
		AutoRetryError:    &common.AutoRetryError{Open: true},
		NotRetryError:     &common.NotRetryError{},
		AutoDisabledError: &common.AutoDisabledError{},
	}}

	providerId, err := insertDoc(ctx, dao.Provider.MongoDB, &entity.Provider{Code: provider, Name: provider, Status: 1})
	if err != nil {
		t.Fatal(err)
	}

	agent := &entity.ModelAgent{ProviderId: providerId, Name: "test", BaseUrl: baseUrl, Status: 1, Models: []string{"m-" + providerId}}
	if agent.Id, err = insertDoc(ctx, dao.ModelAgent.MongoDB, agent); err != nil {
		t.Fatal(err)
	}

	if _, err = insertDoc(ctx, dao.Key.MongoDB, &entity.Key{Key: "sk-up", ModelAgents: []string{agent.Id}, Status: 1}); err != nil {
		t.Fatal(err)
	}

	task.TraceId = fmt.Sprintf("trace-%d", time.Now().UnixNano())
	task.VideoId = "video_" + task.TraceId
	task.Status = "in_progress"
	task.Action = "create"
	task.ModelAgentId = agent.Id
	task.ModelAgent = slimModelAgent(agent)

	if _, err = insertDoc(ctx, dao.LogVideo.MongoDB, &entity.LogVideo{
		TraceId: task.TraceId, Action: "create", Status: 1, Key: "sk-up", ModelId: "m-" + providerId,
		Model: "m", ModelAgentId: agent.Id, ModelAgent: task.ModelAgent,
	}); err != nil {
		t.Fatal(err)
	}

	id, err := insertDoc(ctx, dao.TaskVideo.MongoDB, task)
	if err != nil {
		t.Fatal(err)
	}

	if len(extra) > 0 {
		if err = dao.TaskVideo.UpdateById(ctx, id, extra); err != nil {
			t.Fatal(err)
		}
	}

	return New().(*sTaskVideo), id
}

// 模拟后台执行多轮
func runTask(t *testing.T, s *sTaskVideo, id string, rounds int) *entity.TaskVideo {

	ctx := context.Background()

	var task *entity.TaskVideo

	for i := 0; i <= rounds; i++ {

		var err error
		if task, err = dao.TaskVideo.FindById(ctx, id); err != nil {
			t.Fatal(err)
		}

		if i == rounds || (task.Status != "in_progress" && task.Status != "queued") {
			break
		}

		s.processVideoTask(ctx, task)
	}

	return task
}

func errorCode(task *entity.TaskVideo) string {
	if task.Error == nil {
		return ""
	}
	return fmt.Sprint(task.Error.Code)
}

func TestBailianOfficialTaskId(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(200, `{"request_id":"req-1","output":{"task_id":"job-1","task_status":"PENDING"}}`)
	up.query = reply(200, `{"request_id":"req-2","output":{"task_id":"job-1","task_status":"RUNNING"}}`)

	s, id := prepareTask(t, "Bailian", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "input": map[string]any{"prompt": "p"}}}, bson.M{"format": "official"})

	if task := runTask(t, s, id, 2); task.JobId != "job-1" || len(up.polls) != 1 || up.polls[0] != "job-1" {
		t.Fatalf("job_id: %s, polls: %v", task.JobId, up.polls)
	}
}

func TestXAIOfficialKeepsNativeBody(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(200, `{"request_id":"job-1"}`)
	up.query = reply(200, `{"status":"pending"}`)

	s, id := prepareTask(t, "X", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "prompt": "p", "native_only": "keep"}}, bson.M{"format": "official"})

	if task := runTask(t, s, id, 1); task.JobId != "job-1" || len(up.submits) != 1 || gjson.New(up.submits[0]).Get("native_only").String() != "keep" {
		t.Fatalf("job_id: %s, submits: %v", task.JobId, up.submits)
	}
}

func TestXAIOfficialErrors(t *testing.T) {

	const moderated = `{"status":"failed","error":{"code":"imagine:video:input-moderated","message":"moderated"},"usage":{"cost_in_usd_ticks":500000000}}`

	data := map[string]any{"model": "m", "prompt": "p"}

	t.Run("审核失败不再重新提交", func(t *testing.T) {

		up := newFakeUpstream(t)
		up.create = reply(400, moderated)

		s, id := prepareTask(t, "X", up.URL, &entity.TaskVideo{RequestData: data}, bson.M{"format": "official"})

		if task := runTask(t, s, id, 3); task.Status != "failed" || errorCode(task) != "imagine:video:input-moderated" || len(up.submits) != 1 {
			t.Fatalf("status: %s, code: %s, submits: %d", task.Status, errorCode(task), len(up.submits))
		}
	})

	t.Run("提交限流换渠道重试", func(t *testing.T) {

		up := newFakeUpstream(t)
		up.create = func(w http.ResponseWriter) {
			if len(up.submits) == 1 {
				reply(429, `{"code":"resource-exhausted","error":"Too many requests"}`)(w)
				return
			}
			reply(200, `{"request_id":"job-2"}`)(w)
		}

		s, id := prepareTask(t, "X", up.URL, &entity.TaskVideo{RequestData: data}, bson.M{"format": "official"})

		if task := runTask(t, s, id, 2); task.JobId != "job-2" || len(up.submits) != 2 {
			t.Fatalf("status: %s, code: %s, submits: %d", task.Status, errorCode(task), len(up.submits))
		}
	})

	t.Run("查询限流不判失败", func(t *testing.T) {

		up := newFakeUpstream(t)
		up.query = reply(429, `{"code":"resource-exhausted","error":"Too many requests"}`)

		s, id := prepareTask(t, "X", up.URL, &entity.TaskVideo{JobId: "job-1", RequestData: data}, bson.M{
			"format": "official", "provider_code": "X", "submitted_at": gtime.TimestampMilli(),
		})

		if task := runTask(t, s, id, 3); task.Status != "in_progress" || len(up.polls) != 3 {
			t.Fatalf("status: %s, code: %s, polls: %d", task.Status, errorCode(task), len(up.polls))
		}
	})
}

// 素材号由上游校验, 后台不检查归属, 原样提交
func TestSubmitKeepsAsset(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(200, `{"id":"job-1"}`)

	s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{RequestData: map[string]any{
		"model": "m", "content": bson.A{bson.M{"type": "image_url", "image_url": bson.M{"url": "asset://asset-unregistered"}}},
	}}, bson.M{"format": "official"})

	if task := runTask(t, s, id, 1); task.Status != "in_progress" || task.JobId != "job-1" || len(up.submits) != 1 || !strings.Contains(up.submits[0], `"url":"asset://asset-unregistered"`) {
		t.Fatalf("status: %s, submits: %v, error: %s", task.Status, up.submits, errorCode(task))
	}
}

func TestNeverResubmitWhenResultUnknown(t *testing.T) {
	for name, create := range map[string]func(w http.ResponseWriter){
		"断线":    dropConnection,
		"502":   reply(502, `bad gateway`),
		"没有任务号": reply(200, `{}`),
	} {
		t.Run(name, func(t *testing.T) {

			up := newFakeUpstream(t)
			up.create = create

			s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "content": []any{}}}, bson.M{"format": "official"})

			if task := runTask(t, s, id, 4); task.Status != "failed" || len(up.submits) != 1 {
				t.Fatalf("status: %s, submits: %d, error: %s", task.Status, len(up.submits), errorCode(task))
			}
		})
	}
}

func TestNeverResubmitAfterRestart(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(200, `{"id":"job-1"}`)

	// 提交途中进程退出: 有提交时间, 没有上游任务号
	s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "content": []any{}}}, bson.M{
		"format": "official", "submitted_at": gtime.TimestampMilli() - time.Hour.Milliseconds(),
	})

	if task := runTask(t, s, id, 3); task.Status != "failed" || errorCode(task) != "submit_unknown" || len(up.submits) != 0 {
		t.Fatalf("status: %s, code: %s, submits: %d", task.Status, errorCode(task), len(up.submits))
	}
}

func TestResubmitWhenRejected(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = func(w http.ResponseWriter) {
		if len(up.submits) == 1 {
			reply(429, `{"error":{"code":"RateLimitExceeded","message":"limit"}}`)(w)
			return
		}
		reply(200, `{"id":"job-2"}`)(w)
	}

	s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{RequestData: map[string]any{"model": "m", "content": []any{}}}, bson.M{"format": "official"})

	if task := runTask(t, s, id, 2); task.JobId != "job-2" || len(up.submits) != 2 {
		t.Fatalf("job_id: %s, submits: %d, status: %s, error: %s", task.JobId, len(up.submits), task.Status, errorCode(task))
	}
}

func TestSlowTaskKeepsPollingSameJob(t *testing.T) {

	up := newFakeUpstream(t)
	up.create = reply(200, `{"id":"job-2"}`)
	up.query = reply(200, `{"id":"job-1","status":"running"}`)

	s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{JobId: "job-1", RequestData: map[string]any{"model": "m", "content": []any{}}}, bson.M{
		"format": "official", "provider_code": "VolcEngine", "updated_at": gtime.TimestampMilli() - time.Hour.Milliseconds(),
	})

	if task := runTask(t, s, id, 3); task.JobId != "job-1" || len(up.submits) != 0 || len(up.polls) != 3 {
		t.Fatalf("job_id: %s, submits: %d, polls: %v", task.JobId, len(up.submits), up.polls)
	}
}

func TestStorageFailureKeepsCompleted(t *testing.T) {

	up := newFakeUpstream(t)
	up.query = func(w http.ResponseWriter) {
		reply(200, `{"id":"job-1","status":"succeeded","created_at":1,"updated_at":2,"content":{"video_url":"`+up.URL+`/media/a.mp4"},"usage":{"completion_tokens":10,"total_tokens":10}}`)(w)
	}

	s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{JobId: "job-1", RequestData: map[string]any{"model": "m", "content": []any{}}}, bson.M{"format": "official"})
	config.Cfg.VideoTask.IsEnableStorage = true
	config.Cfg.VideoTask.StorageDir = t.TempDir()
	config.Cfg.VideoTask.RetryCount = 0

	if task := runTask(t, s, id, 3); task.Status != "completed" || task.VideoUrl != up.URL+"/media/a.mp4" || resolveVideoUrl(task.VideoUrl) != task.VideoUrl {
		t.Fatalf("status: %s, video_url: %s, error: %s", task.Status, task.VideoUrl, errorCode(task))
	}
}

func TestExpiredStorageKeepsCompleted(t *testing.T) {

	s, id := prepareTask(t, "VolcEngine", "http://127.0.0.1:1", &entity.TaskVideo{}, nil)
	config.Cfg.VideoTask.StorageExpiredDelete = true

	file := t.TempDir() + "/a.mp4"
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if err := dao.TaskVideo.UpdateById(ctx, id, bson.M{"status": "completed", "expires_at": 1, "video_url": "/public/video/a.mp4", "file_path": file}); err != nil {
		t.Fatal(err)
	}

	s.cleanExpiredAndFiles(ctx, gtime.TimestampMilli())

	task, err := dao.TaskVideo.FindById(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = os.Stat(file); task.Status != "completed" || task.VideoUrl != "" || !os.IsNotExist(err) {
		t.Fatalf("status: %s, video_url: %s, file: %v", task.Status, task.VideoUrl, err)
	}
}

func TestOfficialStatusFollowsUpstream(t *testing.T) {
	for upstream, want := range map[string]string{"queued": "queued", "running": "in_progress", "cancelled": "cancelled", "expired": "expired", "failed": "failed"} {
		t.Run(upstream, func(t *testing.T) {

			up := newFakeUpstream(t)
			up.query = reply(200, `{"id":"job-1","status":"`+upstream+`"}`)

			s, id := prepareTask(t, "VolcEngine", up.URL, &entity.TaskVideo{JobId: "job-1", Status: "queued"}, bson.M{
				"format": "official", "provider_code": "VolcEngine", "submitted_at": gtime.TimestampMilli(), "status": "queued",
			})

			if task := runTask(t, s, id, 1); task.Status != want {
				t.Fatalf("status: %s, want: %s", task.Status, want)
			}
		})
	}
}

func TestCompletedNeverFree(t *testing.T) {

	for name, tt := range map[string]struct {
		provider, response string
		spend              common.Spend
		want               float64
	}{
		"火山没有用量按公式估算": {"VolcEngine", `{"id":"job-1","status":"succeeded","resolution":"720p","ratio":"16:9","duration":5,"content":{"video_url":"http://127.0.0.1/a.mp4"}}`,
			common.Spend{BillingItems: []string{"video_generation"}, VideoGeneration: &common.VideoGenerationSpend{Pricing: &common.VideoGenerationPricing{OnceRatio: 70}}}, 108000 * 70},
		"百炼只按次计费": {"Bailian", `{"output":{"task_id":"job-1","task_status":"SUCCEEDED","video_url":"http://127.0.0.1/a.mp4"},"usage":{"duration":5,"output_video_duration":5}}`,
			common.Spend{BillingItems: []string{"once"}, Once: &common.OnceSpend{Pricing: &common.OncePricing{OnceRatio: 2}, SpendTokens: 2000000}}, 2000000},
	} {
		t.Run(name, func(t *testing.T) {

			up := newFakeUpstream(t)
			up.query = reply(200, tt.response)

			s, id := prepareTask(t, tt.provider, up.URL, &entity.TaskVideo{JobId: "job-1", RequestData: map[string]any{"model": "m", "input": map[string]any{}}}, bson.M{"format": "official"})

			ctx := context.Background()

			task, _ := dao.TaskVideo.FindById(ctx, id)
			if err := dao.LogVideo.UpdateOne(ctx, bson.M{"trace_id": task.TraceId}, bson.M{"spend": tt.spend}); err != nil {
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

			if task = runTask(t, s, id, 1); task.Status != "completed" {
				t.Fatalf("status: %s, error: %s", task.Status, errorCode(task))
			}

			if logVideo, _ := dao.LogVideo.FindOne(ctx, bson.M{"trace_id": task.TraceId}); logVideo.Spend.TotalSpendTokens != tt.want {
				t.Fatalf("total: %f, want: %f", logVideo.Spend.TotalSpendTokens, tt.want)
			}

			user, err := dao.User.FindOne(ctx, bson.M{"user_id": userId})
			if err != nil || float64(user.UsedQuota) != tt.want {
				t.Fatalf("used: %+v, err: %v", user, err)
			}
		})
	}
}
