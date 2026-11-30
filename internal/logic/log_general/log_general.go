package log_general

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type sLogGeneral struct{}

func init() {
	service.RegisterLogGeneral(New())
}

func New() service.ILogGeneral {
	return &sLogGeneral{}
}

// 通用日志详情
func (s *sLogGeneral) Detail(ctx context.Context, id string) (*model.LogGeneral, error) {

	result, err := dao.LogGeneral.FindById(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if service.Session().IsResellerRole(ctx) && result.Rid != service.Session().GetRid(ctx) {
		return nil, errors.ERR_UNAUTHORIZED
	}

	if service.Session().IsUserRole(ctx) && result.UserId != service.Session().GetUserId(ctx) {
		return nil, errors.ERR_UNAUTHORIZED
	}

	general := &model.LogGeneral{
		Id:           result.Id,
		TraceId:      result.TraceId,
		UserId:       result.UserId,
		AppId:        result.AppId,
		ProviderName: result.ProviderName,
		Model:        result.Model,
		ModelType:    result.ModelType,
		Action:       result.Action,
		RequestData:  result.RequestData,
		ResponseData: result.ResponseData,
		Stream:       result.Stream,
		Completion:   result.Completion,
		Spend:        common.ConvSpend(result.Spend),
		ConnTime:     result.ConnTime,
		Duration:     result.Duration,
		TotalTime:    result.TotalTime,
		ReqTime:      util.FormatDateTime(result.ReqTime),
		ClientIp:     result.ClientIp,
		Retry:        result.Retry,
		Status:       result.Status,
		Host:         result.Host,
		Method:       result.Method,
		Path:         result.Path,
		MsgId:        result.MsgId,
		Creator:      util.Desensitize(result.Creator),
	}

	general.ErrMsg = common.ConvErrMsg(ctx, result.ErrMsg, result.Status, result.UserId, result.Creator)

	if service.Session().IsAdminRole(ctx) {

		general.ProviderId = result.ProviderId
		general.ProviderCode = result.ProviderCode
		general.ModelId = result.ModelId
		general.ModelName = result.ModelName
		general.Key = util.Desensitize(result.Key)
		general.IsEnablePresetConfig = result.IsEnablePresetConfig
		general.ModelAgentId = result.ModelAgentId
		general.IsEnableForward = result.IsEnableForward
		general.ForwardConfig = result.ForwardConfig
		general.IsSmartMatch = result.IsSmartMatch
		general.IsEnableFallback = result.IsEnableFallback
		general.FallbackConfig = result.FallbackConfig
		general.RealModelId = result.RealModelId
		general.RealModelName = result.RealModelName
		general.RealModel = result.RealModel
		general.RemoteIp = result.RemoteIp
		general.LocalIp = result.LocalIp
		general.InternalTime = result.InternalTime
		general.ReceiveTime = result.ReceiveTime
		general.IsRetry = result.IsRetry
		general.RequestIds = result.RequestIds
		general.CreatedAt = util.FormatDateTime(result.CreatedAt)
		general.UpdatedAt = util.FormatDateTime(result.UpdatedAt)

		if result.ModelAgent != nil {

			providerName := result.ModelAgent.ProviderId
			if provider, err := dao.Provider.FindById(ctx, result.ModelAgent.ProviderId); err == nil && provider != nil {
				providerName = provider.Name
			}

			general.ModelAgent = &model.ModelAgent{
				ProviderId:   result.ModelAgent.ProviderId,
				ProviderName: providerName,
				Name:         result.ModelAgent.Name,
				BaseUrl:      result.ModelAgent.BaseUrl,
				Path:         result.ModelAgent.Path,
				Weight:       result.ModelAgent.Weight,
				Remark:       result.ModelAgent.Remark,
			}
		}
	}

	return general, nil
}

// 通用日志分页列表
func (s *sLogGeneral) Page(ctx context.Context, params model.LogGeneralPageReq) (*model.LogGeneralPageRes, error) {

	paging := &db.Paging{
		Page:     params.Page,
		PageSize: params.PageSize,
	}

	filter := bson.M{}

	if service.Session().IsResellerRole(ctx) {
		filter["rid"] = service.Session().GetRid(ctx)
		filter["is_retry"] = bson.M{"$exists": false}
	}

	if service.Session().IsUserRole(ctx) {
		filter["user_id"] = service.Session().GetUserId(ctx)
		filter["is_retry"] = bson.M{"$exists": false}
	} else if params.UserId != 0 {
		filter["user_id"] = params.UserId
	}

	if params.AppId != 0 {
		filter["app_id"] = params.AppId
	}

	if params.Key != "" {
		if service.Session().IsAdminRole(ctx) {
			filter["$or"] = bson.A{
				bson.M{"key": params.Key},
				bson.M{"creator": params.Key},
			}
		} else {
			filter["creator"] = params.Key
		}
	}

	if len(params.Models) > 0 {
		filter["model_id"] = bson.M{
			"$in": params.Models,
		}
	}

	if len(params.ModelAgents) > 0 && service.Session().IsAdminRole(ctx) {
		filter["model_agent_id"] = bson.M{
			"$in": params.ModelAgents,
		}
	}

	if len(params.Actions) > 0 {
		filter["action"] = bson.M{
			"$in": params.Actions,
		}
	}

	if params.Status != 0 {
		filter["status"] = params.Status
	}

	if params.Status == -100 {
		filter["status"] = bson.M{"$ne": 1}
	}

	if len(params.ReqTime) > 0 && params.TraceId == "" {
		gte := gtime.NewFromStrFormat(params.ReqTime[0], time.DateTime).TimestampMilli()
		lte := gtime.NewFromStrLayout(params.ReqTime[1], time.DateTime).TimestampMilli() + 999
		filter["req_time"] = bson.M{
			"$gte": gte,
			"$lte": lte,
		}
	}

	results, err := common.FindLogByPageWithSearchId(params.TraceId, filter, paging, func() ([]*entity.LogGeneral, error) {
		return dao.LogGeneral.FindByPage(ctx, paging, filter, &dao.FindOptions{SortFields: []string{"-req_time", "status", "-created_at"}})
	})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	items := make([]*model.LogGeneral, 0)
	for _, result := range results {

		general := &model.LogGeneral{
			Id:           result.Id,
			UserId:       result.UserId,
			AppId:        result.AppId,
			Action:       result.Action,
			ProviderName: result.ProviderName,
			Model:        result.Model,
			ModelType:    result.ModelType,
			Stream:       result.Stream,
			Spend:        common.ConvSpend(result.Spend),
			ConnTime:     result.ConnTime,
			Duration:     result.Duration,
			TotalTime:    result.TotalTime,
			ReqTime:      util.FormatDateTimeMonth(result.ReqTime),
			Status:       result.Status,
			ErrMsg:       common.ConvErrMsg(ctx, result.ErrMsg, result.Status, result.UserId, result.Creator),
		}

		if service.Session().IsAdminRole(ctx) {
			general.ProviderCode = result.ProviderCode
			general.InternalTime = result.InternalTime
			general.ReceiveTime = result.ReceiveTime
			general.IsSmartMatch = result.IsSmartMatch
		}

		items = append(items, general)
	}

	if service.Session().IsUserRole(ctx) {

		appIds := make([]int, 0)
		keys := make([]string, 0)
		for _, result := range results {
			appIds = append(appIds, result.AppId)
			keys = append(keys, result.Creator)
		}

		appNames := common.GetAppNames(ctx, appIds)
		keyNames := common.GetKeyNames(ctx, keys)

		for i, result := range results {
			items[i].AppName = appNames[result.AppId]
			items[i].KeyName = keyNames[result.Creator]
		}
	}

	return &model.LogGeneralPageRes{
		Items: items,
		Paging: &model.Paging{
			Page:     paging.Page,
			PageSize: paging.PageSize,
			Total:    paging.Total,
		},
	}, nil
}

// 通用日志批量操作
func (s *sLogGeneral) BatchOperate(ctx context.Context, params model.LogGeneralBatchOperateReq) error {

	if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

		switch params.Action {
		case consts.ACTION_TIME:

			reqTime := params.Value.([]any)
			filter := bson.M{
				"req_time": bson.M{
					"$gte": gtime.NewFromStrFormat(gconv.String(reqTime[0]), time.DateTime).TimestampMilli(),
					"$lte": gtime.NewFromStrLayout(gconv.String(reqTime[1]), time.DateTime).TimestampMilli() + 999,
				},
			}

			if params.UserId != 0 {
				filter["user_id"] = params.UserId
			}

			if len(params.Status) != 4 {
				filter["status"] = bson.M{"$in": params.Status}
			}

			if _, err := dao.LogGeneral.DeleteMany(ctx, filter); err != nil {
				logger.Error(ctx, err)
			}

		case consts.ACTION_DELETE:
			if _, err := dao.LogGeneral.DeleteMany(ctx, bson.M{"_id": bson.M{"$in": params.Ids}}); err != nil {
				logger.Error(ctx, err)
			}
		}

	}, nil); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 通用日志详情复制字段值
func (s *sLogGeneral) CopyField(ctx context.Context, params model.LogGeneralCopyFieldReq) (string, error) {

	result, err := dao.LogGeneral.FindById(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	if service.Session().IsResellerRole(ctx) && (params.Field == "key" || result.Rid != service.Session().GetRid(ctx)) {
		return "", errors.ERR_UNAUTHORIZED
	}

	if service.Session().IsUserRole(ctx) && (params.Field == "key" || result.UserId != service.Session().GetUserId(ctx)) {
		return "", errors.ERR_UNAUTHORIZED
	}

	switch params.Field {
	case "key":
		return result.Key, nil
	case "creator":
		return result.Creator, nil
	}

	return "", nil
}
