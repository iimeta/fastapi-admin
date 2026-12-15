package app_key

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	mcommon "github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/do"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type sAppKey struct {
	checkRedsync *redsync.Redsync
}

func init() {
	service.RegisterAppKey(New())
}

func New() service.IAppKey {
	return &sAppKey{
		checkRedsync: redsync.New(goredis.NewPool(redis.UniversalClient)),
	}
}

// 新建应用密钥
func (s *sAppKey) Create(ctx context.Context, params model.AppKeyCreateReq) (string, error) {

	userId := service.Session().GetUserId(ctx)

	if service.Session().IsResellerRole(ctx) || service.Session().IsAdminRole(ctx) {

		if params.UserId == 0 {
			app, err := dao.App.FindByAppId(ctx, params.AppId)
			if err != nil {
				logger.Error(ctx, err)
				return "", err
			}
			params.UserId = app.UserId
		}

		userId = params.UserId
	}

	key := util.NewKey(config.Cfg.Core.SecretKeyPrefix, 51, gconv.String(userId), gconv.String(params.AppId))

	u, a, err := common.ParseSecretKey(ctx, key)
	if err != nil {
		logger.Error(ctx, err)
		return "", errors.New("创建密钥异常, 请重试...")
	}

	if u != userId || a != params.AppId {
		return "", errors.New("创建密钥异常, 请重试...")
	}

	return key, nil
}

// 应用密钥配置
func (s *sAppKey) Config(ctx context.Context, params model.AppKeyConfigReq) (k string, err error) {

	ipWhitelist, ipBlacklist, err := util.NormalizeIpWhiteBlackList(params.IpWhitelist, params.IpBlacklist)
	if err != nil {
		return "", err
	}

	var (
		keyInfo *entity.AppKey
		oldData *entity.AppKey
		action  = consts.ACTION_CREATE
		key     = &do.AppKey{
			UserId:              service.Session().GetUserId(ctx),
			AppId:               params.AppId,
			Name:                params.Name,
			Key:                 params.Key,
			BillingMethods:      params.BillingMethods,
			Models:              params.Models,
			IsLimitQuota:        params.IsLimitQuota,
			Quota:               common.ConvQuotaUnit(params.Quota),
			QuotaExpiresRule:    params.QuotaExpiresRule,
			QuotaExpiresAt:      util.ConvTimestampMilli(params.QuotaExpiresAt),
			QuotaExpiresMinutes: params.QuotaExpiresMinutes,
			IsCycleResetQuota:   params.IsLimitQuota && params.IsCycleResetQuota,
			ResetQuota:          common.ConvQuotaUnit(params.ResetQuota),
			CyclePeriod:         params.CyclePeriod,
			PeriodUnit:          params.PeriodUnit,
			ResetMode:           params.ResetMode,
			NextResetAt:         common.GetNextResetAt(params.IsLimitQuota && params.IsCycleResetQuota, params.CyclePeriod, params.PeriodUnit, params.ResetMode),
			IsBindGroup:         params.IsBindGroup,
			Groups:              service.Group().BindGroups(params.Group, params.Groups),
			IpWhitelist:         ipWhitelist,
			IpBlacklist:         ipBlacklist,
			Remark:              params.Remark,
			Status:              params.Status,
		}
	)

	if params.Id != "" {

		action = consts.ACTION_UPDATE
		if oldData, err = dao.AppKey.FindById(ctx, params.Id); err != nil {
			logger.Error(ctx, err)
			return "", err
		}

		if service.Session().IsResellerRole(ctx) && oldData.Rid != service.Session().GetRid(ctx) {
			return "", errors.New("Unauthorized")
		}

		if service.Session().IsUserRole(ctx) && oldData.UserId != service.Session().GetUserId(ctx) {
			return "", errors.New("Unauthorized")
		}

		key.UserId = 0
		key.AppId = 0
		key.Key = ""

		if common.IsResetRuleChanged(oldData.IsCycleResetQuota, oldData.ResetQuota, oldData.CyclePeriod, oldData.PeriodUnit, oldData.ResetMode, key.IsCycleResetQuota, key.ResetQuota, key.CyclePeriod, key.PeriodUnit, key.ResetMode) {
			key.NextResetAt = common.GetNextResetAt(key.IsLimitQuota && key.IsCycleResetQuota, key.CyclePeriod, key.PeriodUnit, key.ResetMode)
		} else {
			key.NextResetAt = oldData.NextResetAt
		}

		if keyInfo, err = dao.AppKey.FindOneAndUpdateById(ctx, params.Id, key); err != nil {
			logger.Error(ctx, err)
			return k, err
		}

	} else {

		app, err := dao.App.FindByAppId(ctx, params.AppId)
		if err != nil {
			logger.Error(ctx, err)
			return "", err
		}

		if service.Session().IsResellerRole(ctx) || service.Session().IsAdminRole(ctx) {

			if params.UserId == 0 {
				params.UserId = app.UserId
				key.Rid = app.Rid
			}

			key.UserId = params.UserId
		}

		if service.Session().IsResellerRole(ctx) && app.Rid != service.Session().GetRid(ctx) {
			return "", errors.New("Unauthorized")
		}

		if key.UserId != app.UserId {
			return "", errors.New("Unauthorized")
		}

		userId, appId, err := common.ParseSecretKey(ctx, key.Key)
		if err != nil {
			logger.Error(ctx, err)
			return "", err
		}

		if userId != key.UserId || appId != key.AppId {
			return "", errors.New("Unauthorized")
		}

		if key.Rid == 0 && service.Session().IsUserRole(ctx) {
			key.Rid = service.Session().GetRid(ctx)
		}

		id, err := dao.AppKey.Insert(ctx, key)
		if err != nil {
			logger.Error(ctx, err)
			return k, err
		}

		keyInfo = &entity.AppKey{
			Id:                  id,
			UserId:              key.UserId,
			AppId:               key.AppId,
			Name:                key.Name,
			Key:                 key.Key,
			BillingMethods:      key.BillingMethods,
			Models:              key.Models,
			IsLimitQuota:        key.IsLimitQuota,
			Quota:               key.Quota,
			UsedQuota:           key.UsedQuota,
			QuotaExpiresRule:    key.QuotaExpiresRule,
			QuotaExpiresAt:      key.QuotaExpiresAt,
			QuotaExpiresMinutes: key.QuotaExpiresMinutes,
			IsCycleResetQuota:   key.IsCycleResetQuota,
			ResetQuota:          key.ResetQuota,
			CyclePeriod:         key.CyclePeriod,
			PeriodUnit:          key.PeriodUnit,
			ResetMode:           key.ResetMode,
			NextResetAt:         key.NextResetAt,
			IsBindGroup:         key.IsBindGroup,
			Group:               key.Group,
			Groups:              service.Group().BindGroups(key.Group, key.Groups),
			IpWhitelist:         key.IpWhitelist,
			IpBlacklist:         key.IpBlacklist,
			Remark:              key.Remark,
			Status:              key.Status,
			Rid:                 key.Rid,
		}
	}

	app, err := dao.App.FindByAppId(ctx, keyInfo.AppId)
	if err != nil {
		logger.Error(ctx, err)
		return k, err
	}

	fields := g.Map{
		fmt.Sprintf(consts.KEY_QUOTA_FIELD, keyInfo.AppId, keyInfo.Key):          key.Quota,
		fmt.Sprintf(consts.KEY_IS_LIMIT_QUOTA_FIELD, keyInfo.AppId, keyInfo.Key): key.IsLimitQuota,
	}

	if _, err = redis.HSet(ctx, fmt.Sprintf(consts.API_USER_USAGE_KEY, app.UserId), fields); err != nil {
		logger.Error(ctx, err)
		return k, err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
		Action:  action,
		OldData: oldData,
		NewData: keyInfo,
	}); err != nil {
		logger.Error(ctx, err)
		return k, err
	}

	return keyInfo.Key, err
}

// 更改应用密钥状态
func (s *sAppKey) ChangeStatus(ctx context.Context, params model.AppKeyChangeStatusReq) error {

	if service.Session().IsResellerRole(ctx) {

		key, err := dao.AppKey.FindById(ctx, params.Id)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if key.Rid != service.Session().GetRid(ctx) {
			return errors.New("Unauthorized")
		}
	}

	if service.Session().IsUserRole(ctx) {

		key, err := dao.AppKey.FindById(ctx, params.Id)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if key.UserId != service.Session().GetUserId(ctx) {
			return errors.New("Unauthorized")
		}
	}

	key, err := dao.AppKey.FindOneAndUpdateById(ctx, params.Id, bson.M{
		"status": params.Status,
	})
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
		Action:  consts.ACTION_STATUS,
		NewData: key,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 删除应用密钥
func (s *sAppKey) Delete(ctx context.Context, id string) error {

	if service.Session().IsResellerRole(ctx) {

		key, err := dao.AppKey.FindById(ctx, id)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if key.Rid != service.Session().GetRid(ctx) {
			return errors.New("Unauthorized")
		}
	}

	if service.Session().IsUserRole(ctx) {

		key, err := dao.AppKey.FindById(ctx, id)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if key.UserId != service.Session().GetUserId(ctx) {
			return errors.New("Unauthorized")
		}
	}

	key, err := dao.AppKey.FindOneAndDeleteById(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
		Action:  consts.ACTION_DELETE,
		OldData: key,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 应用密钥详情
func (s *sAppKey) Detail(ctx context.Context, id string) (*model.AppKey, error) {

	appKey, err := dao.AppKey.FindById(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if service.Session().IsResellerRole(ctx) && appKey.Rid != service.Session().GetRid(ctx) {
		return nil, errors.New("Unauthorized")
	}

	if service.Session().IsUserRole(ctx) && appKey.UserId != service.Session().GetUserId(ctx) {
		return nil, errors.New("Unauthorized")
	}

	detail := &model.AppKey{
		Id:                  appKey.Id,
		UserId:              appKey.UserId,
		AppId:               appKey.AppId,
		Name:                appKey.Name,
		Key:                 appKey.Key,
		BillingMethods:      appKey.BillingMethods,
		Models:              appKey.Models,
		IsLimitQuota:        appKey.IsLimitQuota,
		Quota:               common.ConvQuotaUnitReverse(appKey.Quota),
		UsedQuota:           common.ConvQuotaUnitReverse(appKey.UsedQuota),
		QuotaExpiresRule:    appKey.QuotaExpiresRule,
		QuotaExpiresAt:      util.FormatDateTime(appKey.QuotaExpiresAt),
		QuotaExpiresMinutes: appKey.QuotaExpiresMinutes,
		IsCycleResetQuota:   appKey.IsCycleResetQuota,
		ResetQuota:          common.ConvQuotaUnitReverse(appKey.ResetQuota),
		CyclePeriod:         appKey.CyclePeriod,
		PeriodUnit:          appKey.PeriodUnit,
		ResetMode:           appKey.ResetMode,
		ResetAt:             util.FormatDateTime(appKey.ResetAt),
		NextResetAt:         util.FormatDateTime(appKey.NextResetAt),
		IsBindGroup:         appKey.IsBindGroup,
		Group:               appKey.Group,
		Groups:              service.Group().BindGroups(appKey.Group, appKey.Groups),
		IpWhitelist:         appKey.IpWhitelist,
		IpBlacklist:         appKey.IpBlacklist,
		Remark:              appKey.Remark,
		Status:              appKey.Status,
		Creator:             appKey.Creator,
		Updater:             appKey.Updater,
		CreatedAt:           util.FormatDateTime(appKey.CreatedAt),
		UpdatedAt:           util.FormatDateTime(appKey.UpdatedAt),
	}

	if detail.ModelNames, err = service.Model().ModelNames(ctx, appKey.Models); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if appKey.IsBindGroup {
		for _, id := range detail.Groups {
			group, err := dao.Group.FindById(ctx, id)
			if err != nil {
				logger.Error(ctx, err)
				continue
			}
			detail.GroupInfos = append(detail.GroupInfos, &mcommon.BindGroup{Id: group.Id, Name: group.Name, TimeRules: common.ConvTimeRulesToPercent(group.TimeRules), Status: group.Status, ExpiresAt: util.FormatDateTime(group.ExpiresAt)})
		}
	}

	return detail, nil
}

// 应用密钥分页列表
func (s *sAppKey) Page(ctx context.Context, params model.AppKeyPageReq) (*model.AppKeyPageRes, error) {

	paging := &db.Paging{
		Page:     params.Page,
		PageSize: params.PageSize,
	}

	filter := bson.M{}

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

	if params.Key != "" {
		filter["$or"] = bson.A{
			bson.M{"key": bson.M{
				"$regex": regexp.QuoteMeta(params.Key),
			}},
			bson.M{"name": bson.M{
				"$regex": regexp.QuoteMeta(params.Key),
			}},
		}
	}

	if len(params.Models) > 0 {
		filter["models"] = bson.M{
			"$in": params.Models,
		}
	}

	if params.Status != 0 {
		filter["status"] = params.Status
	}

	if params.Quota != 0 {
		filter["is_limit_quota"] = true
		filter["quota"] = bson.M{
			"$lte": params.Quota * consts.QUOTA_DEFAULT_UNIT,
		}
	}

	if len(params.QuotaExpiresAt) > 0 {
		gte := gtime.NewFromStrFormat(params.QuotaExpiresAt[0], time.DateOnly).StartOfDay().TimestampMilli()
		lte := gtime.NewFromStrLayout(params.QuotaExpiresAt[1], time.DateOnly).EndOfDay(true).TimestampMilli()
		filter["quota_expires_at"] = bson.M{
			"$gte": gte,
			"$lte": lte,
		}
	}

	if params.Remark != "" {
		filter["remark"] = bson.M{
			"$regex": regexp.QuoteMeta(params.Remark),
		}
	}

	results, err := dao.AppKey.FindByPage(ctx, paging, filter, &dao.FindOptions{SortFields: []string{"status", "-updated_at", "key"}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	groups, err := service.Group().List(ctx, model.GroupListReq{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	groupMap := util.ToMap(groups, func(t *model.Group) string {
		return t.Id
	})

	items := make([]*model.AppKey, 0)
	for _, result := range results {

		appKey := &model.AppKey{
			Id:                  result.Id,
			UserId:              result.UserId,
			AppId:               result.AppId,
			Name:                result.Name,
			Key:                 util.Desensitize(result.Key),
			BillingMethods:      result.BillingMethods,
			Models:              result.Models,
			IsLimitQuota:        result.IsLimitQuota,
			Quota:               common.ConvQuotaUnitReverse(result.Quota),
			UsedQuota:           common.ConvQuotaUnitReverse(result.UsedQuota),
			QuotaExpiresRule:    result.QuotaExpiresRule,
			QuotaExpiresAt:      util.FormatDateTime(result.QuotaExpiresAt),
			QuotaExpiresMinutes: result.QuotaExpiresMinutes,
			IsCycleResetQuota:   result.IsCycleResetQuota,
			ResetQuota:          common.ConvQuotaUnitReverse(result.ResetQuota),
			CyclePeriod:         result.CyclePeriod,
			PeriodUnit:          result.PeriodUnit,
			ResetMode:           result.ResetMode,
			ResetAt:             util.FormatDateTime(result.ResetAt),
			NextResetAt:         util.FormatDateTime(result.NextResetAt),
			IsBindGroup:         result.IsBindGroup,
			Group:               result.Group,
			Groups:              service.Group().BindGroups(result.Group, result.Groups),
			IpWhitelist:         result.IpWhitelist,
			IpBlacklist:         result.IpBlacklist,
			Remark:              result.Remark,
			Status:              result.Status,
			CreatedAt:           util.FormatDateTimeMonth(result.CreatedAt),
			UpdatedAt:           util.FormatDateTimeMonth(result.UpdatedAt),
		}

		if result.IsBindGroup {
			for _, id := range appKey.Groups {
				if group, ok := groupMap[id]; ok {
					appKey.GroupInfos = append(appKey.GroupInfos, &mcommon.BindGroup{Id: group.Id, Name: group.Name, TimeRules: group.TimeRules, Status: group.Status, ExpiresAt: group.ExpiresAt})
				}
			}
		}

		items = append(items, appKey)
	}

	return &model.AppKeyPageRes{
		Items: items,
		Paging: &model.Paging{
			Page:     paging.Page,
			PageSize: paging.PageSize,
			Total:    paging.Total,
		},
	}, nil
}

// 应用密钥模型权限
func (s *sAppKey) Models(ctx context.Context, params model.AppKeyModelsReq) error {

	oldData, err := dao.AppKey.FindById(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if service.Session().IsResellerRole(ctx) && oldData.Rid != service.Session().GetRid(ctx) {
		return errors.New("Unauthorized")
	}

	if service.Session().IsUserRole(ctx) && oldData.UserId != service.Session().GetUserId(ctx) {
		return errors.New("Unauthorized")
	}

	newData, err := dao.AppKey.FindOneAndUpdateById(ctx, params.Id, bson.M{
		"models": params.Models,
	})
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
		Action:  consts.ACTION_UPDATE,
		OldData: oldData,
		NewData: newData,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 应用密钥绑定分组
func (s *sAppKey) Group(ctx context.Context, params model.AppKeyGroupReq) error {

	oldData, err := dao.AppKey.FindById(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if service.Session().IsResellerRole(ctx) && oldData.Rid != service.Session().GetRid(ctx) {
		return errors.New("Unauthorized")
	}

	if service.Session().IsUserRole(ctx) && oldData.UserId != service.Session().GetUserId(ctx) {
		return errors.New("Unauthorized")
	}

	newData, err := dao.AppKey.FindOneAndUpdateById(ctx, params.Id, bson.M{
		"is_bind_group": params.IsBindGroup,
		"group":         "",
		"groups":        service.Group().BindGroups(params.Group, params.Groups),
	})
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
		Action:  consts.ACTION_UPDATE,
		OldData: oldData,
		NewData: newData,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 应用密钥批量操作
func (s *sAppKey) BatchOperate(ctx context.Context, params model.AppKeyBatchOperateReq) (keys string, err error) {

	// 批量更新为异步执行, 需在提交前校验IP名单, 避免格式错误时仅记录日志而提示成功
	ipWhitelist, ipBlacklist, err := util.NormalizeIpWhiteBlackList(params.IpWhitelist, params.IpBlacklist)
	if err != nil {
		return "", err
	}

	userId := service.Session().GetUserId(ctx)

	switch params.Action {
	case consts.ACTION_CREATE:

		app, err := dao.App.FindByAppId(ctx, params.AppId)
		if err != nil {
			logger.Error(ctx, err)
			return "", errors.New("应用ID不存在, 请重新输入")
		}

		if service.Session().IsResellerRole(ctx) || service.Session().IsAdminRole(ctx) {

			if params.UserId == 0 {
				params.UserId = app.UserId
			}

			userId = params.UserId

			user, err := service.User().GetUserByUserId(ctx, userId)
			if err != nil {
				logger.Error(ctx, err)
				return "", errors.New("用户ID不存在, 请重新输入")
			}

			if user.UserId != app.UserId {
				return "", errors.New("用户ID与应用ID不匹配, 请核对后重新输入")
			}

		} else if app.UserId != userId {
			return "", errors.New("Unauthorized")
		}

		for i := 0; i < params.N; i++ {

			createKey, err := s.Create(ctx, model.AppKeyCreateReq{UserId: userId, AppId: params.AppId})
			if err != nil {
				logger.Error(ctx, err)
				return keys, err
			}

			key := &do.AppKey{
				UserId:              userId,
				AppId:               params.AppId,
				Name:                params.Name,
				Key:                 createKey,
				BillingMethods:      params.BillingMethods,
				Models:              params.Models,
				IsLimitQuota:        params.IsLimitQuota,
				Quota:               common.ConvQuotaUnit(params.Quota),
				QuotaExpiresRule:    params.QuotaExpiresRule,
				QuotaExpiresAt:      util.ConvTimestampMilli(params.QuotaExpiresAt),
				QuotaExpiresMinutes: params.QuotaExpiresMinutes,
				IsCycleResetQuota:   params.IsLimitQuota && params.IsCycleResetQuota,
				ResetQuota:          common.ConvQuotaUnit(params.ResetQuota),
				CyclePeriod:         params.CyclePeriod,
				PeriodUnit:          params.PeriodUnit,
				ResetMode:           params.ResetMode,
				NextResetAt:         common.GetNextResetAt(params.IsLimitQuota && params.IsCycleResetQuota, params.CyclePeriod, params.PeriodUnit, params.ResetMode),
				IsBindGroup:         params.IsBindGroup,
				Groups:              service.Group().BindGroups(params.Group, params.Groups),
				IpWhitelist:         ipWhitelist,
				IpBlacklist:         ipBlacklist,
				Remark:              params.Remark,
				Status:              1,
			}

			keys += key.Key + "\n"

			if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

				id, err := dao.AppKey.Insert(ctx, key)
				if err != nil {
					logger.Error(ctx, err)
					return
				}

				keyInfo := &entity.AppKey{
					Id:                  id,
					UserId:              key.UserId,
					AppId:               key.AppId,
					Name:                key.Name,
					Key:                 key.Key,
					BillingMethods:      key.BillingMethods,
					Models:              key.Models,
					IsLimitQuota:        key.IsLimitQuota,
					Quota:               key.Quota,
					UsedQuota:           key.UsedQuota,
					QuotaExpiresRule:    key.QuotaExpiresRule,
					QuotaExpiresAt:      key.QuotaExpiresAt,
					QuotaExpiresMinutes: key.QuotaExpiresMinutes,
					IsCycleResetQuota:   key.IsCycleResetQuota,
					ResetQuota:          key.ResetQuota,
					CyclePeriod:         key.CyclePeriod,
					PeriodUnit:          key.PeriodUnit,
					NextResetAt:         key.NextResetAt,
					IsBindGroup:         key.IsBindGroup,
					Group:               key.Group,
					Groups:              service.Group().BindGroups(key.Group, key.Groups),
					IpWhitelist:         key.IpWhitelist,
					IpBlacklist:         key.IpBlacklist,
					Remark:              key.Remark,
					Status:              key.Status,
					Rid:                 key.Rid,
				}

				fields := g.Map{
					fmt.Sprintf(consts.KEY_QUOTA_FIELD, keyInfo.AppId, keyInfo.Key):          key.Quota,
					fmt.Sprintf(consts.KEY_IS_LIMIT_QUOTA_FIELD, keyInfo.AppId, keyInfo.Key): key.IsLimitQuota,
				}

				if _, err = redis.HSet(ctx, fmt.Sprintf(consts.API_USER_USAGE_KEY, app.UserId), fields); err != nil {
					logger.Error(ctx, err)
				}

				if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_APP_KEY, model.PubMessage{
					Action:  consts.ACTION_CREATE,
					NewData: keyInfo,
				}); err != nil {
					logger.Error(ctx, err)
				}

			}, nil); err != nil {
				logger.Error(ctx, err)
			}
		}

		if len(keys) > 0 {
			keys = keys[:len(keys)-1]
		}

	case consts.ACTION_UPDATE:

		for _, id := range params.Ids {
			if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

				if _, err := s.Config(ctx, model.AppKeyConfigReq{
					Id:                  id,
					BillingMethods:      params.BillingMethods,
					Models:              params.Models,
					IsLimitQuota:        params.IsLimitQuota,
					Quota:               params.Quota,
					QuotaExpiresRule:    params.QuotaExpiresRule,
					QuotaExpiresAt:      params.QuotaExpiresAt,
					QuotaExpiresMinutes: params.QuotaExpiresMinutes,
					IsCycleResetQuota:   params.IsCycleResetQuota,
					ResetQuota:          params.ResetQuota,
					CyclePeriod:         params.CyclePeriod,
					PeriodUnit:          params.PeriodUnit,
					IsBindGroup:         params.IsBindGroup,
					Groups:              service.Group().BindGroups(params.Group, params.Groups),
					IpWhitelist:         params.IpWhitelist,
					IpBlacklist:         params.IpBlacklist,
					Remark:              params.Remark,
					Status:              params.Status,
				}); err != nil {
					logger.Error(ctx, err)
				}

			}, nil); err != nil {
				logger.Error(ctx, err)
			}
		}

	case consts.ACTION_STATUS:
		for _, id := range params.Ids {
			if err := s.ChangeStatus(ctx, model.AppKeyChangeStatusReq{
				Id:     id,
				Status: gconv.Int(params.Value),
			}); err != nil {
				logger.Error(ctx, err)
			}
		}
	case consts.ACTION_DELETE:
		for _, id := range params.Ids {
			if err := s.Delete(ctx, id); err != nil {
				logger.Error(ctx, err)
			}
		}
	case consts.ACTION_ALL_UPDATE, consts.ACTION_ALL_STATUS, consts.ACTION_ALL_DELETE:

		filter := bson.M{}

		if service.Session().IsResellerRole(ctx) {
			filter["rid"] = service.Session().GetRid(ctx)
		}

		if service.Session().IsUserRole(ctx) {
			filter["user_id"] = service.Session().GetUserId(ctx)
		} else if params.QueryParams.UserId != 0 {
			filter["user_id"] = params.QueryParams.UserId
		}

		if params.QueryParams.AppId != 0 {
			filter["app_id"] = params.QueryParams.AppId
		}

		if params.QueryParams.Key != "" {
			filter["key"] = bson.M{
				"$regex": regexp.QuoteMeta(params.QueryParams.Key),
			}
		}

		if len(params.QueryParams.Models) > 0 {
			filter["models"] = bson.M{
				"$in": params.QueryParams.Models,
			}
		}

		if params.QueryParams.Status != 0 {
			filter["status"] = params.QueryParams.Status
		}

		if params.QueryParams.Quota != 0 {
			filter["is_limit_quota"] = true
			filter["quota"] = bson.M{
				"$lte": params.QueryParams.Quota * consts.QUOTA_DEFAULT_UNIT,
			}
		}

		if len(params.QueryParams.QuotaExpiresAt) > 0 {
			gte := gtime.NewFromStrFormat(params.QueryParams.QuotaExpiresAt[0], time.DateOnly).StartOfDay().TimestampMilli()
			lte := gtime.NewFromStrLayout(params.QueryParams.QuotaExpiresAt[1], time.DateOnly).EndOfDay(true).TimestampMilli()
			filter["quota_expires_at"] = bson.M{
				"$gte": gte,
				"$lte": lte,
			}
		}

		if params.QueryParams.Remark != "" {
			filter["remark"] = bson.M{
				"$regex": regexp.QuoteMeta(params.QueryParams.Remark),
			}
		}

		keys, err := dao.AppKey.Find(ctx, filter)
		if err != nil {
			logger.Error(ctx, err)
			return "", err
		}

		switch params.Action {
		case consts.ACTION_ALL_UPDATE:

			for _, key := range keys {
				if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

					if _, err := s.Config(ctx, model.AppKeyConfigReq{
						Id:                  key.Id,
						UserId:              key.UserId,
						AppId:               key.AppId,
						BillingMethods:      params.BillingMethods,
						Models:              params.Models,
						IsLimitQuota:        params.IsLimitQuota,
						Quota:               params.Quota,
						QuotaExpiresRule:    params.QuotaExpiresRule,
						QuotaExpiresAt:      params.QuotaExpiresAt,
						QuotaExpiresMinutes: params.QuotaExpiresMinutes,
						IsCycleResetQuota:   params.IsCycleResetQuota,
						ResetQuota:          params.ResetQuota,
						CyclePeriod:         params.CyclePeriod,
						PeriodUnit:          params.PeriodUnit,
						IsBindGroup:         params.IsBindGroup,
						Groups:              service.Group().BindGroups(params.Group, params.Groups),
						IpWhitelist:         params.IpWhitelist,
						IpBlacklist:         params.IpBlacklist,
						Remark:              params.Remark,
						Status:              params.Status,
					}); err != nil {
						logger.Error(ctx, err)
					}

				}, nil); err != nil {
					logger.Error(ctx, err)
				}
			}

		case consts.ACTION_ALL_STATUS:

			for _, key := range keys {
				if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

					if err := s.ChangeStatus(ctx, model.AppKeyChangeStatusReq{
						Id:     key.Id,
						Status: gconv.Int(params.Value),
					}); err != nil {
						logger.Error(ctx, err)
					}

				}, nil); err != nil {
					logger.Error(ctx, err)
				}
			}

		case consts.ACTION_ALL_DELETE:

			for _, key := range keys {
				if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

					if err := s.Delete(ctx, key.Id); err != nil {
						logger.Error(ctx, err)
					}

				}, nil); err != nil {
					logger.Error(ctx, err)
				}
			}
		}
	}

	return keys, err
}

// 应用密钥导出
func (s *sAppKey) Export(ctx context.Context, params model.AppKeyExportReq) (string, error) {

	filter := bson.M{}

	if len(params.Ids) > 0 {
		filter = bson.M{"_id": bson.M{"$in": params.Ids}}
	} else {
		if params.AppId != 0 {
			filter["app_id"] = params.AppId
		}
	}

	if service.Session().IsResellerRole(ctx) {
		filter["rid"] = service.Session().GetRid(ctx)
	}

	if service.Session().IsUserRole(ctx) {
		filter["user_id"] = service.Session().GetUserId(ctx)
	} else {
		if params.UserId != 0 {
			filter["user_id"] = params.UserId
		}
	}

	results, err := dao.AppKey.Find(ctx, filter, &dao.FindOptions{SortFields: []string{"-updated_at"}})
	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	apps, err := service.App().List(ctx, model.AppListReq{UserId: params.UserId, AppId: params.AppId})
	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	appMap := util.ToMap(apps, func(t *model.App) int {
		return t.AppId
	})

	colFieldMap := make(map[string]string)
	colFieldMap["应用ID"] = "AppId"
	colFieldMap["应用名称"] = "AppName"
	colFieldMap["密钥名称"] = "Name"
	colFieldMap["应用密钥"] = "Key"
	colFieldMap["额度"] = "Quota"
	colFieldMap["额度过期时间"] = "QuotaExpiresAt"
	colFieldMap["备注"] = "Remark"

	var titleCols []string
	if service.Session().IsUserRole(ctx) {
		titleCols = append(titleCols, "应用ID", "应用名称", "密钥名称", "应用密钥", "额度", "额度过期时间", "备注")
	} else {
		titleCols = append(titleCols, "用户ID", "应用ID", "应用名称", "密钥名称", "应用密钥", "额度", "额度过期时间", "备注")
		colFieldMap["用户ID"] = "UserId"
	}

	filePath := fmt.Sprintf("./resource/export/app_key_%d.xlsx", gtime.TimestampMilli())

	values := make([]any, 0)
	for _, result := range results {

		appKeyExport := &model.AppKeyExport{
			UserId:         result.UserId,
			AppId:          result.AppId,
			Name:           result.Name,
			Key:            result.Key,
			Quota:          "不限",
			QuotaExpiresAt: util.FormatDateTime(result.QuotaExpiresAt),
			Remark:         result.Remark,
		}

		if appKeyExport.Name == "" {
			appKeyExport.Name = result.Key[len(result.Key)-5:]
		}

		if result.Quota > 0 {
			appKeyExport.Quota = gconv.String(common.ConvQuotaUnitReverse(result.Quota))
		}

		if app, ok := appMap[result.AppId]; ok {
			appKeyExport.AppName = app.Name
		}

		values = append(values, appKeyExport)
	}

	if err = util.ExcelExport("应用密钥", titleCols, colFieldMap, values, filePath); err != nil {
		return "", err
	}

	return filePath, nil
}
