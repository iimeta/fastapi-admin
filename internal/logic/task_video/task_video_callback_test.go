//go:build integration

package task_video

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestIsPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false, "169.254.169.254": false, "100.100.100.200": false,
		"0.0.0.0": false, "::1": false, "fd00::1": false, "fe80::1": false, "::ffff:127.0.0.1": false, "64:ff9b::7f00:1": false,
	} {
		if got := isPublicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: got %v", addr, got)
		}
	}
}

func TestNotifyCallback(t *testing.T) {

	var bodies []map[string]any
	status := http.StatusOK

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make(map[string]any)
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.WriteHeader(status)
	}))
	defer server.Close()

	if _, err := postCallback(context.Background(), server.URL, nil); err == nil || !strings.Contains(err.Error(), "not a public address") || len(bodies) != 0 {
		t.Fatalf("private address must be rejected, err: %v", err)
	}

	control := callbackDialControl
	callbackDialControl = nil
	defer func() { callbackDialControl = control }()

	s, id := prepareTask(t, "VolcEngine", server.URL, &entity.TaskVideo{JobId: "job-1"}, bson.M{
		"provider_code": "VolcEngine", "callback_url": server.URL, "callback_pending": true, "model": "public",
		"response_data": bson.M{"id": "job-1", "model": "ep-1", "status": "running", "created_at": 1},
	})

	ctx := context.Background()

	notify := func() *entity.TaskVideo {
		task, err := dao.TaskVideo.FindById(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		s.notifyCallback(ctx, task)
		if task, err = dao.TaskVideo.FindById(ctx, id); err != nil {
			t.Fatal(err)
		}
		return task
	}

	task := notify()
	if len(bodies) != 1 || bodies[0]["id"] != task.VideoId || bodies[0]["model"] != "public" || bodies[0]["status"] != "running" || task.CallbackStatus != "in_progress" || !task.CallbackPending {
		t.Fatalf("bodies: %v, task: %+v", bodies, task)
	}

	// 失败最多发送三次
	status = http.StatusInternalServerError
	if err := dao.TaskVideo.UpdateById(ctx, id, bson.M{"status": "failed"}); err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 3; i++ {
		if task = notify(); task.CallbackPending != (i < 3) {
			t.Fatalf("retry: %d, pending: %v", i, task.CallbackPending)
		}
	}

	if len(bodies) != 4 {
		t.Fatalf("sent: %d", len(bodies))
	}
}

func TestMiniMaxCallbackChallenge(t *testing.T) {

	var (
		challenges int
		bodies     []map[string]any
		echo       bool
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make(map[string]any)
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["challenge"] == nil {
			bodies = append(bodies, body)
			return
		}
		if challenges++; echo {
			_ = json.NewEncoder(w).Encode(body)
		}
	}))
	defer server.Close()

	control := callbackDialControl
	callbackDialControl = nil
	defer func() { callbackDialControl = control }()

	ctx := context.Background()

	prepare := func(format string) func(update bson.M) *entity.TaskVideo {

		s, id := prepareTask(t, "MiniMax", server.URL, &entity.TaskVideo{JobId: "up-1"}, bson.M{
			"provider_code": "MiniMax", "callback_url": server.URL, "callback_pending": true, "model": "public", "request_data": bson.M{"response_format": format},
			"response_data": bson.M{"task": bson.M{"id": "up-1", "model": "ep-1", "status": "running", "created_at": 1}},
		})

		return func(update bson.M) *entity.TaskVideo {
			if err := dao.TaskVideo.UpdateById(ctx, id, update); err != nil {
				t.Fatal(err)
			}
			task, err := dao.TaskVideo.FindById(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			s.notifyCallback(ctx, task)
			if task, err = dao.TaskVideo.FindById(ctx, id); err != nil {
				t.Fatal(err)
			}
			return task
		}
	}

	// 没有通过验证的地址不发送任务内容, 三次后不再通知
	notify := prepare("task")
	for i := 1; i <= 3; i++ {
		if task := notify(bson.M{"model": "public"}); task.CallbackPending != (i < 3) || len(bodies) != 0 || challenges != i {
			t.Fatalf("round: %d, pending: %v, bodies: %v, challenges: %d", i, task.CallbackPending, bodies, challenges)
		}
	}

	// 通过后只验证一次
	echo, challenges = true, 0
	notify = prepare("task")
	notify(bson.M{"model": "public"})
	task := notify(bson.M{"status": "completed", "video_url": "https://cdn/v.mp4", "response_data": bson.M{"task": bson.M{"id": "up-1", "created_at": 1, "content": bson.M{"url": "https://up/v.mp4"}}}})

	if challenges != 1 || len(bodies) != 2 || task.CallbackPending {
		t.Fatalf("challenges: %d, bodies: %v, pending: %v", challenges, bodies, task.CallbackPending)
	}

	first, last := bodies[0]["task"].(map[string]any), bodies[1]["task"].(map[string]any)
	if first["id"] != task.VideoId || first["model"] != "public" || first["status"] != "running" || last["status"] != "succeeded" || last["content"].(map[string]any)["url"] != "https://cdn/v.mp4" {
		t.Fatalf("bodies: %v", bodies)
	}

	// 平铺
	task = prepare("flat")(bson.M{"model": "public"})
	if flat := bodies[2]; flat["task"] != nil || flat["id"] != task.VideoId || flat["status"] != "running" {
		t.Fatalf("flat: %v", flat)
	}
}

// 回调体与查询响应一致: 不带出官方没有定义的上游链接
func TestVolcCallbackBodyUrls(t *testing.T) {

	body := volcCallbackBody(&entity.TaskVideo{
		VideoId: "video_1", Model: "public", Status: "completed", VideoUrl: "https://cdn/v.mp4", LastFrameUrl: "https://cdn/l.png",
		ResponseData: map[string]any{"id": "cgt-1", "created_at": 1, "content": bson.M{
			"video_url": "https://up/v.mp4", "last_frame_url": "https://up/l.png", "extra_url": "https://up/x.mp4?sign=1", "new_field": "kept",
		}},
	})

	content, _ := body["content"].(map[string]any)
	if len(content) != 3 || content["video_url"] != "https://cdn/v.mp4" || content["last_frame_url"] != "https://cdn/l.png" || content["new_field"] != "kept" {
		t.Fatalf("content = %v", content)
	}
}

func TestConvOfficialRequest(t *testing.T) {

	ctx := context.Background()

	s, draftId := prepareTask(t, "VolcEngine", "http://127.0.0.1", &entity.TaskVideo{JobId: "cgt-draft", Creator: "sk-1"}, bson.M{"creator": "sk-1"})
	draft, err := dao.TaskVideo.FindById(ctx, draftId)
	if err != nil {
		t.Fatal(err)
	}

	_, id := prepareTask(t, "VolcEngine", "http://127.0.0.1", &entity.TaskVideo{}, bson.M{
		"creator": "sk-1", "callback_url": "https://a.com/cb",
		"request_data": bson.M{"model": "m", "callback_url": "https://a.com/cb", "content": bson.A{bson.M{"type": "draft_task", "draft_task": bson.M{"id": draft.VideoId}}}},
	})

	task, err := dao.TaskVideo.FindById(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	data, err := s.convOfficialRequest(ctx, task)
	if err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(data)
	if string(raw) != `{"content":[{"draft_task":{"id":"cgt-draft"},"type":"draft_task"}],"model":"m"}` {
		t.Fatalf("data = %s", raw)
	}

	// 不能使用其他用户的样片
	task.Creator = "sk-2"
	if _, err = s.convOfficialRequest(ctx, task); err == nil {
		t.Fatal("draft of another user must be rejected")
	}

	if seconds := videoSecondsFromRequest(&entity.TaskVideo{RequestData: map[string]any{"parameters": bson.D{{Key: "duration", Value: 8}}}}); seconds != 8 {
		t.Fatalf("seconds = %d", seconds)
	}
}

// 网关自身判定的失败带有上游任务号和响应原文, 回调与查询接口一样按"不屏蔽错误"配置处理
func TestCallbackShieldsInternalError(t *testing.T) {

	message := `error, status code: 404, response: {"message":"task up-1 not found"}`

	task := &entity.TaskVideo{
		VideoId: "video_1", JobId: "up-1", Status: "failed", CreatedAt: 1, UpdatedAt: 1, Creator: "sk-1", UserId: 1,
		Error:        &smodel.VideoError{Code: "upstream_not_found", Message: message},
		ResponseData: map[string]any{"status": "failed", "error": map[string]any{"code": "upstream_not_found", "message": message}},
	}

	cfg := config.Cfg
	config.Cfg = &config.Config{SysConfig: &entity.SysConfig{}}
	defer func() { config.Cfg = cfg }()

	for name, build := range videoCallbackBodies {

		config.Cfg.NotShieldError = nil
		if raw, _ := json.Marshal(build(task)); strings.Contains(string(raw), "up-1") || strings.Contains(string(raw), "404") || !strings.Contains(string(raw), "Unknown Error.") {
			t.Errorf("%s: %s", name, raw)
		}

		// 命中不屏蔽配置时返回原因, 但上游任务号仍换成网关任务号
		for _, notShieldError := range []*common.NotShieldError{
			{Open: true, WhitelistUserIds: []int{1}}, {Open: true, WhitelistKeys: []string{"sk-1"}}, {Open: true, Errors: []string{"not found"}},
		} {
			config.Cfg.NotShieldError = notShieldError
			if raw, _ := json.Marshal(build(task)); strings.Contains(string(raw), "up-1") || !strings.Contains(string(raw), "task video_1 not found") {
				t.Errorf("%s: %s", name, raw)
			}
		}
	}
}
