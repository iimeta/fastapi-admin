package task_image

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"regexp"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/net/gtrace"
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
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	mcommon "github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	sdk "github.com/iimeta/fastapi-sdk/v2"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"github.com/iimeta/fastapi-sdk/v2/options"
	sutil "github.com/iimeta/fastapi-sdk/v2/util"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sTaskImage struct {
	imageRedsync *redsync.Redsync
}

func init() {
	service.RegisterTaskImage(New())
}

func New() service.ITaskImage {
	return &sTaskImage{
		imageRedsync: redsync.New(goredis.NewPool(redis.UniversalClient)),
	}
}

// 绘图任务详情
func (s *sTaskImage) Detail(ctx context.Context, id string) (*model.TaskImage, error) {

	taskImage, err := dao.TaskImage.FindById(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if service.Session().IsResellerRole(ctx) && taskImage.Rid != service.Session().GetRid(ctx) {
		return nil, errors.ERR_UNAUTHORIZED
	}

	if service.Session().IsUserRole(ctx) && taskImage.UserId != service.Session().GetUserId(ctx) {
		return nil, errors.ERR_UNAUTHORIZED
	}

	detail := &model.TaskImage{
		Id:             taskImage.Id,
		TraceId:        taskImage.TraceId,
		UserId:         taskImage.UserId,
		AppId:          taskImage.AppId,
		Model:          taskImage.Model,
		Action:         taskImage.Action,
		ImageId:        taskImage.ImageId,
		Width:          taskImage.Width,
		Height:         taskImage.Height,
		N:              taskImage.N,
		Quality:        taskImage.Quality,
		Size:           taskImage.Size,
		OutputFormat:   taskImage.OutputFormat,
		ResponseFormat: taskImage.ResponseFormat,
		Prompt:         taskImage.Prompt,
		Progress:       taskImage.Progress,
		Status:         taskImage.Status,
		CompletedAt:    util.FormatDateTime(taskImage.CompletedAt),
		ExpiresAt:      util.FormatDateTime(taskImage.ExpiresAt),
		Error:          taskImage.Error,
		Creator:        util.Desensitize(taskImage.Creator),
		CreatedAt:      util.FormatDateTime(taskImage.CreatedAt),
		UpdatedAt:      util.FormatDateTime(taskImage.UpdatedAt),
	}

	if detail.Error != nil {
		common.ShieldTaskError(ctx, detail.Error, taskImage.UserId, taskImage.Creator)
	}

	if taskImage.ImageUrl != "" {
		detail.ImageUrl = resolveImageUrl(taskImage.ImageUrl)
	}

	if len(taskImage.ImageUrls) > 0 {
		for _, u := range taskImage.ImageUrls {
			detail.ImageUrls = append(detail.ImageUrls, resolveImageUrl(u))
		}
	}

	if service.Session().IsAdminRole(ctx) {
		detail.JobId = taskImage.JobId
		detail.FileName = taskImage.FileName
		detail.FilePath = taskImage.FilePath
		detail.FileNames = taskImage.FileNames
		detail.FilePaths = taskImage.FilePaths
		detail.InputFilePaths = taskImage.InputFilePaths
		detail.ModelAgentId = taskImage.ModelAgentId

		if taskImage.ModelAgent != nil {

			providerName := taskImage.ModelAgent.ProviderId
			if provider, err := dao.Provider.FindById(ctx, taskImage.ModelAgent.ProviderId); err == nil && provider != nil {
				providerName = provider.Name
			}

			detail.ModelAgent = &model.ModelAgent{
				ProviderId:   taskImage.ModelAgent.ProviderId,
				ProviderName: providerName,
				Name:         taskImage.ModelAgent.Name,
				BaseUrl:      taskImage.ModelAgent.BaseUrl,
				Path:         taskImage.ModelAgent.Path,
				Weight:       taskImage.ModelAgent.Weight,
				Remark:       taskImage.ModelAgent.Remark,
			}
		}
	}

	return detail, nil
}

// 绘图任务分页列表
func (s *sTaskImage) Page(ctx context.Context, params model.TaskImagePageReq) (*model.TaskImagePageRes, error) {

	paging := &db.Paging{
		Page:     params.Page,
		PageSize: params.PageSize,
	}

	filter := bson.M{}

	if params.TraceId != "" {
		filter["trace_id"] = gstr.Trim(params.TraceId)
	}

	if service.Session().IsResellerRole(ctx) {
		filter["rid"] = service.Session().GetRid(ctx)
	}

	if service.Session().IsUserRole(ctx) {
		filter["user_id"] = service.Session().GetUserId(ctx)
	} else if params.UserId != 0 {
		filter["user_id"] = params.UserId
	}

	if params.AppId != 0 {
		filter["app_id"] = params.AppId
	}

	if params.ImageId != "" {
		filter["image_id"] = params.ImageId
	}

	if params.ImageUrl != "" {

		if gstr.HasPrefix(params.ImageUrl, "http") {
			if parse, err := url.Parse(params.ImageUrl); err == nil {
				params.ImageUrl = parse.Path
			}
		}

		filter["image_url"] = bson.M{
			"$regex": regexp.QuoteMeta(params.ImageUrl),
		}
	}

	if params.Prompt != "" {
		filter["prompt"] = bson.M{
			"$regex": regexp.QuoteMeta(gstr.Trim(params.Prompt)),
		}
	}

	if params.Quality != "" {
		filter["quality"] = gstr.Trim(params.Quality)
	}

	if service.Session().IsAdminRole(ctx) && len(params.ModelAgents) > 0 {
		filter["model_agent_id"] = bson.M{"$in": params.ModelAgents}
	}

	if params.Status != "" {
		filter["status"] = params.Status
	} else if !service.Session().IsAdminRole(ctx) {
		filter["status"] = bson.M{"$ne": "deleted"}
	}

	if len(params.CreatedAt) > 0 && params.TraceId == "" {
		gte := gtime.NewFromStrFormat(params.CreatedAt[0], time.DateTime).TimestampMilli()
		lte := gtime.NewFromStrLayout(params.CreatedAt[1], time.DateTime).TimestampMilli() + 999
		filter["created_at"] = bson.M{
			"$gte": gte,
			"$lte": lte,
		}
	}

	results, err := dao.TaskImage.FindByPage(ctx, paging, filter, &dao.FindOptions{SortFields: []string{"-created_at"}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	items := make([]*model.TaskImage, 0)
	for _, result := range results {

		image := &model.TaskImage{
			Id:        result.Id,
			TraceId:   result.TraceId,
			UserId:    result.UserId,
			AppId:     result.AppId,
			Model:     result.Model,
			Action:    result.Action,
			ImageId:   result.ImageId,
			Width:     result.Width,
			Height:    result.Height,
			N:         result.N,
			Quality:   result.Quality,
			Size:      result.Size,
			Prompt:    result.Prompt,
			Progress:  result.Progress,
			Status:    result.Status,
			CreatedAt: util.FormatDateTimeMonth(result.CreatedAt),
		}

		if result.Status == "failed" && result.Error != nil {
			image.ErrMsg = common.ConvTaskErrMsg(ctx, result.Error, result.UserId, result.Creator)
		}

		if result.ImageUrl != "" {
			image.ImageUrl = resolveImageUrl(result.ImageUrl)
		}

		if len(result.ImageUrls) > 0 {
			for _, u := range result.ImageUrls {
				image.ImageUrls = append(image.ImageUrls, resolveImageUrl(u))
			}
		}

		if service.Session().IsAdminRole(ctx) {
			image.TotalTime = taskImageTotalTime(result)
		}

		items = append(items, image)
	}

	return &model.TaskImagePageRes{
		Items: items,
		Paging: &model.Paging{
			Page:     paging.Page,
			PageSize: paging.PageSize,
			Total:    paging.Total,
		},
	}, nil
}

// 绘图任务详情复制字段值
func (s *sTaskImage) CopyField(ctx context.Context, params model.TaskImageCopyFieldReq) (string, error) {

	result, err := dao.TaskImage.FindById(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	if service.Session().IsResellerRole(ctx) && result.Rid != service.Session().GetRid(ctx) {
		return "", errors.ERR_UNAUTHORIZED
	}

	if service.Session().IsUserRole(ctx) && result.UserId != service.Session().GetUserId(ctx) {
		return "", errors.ERR_UNAUTHORIZED
	}

	switch params.Field {
	case "creator":
		return result.Creator, nil
	}

	return "", nil
}

// 绘图任务重新生成
func (s *sTaskImage) Regenerate(ctx context.Context, id string) error {

	taskImage, err := dao.TaskImage.FindOneAndUpdate(ctx, bson.M{
		"_id": id,
		"status": bson.M{
			"$in": []string{"in_progress", "failed"},
		},
	}, bson.M{
		"status":        "queued",
		"progress":      0,
		"error":         nil,
		"requeue_count": 0,
	})
	if err != nil {

		if errors.Is(err, mongo.ErrNoDocuments) {
			return errors.New("任务不在进行中或已失败状态, 无法重新生成")
		}

		logger.Error(ctx, err)
		return err
	}

	if taskImage != nil && taskImage.TraceId != "" {
		if err = dao.LogImage.UpdateOne(ctx, bson.M{"trace_id": taskImage.TraceId}, bson.M{
			"status":  1,
			"err_msg": "",
		}); err != nil {
			logger.Error(ctx, err)
			return err
		}
	}

	return nil
}

// 绘图任务批量操作
func (s *sTaskImage) BatchOperate(ctx context.Context, params model.TaskImageBatchOperateReq) error {

	switch params.Action {
	case consts.ACTION_REGENERATE:
		for _, id := range params.Ids {
			// 跳过不可重新生成的任务(如已完成、已过期等), 不中断整个批次
			if err := s.Regenerate(ctx, id); err != nil {
				logger.Error(ctx, err)
			}
		}
	}

	return nil
}

// 绘图任务
func (s *sTaskImage) Task(ctx context.Context) {

	logger.Info(ctx, "sTaskImage Task start")

	now := gtime.TimestampMilli()

	mutex := s.imageRedsync.NewMutex(consts.TASK_IMAGE_LOCK_KEY, redsync.WithExpiry(config.Cfg.ImageTask.LockMinutes*time.Minute))
	if err := mutex.LockContext(ctx); err != nil {
		logger.Info(ctx, "sTaskImage Task", err)
		logger.Debugf(ctx, "sTaskImage Task end time: %d", gtime.TimestampMilli()-now)
		return
	}
	logger.Debug(ctx, "sTaskImage Task lock")

	defer func() {
		if ok, err := mutex.UnlockContext(ctx); !ok || err != nil {
			logger.Error(ctx, err)
		} else {
			logger.Debug(ctx, "sTaskImage Task unlock")
		}
		logger.Debugf(ctx, "sTaskImage Task end time: %d", gtime.TimestampMilli()-now)
	}()

	// 计算僵死判定阈值: 服务重启或worker协程异常退出会导致任务一直停留在in_progress, 既不重试也不过期
	// 这里不单独写库, 而是把in_progress一并查出, 在内存里判断: updated_at超过最大处理时长仍未变化的视为僵死, 重新提升处理; 否则视为正在运行
	reclaimMillis := (config.Cfg.ImageTask.Reclaim * time.Second).Milliseconds()
	if reclaimMillis <= 0 {
		// 自动按单次超时 ×(重试次数+1)推算最大处理时长
		timeout := config.Cfg.ImageTask.Timeout
		if timeout <= 0 {
			timeout = config.Cfg.Base.LongTimeout
		}
		retryCount := config.Cfg.ImageTask.RetryCount
		if retryCount < 0 {
			retryCount = 0
		}
		reclaimMillis = (timeout * time.Duration(retryCount+1) * time.Second).Milliseconds()
	}

	// updated_at早于staleBefore的in_progress任务视为僵死; reclaimMillis<=0时不回收(staleBefore为0, 不会有任务命中)
	var staleBefore int64
	if reclaimMillis > 0 {
		staleBefore = now - reclaimMillis
	}

	taskImages, err := dao.TaskImage.Find(ctx, bson.M{"status": bson.M{"$in": []string{"queued", "in_progress"}}}, &dao.FindOptions{SortFields: []string{"created_at"}})
	if err != nil {
		logger.Error(ctx, err)
		return
	}

	// 进行中数量限制: 0为不限制, 大于0则限制同时进行中的任务数量
	// availableSlots为本轮还可(重新)提升为进行中的任务数量, 小于0表示不限制
	availableSlots := -1
	if config.Cfg.ImageTask.ConcurrencyLimit > 0 {
		// 统计真正在运行(未僵死)的in_progress数量, 僵死的不计入(本轮会被重新提升)
		liveInProgress := 0
		for _, taskImage := range taskImages {
			if taskImage.Status == "in_progress" && taskImage.UpdatedAt >= staleBefore {
				liveInProgress++
			}
		}
		if availableSlots = config.Cfg.ImageTask.ConcurrencyLimit - liveInProgress; availableSlots < 0 {
			availableSlots = 0
		}
	}

	var queuedTasks []*entity.TaskImage

	for _, taskImage := range taskImages {

		// 正在运行(未僵死)的in_progress任务跳过; 僵死的往下走重新提升处理
		if taskImage.Status == "in_progress" && taskImage.UpdatedAt >= staleBefore {
			// 巡检顺带推进伪进度(画图无真实进度), 由Task每轮按已耗时驱动, 重启后仍能续推, 无需常驻协程
			s.advanceFakeProgress(ctx, now, taskImage)
			continue
		}

		// 已达到进行中数量上限, 本轮不再(重新)提升任务为进行中
		if availableSlots == 0 {
			continue
		}

		// 提升为进行中时不重置progress: queued任务创建时progress已为0, 超时续轮询/回收的任务保留已有进度避免进度条倒退, 仅Regenerate(全新生图)才显式归零
		if err = dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{"status": "in_progress", "error": nil}); err != nil {
			logger.Error(ctx, err)
			continue
		}

		queuedTasks = append(queuedTasks, taskImage)

		if availableSlots > 0 {
			availableSlots--
		}
	}

	for _, taskImage := range queuedTasks {
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			ctx, _ = gtrace.WithTraceID(ctx, taskImage.TraceId)

			s.processImageTask(ctx, taskImage)

		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	// 任务调度完成后, 统一清理过期任务和残留文件
	s.cleanExpiredAndFiles(ctx, now)

	if _, err := redis.Set(ctx, consts.TASK_IMAGE_END_TIME_KEY, gtime.TimestampMilli()); err != nil {
		logger.Error(ctx, err)
	}
}

func (s *sTaskImage) processImageTask(ctx context.Context, taskImage *entity.TaskImage) {

	logImages, err := dao.LogImage.Find(ctx, bson.M{
		"trace_id": taskImage.TraceId,
		"action":   bson.M{"$in": []string{"generations", "edits"}},
		"status":   bson.M{"$in": []int{1, -1}},
	}, &dao.FindOptions{SortFields: []string{"-created_at"}})
	if err != nil {
		logger.Error(ctx, err)
		s.failTask(ctx, taskImage.Id, "log_not_found", err.Error(), nil)
		return
	}

	// 择优: 有成功日志则优先取最新的成功日志(即下游重试后最新可用代理), 一条成功都没有才取最新的失败日志
	logImage := pickBestLogImage(logImages)

	// 暂无可用日志(提交日志尚未落库, 与 TaskImage 插入存在极短时间窗)则置回排队, 下一轮再处理
	// 必须有上限: 日志若始终不存在(如仅有中止/重试状态日志)会无限"排队中→进行中"循环; 以创建时间计, 超过单次超时仍无可用日志则判失败
	if logImage == nil {
		waitTimeout := config.Cfg.ImageTask.Timeout * time.Second
		if waitTimeout <= 0 {
			waitTimeout = config.Cfg.Base.LongTimeout * time.Second
		}
		if waitTimeout > 0 && taskImage.CreatedAt > 0 && gtime.TimestampMilli()-taskImage.CreatedAt >= waitTimeout.Milliseconds() {
			logger.Errorf(ctx, "sTaskImage processImageTask task: %s no available log_image until timeout, mark task failed", taskImage.Id)
			s.failTask(ctx, taskImage.Id, "log_not_found", "no available log_image", nil)
			return
		}
		if err = dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{"status": "queued", "error": nil}); err != nil {
			logger.Error(ctx, err)
		}
		return
	}

	// 没有任何成功日志, 全是失败: 直接判失败
	if logImage.Status == -1 {
		logger.Infof(ctx, "sTaskImage processImageTask task: %s all log_image failed, mark task failed directly", taskImage.Id)
		s.failTask(ctx, taskImage.Id, "log_failed", logImage.ErrMsg, nil, logImage.Id)
		return
	}

	// 成功日志理论上必带代理, 兜底防空指针
	if logImage.ModelAgent == nil {
		logger.Errorf(ctx, "sTaskImage processImageTask task: %s log_image: %s has no model_agent", taskImage.Id, logImage.Id)
		s.failTask(ctx, taskImage.Id, "model_agent_not_found", "log_image has no model_agent", nil, logImage.Id)
		return
	}

	provider, err := dao.Provider.FindById(ctx, logImage.ModelAgent.ProviderId)
	if err != nil {
		logger.Error(ctx, err)
		s.failTask(ctx, taskImage.Id, "provider_not_found", err.Error(), nil, logImage.Id)
		return
	}

	timeout := config.Cfg.ImageTask.Timeout * time.Second
	if timeout <= 0 {
		timeout = config.Cfg.Base.LongTimeout * time.Second
	}

	retryCount := config.Cfg.ImageTask.RetryCount
	if retryCount < 0 {
		retryCount = 0
	}

	var (
		response smodel.ImageResponse
		errCode  string

		imageUrl  string
		fileName  string
		filePath  string
		imageUrls []string
		fileNames []string
		filePaths []string

		errorAgentIds = make([]string, 0)
		errorKeys     = make([]string, 0)
		cachedEditReq *smodel.ImageEditRequest
	)

	sizeCheckGroup := loadImageSizeCheckGroup(ctx, logImage)
	enableSizeCheck := imageSizeCheckEnabled(sizeCheckGroup)
	maxSizeRetry := 0
	sizeMismatchAttempts := 0

	if enableSizeCheck {
		agents, _, _ := s.listCandidateAgents(ctx, taskImage, logImage)
		maxSizeRetry = imageSizeCheckMaxRetry(sizeCheckGroup, len(agents))
	}

	for attempt := 0; ; attempt++ {

		// 需要重新提交时(无上游句柄)才换代理; 已有 job_id 的续轮询必须留在原代理
		if attempt > 0 && taskImage.JobId == "" {
			agentChanged, e := s.switchRetryAgent(ctx, taskImage, logImage, errorAgentIds, errorKeys, attempt)
			if e != nil {
				logger.Errorf(ctx, "sTaskImage processImageTask task: %s switch agent failed: %v, retry current agent", taskImage.Id, e)
			} else if agentChanged && logImage.ModelAgent != nil {
				provider, err = dao.Provider.FindById(ctx, logImage.ModelAgent.ProviderId)
				if err != nil {
					logger.Error(ctx, err)
					s.failTask(ctx, taskImage.Id, "provider_not_found", err.Error(), nil, logImage.Id)
					return
				}
			}
		}

		taskCtx, cancel := context.WithTimeout(ctx, timeout)

		if config.Cfg.ImageTask.SubmitMode == 2 {
			response, errCode, err = s.requestImageAsync(taskCtx, taskImage, logImage, provider, timeout)
		} else {
			response, errCode, err = s.requestImageSync(taskCtx, taskImage, logImage, provider, timeout, &cachedEditReq)
		}

		cancel()

		if err == nil && config.Cfg.ImageTask.IsEnableStorage && len(response.Data) > 0 {

			imageUrl, fileName, filePath = "", "", ""
			imageUrls, fileNames, filePaths = nil, nil, nil

			storageDir := config.Cfg.ImageTask.StorageDir

			if storageDir == "" {
				storageDir = "./resource/public/image/"
			} else if !gstr.HasSuffix(storageDir, "/") {
				storageDir = storageDir + "/"
			}

			outputFormat := taskImage.OutputFormat
			if outputFormat == "" {
				outputFormat = "png"
			}

			for i, imageData := range response.Data {

				curFileName := fmt.Sprintf("%s%d_image.%s", taskImage.ImageId, i, outputFormat)

				var imageBytes []byte

				if len(imageData.B64Json) > 0 {
					if decoded, err := base64.StdEncoding.DecodeString(imageData.B64Json); err == nil {
						imageBytes = decoded
					} else {
						logger.Error(ctx, err)
					}
				} else if len(imageData.Url) > 0 {

					if gstr.HasPrefix(imageData.Url, "data:") {

						if decoded, err := decodeDataURI(imageData.Url); err == nil {
							imageBytes = decoded
						} else {
							logger.Error(ctx, err)
						}

					} else if gstr.HasPrefix(imageData.Url, "http") {

						if body, _, err := s.downloadImage(ctx, imageData.Url, timeout); err != nil {
							logger.Error(ctx, err)
						} else {
							imageBytes = body
						}
					}
				}

				if imageBytes == nil {
					continue
				}

				if err = gfile.PutBytes(storageDir+curFileName, imageBytes); err != nil {
					logger.Error(ctx, err)
					continue
				}

				var curImageUrl string
				if gstr.HasPrefix(storageDir, "./resource/public/") {
					curImageUrl = "/public/" + gstr.TrimLeftStr(storageDir, "./resource/public/") + curFileName
				} else if config.Cfg.ImageTask.StorageBaseUrl == "" {
					curImageUrl = "/open/image/" + curFileName
				} else {
					curImageUrl = curFileName
				}

				// 第一张保持向后兼容
				if i == 0 {
					imageUrl = curImageUrl
					fileName = curFileName
					filePath = storageDir + curFileName
				}

				imageUrls = append(imageUrls, curImageUrl)
				fileNames = append(fileNames, curFileName)
				filePaths = append(filePaths, storageDir+curFileName)
			}

			// 开启了存储但一张图都没存下来, 视为失败走重试
			if len(imageUrls) == 0 {
				err = errors.New("no image saved to storage")
				errCode = "storage_failed"
				logger.Errorf(ctx, "sTaskImage processImageTask task: %s response has %d data but no image saved", taskImage.Id, len(response.Data))
			}
		}

		if enableSizeCheck && err == nil {
			if e := s.checkGeneratedImageSize(ctx, taskImage, response, timeout); e != nil {
				err = e
				errCode = "image_size_mismatch"
				taskImage.JobId = ""
				if uerr := dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{"job_id": ""}); uerr != nil {
					logger.Error(ctx, uerr)
				}
				for _, fp := range filePaths {
					if fp != "" {
						if rerr := gfile.RemoveFile(fp); rerr != nil {
							logger.Error(ctx, rerr)
						}
					}
				}
				imageUrl, fileName, filePath = "", "", ""
				imageUrls, fileNames, filePaths = nil, nil, nil
			}
		}

		if err == nil {
			break
		}

		if errCode == "image_size_mismatch" {
			if sizeMismatchAttempts >= maxSizeRetry {
				logger.Error(ctx, err)
				s.failTask(ctx, taskImage.Id, errCode, err.Error(), util.ConvToMap(response.ResponseBytes), logImage.Id)
				return
			}
			if latest, e := dao.TaskImage.FindById(ctx, taskImage.Id); e != nil {
				logger.Error(ctx, e)
			} else if latest.Status != "in_progress" {
				logger.Infof(ctx, "sTaskImage processImageTask task: %s status is %s, skip size mismatch retry", taskImage.Id, latest.Status)
				return
			}
			sizeMismatchAttempts++
			errorAgentIds = appendUnique(errorAgentIds, logImage.ModelAgentId)
			logger.Errorf(ctx, "sTaskImage processImageTask task: %s image size mismatch, retry: %d/%d", taskImage.Id, sizeMismatchAttempts, maxSizeRetry)
			continue
		}

		// 仅异步 & 接口异常型超时(retrieve_error, B类): 上游接口异常但任务大概率仍在进行, 置回queued并保留job_id,
		// 交由下一轮cron凭job_id续轮询, 避免重新提交导致上游重复出图与重复计费
		// 注意: 上游任务一直进行直到超过配置窗口的正常超时(errCode=="timeout", A类)不在此拦截, 继续往下走原有的"清job_id重新提交"重试逻辑
		// 置回queued次数持久化在任务上(requeue_count), 跨轮累计; 超过RetryCount后不再续轮询, 清空job_id按正常失败/重试逻辑处理,
		// 否则上游retrieve持续报错(如5xx)时: 本轮pollImageJob判死 → requeue → 下一轮重新提升in_progress → 再判死 → 再requeue, 无限循环
		if config.Cfg.ImageTask.SubmitMode == 2 && errCode == "retrieve_error" {
			if taskImage.RequeueCount < retryCount {
				logger.Infof(ctx, "sTaskImage processImageTask task: %s async upstream api abnormal, requeue to resume next round: %d/%d", taskImage.Id, taskImage.RequeueCount+1, retryCount)
				s.requeueTask(ctx, taskImage.Id)
				return
			}
			logger.Errorf(ctx, "sTaskImage processImageTask task: %s async upstream api abnormal, requeue count exceeded: %d/%d, give up job_id: %s", taskImage.Id, taskImage.RequeueCount, retryCount, taskImage.JobId)
			s.resetRequeue(ctx, taskImage)
		}

		// 依据配置判断该错误是否需要重试及是否需要自动禁用密钥
		isRetry, isDisabled := common.IsNeedRetry(err)

		// 命中自动禁用错误: 异步禁用本次使用的密钥, 与fastapi运行时行为保持一致
		if isDisabled {
			// 闭包异步执行, 先取出本次失败的密钥和错误信息: 重试循环下一轮会切换 logImage.Key 并覆盖 err
			disabledKey, disabledErrMsg := logImage.Key, err.Error()
			if e := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

				service.Key().AutoDisabled(ctx, disabledKey, disabledErrMsg)

			}, nil); e != nil {
				logger.Error(ctx, e)
			}
		}

		// 超时(errCode=="timeout")属处理窗口耗尽而非上游明确报错, 保留原有重试语义, 不受配置白名单限制;
		// 其余错误命中不重试错误、未命中自动重试白名单或自动重试关闭时, 直接置为失败, 不再重试
		if errCode != "timeout" && !isRetry {
			logger.Errorf(ctx, "sTaskImage processImageTask task: %s failed: %s, error: %v, no need to retry by config", taskImage.Id, errCode, err)
			s.failTask(ctx, taskImage.Id, errCode, err.Error(), util.ConvToMap(response.ResponseBytes), logImage.Id)
			return
		}

		if attempt < retryCount {

			// 重试前回查任务状态, 若已不在进行中(已被其它进程完成、被管理员重置或删除等), 则无需重试, 直接退出
			if latest, e := dao.TaskImage.FindById(ctx, taskImage.Id); e != nil {
				logger.Error(ctx, e)
			} else if latest.Status != "in_progress" {
				logger.Infof(ctx, "sTaskImage processImageTask task: %s status is %s, no need to retry, skip", taskImage.Id, latest.Status)
				return
			}

			errorAgentIds = appendUnique(errorAgentIds, logImage.ModelAgentId)
			errorKeys = appendUnique(errorKeys, logImage.Key)

			logger.Errorf(ctx, "sTaskImage processImageTask task: %s failed: %s, retry: %d/%d", taskImage.Id, errCode, attempt+1, retryCount)
			continue
		}

		logger.Error(ctx, err)
		s.failTask(ctx, taskImage.Id, errCode, err.Error(), util.ConvToMap(response.ResponseBytes), logImage.Id)
		return
	}

	completedAt := gtime.TimestampMilli() / 1000
	var expiresAt int64

	if config.Cfg.ImageTask.IsEnableStorage {
		// 开启转储: 图片已落本地, 过期时间按本地配置(StorageExpiresAt)计算
		if len(imageUrls) > 0 && config.Cfg.ImageTask.StorageExpiresAt > 0 {
			expiresAt = gtime.NewFromTimeStamp(completedAt).Add(config.Cfg.ImageTask.StorageExpiresAt * time.Minute).Unix()
		}
	} else if config.Cfg.ImageTask.SubmitMode == 2 {
		// 未开启转储 + 异步: 上游(同款系统)已托管图片, 直接透传上游返回的地址与过期时间, 不再本地下载与落盘
		var job smodel.ImageJobResponse
		if response.ResponseBytes != nil {
			if err := json.Unmarshal(response.ResponseBytes, &job); err != nil {
				logger.Error(ctx, err)
			}
		}

		imageUrl = job.ImageUrl
		imageUrls = job.ImageUrls

		// 兜底补齐: 上游只给单值、只给列表、或仅在 data 里给地址时, 统一对齐单值与列表
		if imageUrl == "" && len(imageUrls) > 0 {
			imageUrl = imageUrls[0]
		}
		if len(imageUrls) == 0 {
			if imageUrl != "" {
				imageUrls = []string{imageUrl}
			} else {
				for _, d := range job.Data {
					if d.Url != "" {
						imageUrls = append(imageUrls, d.Url)
					}
				}
				if len(imageUrls) > 0 {
					imageUrl = imageUrls[0]
				}
			}
		}

		// 过期时间以上游为准; 上游未返回则为0(不过期, 也不参与本地过期清理)
		if job.ExpiresAt != nil {
			expiresAt = *job.ExpiresAt
		}
	}

	responseData := make(map[string]any)
	if response.ResponseBytes != nil {
		if err := json.Unmarshal(response.ResponseBytes, &responseData); err != nil {
			logger.Error(ctx, err)
		} else {
			if data, ok := responseData["data"].([]any); ok {
				for _, d := range data {
					if v, ok := d.(map[string]any); ok {
						v["b64_json"] = ""
						if gstr.HasPrefix(gconv.String(v["url"]), "data:") {
							v["url"] = ""
						}
					}
				}
			} else if candidates, ok := responseData["candidates"].([]any); ok {
				for _, c := range candidates {
					if v, ok := c.(map[string]any); ok {
						if content, ok := v["content"].(map[string]any); ok {
							if parts, ok := content["parts"].([]any); ok {
								for _, part := range parts {
									if p, ok := part.(map[string]any); ok {
										if inlineData, ok := p["inlineData"].(map[string]any); ok {
											inlineData["data"] = ""
										}
										p["thoughtSignature"] = ""
									}
								}
							}
						}
					}
				}
			}
		}
	}

	// 通过CAS抢占任务完成: 仅当任务仍为进行中时才落库, 避免被管理员重新生成后多个进程重复完成、重复覆盖、重复计费
	if _, err = dao.TaskImage.FindOneAndUpdate(ctx, bson.M{
		"_id":    taskImage.Id,
		"status": "in_progress",
	}, bson.M{
		"progress":       100,
		"status":         "completed",
		"completed_at":   completedAt,
		"expires_at":     expiresAt,
		"image_url":      imageUrl,
		"image_urls":     imageUrls,
		"file_name":      fileName,
		"file_names":     fileNames,
		"file_path":      filePath,
		"file_paths":     filePaths,
		"response_data":  responseData,
		"model_agent_id": taskImage.ModelAgentId,
		"model_agent":    taskImage.ModelAgent,
		"error":          nil,
	}); err != nil {

		// 任务已不在进行中, 说明已被其它进程完成或被重置/删除, 跳过且不计费
		if errors.Is(err, mongo.ErrNoDocuments) {
			logger.Infof(ctx, "sTaskImage processImageTask task: %s already handled by another worker, skip", taskImage.Id)
			// 抢占失败(任务已被删除/重置), 清理本次已落盘的孤儿文件, 避免无人回收
			for _, fp := range filePaths {
				if e := gfile.RemoveFile(fp); e != nil {
					logger.Error(ctx, e)
				}
			}
			return
		}

		logger.Error(ctx, err)
		return
	}

	if n := len(response.Data); n > 0 {

		if logImage.Spend.ImageGeneration != nil {
			logImage.Spend.ImageGeneration.N = n
		}

		if logImage.Spend.LayerDecomp != nil {
			logImage.Spend.LayerDecomp.N = n
		}
	}

	var modelPricing *mcommon.Pricing
	if logImage.ModelId != "" {
		if m, err := dao.Model.FindById(ctx, logImage.ModelId); err == nil && m != nil {
			modelPricing = &m.Pricing
		} else if err != nil {
			logger.Error(ctx, err)
		}
	}

	if modelPricing != nil {
		common.EnsureSpendPricing(&logImage.Spend, *modelPricing)
	}

	common.Billing(ctx, response.Usage, &logImage.Spend)

	var sizes []string

	for _, d := range response.Data {
		if d.Size != "" {
			sizes = append(sizes, d.Size)
		}
	}

	if len(sizes) > 0 && modelPricing != nil {
		common.RecalcImageOutputSpend(&logImage.Spend, sizes, *modelPricing)
	}

	common.SanitizeSpendForStore(&logImage.Spend)

	if err = common.RecordSpend(ctx, logImage.UserId, logImage.AppId, logImage.Creator, logImage.Rid, logImage.Key, logImage.Spend); err != nil {
		logger.Error(ctx, err)
		return
	}

	if err = dao.LogImage.UpdateById(ctx, logImage.Id, bson.M{
		"spend":          logImage.Spend,
		"model_agent_id": logImage.ModelAgentId,
		"model_agent":    logImage.ModelAgent,
		"key":            logImage.Key,
	}); err != nil {
		logger.Error(ctx, err)
		return
	}

	// 将转储文件信息同步更新到LogImage, 以支持日志查询和定时清理
	if len(imageUrls) > 0 {

		logImageData := make([]mcommon.ImageData, 0, len(imageUrls))
		for i, u := range imageUrls {
			data := mcommon.ImageData{
				// 开启转储时拼本地前缀; 未开启转储时上游地址已完整, 原样使用
				URL: resolveImageUrl(u),
			}
			// 仅开启转储时才有本地文件路径, 未开启转储时 filePaths 为空
			if i < len(filePaths) {
				data.FilePath = filePaths[i]
			}
			if i < len(response.Data) {
				data.RevisedPrompt = response.Data[i].RevisedPrompt
			}
			logImageData = append(logImageData, data)
		}

		logUpdate := bson.M{"image_data": logImageData}
		if expiresAt > 0 {
			logUpdate["expires_at"] = expiresAt
		}

		if err = dao.LogImage.UpdateById(ctx, logImage.Id, logUpdate); err != nil {
			logger.Error(ctx, err)
		}
	}
}

// 统一清理过期任务和残留文件
// 1. 已完成且已过期的任务: 标记为expired, 删除输出文件和输入转储文件
// 2. 已失败/已删除但仍残留文件的任务: 删除输入转储文件
func (s *sTaskImage) cleanExpiredAndFiles(ctx context.Context, now int64) {

	// 第一批: 已完成且已过期 → 标记expired + 清理所有文件
	expiredTasks, err := dao.TaskImage.Find(ctx, bson.M{
		"status":     "completed",
		"expires_at": bson.M{"$gt": 0, "$lte": now / 1000},
	})
	if err != nil {
		logger.Error(ctx, err)
	}

	for _, taskImage := range expiredTasks {

		update := bson.M{"status": "expired"}

		// 清理输出文件
		if config.Cfg.ImageTask.StorageExpiredDelete {

			// 删除本地输出文件(仅开启转储时存在)
			if taskImage.FilePath != "" {
				if err := gfile.RemoveFile(taskImage.FilePath); err != nil {
					logger.Error(ctx, err)
				}
			}

			for _, fp := range taskImage.FilePaths {
				if fp != "" && fp != taskImage.FilePath {
					if err := gfile.RemoveFile(fp); err != nil {
						logger.Error(ctx, err)
					}
				}
			}

			// 过期后清空图片地址与文件信息:
			//   开启转储 → 本地文件已删
			//   未开启转储 → 上游到期已删图, 记录里的上游地址已失效
			// 只要记录里还挂着地址或文件信息, 就一并清空, 不再依赖是否存在本地文件
			if taskImage.ImageUrl != "" || len(taskImage.ImageUrls) > 0 || taskImage.FilePath != "" || len(taskImage.FilePaths) > 0 {
				update["image_url"] = ""
				update["image_urls"] = nil
				update["file_name"] = ""
				update["file_names"] = nil
				update["file_path"] = ""
				update["file_paths"] = nil
			}
		}

		// 清理输入转储文件
		if len(taskImage.InputFilePaths) > 0 {
			for _, fp := range taskImage.InputFilePaths {
				if fp != "" {
					if err := gfile.RemoveFile(fp); err != nil {
						logger.Error(ctx, err)
					}
				}
			}
			update["input_file_paths"] = nil
		}

		if err := dao.TaskImage.UpdateById(ctx, taskImage.Id, update); err != nil {
			logger.Error(ctx, err)
		}
	}

	// 第二批: 已失败/已删除且仍残留文件 → 清理所有文件
	staleTasks, err := dao.TaskImage.Find(ctx, bson.M{
		"status": bson.M{"$in": []string{"failed", "deleted"}},
		"$or": bson.A{
			bson.M{"file_path": bson.M{"$exists": true, "$ne": ""}},
			bson.M{"file_paths": bson.M{"$exists": true, "$not": bson.M{"$size": 0}, "$ne": nil}},
			bson.M{"input_file_paths": bson.M{"$exists": true, "$not": bson.M{"$size": 0}, "$ne": nil}},
		},
	})
	if err != nil {
		logger.Error(ctx, err)
	}

	for _, taskImage := range staleTasks {

		// 未配置过期时间或创建时间未超过过期期限, 暂不清理
		if config.Cfg.ImageTask.StorageExpiresAt <= 0 {
			continue
		}

		expiresAtMillis := taskImage.CreatedAt + (config.Cfg.ImageTask.StorageExpiresAt * time.Minute).Milliseconds()
		if expiresAtMillis > now {
			continue
		}

		// 清理输出文件
		if taskImage.FilePath != "" {
			if err := gfile.RemoveFile(taskImage.FilePath); err != nil {
				logger.Error(ctx, err)
			}
		}

		for _, fp := range taskImage.FilePaths {
			if fp != "" && fp != taskImage.FilePath {
				if err := gfile.RemoveFile(fp); err != nil {
					logger.Error(ctx, err)
				}
			}
		}

		// 清理输入转储文件
		for _, fp := range taskImage.InputFilePaths {
			if fp != "" {
				if err := gfile.RemoveFile(fp); err != nil {
					logger.Error(ctx, err)
				}
			}
		}

		if err := dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{
			"image_url":        "",
			"image_urls":       nil,
			"file_name":        "",
			"file_names":       nil,
			"file_path":        "",
			"file_paths":       nil,
			"input_file_paths": nil,
		}); err != nil {
			logger.Error(ctx, err)
		}
	}
}

// 按进行中已耗时(秒)计算伪进度档位: 30s→20, 60s→40, 90s→60, 120s→80, 150s→90, 180s→95, 210s→99, 此后维持99, 不足30s为0
func progressForElapsed(elapsedSec int64) int {
	switch {
	case elapsedSec >= 210:
		return 99
	case elapsedSec >= 180:
		return 95
	case elapsedSec >= 150:
		return 90
	case elapsedSec >= 120:
		return 80
	case elapsedSec >= 90:
		return 60
	case elapsedSec >= 60:
		return 40
	case elapsedSec >= 30:
		return 20
	default:
		return 0
	}
}

// 在Task()巡检中推进伪进度: 依据进行中已耗时(now-updated_at)计算应达档位, 仅在更高时CAS推进
// 进度写库时显式保留updated_at, 既不影响僵死回收判定, 也不会因写进度而刷新存活时间
func (s *sTaskImage) advanceFakeProgress(ctx context.Context, now int64, taskImage *entity.TaskImage) {

	target := progressForElapsed((now - taskImage.UpdatedAt) / 1000)
	if target <= taskImage.Progress {
		return
	}

	// CAS: 仍为进行中且进度未被更高值(如完成的100)覆盖时才更新; 用$not兼容progress字段缺失($lt不匹配缺失字段)
	if _, err := dao.TaskImage.FindOneAndUpdate(ctx, bson.M{
		"_id":      taskImage.Id,
		"status":   "in_progress",
		"progress": bson.M{"$not": bson.M{"$gte": target}},
	}, bson.M{
		"progress":   target,
		"updated_at": taskImage.UpdatedAt,
	}); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return
		}
		logger.Error(ctx, err)
	}
}

func (s *sTaskImage) requeueTask(ctx context.Context, taskId string) {

	// 仅当任务仍为进行中时才置回排队中, 避免覆盖已被重新生成、重置或删除的任务; 保留job_id以便下一轮续轮询
	if _, err := dao.TaskImage.FindOneAndUpdate(ctx, bson.M{
		"_id":    taskId,
		"status": "in_progress",
	}, bson.M{
		"status": "queued",
		"$inc":   bson.M{"requeue_count": 1},
	}); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return
		}
		logger.Error(ctx, err)
	}
}

// 放弃续轮询: 清空上游句柄, 后续按正常失败/重试(重新提交)逻辑处理
// 注意不重置requeue_count: 否则重新提交后再遇retrieve_error又会重新累计requeue, 仍是无限循环; 仅Regenerate时归零
func (s *sTaskImage) resetRequeue(ctx context.Context, taskImage *entity.TaskImage) {

	taskImage.JobId = ""

	if err := dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{
		"job_id": "",
	}); err != nil {
		logger.Error(ctx, err)
	}
}

func (s *sTaskImage) failTask(ctx context.Context, taskId, code, message string, responseData map[string]any, logImageId ...string) {

	// 失败时也记录响应数据: 有上游响应则落上游原文, 否则按错误信息构造, 便于任务详情查看与排查
	if len(responseData) == 0 {
		responseData = map[string]any{
			"status": "failed",
			"error": map[string]any{
				"code":    code,
				"message": message,
			},
		}
	}

	// 仅当任务仍为进行中时才置为失败, 避免旧任务的失败覆盖已被重新生成并完成的新结果
	if _, err := dao.TaskImage.FindOneAndUpdate(ctx, bson.M{
		"_id":    taskId,
		"status": "in_progress",
	}, bson.M{
		"status":        "failed",
		"error":         &smodel.ImageError{Code: code, Message: message},
		"response_data": responseData,
	}); err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			logger.Error(ctx, err)
		}
		return
	}

	// 任务确实被置为失败(CAS成功), 同步更新对应绘图日志的状态与错误信息
	if len(logImageId) > 0 && logImageId[0] != "" {
		if err := dao.LogImage.UpdateById(ctx, logImageId[0], bson.M{
			"status":  -1,
			"err_msg": message,
		}); err != nil {
			logger.Error(ctx, err)
		}
	}
}

// 同步提交绘图任务, 阻塞等待上游返回结果
func (s *sTaskImage) requestImageSync(ctx context.Context, taskImage *entity.TaskImage, logImage *entity.LogImage, provider *entity.Provider, timeout time.Duration, cachedEditReq **smodel.ImageEditRequest) (smodel.ImageResponse, string, error) {

	var response smodel.ImageResponse

	upstreamModel := s.prepareUpstreamModel(ctx, taskImage, logImage)

	adapter := sdk.NewAdapter(ctx, &options.AdapterOptions{
		Provider: provider.Code,
		Model:    upstreamModel,
		Key:      logImage.Key,
		BaseUrl:  logImage.ModelAgent.BaseUrl,
		Path:     logImage.ModelAgent.Path,
		Timeout:  timeout,
		ProxyUrl: config.Cfg.Http.ProxyUrl,
	})

	if taskImage.Action == "edits" {

		var (
			imageEditReq smodel.ImageEditRequest
			err          error
		)

		dataFormat := 0
		if config.Cfg != nil && config.Cfg.ImageTask != nil {
			dataFormat = config.Cfg.ImageTask.DataFormat
		}

		if dataFormat == 2 {
			imageEditReq, err = s.buildImageEditRequestByURL(ctx, taskImage)
		} else if cachedEditReq != nil && *cachedEditReq != nil {
			imageEditReq = **cachedEditReq
			imageEditReq.Model = requestDataModel(taskImage)
		} else {
			imageEditReq, err = s.buildImageEditRequest(ctx, taskImage)
		}

		if err != nil {
			return response, "build_edit_request_error", err
		}

		if cachedEditReq != nil && dataFormat != 2 && isCachedImageEditRequest(imageEditReq) {
			cache := imageEditReq
			*cachedEditReq = &cache
		}

		if response, err = adapter.ImageEdits(ctx, imageEditReq); err != nil {
			errCode := "edit_error"
			if ctx.Err() != nil {
				errCode = "timeout"
			}
			return response, errCode, err
		}

	} else {

		requestBytes, err := gjson.Encode(taskImage.RequestData)
		if err != nil {
			return response, "request_encode_error", err
		}

		if response, err = adapter.ImageGenerations(ctx, requestBytes); err != nil {
			errCode := "generation_error"
			if ctx.Err() != nil {
				errCode = "timeout"
			}
			return response, errCode, err
		}
	}

	// 上游返回成功但无图像数据视为失败, 不能落库为已完成更不能计费
	if len(response.Data) == 0 {
		return response, "no_image", errors.New("no image in response")
	}

	return response, "", nil
}

// 异步提交绘图任务, 复用适配器提交后轮询上游任务状态
func (s *sTaskImage) requestImageAsync(ctx context.Context, taskImage *entity.TaskImage, logImage *entity.LogImage, provider *entity.Provider, timeout time.Duration) (smodel.ImageResponse, string, error) {

	var response smodel.ImageResponse

	jobId := taskImage.JobId

	// 已有上游句柄(进程内重试或重启后reclaim恢复)直接续轮询, 跳过提交, 避免上游重复出图与重复计费
	if jobId == "" {

		upstreamModel := s.prepareUpstreamModel(ctx, taskImage, logImage)

		adapter := sdk.NewAdapter(ctx, &options.AdapterOptions{
			Provider: provider.Code,
			Model:    upstreamModel,
			Key:      logImage.Key,
			BaseUrl:  logImage.ModelAgent.BaseUrl,
			Path:     logImage.ModelAgent.Path,
			Timeout:  timeout,
			ProxyUrl: config.Cfg.Http.ProxyUrl,
			Async:    true,
		})

		var submitResponse smodel.ImageResponse

		if taskImage.Action == "edits" {

			// 异步编辑仅支持图像URL或file_id, 统一走URL方式提交
			imageEditReq, err := s.buildImageEditRequestByURL(ctx, taskImage)
			if err != nil {
				return response, "build_edit_request_error", err
			}

			if submitResponse, err = adapter.ImageEdits(ctx, imageEditReq); err != nil {
				errCode := "edit_error"
				if ctx.Err() != nil {
					errCode = "timeout"
				}
				return response, errCode, err
			}

		} else {

			requestBytes, err := gjson.Encode(taskImage.RequestData)
			if err != nil {
				return response, "request_encode_error", err
			}

			if submitResponse, err = adapter.ImageGenerations(ctx, requestBytes); err != nil {
				errCode := "generation_error"
				if ctx.Err() != nil {
					errCode = "timeout"
				}
				return response, errCode, err
			}
		}

		var jobResponse smodel.ImageJobResponse
		if submitResponse.ResponseBytes != nil {
			if err := json.Unmarshal(submitResponse.ResponseBytes, &jobResponse); err != nil {
				return response, "submit_response_parse_error", err
			}
		}

		if jobResponse.Id == "" {
			return response, "submit_response_invalid", errors.New("missing image id in async submit response")
		}

		jobId = jobResponse.Id

		// 立刻落库上游句柄, 必须先于轮询: 重启后reclaim可凭此续轮询而非重新提交
		if err := dao.TaskImage.UpdateById(ctx, taskImage.Id, bson.M{"job_id": jobId}); err != nil {
			logger.Error(ctx, err)
		}

		taskImage.JobId = jobId
	}

	// 轮询上游任务状态, 直到完成或超时
	job, errCode, err := s.pollImageJob(ctx, logImage, jobId, timeout)
	if err != nil {
		// 区分两类超时:
		//   retrieve_error(B类): 上游接口异常型超时(网络波动/请求被截断), 上游任务大概率仍在进行 → 保留job_id, 由上层置回queued续轮询, 不重新提交
		//   timeout(A类): 上游任务一直在进行直到超过配置窗口 → 清空job_id, 放弃旧任务, 由重试逻辑重新提交(原有语义)
		//   其余(async_failed/expired/deleted/unknown 等明确终态或异常): 清空job_id, 由重试重新提交
		if errCode != "retrieve_error" {
			taskImage.JobId = ""
		}
		return response, errCode, err
	}

	if job.Usage != nil {
		response.Usage = *job.Usage
	}

	// 上游标记已完成但无图像(无data且无image_url)视为失败, 清空句柄交由重试重新提交, 不能落库为已完成更不能计费
	if len(job.Data) == 0 && job.ImageUrl == "" {
		taskImage.JobId = ""
		return response, "no_image", errors.New("no image in completed job")
	}

	// 获取图像数据: 优先从job.Data获取所有图, 其次job.ImageUrls数组(N>1时上游查询接口只返回image_urls而非data), 再回退job.ImageUrl单张, 最后兜底content接口
	if config.Cfg.ImageTask.IsEnableStorage {

		var allData []smodel.ImageResponseData

		if len(job.Data) > 0 {
			// 上游返回了Data数组, 逐张下载
			for i, d := range job.Data {
				var imageBytes []byte

				if len(d.B64Json) > 0 {
					allData = append(allData, d)
					continue
				}

				imgUrl := d.Url
				if imgUrl == "" && i == 0 && job.ImageUrl != "" {
					imgUrl = job.ImageUrl
				}

				if imgUrl != "" {
					if imageBytes, _, err = s.downloadImage(ctx, imgUrl, timeout); err != nil {
						logger.Errorf(ctx, "sTaskImage requestImageAsync download data[%d] url: %s, error: %v", i, imgUrl, err)
						imageBytes = nil
					}
				}

				if len(imageBytes) > 0 {
					allData = append(allData, smodel.ImageResponseData{B64Json: base64.StdEncoding.EncodeToString(imageBytes)})
				}
			}
		} else if len(job.ImageUrls) > 0 {
			// Data为空但上游返回了image_urls数组(N>1时上游查询接口返回全部图片地址于此字段), 逐张下载, 避免只取到第一张
			for i, imgUrl := range job.ImageUrls {
				if imgUrl == "" {
					continue
				}
				var imageBytes []byte
				if imageBytes, _, err = s.downloadImage(ctx, imgUrl, timeout); err != nil {
					logger.Errorf(ctx, "sTaskImage requestImageAsync download image_urls[%d] url: %s, error: %v", i, imgUrl, err)
					imageBytes = nil
				}
				if len(imageBytes) > 0 {
					allData = append(allData, smodel.ImageResponseData{B64Json: base64.StdEncoding.EncodeToString(imageBytes)})
				}
			}
		} else if job.ImageUrl != "" {
			// Data和ImageUrls均为空, 回退到单张ImageUrl
			var imageBytes []byte
			if imageBytes, _, err = s.downloadImage(ctx, job.ImageUrl, timeout); err != nil {
				logger.Errorf(ctx, "sTaskImage requestImageAsync download imageUrl: %s, error: %v", job.ImageUrl, err)
				imageBytes = nil
			}
			if len(imageBytes) > 0 {
				allData = append(allData, smodel.ImageResponseData{B64Json: base64.StdEncoding.EncodeToString(imageBytes)})
			}
		}

		// 如果一张都没拿到, 兜底content接口(只能取一张)
		if len(allData) == 0 {

			var imageBytes []byte

			if imageBytes, err = s.fetchImageContent(ctx, logImage, jobId, timeout); err != nil {
				logger.Errorf(ctx, "sTaskImage requestImageAsync fetchImageContent imageId: %s, error: %v", jobId, err)
				imageBytes = nil
			}

			if len(imageBytes) > 0 {
				allData = append(allData, smodel.ImageResponseData{B64Json: base64.StdEncoding.EncodeToString(imageBytes)})
			}
		}

		if len(allData) > 0 {
			response.Data = allData
		} else {
			// 开启了存储但一张图都没下载到, 清空句柄交由重试重新提交
			taskImage.JobId = ""
			return response, "download_failed", errors.New("all image downloads failed in async mode")
		}
	}

	if responseBytes, err := json.Marshal(job); err == nil {
		response.ResponseBytes = responseBytes
	}

	return response, "", nil
}

// 每5秒轮询一次上游任务状态, 直到任务完成、失败或超时
// retrieve持续报错或上游返回未知状态时累计连续失败次数(复用RetryCount, 与同步提交同一套阈值语义):
// 超过阈值即判定上游异常, 返回可失败的errCode(而非timeout), 交由上层清空job_id并按重试逻辑重新提交,
// 避免把上游异常误当成"仍在进行"而无限requeue续轮询导致死循环
func (s *sTaskImage) pollImageJob(ctx context.Context, logImage *entity.LogImage, imageId string, timeout time.Duration) (smodel.ImageJobResponse, string, error) {

	var jobResponse smodel.ImageJobResponse

	retryCount := config.Cfg.ImageTask.RetryCount
	if retryCount < 0 {
		retryCount = 0
	}

	// 连续失败(retrieve报错或未知状态)计数; 一旦识别到明确的运行中状态即清零, 仅"连续"异常才判死
	consecutiveFailures := 0

	// 记录最近一次轮询是否为"上游成功返回且仍在进行中", 用于在轮询窗口耗尽(ctx到点)时区分两类超时:
	//   true  → 上游任务确实一直在进行, 只是超过了配置窗口 → 返回timeout, 由上层放弃旧任务重新提交(原有语义)
	//   false → 最近一次是retrieve报错/未知状态(接口异常) → 返回retrieve_error, 由上层保留job_id续轮询, 避免误伤仍在进行的任务
	lastPollInProgress := false

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {

		job, err := s.retrieveImageJob(ctx, logImage, imageId, timeout)
		if err != nil {

			lastPollInProgress = false

			// retrieve报错且ctx已到点: 属于"接口异常型超时"(请求被窗口截断/网络不通), 上游任务可能仍在进行, 返回retrieve_error保留job_id续轮询
			if ctx.Err() != nil {
				return jobResponse, "retrieve_error", err
			}

			// 非ctx原因的retrieve报错(上游5xx/网络不通/404等)累计连续失败, 超阈值判定上游不可用
			logger.Errorf(ctx, "sTaskImage pollImageJob retrieve imageId: %s, error: %v", imageId, err)
			if consecutiveFailures++; consecutiveFailures > retryCount {
				return jobResponse, "retrieve_error", err
			}

		} else {
			// 上游为同款系统, 状态取值固定为[queued:排队中, in_progress:进行中, completed:已完成, failed:已失败, expired:已过期, deleted:已删除]
			switch job.Status {
			case "completed":
				return job, "", nil
			case "failed", "expired", "deleted":
				message := job.Status
				if job.Error != nil {
					message = job.Error.Message
				}
				return job, "async_" + job.Status, errors.New(message)
			case "queued", "in_progress":
				// 明确的运行中状态, 继续轮询并清零连续失败计数; 标记本次为"进行中", 供窗口耗尽时判定为A类正常超时
				consecutiveFailures = 0
				lastPollInProgress = true
			default:
				// 未知状态: 既非运行中也非已知终态, 累计连续失败, 超阈值判定上游异常
				lastPollInProgress = false
				logger.Errorf(ctx, "sTaskImage pollImageJob imageId: %s, unknown status: %s", imageId, job.Status)
				if consecutiveFailures++; consecutiveFailures > retryCount {
					message := "unknown status: " + job.Status
					if job.Error != nil {
						message = job.Error.Message
					}
					return job, "async_unknown_status", errors.New(message)
				}
			}
		}

		select {
		case <-ctx.Done():
			// 轮询窗口耗尽: 依据最近一次轮询性质区分超时类型
			//   上游确实仍在进行 → timeout(A类: 任务进行中的正常超时, 上层放弃旧任务重新提交)
			//   最近一次是接口异常 → retrieve_error(B类: 保留job_id续轮询)
			if lastPollInProgress {
				return jobResponse, "timeout", ctx.Err()
			}
			return jobResponse, "retrieve_error", ctx.Err()
		case <-ticker.C:
		}
	}
}

// 查询上游绘图任务状态
func (s *sTaskImage) retrieveImageJob(ctx context.Context, logImage *entity.LogImage, imageId string, timeout time.Duration) (smodel.ImageJobResponse, error) {

	var jobResponse smodel.ImageJobResponse

	reqUrl := gstr.TrimRight(logImage.ModelAgent.BaseUrl, "/") + "/images/" + imageId

	header := map[string]string{
		"Authorization": "Bearer " + logImage.Key,
	}

	if _, _, err := sutil.HttpGet(ctx, reqUrl, header, nil, &jobResponse, timeout, config.Cfg.Http.ProxyUrl, nil); err != nil {
		logger.Errorf(ctx, "sTaskImage retrieveImageJob request url: %s, error: %v", reqUrl, err)
		return jobResponse, err
	}

	return jobResponse, nil
}

// 调用上游content接口下载图像字节数据
func (s *sTaskImage) fetchImageContent(ctx context.Context, logImage *entity.LogImage, imageId string, timeout time.Duration) ([]byte, error) {

	reqUrl := gstr.TrimRight(logImage.ModelAgent.BaseUrl, "/") + "/images/" + imageId + "/content"

	header := map[string]string{
		"Authorization": "Bearer " + logImage.Key,
	}

	body, _, err := sutil.HttpGet(ctx, reqUrl, header, nil, nil, timeout, config.Cfg.Http.ProxyUrl, nil)
	if err != nil {
		logger.Errorf(ctx, "sTaskImage fetchImageContent request url: %s, error: %v", reqUrl, err)
		return nil, err
	}

	return body, nil
}

// 通过URL下载图像字节数据, 下载失败或内容为空时按配置重试
func (s *sTaskImage) downloadImage(ctx context.Context, imageUrl string, timeout time.Duration, retry ...int) ([]byte, http.Header, error) {

	var proxyURL string

	if config.Cfg != nil && config.Cfg.Http != nil {
		proxyURL = config.Cfg.Http.ProxyUrl
	}

	body, respHeader, err := sutil.HttpGet(ctx, imageUrl, nil, nil, nil, timeout, proxyURL, nil)
	if err == nil && len(body) > 0 {
		return body, respHeader, nil
	}

	if err != nil {
		logger.Errorf(ctx, "sTaskImage downloadImage url: %s, error: %v", imageUrl, err)
	} else {
		err = errors.New("downloaded image content is empty")
		logger.Errorf(ctx, "sTaskImage downloadImage url: %s, empty content", imageUrl)
	}

	retryCount := 0
	if config.Cfg != nil && config.Cfg.ImageTask != nil {
		retryCount = config.Cfg.ImageTask.RetryCount
	}

	if retryCount < 0 {
		retryCount = 0
	}

	if len(retry) == retryCount {
		return nil, nil, err
	}

	retry = append(retry, 1)

	time.Sleep(time.Duration(len(retry)*5) * time.Second)

	logger.Infof(ctx, "sTaskImage downloadImage retry: %d, url: %s", len(retry), imageUrl)

	return s.downloadImage(ctx, imageUrl, timeout, retry...)
}

func (s *sTaskImage) buildImageEditRequest(ctx context.Context, taskImage *entity.TaskImage) (smodel.ImageEditRequest, error) {

	req := smodel.ImageEditRequest{
		Model: requestDataModel(taskImage),
	}

	if v, ok := taskImage.RequestData["prompt"]; ok {
		req.Prompt, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["n"]; ok {
		if n, ok := v.(float64); ok {
			req.N = int(n)
		}
	}
	if v, ok := taskImage.RequestData["quality"]; ok {
		req.Quality, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["size"]; ok {
		req.Size, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["response_format"]; ok {
		req.ResponseFormat, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["background"]; ok {
		req.Background, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["output_format"]; ok {
		req.OutputFormat, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["output_compression"]; ok {
		if n, ok := v.(float64); ok {
			req.OutputCompression = int(n)
		}
	}
	if v, ok := taskImage.RequestData["frame_count"]; ok {
		req.FrameCount = gconv.Int(v)
	}
	if v, ok := taskImage.RequestData["frame_duration_ms"]; ok {
		req.FrameDurationMs = gconv.Int(v)
	}

	imageVal, ok := taskImage.RequestData["images"]
	if !ok {
		imageVal, ok = taskImage.RequestData["image"]
		if !ok {
			return req, errors.New("missing image parameter in request data")
		}
	}

	var imageUrls []string
	switch v := imageVal.(type) {
	case string:
		imageUrls = append(imageUrls, v)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				imageUrls = append(imageUrls, s)
			}
		}
	case bson.A:
		for _, item := range v {
			if s, ok := item.(string); ok {
				imageUrls = append(imageUrls, s)
			} else if urls, ok := item.(bson.D); ok {
				for _, u := range urls {
					imageUrls = append(imageUrls, u.Value.(string))
				}
			}
		}
	case any:
		if url, ok := v.(string); ok {
			imageUrls = append(imageUrls, url)
		} else if urls, ok := v.([]any); ok {
			for _, item := range urls {
				if s, ok := item.(string); ok {
					imageUrls = append(imageUrls, s)
				}
			}
		} else {
			return req, errors.New("invalid image parameter type")
		}
	default:
		return req, errors.New("invalid image parameter type")
	}

	if len(imageUrls) == 0 {
		return req, errors.New("empty image urls")
	}

	timeout := 60 * time.Second
	if config.Cfg != nil && config.Cfg.ImageTask != nil && config.Cfg.ImageTask.Timeout > 0 {
		timeout = config.Cfg.ImageTask.Timeout * time.Second
	} else if config.Cfg != nil && config.Cfg.Base != nil && config.Cfg.Base.LongTimeout > 0 {
		timeout = config.Cfg.Base.LongTimeout * time.Second
	}

	fileHeaders := make([]*multipart.FileHeader, 0, len(imageUrls))

	// 构建文件名→本地路径的映射, 用于优先读取本地转储文件
	inputFileMap := make(map[string]string, len(taskImage.InputFilePaths))
	for _, fp := range taskImage.InputFilePaths {
		if fp != "" {
			inputFileMap[path.Base(fp)] = fp
		}
	}

	loaded := make(map[string]loadedImage, len(imageUrls))

	for _, imageUrl := range imageUrls {

		loadedImg, err := s.loadEditImage(ctx, imageUrl, timeout, inputFileMap, loaded)
		if err != nil {
			return req, err
		}

		fileHeader, err := bytesToFileHeader(imageUrl, loadedImg.data, loadedImg.contentType)
		if err != nil {
			return req, err
		}

		fileHeaders = append(fileHeaders, fileHeader)
	}

	req.Image = fileHeaders

	// 处理mask: 从URL或对象中提取URL, 下载转为文件方式
	if maskVal, ok := taskImage.RequestData["mask"]; ok && maskVal != nil {

		var maskUrl string

		switch v := maskVal.(type) {
		case string:
			maskUrl = v
		case map[string]any:
			maskUrl, _ = v["image_url"].(string)
		case bson.D:
			for _, elem := range v {
				if elem.Key == "image_url" {
					maskUrl, _ = elem.Value.(string)
				}
			}
		}

		if maskUrl != "" && !gstr.HasPrefix(maskUrl, "data:") {

			loadedImg, err := s.loadEditImage(ctx, maskUrl, timeout, inputFileMap, loaded)
			if err != nil {
				return req, err
			}

			maskFileHeader, err := bytesToFileHeader(maskUrl, loadedImg.data, loadedImg.contentType)
			if err != nil {
				return req, err
			}

			req.Mask = maskFileHeader
		}
	}

	return req, nil
}

func (s *sTaskImage) buildImageEditRequestByURL(ctx context.Context, taskImage *entity.TaskImage) (smodel.ImageEditRequest, error) {

	var req smodel.ImageEditRequest

	req.Model = requestDataModel(taskImage)

	if v, ok := taskImage.RequestData["prompt"]; ok {
		req.Prompt, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["n"]; ok {
		req.N, _ = v.(int)
	}
	if v, ok := taskImage.RequestData["quality"]; ok {
		req.Quality, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["size"]; ok {
		req.Size, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["response_format"]; ok {
		req.ResponseFormat, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["background"]; ok {
		req.Background, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["output_format"]; ok {
		req.OutputFormat, _ = v.(string)
	}
	if v, ok := taskImage.RequestData["output_compression"]; ok {
		if n, ok := v.(float64); ok {
			req.OutputCompression = int(n)
		}
	}
	if v, ok := taskImage.RequestData["frame_count"]; ok {
		req.FrameCount = gconv.Int(v)
	}
	if v, ok := taskImage.RequestData["frame_duration_ms"]; ok {
		req.FrameDurationMs = gconv.Int(v)
	}

	imageVal, ok := taskImage.RequestData["images"]
	if !ok {
		imageVal, ok = taskImage.RequestData["image"]
		if !ok {
			return req, errors.New("missing image parameter in request data")
		}
	}

	var imageUrls []string
	switch v := imageVal.(type) {
	case string:
		imageUrls = append(imageUrls, v)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				imageUrls = append(imageUrls, s)
			}
		}
	case bson.A:
		for _, item := range v {
			if s, ok := item.(string); ok {
				imageUrls = append(imageUrls, s)
			} else if urls, ok := item.(bson.D); ok {
				for _, u := range urls {
					imageUrls = append(imageUrls, u.Value.(string))
				}
			}
		}
	case any:
		if url, ok := v.(string); ok {
			imageUrls = append(imageUrls, url)
		} else if urls, ok := v.([]any); ok {
			for _, item := range urls {
				if s, ok := item.(string); ok {
					imageUrls = append(imageUrls, s)
				}
			}
		} else {
			return req, errors.New("invalid image parameter type")
		}
	default:
		return req, errors.New("invalid image parameter type")
	}

	if len(imageUrls) == 0 {
		return req, errors.New("empty image urls")
	}

	req.Images = make([]smodel.ImageEditImage, 0, len(imageUrls))
	for _, imageUrl := range imageUrls {
		req.Images = append(req.Images, smodel.ImageEditImage{ImageUrl: imageUrl})
	}

	// 处理mask: 转为ImageEditImage对象
	if maskVal, ok := taskImage.RequestData["mask"]; ok && maskVal != nil {
		switch v := maskVal.(type) {
		case string:
			if v != "" {
				req.Mask = smodel.ImageEditImage{ImageUrl: v}
			}
		case map[string]any:
			maskImage := smodel.ImageEditImage{}
			if imageUrl, ok := v["image_url"].(string); ok {
				maskImage.ImageUrl = imageUrl
			}
			if fileId, ok := v["file_id"].(string); ok {
				maskImage.FileId = fileId
			}
			req.Mask = maskImage
		case bson.D:
			maskImage := smodel.ImageEditImage{}
			for _, elem := range v {
				switch elem.Key {
				case "image_url":
					maskImage.ImageUrl, _ = elem.Value.(string)
				case "file_id":
					maskImage.FileId, _ = elem.Value.(string)
				}
			}
			req.Mask = maskImage
		}
	}

	return req, nil
}

type loadedImage struct {
	data        []byte
	contentType string
}

// 优先读本地转储, 否则下载; 相同 URL 只加载一次, 供多图和 mask 复用
func (s *sTaskImage) loadEditImage(ctx context.Context, imageUrl string, timeout time.Duration, inputFileMap map[string]string, loaded map[string]loadedImage) (loadedImage, error) {

	if img, ok := loaded[imageUrl]; ok {
		return img, nil
	}

	var imageBytes []byte
	var respHeader http.Header

	if parsed, err := url.Parse(imageUrl); err == nil {
		if localPath, ok := inputFileMap[path.Base(parsed.Path)]; ok {
			imageBytes = gfile.GetBytes(localPath)
		}
	}

	if imageBytes == nil {
		var err error
		imageBytes, respHeader, err = s.downloadImage(ctx, imageUrl, timeout)
		if err != nil {
			return loadedImage{}, errors.Newf("download image failed: %s, error: %v", imageUrl, err)
		}
	}

	contentType := ""
	if respHeader != nil {
		contentType = respHeader.Get("Content-Type")
	}

	img := loadedImage{data: imageBytes, contentType: contentType}
	loaded[imageUrl] = img
	return img, nil
}

func isCachedImageEditRequest(req smodel.ImageEditRequest) bool {

	if _, ok := req.Image.([]*multipart.FileHeader); !ok {
		return false
	}

	if req.Mask == nil {
		return true
	}

	_, ok := req.Mask.(*multipart.FileHeader)

	return ok
}

func bytesToFileHeader(fileUrl string, data []byte, contentType string) (*multipart.FileHeader, error) {

	parsed, _ := url.Parse(fileUrl)
	fileName := path.Base(parsed.Path)
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "image.png"
	}

	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image"; filename="%s"`, fileName))
	h.Set("Content-Type", contentType)

	part, err := writer.CreatePart(h)
	if err != nil {
		return nil, err
	}

	if _, err = part.Write(data); err != nil {
		return nil, err
	}

	if err = writer.Close(); err != nil {
		return nil, err
	}

	reader := multipart.NewReader(body, writer.Boundary())
	form, err := reader.ReadForm(int64(len(data)) + 1024)
	if err != nil {
		return nil, err
	}

	files := form.File["image"]
	if len(files) == 0 {
		return nil, errors.Newf("failed to create file header for %s", fileUrl)
	}

	return files[0], nil
}

// 根据是否开启转储决定图片对外地址
// 开启转储: 图片落在本地, 拼接 StorageBaseUrl 前缀
// 未开启转储: 图片由上游托管, image_url 存的即上游完整地址, 原样返回, 不再拼本地前缀
func resolveImageUrl(imageUrl string) string {

	if imageUrl == "" {
		return ""
	}

	if config.Cfg.ImageTask.IsEnableStorage {
		return common.ReplaceImageUrl(buildStorageUrl(imageUrl))
	}

	return common.ReplaceImageUrl(imageUrl)
}

// 为存储的图片路径拼接 StorageBaseUrl 前缀
func buildStorageUrl(imageUrl string) string {

	if imageUrl == "" {
		return ""
	}

	if config.Cfg.ImageTask.StorageBaseUrl != "" {
		if gstr.HasSuffix(config.Cfg.ImageTask.StorageBaseUrl, "/") {
			imageUrl = gstr.TrimLeftStr(imageUrl, "/")
		} else if !gstr.HasPrefix(imageUrl, "/") {
			imageUrl = "/" + imageUrl
		}
	}

	return config.Cfg.ImageTask.StorageBaseUrl + imageUrl
}

// 解析 data URI(形如 data:[<mediatype>][;base64],<data>), 返回解码后的字节数据
// 兼容任意图片格式(png/jpeg/webp/gif等)及可选的 charset、base64 标记, 不再硬编码具体 MIME 类型
func decodeDataURI(dataURI string) ([]byte, error) {

	// 必须以 data: 开头, 且包含分隔数据的逗号
	if !gstr.HasPrefix(dataURI, "data:") {
		return nil, errors.New("invalid data uri: missing data: prefix")
	}

	idx := gstr.Pos(dataURI, ",")
	if idx < 0 {
		return nil, errors.New("invalid data uri: missing comma separator")
	}

	meta := dataURI[len("data:"):idx]
	payload := dataURI[idx+1:]

	// meta 形如 image/png;base64 或 image/jpeg 或 ;base64, 末段为 base64 时按 base64 解码, 否则按 URL 编码解码
	if gstr.HasSuffix(gstr.ToLower(meta), "base64") {
		return base64.StdEncoding.DecodeString(payload)
	}

	// 非 base64 的 data URI 为百分号编码的原始数据
	decoded, err := url.QueryUnescape(payload)
	if err != nil {
		return nil, err
	}

	return []byte(decoded), nil
}

// 对齐 API 同步生图: 先用真实模型(不含 *), 再按模型代理替换映射, 并把替换后的模型写回 RequestData
func (s *sTaskImage) prepareUpstreamModel(ctx context.Context, taskImage *entity.TaskImage, logImage *entity.LogImage) string {

	requestModel := ""
	if taskImage.RequestData != nil {
		if v, ok := taskImage.RequestData["model"].(string); ok {
			requestModel = v
		}
	}

	model := s.resolveUpstreamModel(ctx, logImage, requestModel)

	if taskImage.RequestData != nil {
		taskImage.RequestData["model"] = model
	}

	return model
}

// 解析实际上游请求模型
// 1. 真实模型不含 * 时, 用 logImage.RealModel 覆盖请求模型
// 2. 模型代理开启替换时, 按 ReplaceModels -> TargetModels 映射
// 查不到代理或未开启替换时, 使用已解析出的模型继续
func (s *sTaskImage) resolveUpstreamModel(ctx context.Context, logImage *entity.LogImage, requestModel string) string {

	model := requestModel
	if model == "" {
		model = logImage.Model
	}

	if logImage.RealModel != "" && !gstr.Contains(logImage.RealModel, "*") {
		model = logImage.RealModel
	}

	if logImage.ModelAgentId == "" {
		return model
	}

	agent, err := dao.ModelAgent.FindById(ctx, logImage.ModelAgentId)
	if err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			logger.Error(ctx, err)
		}
		return model
	}

	if agent == nil || !agent.IsEnableModelReplace {
		return model
	}

	for i, replaceModel := range agent.ReplaceModels {
		if replaceModel == model {
			if i >= len(agent.TargetModels) {
				break
			}
			logger.Infof(ctx, "sTaskImage resolveUpstreamModel request.Model: %s replaced %s", model, agent.TargetModels[i])
			model = agent.TargetModels[i]
			break
		}
	}

	return model
}

// 从 RequestData 中取 model, 没有则回退到任务展示模型
func requestDataModel(taskImage *entity.TaskImage) string {

	if taskImage.RequestData != nil {
		if v, ok := taskImage.RequestData["model"].(string); ok && v != "" {
			return v
		}
	}

	return taskImage.Model
}

func taskImageTotalTime(result *entity.TaskImage) int64 {

	if result.CreatedAt <= 0 {
		return 0
	}

	var end int64
	switch result.Status {
	case "completed", "expired", "deleted":
		end = result.CompletedAt * 1000
	case "failed":
		end = result.UpdatedAt
	default: // queued, in_progress
		return 0
	}

	if end <= 0 {
		return 0
	}

	return end - result.CreatedAt
}

// 从同一 trace_id 的多条绘图日志中择优选出一条
// 优先级: 成功(1) > 失败(-1); 同状态取 created_at 最新的一条
// 语义: 有成功日志就用最新的成功日志(下游重试后最新可用代理), 一条成功都没有才退而取最新的失败日志; 无记录返回 nil
func pickBestLogImage(logImages []*entity.LogImage) *entity.LogImage {

	var best *entity.LogImage

	for _, l := range logImages {

		if best == nil {
			best = l
			continue
		}

		pl, pb := logImageStatusPriority(l.Status), logImageStatusPriority(best.Status)
		if pl < pb || (pl == pb && l.CreatedAt > best.CreatedAt) {
			best = l
		}
	}

	return best
}

// 绘图日志状态排序权重, 数值越小优先级越高: 成功 > 失败 > 其它
func logImageStatusPriority(status int) int {
	switch status {
	case 1:
		return 0
	case -1:
		return 1
	default:
		return 2
	}
}
