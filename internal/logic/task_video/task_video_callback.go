package task_video

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	videoCallbackTimeout  = 5 * time.Second
	videoCallbackMaxRetry = 3
)

// 各厂商官方格式的回调请求体. 接入新厂商的回调时在这里登记, 返回 nil 表示该状态不需要通知
var videoCallbackBodies = map[string]func(taskVideo *entity.TaskVideo) map[string]any{
	sconsts.PROVIDER_VOLC_ENGINE: volcCallbackBody,
}

// 任务状态变化时通知客户端. 每轮任务扫描一次, 发送失败的下一轮重试, 同一状态最多三次
func (s *sTaskVideo) notifyCallbacks(ctx context.Context) {

	taskVideos, err := dao.TaskVideo.Find(ctx, bson.M{"callback_pending": true})
	if err != nil {
		logger.Error(ctx, err)
		return
	}

	for _, taskVideo := range taskVideos {

		if taskVideo.Status == taskVideo.CallbackStatus {
			continue
		}

		id := "callback_" + taskVideo.Id
		if _, loaded := s.running.LoadOrStore(id, struct{}{}); loaded {
			continue
		}

		if err = grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {
			defer s.running.Delete(id)
			s.notifyCallback(ctx, taskVideo)
		}, nil); err != nil {
			s.running.Delete(id)
			logger.Error(ctx, err)
		}
	}
}

func (s *sTaskVideo) notifyCallback(ctx context.Context, taskVideo *entity.TaskVideo) {

	var body map[string]any
	if build := videoCallbackBodies[taskVideo.ProviderCode]; build != nil {
		body = build(taskVideo)
	}

	retry := 0

	if body != nil {
		if err := postCallback(ctx, taskVideo.CallbackUrl, body); err != nil {
			retry = taskVideo.CallbackRetry + 1
			logger.Errorf(ctx, "sTaskVideo notifyCallback task: %s, status: %s, retry: %d, error: %v", taskVideo.Id, taskVideo.Status, retry, err)
		}
	}

	update := bson.M{"callback_retry": retry, "updated_at": taskVideo.UpdatedAt}

	if retry == 0 || retry >= videoCallbackMaxRetry {
		update["callback_retry"] = 0
		update["callback_status"] = taskVideo.Status
		update["callback_pending"] = taskVideo.Status == "queued" || taskVideo.Status == "in_progress"
	}

	// 带上状态条件: 发送期间状态又变化时, 下一轮继续通知新状态, 也不会覆盖新的更新时间
	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, bson.M{"_id": taskVideo.Id, "status": taskVideo.Status, "updated_at": taskVideo.UpdatedAt}, update); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		logger.Error(ctx, err)
	}
}

// 与官方一致: 回调体与查询响应相同, 只替换任务号、模型名和文件地址; 官方没有列出 cancelled 状态的回调
func volcCallbackBody(taskVideo *entity.TaskVideo) map[string]any {

	status, ok := map[string]string{
		"queued": "queued", "in_progress": "running", "completed": "succeeded", "failed": "failed", "expired": "expired",
	}[taskVideo.Status]
	if !ok {
		return nil
	}

	body := make(map[string]any)

	if data, err := json.Marshal(taskVideo.ResponseData); err == nil {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		_ = decoder.Decode(&body)
	}

	if body == nil || body["created_at"] == nil {
		body = map[string]any{"created_at": taskVideo.CreatedAt / 1000, "updated_at": taskVideo.UpdatedAt / 1000}
		if taskVideo.Error != nil {
			body["error"] = map[string]any{"code": taskVideo.Error.Code, "message": taskVideo.Error.Message}
		}
	}

	body["id"] = taskVideo.VideoId
	body["model"] = taskVideo.Model
	body["status"] = status
	delete(body, "draft_task_id")

	if content, _ := body["content"].(map[string]any); content != nil {
		if taskVideo.VideoUrl != "" {
			content["video_url"] = resolveVideoUrl(taskVideo.VideoUrl)
		}
		if taskVideo.LastFrameUrl != "" {
			content["last_frame_url"] = resolveVideoUrl(taskVideo.LastFrameUrl)
		}
	}

	return body
}

// 回调地址由用户填写, 只允许访问公网地址, 防止借网关探测内网.
// 在建立连接时检查实际 IP, 域名解析到内网或跳转到内网同样会被拒绝
var callbackDialControl = func(network, address string, _ syscall.RawConn) error {

	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}

	if !isPublicAddr(addrPort.Addr()) {
		return errors.New("callback address is not a public address")
	}

	return nil
}

// 不属于公网但 netip 没有归为私有的地址段
var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // 运营商级 NAT, 部分云厂商的元数据服务也在此段
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64
	netip.MustParsePrefix("2002::/16"),    // 6to4
}

func isPublicAddr(addr netip.Addr) bool {

	addr = addr.Unmap()

	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}

	for _, prefix := range reservedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}

	return true
}

func postCallback(ctx context.Context, callbackUrl string, body map[string]any) error {

	data, err := json.Marshal(body)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, videoCallbackTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, callbackUrl, bytes.NewReader(data))
	if err != nil {
		return err
	}

	request.Header.Set("Content-Type", "application/json")

	dialer := &net.Dialer{Timeout: videoCallbackTimeout, Control: callbackDialControl}

	// 不使用代理, 否则地址检查只能看到代理的 IP
	transport := &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}

	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return errors.New(fmt.Sprintf("callback response status code: %d", response.StatusCode))
	}

	return nil
}
