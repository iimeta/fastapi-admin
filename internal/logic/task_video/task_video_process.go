package task_video

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	mcommon "github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	sdk "github.com/iimeta/fastapi-sdk/v2"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	serrors "github.com/iimeta/fastapi-sdk/v2/errors"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"github.com/iimeta/fastapi-sdk/v2/options"
	sutil "github.com/iimeta/fastapi-sdk/v2/util"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// 每轮 Task 只走一步: 无上游句柄则提交, 有句柄则查询一次, 然后退出等下一轮
func (s *sTaskVideo) processVideoTask(ctx context.Context, taskVideo *entity.TaskVideo) {

	logVideos, err := dao.LogVideo.Find(ctx, bson.M{
		"trace_id": taskVideo.TraceId,
		"action":   bson.M{"$in": []string{"create", "remix"}},
		"status":   bson.M{"$in": []int{1, -1}},
	}, &dao.FindOptions{SortFields: []string{"-created_at"}})
	if err != nil {
		logger.Error(ctx, err)
		s.failTask(ctx, taskVideo, "log_not_found", err.Error(), nil)
		return
	}

	if len(logVideos) == 0 {
		logVideos, err = dao.LogVideo.Find(ctx, bson.M{
			"trace_id": taskVideo.TraceId,
			"status":   bson.M{"$in": []int{1, -1}},
		}, &dao.FindOptions{SortFields: []string{"-created_at"}})
		if err != nil {
			logger.Error(ctx, err)
			s.failTask(ctx, taskVideo, "log_not_found", err.Error(), nil)
			return
		}
	}

	logVideo := pickBestLogVideo(logVideos)

	if logVideo == nil {
		// 日志落库与任务插入存在极短时间窗, 置回排队等下一轮; 但必须有上限:
		// 置回queued后下一轮提升in_progress会刷新updated_at, isAttemptTimeout永远不会命中, 日志若始终不存在(如仅有中止/重试状态日志)会无限循环
		// 以创建时间计, 超过单次尝试超时仍无可用日志则判失败
		if timeout := videoAttemptTimeout(); timeout > 0 && taskVideo.CreatedAt > 0 && gtime.TimestampMilli()-taskVideo.CreatedAt >= timeout.Milliseconds() {
			logger.Errorf(ctx, "sTaskVideo processVideoTask task: %s no available log_video until timeout, mark task failed", taskVideo.Id)
			s.failTask(ctx, taskVideo, "log_not_found", "no available log_video", nil)
			return
		}
		s.requeueTask(ctx, taskVideo)
		return
	}

	if logVideo.Status == -1 && !canResubmitVideo(taskVideo) {
		logger.Infof(ctx, "sTaskVideo processVideoTask task: %s all log_video failed, mark task failed directly", taskVideo.Id)
		s.failTask(ctx, taskVideo, "log_failed", logVideo.ErrMsg, nil, logVideo.Id)
		return
	}

	if logVideo.Status == -1 {
		logger.Infof(ctx, "sTaskVideo processVideoTask task: %s log_video failed but request_data present, resubmit instead of log_failed", taskVideo.Id)
	}

	// 查询固定使用任务提交时的渠道和密钥
	if taskVideo.Key != "" && taskVideo.ModelAgent != nil {
		logVideo.Key = taskVideo.Key
		logVideo.ModelAgentId = taskVideo.ModelAgentId
		logVideo.ModelAgent = taskVideo.ModelAgent
	}

	if logVideo.ModelAgent == nil {
		logger.Errorf(ctx, "sTaskVideo processVideoTask task: %s log_video: %s has no model_agent", taskVideo.Id, logVideo.Id)
		s.failTask(ctx, taskVideo, "model_agent_not_found", "log_video has no model_agent", nil, logVideo.Id)
		return
	}

	provider, err := dao.Provider.FindById(ctx, logVideo.ModelAgent.ProviderId)
	if err != nil && taskVideo.ProviderCode != "" && errors.Is(err, mongo.ErrNoDocuments) {
		// 提供商已删除, 按提交时的厂商代码继续查询
		provider, err = &entity.Provider{Id: logVideo.ModelAgent.ProviderId, Code: taskVideo.ProviderCode}, nil
	}
	if err != nil {
		logger.Error(ctx, err)
		s.failTask(ctx, taskVideo, "provider_not_found", err.Error(), nil, logVideo.Id)
		return
	}

	httpTimeout := videoHTTPTimeout()

	if videoPollHandle(taskVideo) == "" {

		if taskVideo.SubmittedAt == 0 {
			s.submitOnce(ctx, taskVideo, logVideo, provider, httpTimeout)
			return
		}

		// 已经发起过提交但没有拿到上游任务号(如提交途中进程退出), 上游可能已受理, 不能重新提交.
		// 等到提交请求必然结束后再判失败, 避免误伤其他实例上正在进行的提交
		if gtime.TimestampMilli()-taskVideo.SubmittedAt >= (httpTimeout + time.Minute).Milliseconds() {
			logger.Errorf(ctx, "sTaskVideo processVideoTask task: %s submitted without job_id, submit result unknown", taskVideo.Id)
			s.failTask(ctx, taskVideo, errCodeSubmitUnknown, submitUnknownMessage, nil, logVideo.Id)
		}
		return
	}

	// 有上游任务号时, 无论等待多久都只查询原任务, 不重新提交; 超过上游最长保留时间才放弃
	if age := videoSubmittedAge(taskVideo); age >= videoPollMaxAge {
		logger.Errorf(ctx, "sTaskVideo processVideoTask task: %s job_id: %s no result after %s, give up", taskVideo.Id, taskVideo.JobId, age)
		s.failTask(ctx, taskVideo, "timeout", "generation timeout", nil, logVideo.Id)
		return
	}

	s.pollOnce(ctx, taskVideo, logVideo, provider, httpTimeout)
}

func (s *sTaskVideo) submitOnce(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, timeout time.Duration) {

	if taskVideo.Retry > 0 {

		agentChanged, e := s.switchRetryAgent(ctx, taskVideo, logVideo, []string{logVideo.ModelAgentId}, []string{logVideo.Key}, taskVideo.Retry)
		if e != nil {
			logger.Errorf(ctx, "sTaskVideo submitOnce task: %s switch agent failed: %v, skip", taskVideo.Id, e)
			// 一直没有可用渠道时不能无限等待
			if limit := videoAttemptTimeout(); limit > 0 && taskVideo.UpdatedAt > 0 && gtime.TimestampMilli()-taskVideo.UpdatedAt >= limit.Milliseconds() {
				s.failTask(ctx, taskVideo, "no_available_agent", e.Error(), nil, logVideo.Id)
			}
			return
		}

		if agentChanged && logVideo.ModelAgent != nil {

			p, err := dao.Provider.FindById(ctx, logVideo.ModelAgent.ProviderId)
			if err != nil {
				logger.Error(ctx, err)
				s.failTask(ctx, taskVideo, "provider_not_found", err.Error(), nil, logVideo.Id)
				return
			}

			provider = p
		}
	}

	if isSand(provider) && !acquireSandLimit(ctx, logVideo.ModelAgentId, sandLimitCreate, sandCreatePercent) {
		return
	}

	// 先落库提交时间再提交: 之后即使进程退出也能知道已经提交过
	if !s.markSubmitted(ctx, taskVideo) {
		return
	}

	taskCtx, cancel := context.WithTimeout(ctx, timeout)
	created, errCode, err := s.submitVideoJob(taskCtx, taskVideo, logVideo, provider, timeout)

	cancel()

	if isSand(provider) {
		observeSandLimit(ctx, logVideo.ModelAgentId, sandLimitCreate, err)
	}

	if err != nil {

		// 上游限流(包括同时运行的任务数已满)只需要等待, 不消耗重试次数
		if isSand(provider) && isSandRateLimited(err) && videoCreatedAge(taskVideo) < videoNotFoundMaxAge {
			logger.Infof(ctx, "sTaskVideo submitOnce task: %s rate limited by upstream, wait next tick", taskVideo.Id)
			if _, e := dao.TaskVideo.FindOneAndUpdate(ctx, videoWorkerFilter(taskVideo), bson.M{"submitted_at": 0}); e != nil && !errors.Is(e, mongo.ErrNoDocuments) {
				logger.Error(ctx, e)
			}
			return
		}

		if isSubmitUnknown(errCode, err) {
			logger.Errorf(ctx, "sTaskVideo submitOnce task: %s submit result unknown, will not resubmit, error: %v", taskVideo.Id, err)
			s.failTask(ctx, taskVideo, errCodeSubmitUnknown, submitUnknownMessage+" "+err.Error(), util.ConvToMap(created.ResponseBytes), logVideo.Id)
			return
		}

		s.retryOrFail(ctx, taskVideo, logVideo, errCode, err, util.ConvToMap(created.ResponseBytes), true)
		return
	}

	if isVideoJobFailed(created.Status) {
		s.failVideoJob(ctx, taskVideo, logVideo, created)
		return
	}

	jobId := created.Id
	if jobId == "" || (isLocalVideoId(jobId) && jobId == taskVideo.VideoId) {
		s.failTask(ctx, taskVideo, "submit_response_invalid", "create video task failed: missing or local task_id", util.ConvToMap(created.ResponseBytes), logVideo.Id)
		return
	}

	if !s.persistJobId(ctx, taskVideo, jobId, false) {
		return
	}

	if created.Status == "completed" {
		s.completeOnce(ctx, taskVideo, logVideo, provider, created, timeout)
	}
}

func (s *sTaskVideo) pollOnce(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, timeout time.Duration) {

	jobId := videoPollHandle(taskVideo)
	if jobId == "" {
		return
	}

	if !isVideoJobHandle(taskVideo.JobId) {
		if !s.persistJobId(ctx, taskVideo, jobId, true) {
			return
		}
	}

	if isSand(provider) && !s.acquireSandPoll(ctx, taskVideo) {
		s.advanceFakeProgress(ctx, gtime.TimestampMilli(), taskVideo)
		return
	}

	taskCtx, cancel := context.WithTimeout(ctx, timeout)
	job, err := s.retrieveVideoJob(taskCtx, taskVideo, logVideo, provider, jobId, timeout)

	cancel()

	if isSand(provider) {
		observeSandLimit(ctx, taskVideo.ModelAgentId, sandLimitQuery, err)
	}

	if err != nil {

		if isUpstreamNotFound(err) && videoSubmittedAge(taskVideo) >= videoNotFoundMaxAge {
			logger.Errorf(ctx, "sTaskVideo pollOnce task: %s job %s not found in upstream, error: %v", taskVideo.Id, jobId, err)
			s.failTask(ctx, taskVideo, "upstream_not_found", err.Error(), nil, logVideo.Id)
			return
		}

		logger.Errorf(ctx, "sTaskVideo pollOnce task: %s retrieve job %s error: %v, wait next tick", taskVideo.Id, jobId, err)
		s.advanceFakeProgress(ctx, gtime.TimestampMilli(), taskVideo)
		return
	}

	// 百炼用 UNKNOWN 表示查不到任务, 有效期内出现时不能当成任务已过期
	if job.Status == "expired" && provider.Code == sconsts.PROVIDER_BAILIAN && videoSubmittedAge(taskVideo) < videoNotFoundMaxAge {
		logger.Errorf(ctx, "sTaskVideo pollOnce task: %s job %s unknown in upstream, wait next tick", taskVideo.Id, jobId)
		return
	}

	switch job.Status {
	case "completed":
		s.completeOnce(ctx, taskVideo, logVideo, provider, job, timeout)
	case "failed", "expired", "deleted", "cancelled":
		s.failVideoJob(ctx, taskVideo, logVideo, job)
	case "queued", "in_progress", "running", "pending":
		if isSyncSubmitted(taskVideo) {
			s.updateRunningJob(ctx, taskVideo, job)
		} else {
			s.updateRunningProgress(ctx, taskVideo, job.Progress)
		}
	default:
		logger.Errorf(ctx, "sTaskVideo pollOnce task: %s job %s unknown status: %s, wait next tick", taskVideo.Id, jobId, job.Status)
		s.advanceFakeProgress(ctx, gtime.TimestampMilli(), taskVideo)
	}
}

func (s *sTaskVideo) completeOnce(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, retrieve smodel.VideoJobResponse, timeout time.Duration) {

	videoUrl, fileName, filePath, errCode, err := s.storeCompletedMedia(ctx, taskVideo, logVideo, provider, retrieve, timeout)
	if err != nil {

		// 上游已经成功并收费, 转存失败只能稍后再试, 不能判任务失败
		if s.retryStorage(ctx, taskVideo, errCode, err) {
			return
		}

		// 仍然失败则直接使用上游地址完成任务并结算
		logger.Errorf(ctx, "sTaskVideo completeOnce task: %s %s: %v, fallback to upstream url", taskVideo.Id, errCode, err)
		videoUrl, fileName, filePath = retrieve.VideoUrl, "", ""
	}

	s.finishCompleted(ctx, taskVideo, logVideo, provider, retrieve, videoUrl, fileName, filePath)
}

func (s *sTaskVideo) storeCompletedMedia(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, retrieve smodel.VideoJobResponse, timeout time.Duration) (videoUrl, fileName, filePath, errCode string, err error) {

	if config.Cfg.VideoTask.IsEnableStorage {

		var content []byte

		if isSand(provider) {
			// 任务已完成但上游没有链接(如审核下架), 重试也拿不到
			if retrieve.VideoUrl == "" {
				return "", "", "", "no_video", errors.New("no video in completed job")
			}
			content, err = downloadSandVideo(ctx, retrieve.VideoUrl)
		} else {
			content, err = s.downloadVideo(ctx, logVideo, provider, taskVideo, timeout)
		}
		if err != nil {
			logger.Error(ctx, err)
			return "", "", "", "storage_failed", err
		}

		if len(content) == 0 {
			return "", "", "", "storage_failed", errors.New("downloaded video content is empty")
		}

		fileName = taskVideo.VideoId + "_video." + videoFileExt(retrieve)

		if videoUrl, filePath, err = storeVideoFile(fileName, content); err != nil {
			logger.Error(ctx, err)
			return "", "", "", "storage_failed", err
		}

		return videoUrl, fileName, filePath, "", nil
	}

	if retrieve.VideoUrl != "" {
		return retrieve.VideoUrl, "", "", "", nil
	}

	return "", "", "", "no_video", errors.New("no video in completed job")
}

// 保存到存储目录, 返回访问地址和文件路径
func storeVideoFile(fileName string, content []byte) (fileUrl, filePath string, err error) {

	storageDir := config.Cfg.VideoTask.StorageDir

	if storageDir == "" {
		storageDir = "./resource/public/video/"
	} else if !gstr.HasSuffix(storageDir, "/") {
		storageDir = storageDir + "/"
	}

	filePath = storageDir + fileName

	if err = gfile.PutBytes(filePath, content); err != nil {
		return "", "", err
	}

	if gstr.HasPrefix(storageDir, "./resource/public/") {
		fileUrl = "/public/" + gstr.TrimLeftStr(storageDir, "./resource/public/") + fileName
	} else if config.Cfg.VideoTask.StorageBaseUrl == "" {
		fileUrl = "/open/video/" + fileName
	} else {
		fileUrl = fileName
	}

	return fileUrl, filePath, nil
}

func videoFileExt(retrieve smodel.VideoJobResponse) string {
	if gstr.ToLower(retrieve.OutputFormat) == "mov" {
		return "mov"
	}
	return "mp4"
}

// 转存尾帧图, 上游链接有效期只有24小时. 失败时保留上游地址, 不影响视频结果
func (s *sTaskVideo) storeLastFrame(ctx context.Context, taskVideo *entity.TaskVideo, retrieve smodel.VideoJobResponse) (lastFrameUrl, lastFramePath string) {

	if retrieve.LastFrameUrl == "" || !config.Cfg.VideoTask.IsEnableStorage {
		return retrieve.LastFrameUrl, ""
	}

	content, _, err := sutil.HttpGet(ctx, retrieve.LastFrameUrl, nil, nil, nil, videoHTTPTimeout(), config.Cfg.Http.ProxyUrl, nil)
	if err == nil && len(content) == 0 {
		err = errors.New("last frame is empty")
	}

	if err == nil {
		if lastFrameUrl, lastFramePath, err = storeVideoFile(taskVideo.VideoId+"_last_frame.jpg", content); err == nil {
			return lastFrameUrl, lastFramePath
		}
	}

	logger.Errorf(ctx, "sTaskVideo storeLastFrame task: %s, error: %v", taskVideo.Id, err)

	return retrieve.LastFrameUrl, ""
}

// 转存主视频以外的文件, 如水印视频、多个输出. 失败的保留上游地址, 不影响视频结果
func (s *sTaskVideo) storeExtraFiles(ctx context.Context, taskVideo *entity.TaskVideo, retrieve smodel.VideoJobResponse) []*mcommon.VideoFile {

	files := make([]*mcommon.VideoFile, 0, len(retrieve.ExtraUrls))

	for i, sourceUrl := range retrieve.ExtraUrls {

		content, _, err := sutil.HttpQuiet(ctx, http.MethodGet, sourceUrl, nil, nil, videoHTTPTimeout(), config.Cfg.Http.ProxyUrl, nil)
		if err == nil && len(content) == 0 {
			err = errors.New("extra file is empty")
		}

		if err != nil {
			logger.Errorf(ctx, "sTaskVideo storeExtraFiles task: %s, index: %d, error: %v", taskVideo.Id, i, err)
			continue
		}

		fileUrl, filePath, err := storeVideoFile(fmt.Sprintf("%s_extra_%d.%s", taskVideo.VideoId, i+1, videoFileExt(retrieve)), content)
		if err != nil {
			logger.Errorf(ctx, "sTaskVideo storeExtraFiles task: %s, index: %d, error: %v", taskVideo.Id, i, err)
			continue
		}

		files = append(files, &mcommon.VideoFile{SourceUrl: sourceUrl, Url: fileUrl, FilePath: filePath})
	}

	return files
}

func removeExtraFiles(ctx context.Context, files []*mcommon.VideoFile) {
	for _, file := range files {
		if file.FilePath != "" {
			if err := gfile.RemoveFile(file.FilePath); err != nil {
				logger.Error(ctx, err)
			}
		}
	}
}

func (s *sTaskVideo) finishCompleted(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, retrieve smodel.VideoJobResponse, videoUrl, fileName, filePath string) {

	completedAt := gtime.TimestampMilli() / 1000
	var expiresAt int64

	if config.Cfg.VideoTask.IsEnableStorage && (filePath != "" || retrieve.ExpiresAt == nil) {
		if videoUrl != "" && config.Cfg.VideoTask.StorageExpiresAt > 0 {
			expiresAt = gtime.NewFromTimeStamp(completedAt).Add(config.Cfg.VideoTask.StorageExpiresAt * time.Minute).Unix()
		}
	} else if retrieve.ExpiresAt != nil {
		expiresAt = *retrieve.ExpiresAt
	} else if config.Cfg.VideoTask.StorageExpiresAt > 0 {
		expiresAt = gtime.NewFromTimeStamp(completedAt).Add(config.Cfg.VideoTask.StorageExpiresAt * time.Minute).Unix()
	}

	if retrieve.CompletedAt != nil {
		completedAt = *retrieve.CompletedAt
	}

	responseData := make(map[string]any)
	if retrieve.ResponseBytes != nil {
		if e := json.Unmarshal(retrieve.ResponseBytes, &responseData); e != nil {
			logger.Error(ctx, e)
		}
	}

	update := bson.M{
		"progress":              100,
		"status":                "completed",
		"completed_at":          completedAt,
		"expires_at":            expiresAt,
		"video_url":             videoUrl,
		"file_name":             fileName,
		"file_path":             filePath,
		"remixed_from_video_id": retrieve.RemixedFromVideoId,
		"response_data":         responseData,
		"model_agent_id":        taskVideo.ModelAgentId,
		"model_agent":           taskVideo.ModelAgent,
		"error":                 nil,
	}

	if retrieve.Id != "" {
		update["job_id"] = retrieve.Id
	}

	if retrieve.LastFrameUrl != "" {
		update["last_frame_url"], update["last_frame_path"] = s.storeLastFrame(ctx, taskVideo, retrieve)
	}

	// 主视频没有转存时其余文件也使用上游地址, 与主视频保持一致
	var extraFiles []*mcommon.VideoFile
	if filePath != "" && len(retrieve.ExtraUrls) > 0 {
		extraFiles = s.storeExtraFiles(ctx, taskVideo, retrieve)
		update["extra_files"] = extraFiles
	}

	seconds, isEstimated := resolveCompletedVideoSeconds(taskVideo, logVideo, retrieve)

	// 上游和请求都没有给出时长时按视频文件计费, 文件也无法读取时按最短时长计费
	isUnknownSeconds := false
	if seconds == 0 && isSand(provider) && logVideo.Spend.VideoGeneration != nil {
		seconds, isUnknownSeconds = sandVideoSeconds(ctx, taskVideo, retrieve, filePath)
		isEstimated = isUnknownSeconds
	}

	if seconds > 0 {
		update["seconds"] = seconds
	}

	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, videoWorkerFilter(taskVideo), update); err != nil {

		if errors.Is(err, mongo.ErrNoDocuments) {
			logger.Infof(ctx, "sTaskVideo finishCompleted task: %s already handled by another worker, skip", taskVideo.Id)
			if filePath != "" {
				if e := gfile.RemoveFile(filePath); e != nil {
					logger.Error(ctx, e)
				}
			}
			removeExtraFiles(ctx, extraFiles)
			return
		}

		logger.Error(ctx, err)
		return
	}

	if seconds > 0 && logVideo.Spend.VideoGeneration != nil {
		logVideo.Spend.VideoGeneration.Seconds = seconds
	}

	common.RematchVideoPricing(&logVideo.Spend, taskVideo.Pricing, retrieve.Metrics)

	// 有 cost_in_usd_ticks 按官方 ticks 计费; 火山等按 tokens; 其它按视频秒数
	switch {
	case hasVideoCostTicks(retrieve.Usage):
		common.Billing(ctx, *retrieve.Usage, &logVideo.Spend)
	case isVideoTokenBilling(provider, logVideo, retrieve.Usage):
		common.Billing(ctx, *retrieve.Usage, &logVideo.Spend)
	case provider != nil && provider.Code == sconsts.PROVIDER_VOLC_ENGINE:
		// 上游没有返回 Token 用量, 按官方公式估算, 不能免费放行
		tokens := common.EstimateVideoTokens(taskVideo.Pricing, retrieve.Metrics, seconds)
		logger.Errorf(ctx, "sTaskVideo finishCompleted task: %s volcengine completed without usage, estimated tokens: %d", taskVideo.Id, tokens)
		common.Billing(ctx, smodel.Usage{CompletionTokens: tokens, TotalTokens: tokens}, &logVideo.Spend)
		if tokens > 0 && logVideo.Spend.VideoGeneration != nil {
			logVideo.Spend.VideoGeneration.IsEstimated = true
		}
	case seconds > 0 && logVideo.Spend.VideoGeneration != nil:
		isEstimated = fillInputSeconds(taskVideo, &logVideo.Spend, retrieve.Metrics, seconds) || isEstimated
		common.RecalcVideoSecondsSpend(&logVideo.Spend, seconds, retrieve.Metrics)
		if isEstimated {
			logger.Errorf(ctx, "sTaskVideo finishCompleted task: %s completed without usage, estimated seconds: %d", taskVideo.Id, seconds)
			logVideo.Spend.VideoGeneration.IsEstimated = true
		}
	case retrieve.Usage != nil:
		common.Billing(ctx, *retrieve.Usage, &logVideo.Spend)
	default:
		// 只按次计费的模型不依赖用量
		common.Billing(ctx, smodel.Usage{}, &logVideo.Spend)
	}

	common.SanitizeSpendForStore(&logVideo.Spend)

	update = bson.M{
		"spend":          logVideo.Spend,
		"model_agent_id": logVideo.ModelAgentId,
		"model_agent":    logVideo.ModelAgent,
		"key":            logVideo.Key,
	}

	if isUnknownSeconds {
		update["err_msg"] = fmt.Sprintf("The video duration is unknown, billed as %d seconds, please check it manually.", seconds)
	}

	// 配置了价格却没有算出花费时留下记录, 便于人工补扣
	if logVideo.Spend.TotalSpendTokens <= 0 && common.HasVideoPrice(&logVideo.Spend) {
		logger.Errorf(ctx, "sTaskVideo finishCompleted task: %s completed but not billed, no usage or seconds in upstream response", taskVideo.Id)
		update["err_msg"] = "The video is completed but not billed: no usage or duration in the upstream response."
	}

	if err := common.RecordSpend(ctx, logVideo.UserId, logVideo.AppId, logVideo.Creator, logVideo.Rid, logVideo.Key, logVideo.Spend); err != nil {
		logger.Error(ctx, err)
		return
	}

	if err := dao.LogVideo.UpdateById(ctx, logVideo.Id, update); err != nil {
		logger.Error(ctx, err)
	}
}

// 上游没有返回计费用量, 请求也没有指定时长时, 按生成文件的实际时长估算
func resolveCompletedVideoSeconds(taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, retrieve smodel.VideoJobResponse) (seconds int, isEstimated bool) {

	if seconds = gconv.Int(retrieve.Seconds); seconds > 0 {
		return seconds, false
	}

	if taskVideo != nil && taskVideo.Seconds > 0 {
		return taskVideo.Seconds, false
	}

	if logVideo != nil && logVideo.Spend.VideoGeneration != nil && logVideo.Spend.VideoGeneration.Seconds > 0 {
		return logVideo.Spend.VideoGeneration.Seconds, false
	}

	if retrieve.Metrics != nil && retrieve.Metrics.FileSeconds > 0 {
		return max(int(math.Round(retrieve.Metrics.FileSeconds)), 1), true
	}

	return videoSecondsFromRequest(taskVideo), false
}

// 输入视频单独计费且有最低时长, 但上游没有返回输入时长: 按最低时长估算, 不能漏计
func fillInputSeconds(taskVideo *entity.TaskVideo, spend *mcommon.Spend, metrics *smodel.VideoMetrics, seconds int) bool {

	pricing := spend.VideoGeneration.Pricing

	if pricing == nil || !pricing.IsInputMinOutput || pricing.InputRatio <= 0 || metrics == nil || metrics.InputSeconds > 0 || metrics.VideoInput != nil || taskVideo.VideoMode != "has_video_input" {
		return false
	}

	metrics.InputSeconds = float64(seconds)

	return true
}

func videoSecondsFromRequest(taskVideo *entity.TaskVideo) int {

	if taskVideo == nil || taskVideo.RequestData == nil {
		return 0
	}

	if seconds := gconv.Int(taskVideo.RequestData["seconds"]); seconds > 0 {
		return seconds
	}

	if seconds := gconv.Int(taskVideo.RequestData["duration"]); seconds > 0 {
		return seconds
	}

	// 数据库读出的嵌套数据不是 map, 先转换再取值
	data := gjson.New(gjson.MustEncode(taskVideo.RequestData))

	for _, key := range []string{"parameters.duration", "settings.duration"} {
		if seconds := data.Get(key).Int(); seconds > 0 {
			return seconds
		}
	}

	return 0
}

func isVideoTokenBilling(provider *entity.Provider, logVideo *entity.LogVideo, usage *smodel.Usage) bool {

	if usage == nil || videoTokenCount(*usage) <= 0 {
		return false
	}

	if provider != nil && provider.Code == sconsts.PROVIDER_VOLC_ENGINE {
		return true
	}

	var hasToken, hasOnce bool
	for _, m := range logVideo.Spend.BillingMethods {
		switch m {
		case 1:
			hasToken = true
		case 2:
			hasOnce = true
		}
	}

	if hasToken && !hasOnce {
		return true
	}

	// 创建时未按秒预计算, 且模型支持按 Tokens
	return hasToken && logVideo.Spend.VideoGeneration != nil && logVideo.Spend.VideoGeneration.SpendTokens == 0
}

func videoTokenCount(usage smodel.Usage) int {

	if usage.CompletionTokens > 0 {
		return usage.CompletionTokens
	}

	if usage.OutputTokens > 0 {
		return usage.OutputTokens
	}

	return usage.TotalTokens
}

func hasVideoCostTicks(usage *smodel.Usage) bool {
	return usage != nil && usage.CostInUsdTicks > 0
}

func (s *sTaskVideo) failVideoJob(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, job smodel.VideoJobResponse) {

	code := "async_failed"
	message := "failed"
	if job.Status != "" {
		code = "async_" + job.Status
		message = job.Status
	}

	if job.Error != nil {
		if job.Error.Code != "" {
			code = job.Error.Code
		}
		if job.Error.Message != "" {
			message = job.Error.Message
		}
	}

	logId := ""
	if logVideo != nil {
		logId = logVideo.Id
	}

	s.finishFailed(ctx, taskVideo, failedVideoStatus(taskVideo, job.Status), code, message, util.ConvToMap(job.ResponseBytes), logId)
	s.billVideoUsage(ctx, logVideo, job.Usage)
}

func isVideoJobFailed(status string) bool {
	switch status {
	case "failed", "expired", "deleted", "cancelled":
		return true
	default:
		return false
	}
}

func (s *sTaskVideo) billVideoUsage(ctx context.Context, logVideo *entity.LogVideo, usage *smodel.Usage) {
	if logVideo == nil || !hasVideoCostTicks(usage) {
		return
	}

	common.Billing(ctx, *usage, &logVideo.Spend)

	common.SanitizeSpendForStore(&logVideo.Spend)

	if err := common.RecordSpend(ctx, logVideo.UserId, logVideo.AppId, logVideo.Creator, logVideo.Rid, logVideo.Key, logVideo.Spend); err != nil {
		logger.Error(ctx, err)
		return
	}

	if err := dao.LogVideo.UpdateById(ctx, logVideo.Id, bson.M{
		"spend":          logVideo.Spend,
		"model_agent_id": logVideo.ModelAgentId,
		"model_agent":    logVideo.ModelAgent,
		"key":            logVideo.Key,
		"status":         -1,
	}); err != nil {
		logger.Error(ctx, err)
	}
}

func (s *sTaskVideo) persistJobId(ctx context.Context, taskVideo *entity.TaskVideo, jobId string, preserveUpdatedAt bool) bool {

	filter := videoWorkerFilter(taskVideo)
	update := bson.M{"job_id": jobId}
	if preserveUpdatedAt && taskVideo.UpdatedAt > 0 {
		update["updated_at"] = taskVideo.UpdatedAt
	}

	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, filter, update); err != nil {

		if errors.Is(err, mongo.ErrNoDocuments) {
			logger.Infof(ctx, "sTaskVideo persistJobId task: %s already handled, skip", taskVideo.Id)
			return false
		}

		logger.Error(ctx, err)
		return false
	}

	taskVideo.JobId = jobId
	if !preserveUpdatedAt {
		taskVideo.UpdatedAt = gtime.TimestampMilli()
	}

	return true
}

func (s *sTaskVideo) retryOrFail(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, errCode string, err error, responseData map[string]any, abandon bool) {

	message := ""
	if err != nil {
		message = err.Error()
	}

	if err != nil {
		isRetry, isDisabled := common.IsNeedRetry(err)

		if isDisabled && logVideo != nil && logVideo.Key != "" {
			// 闭包异步执行, 先取出本次失败的密钥: 重试换代理时会覆盖 logVideo.Key
			disabledKey := logVideo.Key
			if e := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {
				service.Key().AutoDisabled(ctx, disabledKey, message)
			}, nil); e != nil {
				logger.Error(ctx, e)
			}
		}

		if errCode != "timeout" && !isRetry {
			logger.Errorf(ctx, "sTaskVideo retryOrFail task: %s failed: %s, error: %v, no need to retry by config", taskVideo.Id, errCode, err)

			logId := ""
			if logVideo != nil {
				logId = logVideo.Id
			}

			s.failTask(ctx, taskVideo, errCode, message, responseData, logId)
			return
		}
	}

	retryCount := config.Cfg.VideoTask.RetryCount
	if retryCount < 0 {
		retryCount = 0
	}

	logId := ""
	if logVideo != nil {
		logId = logVideo.Id
	}

	if taskVideo.Retry >= retryCount {
		logger.Error(ctx, err)
		s.failTask(ctx, taskVideo, errCode, message, responseData, logId)
		return
	}

	if latest, e := dao.TaskVideo.FindById(ctx, taskVideo.Id); e != nil {
		logger.Error(ctx, e)
	} else if latest.Status != "in_progress" {
		logger.Infof(ctx, "sTaskVideo retryOrFail task: %s status is %s, skip", taskVideo.Id, latest.Status)
		return
	} else if isVideoJobHandle(taskVideo.JobId) && latest.JobId != taskVideo.JobId {
		logger.Infof(ctx, "sTaskVideo retryOrFail task: %s job handle changed (%s -> %s), skip", taskVideo.Id, taskVideo.JobId, latest.JobId)
		return
	}

	filter := videoWorkerFilter(taskVideo)

	update := bson.M{"retry": taskVideo.Retry + 1}
	if abandon {
		update["job_id"] = videoJobResubmit
		update["submitted_at"] = 0
	}

	logger.Errorf(ctx, "sTaskVideo retryOrFail task: %s failed: %s, retry: %d/%d, abandon: %v", taskVideo.Id, errCode, taskVideo.Retry+1, retryCount, abandon)

	if _, e := dao.TaskVideo.FindOneAndUpdate(ctx, filter, update); e != nil {
		if !errors.Is(e, mongo.ErrNoDocuments) {
			logger.Error(ctx, e)
		}
	}
}

func (s *sTaskVideo) retrieveVideoJob(ctx context.Context, taskVideo *entity.TaskVideo, logVideo *entity.LogVideo, provider *entity.Provider, videoId string, timeout time.Duration) (smodel.VideoJobResponse, error) {

	adapterOpts := &options.AdapterOptions{
		Provider: provider.Code,
		Model:    s.resolveUpstreamModel(ctx, logVideo, ""),
		Key:      logVideo.Key,
		BaseUrl:  logVideo.ModelAgent.BaseUrl,
		Timeout:  timeout,
		ProxyUrl: config.Cfg.Http.ProxyUrl,
	}

	if isSand(provider) {
		adapterOpts.Path = sandPath(taskVideo)
	}

	adapter := sdk.NewAdapter(ctx, adapterOpts)

	return adapter.VideoRetrieve(ctx, smodel.VideoRetrieveRequest{VideoId: videoId})
}

func (s *sTaskVideo) downloadVideo(ctx context.Context, logVideo *entity.LogVideo, provider *entity.Provider, taskVideo *entity.TaskVideo, timeout time.Duration, retry ...int) ([]byte, error) {

	adapter := sdk.NewAdapter(ctx, &options.AdapterOptions{
		Provider: provider.Code,
		Model:    s.resolveUpstreamModel(ctx, logVideo, ""),
		Key:      logVideo.Key,
		BaseUrl:  logVideo.ModelAgent.BaseUrl,
		Timeout:  timeout,
		ProxyUrl: config.Cfg.Http.ProxyUrl,
	})

	content, err := adapter.VideoContent(ctx, smodel.VideoContentRequest{VideoId: pollVideoId(taskVideo)})
	if err == nil && len(content.Data) > 0 {
		return content.Data, nil
	}

	if err != nil {
		logger.Errorf(ctx, "sTaskVideo downloadVideo videoId: %s, error: %v", pollVideoId(taskVideo), err)
	} else {
		err = errors.New("downloaded video content is empty")
		logger.Errorf(ctx, "sTaskVideo downloadVideo videoId: %s, empty content", pollVideoId(taskVideo))
	}

	retryCount := config.Cfg.VideoTask.RetryCount
	if retryCount < 0 {
		retryCount = 0
	}

	if len(retry) == retryCount {
		return nil, err
	}

	retry = append(retry, 1)
	time.Sleep(time.Duration(len(retry)*5) * time.Second)
	logger.Infof(ctx, "sTaskVideo downloadVideo retry: %d, videoId: %s", len(retry), pollVideoId(taskVideo))

	return s.downloadVideo(ctx, logVideo, provider, taskVideo, timeout, retry...)
}

func (s *sTaskVideo) updateRunningProgress(ctx context.Context, taskVideo *entity.TaskVideo, official int) {
	s.applyRunningProgress(ctx, taskVideo, official, gtime.TimestampMilli())
}

func (s *sTaskVideo) applyRunningProgress(ctx context.Context, taskVideo *entity.TaskVideo, official int, now int64) {

	if taskVideo == nil {
		return
	}

	fake := progressForElapsed(0)
	if taskVideo.UpdatedAt > 0 && now > taskVideo.UpdatedAt {
		fake = progressForElapsed((now - taskVideo.UpdatedAt) / 1000)
	}

	progress := mergeRunningProgress(taskVideo.Progress, official, fake)
	if progress <= taskVideo.Progress {
		return
	}

	taskVideo.Progress = progress

	filter := videoWorkerFilter(taskVideo)
	filter["progress"] = bson.M{"$not": bson.M{"$gte": progress}}

	update := bson.M{"progress": progress}
	if taskVideo.UpdatedAt > 0 {
		update["updated_at"] = taskVideo.UpdatedAt
	}

	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, filter, update); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		logger.Error(ctx, err)
	}
}

func videoHTTPTimeout() time.Duration {

	if config.Cfg.Http.Timeout > 0 {
		return config.Cfg.Http.Timeout * time.Second
	}

	if config.Cfg.Base.LongTimeout > 0 {
		return config.Cfg.Base.LongTimeout * time.Second
	}

	return 60 * time.Second
}

func videoAttemptTimeout() time.Duration {

	if config.Cfg.VideoTask.Timeout > 0 {
		return config.Cfg.VideoTask.Timeout * time.Second
	}

	if config.Cfg.Base.LongTimeout > 0 {
		return config.Cfg.Base.LongTimeout * time.Second
	}

	return 0
}

const (
	// 上游任务最长保留时间, 超过后已无法查询
	videoPollMaxAge = 7 * 24 * time.Hour
	// 上游持续查不到任务多久后才判失败
	videoNotFoundMaxAge = 24 * time.Hour

	errCodeSubmitUnknown = "submit_unknown"
	submitUnknownMessage = "The upstream did not confirm the submission, the task may or may not have been created, not resubmitted."
)

// 在网关内当场提交给上游的厂商官方接口: 状态直接跟随上游, 不占用后台提交的并发数. 接入新厂商时在这里登记
var syncSubmitProviders = []string{sconsts.PROVIDER_VOLC_ENGINE, sconsts.PROVIDER_BAILIAN, sconsts.PROVIDER_X, sconsts.PROVIDER_MINIMAX, sconsts.PROVIDER_KLING, sconsts.PROVIDER_SAND}

func isSyncSubmitted(taskVideo *entity.TaskVideo) bool {
	return taskVideo.Format == consts.VIDEO_FORMAT_OFFICIAL && taskVideo.SubmittedAt > 0 &&
		isVideoJobHandle(taskVideo.JobId) && slices.Contains(syncSubmitProviders, taskVideo.ProviderCode)
}

// 失败任务落库的状态: 官方接口需要区分上游的过期和取消, 其他接口保持统一的 failed
func failedVideoStatus(taskVideo *entity.TaskVideo, status string) string {

	if isSyncSubmitted(taskVideo) && (status == "expired" || status == "cancelled") {
		return status
	}

	return "failed"
}

func videoSubmittedAge(taskVideo *entity.TaskVideo) time.Duration {

	since := taskVideo.SubmittedAt
	if since == 0 {
		since = taskVideo.CreatedAt
	}

	if since == 0 {
		return 0
	}

	return time.Duration(gtime.TimestampMilli()-since) * time.Millisecond
}

// 请求已经发给上游, 但不能确定上游没有受理
func isSubmitUnknown(errCode string, err error) bool {
	switch errCode {
	case "timeout", "generation_error":
		return !serrors.IsSubmitRejected(err)
	case "submit_response_invalid":
		return true
	default:
		return false
	}
}

func isUpstreamNotFound(err error) bool {

	requestError := &serrors.RequestError{}
	if errors.As(err, &requestError) {
		return requestError.HttpStatusCode == http.StatusNotFound
	}

	apiError := &serrors.ApiError{}

	return errors.As(err, &apiError) && apiError.HttpStatusCode == http.StatusNotFound
}

func (s *sTaskVideo) markSubmitted(ctx context.Context, taskVideo *entity.TaskVideo) bool {

	filter := videoWorkerFilter(taskVideo)
	filter["submitted_at"] = bson.M{"$in": []any{nil, 0}}

	now := gtime.TimestampMilli()

	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, filter, bson.M{"submitted_at": now}); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			logger.Infof(ctx, "sTaskVideo markSubmitted task: %s already submitted by another worker, skip", taskVideo.Id)
		} else {
			logger.Error(ctx, err)
		}
		return false
	}

	taskVideo.SubmittedAt = now

	return true
}

// 官方接口提交的任务运行中: 状态和响应跟随上游
func (s *sTaskVideo) updateRunningJob(ctx context.Context, taskVideo *entity.TaskVideo, job smodel.VideoJobResponse) {

	status := "in_progress"
	if job.Status == "queued" {
		status = "queued"
	}

	update := bson.M{
		"status":        status,
		"response_data": util.ConvToMap(job.ResponseBytes),
	}

	if status == taskVideo.Status && taskVideo.UpdatedAt > 0 {
		update["updated_at"] = taskVideo.UpdatedAt
	}

	if status == "in_progress" {
		startedAt := taskVideo.UpdatedAt
		if status != taskVideo.Status {
			startedAt = gtime.TimestampMilli()
		}
		update["progress"] = mergeRunningProgress(taskVideo.Progress, job.Progress, progressForElapsed((gtime.TimestampMilli()-startedAt)/1000))
	}

	if _, err := dao.TaskVideo.FindOneAndUpdate(ctx, videoWorkerFilter(taskVideo), update); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		logger.Error(ctx, err)
	}
}

// 转存失败后留到下一轮重试, 重试次数用尽返回 false
func (s *sTaskVideo) retryStorage(ctx context.Context, taskVideo *entity.TaskVideo, errCode string, err error) bool {

	if errCode != "storage_failed" || taskVideo.StorageRetry >= config.Cfg.VideoTask.RetryCount {
		return false
	}

	logger.Errorf(ctx, "sTaskVideo retryStorage task: %s failed: %v, retry: %d/%d", taskVideo.Id, err, taskVideo.StorageRetry+1, config.Cfg.VideoTask.RetryCount)

	if _, e := dao.TaskVideo.FindOneAndUpdate(ctx, videoWorkerFilter(taskVideo), bson.M{"storage_retry": taskVideo.StorageRetry + 1}); e != nil && !errors.Is(e, mongo.ErrNoDocuments) {
		logger.Error(ctx, e)
	}

	return true
}
