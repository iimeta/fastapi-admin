package sys_config

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcron"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/os/gtimer"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	logiccommon "github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/do"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/internal/task"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sSysConfig struct{}

func init() {

	ctx := gctx.New()
	sSysConfig := New()

	service.RegisterSysConfig(sSysConfig)
	if _, err := sSysConfig.Init(ctx); err != nil {
		panic(err)
	}

	_, _ = gcron.AddSingleton(gctx.New(), "0 0/30 * * * ?", func(ctx context.Context) {
		_, _ = service.SysConfig().Init(ctx)
	})

	_ = gtimer.AddSingleton(gctx.New(), 30*time.Minute, func(ctx context.Context) {
		_, _ = service.SysConfig().Init(ctx)
	})

	conn, _, err := redis.Subscribe(ctx, consts.CHANGE_CHANNEL_CONFIG)
	if err != nil {
		panic(err)
	}

	if err = grpool.AddWithRecover(ctx, func(ctx context.Context) {
		for {

			msg, err := conn.ReceiveMessage(ctx)
			if err != nil {
				logger.Errorf(ctx, "sSysConfig Subscribe error: %v", err)
				time.Sleep(5 * time.Second)
				if conn, _, err = redis.Subscribe(ctx, consts.CHANGE_CHANNEL_CONFIG); err != nil {
					logger.Errorf(ctx, "sSysConfig Subscribe Reconnect error: %v", err)
				} else {
					logger.Info(ctx, "sSysConfig Subscribe Reconnect success")
				}
				continue
			}

			switch msg.Channel {
			case config.Cfg.Core.ChannelPrefix + consts.CHANGE_CHANNEL_CONFIG:
				_, err = service.SysConfig().Init(ctx)
			}

			if err != nil {
				logger.Error(ctx, err)
			}
		}
	}, nil); err != nil {
		panic(err)
	}
}

func New() service.ISysConfig {
	return &sSysConfig{}
}

// 更新配置
func (s *sSysConfig) Update(ctx context.Context, params model.SysConfigUpdateReq) (newData *entity.SysConfig, err error) {

	defer func() {
		if _, err := redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
			Action: consts.ACTION_UPDATE,
		}); err != nil {
			logger.Error(ctx, err)
		}
	}()

	sysConfig := &do.SysConfig{}
	oldData := &entity.SysConfig{}

	switch params.Action {
	case "core":
		sysConfig = &do.SysConfig{Core: params.Core}
	case "http":
		sysConfig = &do.SysConfig{Http: params.Http}
	case "email":
		sysConfig = &do.SysConfig{Email: params.Email}
	case "statistics":
		sysConfig = &do.SysConfig{Statistics: params.Statistics}
	case "base":
		sysConfig = &do.SysConfig{Base: params.Base}
	case "api":
		sysConfig = &do.SysConfig{Api: params.Api}
	case "log":
		sysConfig = &do.SysConfig{Log: params.Log}
	case "user_login_register":
		sysConfig = &do.SysConfig{UserLoginRegister: params.UserLoginRegister}
	case "user_shield_error":
		sysConfig = &do.SysConfig{UserShieldError: params.UserShieldError}
	case "reseller_login_register":
		sysConfig = &do.SysConfig{ResellerLoginRegister: params.ResellerLoginRegister}
	case "reseller_shield_error":
		sysConfig = &do.SysConfig{ResellerShieldError: params.ResellerShieldError}
	case "admin_login":
		sysConfig = &do.SysConfig{AdminLogin: params.AdminLogin}
		if config.Cfg.AdminLogin.Path != params.AdminLogin.Path {
			// 自定义管理端登录路径
			ghttp.GetServer().AddStaticPath("/"+params.AdminLogin.Path, "./resource/fastapi-web/")
		}
	case "two_factor":
		sysConfig = &do.SysConfig{TwoFactor: params.TwoFactor}
	case "ip_blacklist":
		if params.IpBlacklist != nil {
			if params.IpBlacklist.Ips, err = util.NormalizeIpList("IP黑名单", params.IpBlacklist.Ips); err != nil {
				return nil, err
			}
		}
		sysConfig = &do.SysConfig{IpBlacklist: params.IpBlacklist}
	case "trusted_proxy":
		if params.TrustedProxy == nil {
			params.TrustedProxy = &common.TrustedProxy{}
		}
		// 空列表也要保存, 表示仅信任回环地址和本机IP
		if params.TrustedProxy.Ips, err = util.NormalizeTrustedProxyList("可信代理", params.TrustedProxy.Ips); err != nil {
			return nil, err
		}
		sysConfig = &do.SysConfig{TrustedProxy: params.TrustedProxy}
	case "auto_disabled_error":
		sysConfig = &do.SysConfig{AutoDisabledError: params.AutoDisabledError}
	case "auto_enable_error":
		sysConfig = &do.SysConfig{AutoEnableError: params.AutoEnableError}
	case "auto_retry_error":
		sysConfig = &do.SysConfig{AutoRetryError: params.AutoRetryError}
	case "not_retry_error":
		sysConfig = &do.SysConfig{NotRetryError: params.NotRetryError}
	case "not_shield_error":
		sysConfig = &do.SysConfig{NotShieldError: params.NotShieldError}
	case "notice":
		sysConfig = &do.SysConfig{Notice: params.Notice}
	case "quota":
		if params.Quota != nil {
			params.Quota.Thresholds = logiccommon.ConvQuotaUnits(logiccommon.NormalizePositiveInts(params.Quota.Thresholds))
			params.Quota.ExpiredThresholds = logiccommon.NormalizePositiveInts(params.Quota.ExpiredThresholds)
		}
		sysConfig = &do.SysConfig{Quota: params.Quota}
	case "ticket":
		sysConfig = &do.SysConfig{Ticket: params.Ticket}
	case "quota_task":
		sysConfig = &do.SysConfig{QuotaTask: params.QuotaTask}
	case "image_task":
		sysConfig = &do.SysConfig{ImageTask: params.ImageTask}
	case "image_storage":
		sysConfig = &do.SysConfig{ImageStorage: params.ImageStorage}
	case "image_url":
		sysConfig = &do.SysConfig{ImageUrl: params.ImageUrl}
	case "video_url":
		sysConfig = &do.SysConfig{VideoUrl: params.VideoUrl}
	case "video_task":
		sysConfig = &do.SysConfig{VideoTask: params.VideoTask}
	case "file_task":
		sysConfig = &do.SysConfig{FileTask: params.FileTask}
	case "batch_task":
		sysConfig = &do.SysConfig{BatchTask: params.BatchTask}
	case "reset_task":
		sysConfig = &do.SysConfig{ResetTask: params.ResetTask}
	case "user_expire_task":
		sysConfig = &do.SysConfig{UserExpireTask: params.UserExpireTask}
	case "model_agent_health_check_task":
		sysConfig = &do.SysConfig{ModelAgentHealthCheckTask: params.ModelAgentHealthCheckTask}
		if oldData, err = dao.SysConfig.FindOne(ctx, bson.M{}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	case "model_agent_session_keep":
		sysConfig = &do.SysConfig{ModelAgentSessionKeep: params.ModelAgentSessionKeep}
	case "model_agent_session_keep_task":
		sysConfig = &do.SysConfig{ModelAgentSessionKeepTask: params.ModelAgentSessionKeepTask}
	case "service_unavailable":
		if params.ServiceUnavailable != nil {
			if params.ServiceUnavailable.IpWhitelist, err = util.NormalizeIpList("IP白名单", params.ServiceUnavailable.IpWhitelist); err != nil {
				return nil, err
			}
		}
		sysConfig = &do.SysConfig{ServiceUnavailable: params.ServiceUnavailable}
	case "elevenlabs":
		if params.ElevenLabs != nil {
			if err = checkElevenLabs(params.ElevenLabs); err != nil {
				return nil, err
			}
		}
		sysConfig = &do.SysConfig{ElevenLabs: params.ElevenLabs}
	case "general_api":
		if params.GeneralApi != nil {
			if params.GeneralApi.IpWhitelist, err = util.NormalizeIpList("IP白名单", params.GeneralApi.IpWhitelist); err != nil {
				return nil, err
			}
		}
		sysConfig = &do.SysConfig{GeneralApi: params.GeneralApi}
	case "test":
		sysConfig = &do.SysConfig{Test: params.Test}
	case "debug":
		sysConfig = &do.SysConfig{Debug: params.Debug}
	case "logger":
		sysConfig = &do.SysConfig{Logger: params.Logger}
	}

	newData, err = dao.SysConfig.FindOneAndUpdate(ctx, bson.M{}, sysConfig)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if params.Action == "model_agent_health_check_task" && oldData.ModelAgentHealthCheckTask != nil && !slices.Equal(oldData.ModelAgentHealthCheckTask.ModelAgents, newData.ModelAgentHealthCheckTask.ModelAgents) {
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			if err := dao.ModelAgent.UpdateMany(ctx, bson.M{"is_enable_health_check": true}, bson.M{"$set": bson.M{"is_enable_health_check": false}}); err != nil {
				logger.Error(ctx, err)
			}

			if err := dao.ModelAgent.UpdateMany(ctx, bson.M{"_id": bson.M{"$in": newData.ModelAgentHealthCheckTask.ModelAgents}}, bson.M{"$set": bson.M{"is_enable_health_check": true}}); err != nil {
				logger.Error(ctx, err)
			}

		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	return newData, nil
}

// 更改配置状态
func (s *sSysConfig) ChangeStatus(ctx context.Context, params model.SysConfigChangeStatusReq) error {

	defer func() {
		if _, err := redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
			Action: consts.ACTION_STATUS,
		}); err != nil {
			logger.Error(ctx, err)
		}
	}()

	if err := dao.SysConfig.UpdateOne(ctx, bson.M{}, bson.M{
		params.Action + ".open": params.Open,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 配置详情
func (s *sSysConfig) Detail(ctx context.Context) (*model.SysConfig, error) {

	sysConfig, err := dao.SysConfig.FindOne(ctx, bson.M{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if sysConfig.Quota != nil {
		sysConfig.Quota.Thresholds = logiccommon.ConvQuotaUnitsReverse(sysConfig.Quota.Thresholds)
		sysConfig.Quota.ExpiredThresholds = logiccommon.NormalizePositiveInts(sysConfig.Quota.ExpiredThresholds)
	}

	return &model.SysConfig{
		Id:                        sysConfig.Id,
		Core:                      sysConfig.Core,
		Http:                      sysConfig.Http,
		Email:                     sysConfig.Email,
		Statistics:                sysConfig.Statistics,
		Base:                      sysConfig.Base,
		Api:                       sysConfig.Api,
		Log:                       sysConfig.Log,
		UserLoginRegister:         sysConfig.UserLoginRegister,
		UserShieldError:           sysConfig.UserShieldError,
		ResellerLoginRegister:     sysConfig.ResellerLoginRegister,
		ResellerShieldError:       sysConfig.ResellerShieldError,
		AdminLogin:                sysConfig.AdminLogin,
		TwoFactor:                 sysConfig.TwoFactor,
		IpBlacklist:               sysConfig.IpBlacklist,
		TrustedProxy:              sysConfig.TrustedProxy,
		AutoDisabledError:         sysConfig.AutoDisabledError,
		AutoEnableError:           sysConfig.AutoEnableError,
		AutoRetryError:            sysConfig.AutoRetryError,
		NotRetryError:             sysConfig.NotRetryError,
		NotShieldError:            sysConfig.NotShieldError,
		Notice:                    sysConfig.Notice,
		Quota:                     sysConfig.Quota,
		Ticket:                    sysConfig.Ticket,
		QuotaTask:                 sysConfig.QuotaTask,
		ImageTask:                 sysConfig.ImageTask,
		ImageStorage:              sysConfig.ImageStorage,
		ImageUrl:                  sysConfig.ImageUrl,
		VideoUrl:                  sysConfig.VideoUrl,
		VideoTask:                 sysConfig.VideoTask,
		FileTask:                  sysConfig.FileTask,
		BatchTask:                 sysConfig.BatchTask,
		ResetTask:                 sysConfig.ResetTask,
		UserExpireTask:            sysConfig.UserExpireTask,
		ModelAgentHealthCheckTask: sysConfig.ModelAgentHealthCheckTask,
		ModelAgentSessionKeep:     sysConfig.ModelAgentSessionKeep,
		ModelAgentSessionKeepTask: sysConfig.ModelAgentSessionKeepTask,
		ServiceUnavailable:        sysConfig.ServiceUnavailable,
		ElevenLabs:                sysConfig.ElevenLabs,
		GeneralApi:                sysConfig.GeneralApi,
		Test:                      sysConfig.Test,
		Debug:                     sysConfig.Debug,
		Logger:                    sysConfig.Logger,
		Creator:                   sysConfig.Creator,
		Updater:                   sysConfig.Updater,
		CreatedAt:                 util.FormatDateTime(sysConfig.CreatedAt),
		UpdatedAt:                 util.FormatDateTime(sysConfig.UpdatedAt),
	}, nil
}

// 重置配置
func (s *sSysConfig) Reset(ctx context.Context, params model.SysConfigResetReq) (*entity.SysConfig, error) {

	sysConfigUpdateReq := model.SysConfigUpdateReq{
		Action: params.Action,
	}

	switch params.Action {
	case "core":
		sysConfigUpdateReq.Core = s.Default().Core
	case "http":
		sysConfigUpdateReq.Http = s.Default().Http
	case "email":
		sysConfigUpdateReq.Email = s.Default().Email
	case "statistics":
		sysConfigUpdateReq.Statistics = s.Default().Statistics
	case "base":
		sysConfigUpdateReq.Base = s.Default().Base
	case "api":
		sysConfigUpdateReq.Api = s.Default().Api
	case "log":
		sysConfigUpdateReq.Log = s.Default().Log
	case "user_login_register":
		sysConfigUpdateReq.UserLoginRegister = s.Default().UserLoginRegister
	case "user_shield_error":
		sysConfigUpdateReq.UserShieldError = s.Default().UserShieldError
	case "reseller_login_register":
		sysConfigUpdateReq.ResellerLoginRegister = s.Default().ResellerLoginRegister
	case "reseller_shield_error":
		sysConfigUpdateReq.ResellerShieldError = s.Default().ResellerShieldError
	case "admin_login":
		sysConfigUpdateReq.AdminLogin = s.Default().AdminLogin
	case "two_factor":
		sysConfigUpdateReq.TwoFactor = s.Default().TwoFactor
	case "ip_blacklist":
		sysConfigUpdateReq.IpBlacklist = s.Default().IpBlacklist
	case "trusted_proxy":
		sysConfigUpdateReq.TrustedProxy = s.Default().TrustedProxy
	case "auto_disabled_error":
		sysConfigUpdateReq.AutoDisabledError = s.Default().AutoDisabledError
	case "auto_enable_error":
		sysConfigUpdateReq.AutoEnableError = s.Default().AutoEnableError
	case "auto_retry_error":
		sysConfigUpdateReq.AutoRetryError = s.Default().AutoRetryError
	case "not_retry_error":
		sysConfigUpdateReq.NotRetryError = s.Default().NotRetryError
	case "not_shield_error":
		sysConfigUpdateReq.NotShieldError = s.Default().NotShieldError
	case "reset_api_error":

		keys, err := redis.Keys(ctx, "api:error:*")
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		if len(keys) > 0 {
			if _, err = redis.Del(ctx, keys...); err != nil {
				logger.Error(ctx, err)
				return nil, err
			}
		}

		return nil, nil
	case "notice":
		sysConfigUpdateReq.Notice = s.Default().Notice
	case "quota":
		sysConfigUpdateReq.Quota = s.Default().Quota
	case "ticket":
		sysConfigUpdateReq.Ticket = s.Default().Ticket
	case "quota_task":
		sysConfigUpdateReq.QuotaTask = s.Default().QuotaTask
	case "image_task":
		sysConfigUpdateReq.ImageTask = s.Default().ImageTask
	case "image_storage":
		sysConfigUpdateReq.ImageStorage = s.Default().ImageStorage
	case "image_url":
		sysConfigUpdateReq.ImageUrl = s.Default().ImageUrl
	case "video_url":
		sysConfigUpdateReq.VideoUrl = s.Default().VideoUrl
	case "video_task":
		sysConfigUpdateReq.VideoTask = s.Default().VideoTask
	case "file_task":
		sysConfigUpdateReq.FileTask = s.Default().FileTask
	case "batch_task":
		sysConfigUpdateReq.BatchTask = s.Default().BatchTask
	case "reset_task":
		sysConfigUpdateReq.ResetTask = s.Default().ResetTask
	case "user_expire_task":
		sysConfigUpdateReq.UserExpireTask = s.Default().UserExpireTask
	case "model_agent_health_check_task":
		sysConfigUpdateReq.ModelAgentHealthCheckTask = s.Default().ModelAgentHealthCheckTask
	case "model_agent_session_keep":
		sysConfigUpdateReq.ModelAgentSessionKeep = s.Default().ModelAgentSessionKeep
	case "model_agent_session_keep_task":
		sysConfigUpdateReq.ModelAgentSessionKeepTask = s.Default().ModelAgentSessionKeepTask
	case "service_unavailable":
		sysConfigUpdateReq.ServiceUnavailable = s.Default().ServiceUnavailable
	case "elevenlabs":
		sysConfigUpdateReq.ElevenLabs = s.Default().ElevenLabs
	case "general_api":
		sysConfigUpdateReq.GeneralApi = s.Default().GeneralApi
	case "test":
		sysConfigUpdateReq.Test = s.Default().Test
	case "logger":
		sysConfigUpdateReq.Logger = s.Default().Logger
	}

	return s.Update(ctx, sysConfigUpdateReq)
}

// 刷新配置
func (s *sSysConfig) Refresh(ctx context.Context, params model.SysConfigRefreshReq) error {

	switch params.Action {
	case "refresh_api_cache":
		if _, err := redis.Publish(ctx, consts.REFRESH_CHANNEL_API, model.PubMessage{
			Action: consts.ACTION_CACHE,
		}); err != nil {
			logger.Error(ctx, err)
			return err
		}
	}

	return nil
}

// 初始化配置
func (s *sSysConfig) Init(ctx context.Context) (sysConfig *entity.SysConfig, err error) {

	defer func() {
		if err == nil && sysConfig != nil {
			config.Reload(ctx, sysConfig)
			task.Init(ctx)
		}
	}()

	if sysConfig, err = dao.SysConfig.FindOne(ctx, bson.M{}); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			id, err := dao.SysConfig.Insert(ctx, s.Default())
			if err != nil {
				logger.Error(ctx, err)
				return nil, err
			}
			return dao.SysConfig.FindById(ctx, id)
		}
		logger.Error(ctx, err)
		return nil, err
	}

	if sysConfig.Core == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "core"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Notice == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "notice"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Quota == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "quota"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.QuotaTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "quota_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ResellerLoginRegister == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "reseller_login_register"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ResellerShieldError == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "reseller_shield_error"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ServiceUnavailable == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "service_unavailable"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ImageTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "image_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ImageStorage == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "image_storage"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ImageUrl == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "image_url"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.VideoUrl == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "video_url"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.VideoTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "video_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.FileTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "file_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.BatchTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "batch_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ElevenLabs == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "elevenlabs"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.GeneralApi == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "general_api"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Test == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "test"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ResetTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "reset_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.UserExpireTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "user_expire_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ModelAgentHealthCheckTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "model_agent_health_check_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ModelAgentSessionKeep == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "model_agent_session_keep"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.ModelAgentSessionKeepTask == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "model_agent_session_keep_task"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.AutoRetryError == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "auto_retry_error"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Ticket == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "ticket"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Api == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "api"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.Logger == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "logger"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.TwoFactor == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "two_factor"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.IpBlacklist == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "ip_blacklist"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	if sysConfig.TrustedProxy == nil {
		if sysConfig, err = s.Reset(ctx, model.SysConfigResetReq{Action: "trusted_proxy"}); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
	}

	return sysConfig, nil
}

// 默认配置
func (s *sSysConfig) Default() *do.SysConfig {
	return &do.SysConfig{
		Core: &common.Core{
			SecretKeyPrefix: "sk-FastAPI",
			ErrorPrefix:     "fastapi",
		},
		Http: &common.Http{
			Timeout: 300,
		},
		Email: &common.Email{
			Host:     "smtp.xxx.com",
			Port:     465,
			UserName: "xxx@xxx.com",
			Password: "xxx",
			FromName: "智元 Fast API",
			Interval: 3000,
		},
		Statistics: &common.Statistics{
			Open:        true,
			Cron:        "0 0/5 * * * ?",
			Limit:       1000,
			LockMinutes: 30,
		},
		Base: &common.Base{
			ErrRetry:                3,
			ModelKeyErrDisable:      100000,
			ModelAgentErrDisable:    100000,
			ModelAgentKeyErrDisable: 100000,
			ShortTimeout:            500,
			LongTimeout:             600,
			AllowRequestAbort:       false,
		},
		Api: &common.Api{
			Apis: []common.ApiItem{{
				Name:   "默认",
				Url:    "https://api.fastapi.ai",
				Remark: "示例数据, 请根据实际情况修改",
			}},
		},
		Log: &common.Log{
			Open: true,
			TextRecords: []string{
				"prompt",
				"completion",
				"messages",
				"image",
				"audio",
			},
			TextReserve:    90,
			ImageReserve:   90,
			AudioReserve:   90,
			VideoReserve:   90,
			FileReserve:    90,
			BatchReserve:   90,
			GeneralReserve: 90,
			Status:         []int{1, 2, 3, -1},
			Cron:           "0 0 2 * * ?",
			Privacy: &common.LogPrivacy{
				IsEnableRequest:        true,
				IsDefaultEnableRequest: false,
				RequestPrivacyFields: []common.PrivacyLogFieldOption{
					{Key: "messages", Label: "完整消息上下文", Description: "保存文本对话的完整 messages", LogTypes: []string{"log_text"}, Enabled: true, Sort: 10},
					{Key: "prompt", Label: "提示词", Description: "保存文本提示词", LogTypes: []string{"log_text"}, Enabled: true, Sort: 20},
					{Key: "image_prompt", Label: "绘图提示词", Description: "保存绘图提示词", LogTypes: []string{"log_image"}, Enabled: true, Sort: 25},
					{Key: "request_data", Label: "请求参数", Description: "保存视频、文件、批处理、通用请求参数", LogTypes: []string{"log_video", "log_file", "log_batch", "log_general"}, Enabled: true, Sort: 30},
					{Key: "input", Label: "音频输入文本", Description: "保存音频输入文本", LogTypes: []string{"log_audio"}, Enabled: true, Sort: 40},
				},
				IsEnableResponse:        true,
				IsDefaultEnableResponse: false,
				ResponsePrivacyFields: []common.PrivacyLogFieldOption{
					{Key: "completion", Label: "模型输出", Description: "保存文本或通用模型输出", LogTypes: []string{"log_text", "log_general"}, Enabled: true, Sort: 10},
					{Key: "response_data", Label: "响应数据", Description: "保存视频、文件、批处理、通用响应数据", LogTypes: []string{"log_video", "log_file", "log_batch", "log_general"}, Enabled: true, Sort: 20},
					{Key: "text", Label: "音频输出文本", Description: "保存音频输出或转写文本", LogTypes: []string{"log_audio"}, Enabled: true, Sort: 30},
					{Key: "revised_prompt", Label: "改写提示词", Description: "保存绘图返回的改写提示词", LogTypes: []string{"log_image"}, Enabled: true, Sort: 40},
				},
				IsEnableResource:        true,
				IsDefaultEnableResource: false,
				ResourcePrivacyFields: []common.PrivacyLogFieldOption{
					{Key: "image_url", Label: "图片地址", Description: "保存生成图片或图片资源地址", Enabled: true, Sort: 10},
					{Key: "file_url", Label: "文件地址", Description: "保存文件资源地址", Enabled: true, Sort: 20},
					{Key: "video_url", Label: "视频地址", Description: "保存视频资源地址", Enabled: true, Sort: 30},
					{Key: "download_url", Label: "下载地址", Description: "保存下载地址", Enabled: true, Sort: 40},
					{Key: "content_url", Label: "内容地址", Description: "保存内容访问地址", Enabled: true, Sort: 50},
					{Key: "b64_json", Label: "Base64 图片数据", Description: "保存 Base64 图片数据", Enabled: true, Sort: 60},
					{Key: "data", Label: "内联资源数据", Description: "保存内联资源数据", Enabled: true, Sort: 70},
				},
				IsEnableNetwork:        false,
				IsDefaultEnableNetwork: true,
				NetworkPrivacyFields: []common.PrivacyLogFieldOption{
					{Key: "client_ip", Label: "客户端 IP", Description: "保存发起请求的客户端 IP", Enabled: true, Sort: 10},
				},
			},
		},
		UserLoginRegister: &common.UserLoginRegister{
			AccountLogin:             true,
			EmailLogin:               true,
			EmailRegister:            true,
			VerifyEmail:              true,
			EmailRetrieve:            true,
			SessionExpire:            3600 * 6,
			FirstLoginChangePassword: true,
			PasswordExpireDays:       90,
			TwoFactor:                true,
		},
		UserShieldError: &common.UserShieldError{
			Open: true,
			Errors: []string{
				"http",
				"tcp",
				"No available",
				"quota",
				"All key error.",
				"All model agent error.",
				"All model agent key error.",
			},
		},
		ResellerLoginRegister: &common.ResellerLoginRegister{
			AccountLogin:             true,
			EmailLogin:               true,
			EmailRegister:            false,
			VerifyEmail:              true,
			EmailRetrieve:            true,
			SessionExpire:            3600 * 6,
			FirstLoginChangePassword: true,
			PasswordExpireDays:       90,
			TwoFactor:                true,
		},
		ResellerShieldError: &common.ResellerShieldError{
			Open: true,
			Errors: []string{
				"TraceId",
				"http",
				"tcp",
				"No available",
				"quota",
				"All key error.",
				"All model agent error.",
				"All model agent key error.",
			},
		},
		AdminLogin: &common.AdminLogin{
			AccountLogin:             true,
			EmailLogin:               true,
			EmailRetrieve:            true,
			SessionExpire:            3600 * 6,
			Path:                     "admin",
			FirstLoginChangePassword: true,
			PasswordExpireDays:       90,
			TwoFactor:                true,
		},
		TwoFactor: &common.TwoFactor{
			Open:        false,
			Force:       false,
			MaxFailures: 5,
			LockMinutes: 30,
		},
		IpBlacklist: &common.IpBlacklist{
			Ips: []string{},
		},
		TrustedProxy: &common.TrustedProxy{
			Ips: []string{},
		},
		AutoDisabledError: &common.AutoDisabledError{
			Open: true,
			Errors: []string{
				`Incorrect API key provided or has been disabled.`,
				`You exceeded your current quota.`,
				`The OpenAI account associated with this API key has been deactivated.`,
				`PERMISSION_DENIED`,
				`BILLING_DISABLED`,
				`ACCESS_TOKEN_EXPIRED`,
				`is not allowed to use Publisher Model`,
				`Resource has been exhausted`,
				`IAM_PERMISSION_DENIED`,
				`SERVICE_DISABLED`,
				`ACCOUNT_STATE_INVALID`,
				`on requests per min (RPM): Limit`,
				`on tokens per min (TPM): Limit`,
			},
		},
		AutoEnableError: &common.AutoEnableError{
			Open: true,
			EnableErrors: []common.EnableError{
				{
					Cron:       "0 * * * * ?",
					EnableTime: 20,
					Error:      "on requests per min (RPM): Limit",
				},
				{
					Cron:       "0 0 0/2 * * ?",
					EnableTime: 60 * 60 * 2,
					Error:      "on tokens per min (TPM): Limit",
				},
			},
		},
		AutoRetryError: &common.AutoRetryError{
			Open: true,
			Errors: []string{
				`content management policy`,
				`The service is currently unable to handle additional requests`,
				`Your credit balance is too low to access the Anthropic API`,
				`This request would exceed your account's rate limit`,
				`authentication`,
				`Overloaded`,
				`An error occurred while processing your request`,
				`or contact us through our help center`,
				`model is not supported`,
				`invalid type for 'input': expected a string`,
			},
		},
		NotRetryError: &common.NotRetryError{
			Open: true,
			Errors: []string{
				`Please reduce the length of the messages.`,
				`Timeout while downloading`,
				`You uploaded an unsupported image`,
				`Invalid image data`,
				`The image is too large`,
				`safety system`,
				`input length and max_tokens exceed context limit`,
				`Image does not match the provided media type`,
				`Input data may contain inappropriate content`,
				`Too many images in request`,
				`not found in provided tools`,
				`prompt is too long`,
				`image exceeds`,
				`please check url`,
				`aspect_ratio must be one of`,
				`parameter.enable_thinking must be set to false for non-streaming`,
				`Extra usage is required for long context requests`,
				`The URL must be a valid HTTP or HTTPS URL`,
				`Input or output data may contain inappropriate content`,
				`Range of input length should be`,
				`inputs are not permitted`,
				`At least one of the image dimensions exceed max`,
			},
		},
		NotShieldError: &common.NotShieldError{
			Open: true,
			Errors: []string{
				`Please reduce the length of the messages.`,
				`Timeout while downloading`,
				`You uploaded an unsupported image`,
				`Invalid image data`,
				`The image is too large`,
				`safety system`,
				`input length and max_tokens exceed context limit`,
				`Image does not match the provided media type`,
				`Input data may contain inappropriate content`,
				`Too many images in request`,
				`not found in provided tools`,
				`prompt is too long`,
				`image exceeds`,
				`please check url`,
				`aspect_ratio must be one of`,
				`parameter.enable_thinking must be set to false for non-streaming`,
				`Extra usage is required for long context requests`,
				`The URL must be a valid HTTP or HTTPS URL`,
				`Input or output data may contain inappropriate content`,
				`Range of input length should be`,
				`inputs are not permitted`,
				`At least one of the image dimensions exceed max`,
			},
		},
		Notice: &common.Notice{
			Open:        false,
			Cron:        "0 * * * * ?",
			LockMinutes: 30,
		},
		Quota: &common.Quota{
			Warning:           true,
			Thresholds:        []int{100, 50, 10},
			ExpiredWarning:    true,
			ExpiredThresholds: []int{7, 3, 1},
			ExhaustedNotice:   true,
			ExpiredNotice:     true,
			ExpiredClear:      false,
			ExpiredClearDefer: 5,
		},
		Ticket: &common.Ticket{
			Open:          true,
			Notice:        true,
			Cron:          "0 0 2 * * ?",
			LockMinutes:   30,
			AutoCloseDays: 3,
		},
		QuotaTask: &common.QuotaTask{
			Open:        true,
			Cron:        "0 * * * * ?",
			LockMinutes: 30,
		},
		ImageTask: &common.ImageTask{
			Open:                 true,
			Cron:                 "0/20 * * * * ?",
			LockMinutes:          30,
			Timeout:              500,
			RetryCount:           2,
			ConcurrencyLimit:     30,
			Reclaim:              1500,
			SubmitMode:           1,
			DataFormat:           2,
			IsEnableStorage:      true,
			StorageExpiresAt:     1440,
			StorageExpiredDelete: true,
		},
		ImageStorage: &common.ImageStorage{
			Open:                 false,
			Cron:                 "0 0/20 * * * ?",
			LockMinutes:          30,
			DownloadTimeout:      60,
			RetryCount:           2,
			StorageExpiresAt:     1440,
			StorageExpiredDelete: true,
			IsReturnBase64:       true,
		},
		ImageUrl: &common.ImageUrl{
			Open: false,
			Urls: []common.ImageUrlItem{},
		},
		VideoUrl: &common.VideoUrl{
			Open: false,
			Urls: []common.VideoUrlItem{},
		},
		VideoTask: &common.VideoTask{
			Open:                 true,
			Cron:                 "0/20 * * * * ?",
			LockMinutes:          30,
			Timeout:              500,
			RetryCount:           2,
			ConcurrencyLimit:     30,
			Reclaim:              1500,
			IsEnableStorage:      true,
			StorageExpiresAt:     1440,
			StorageExpiredDelete: true,
		},
		FileTask: &common.FileTask{
			Open:                 true,
			Cron:                 "0/20 * * * * ?",
			LockMinutes:          30,
			IsEnableStorage:      true,
			StorageExpiresAt:     1440,
			StorageExpiredDelete: true,
		},
		BatchTask: &common.BatchTask{
			Open:        true,
			Cron:        "0/20 * * * * ?",
			LockMinutes: 30,
		},
		ResetTask: &common.ResetTask{
			Open:        true,
			Cron:        "0 0/5 * * * ?",
			LockMinutes: 30,
		},
		UserExpireTask: &common.UserExpireTask{
			Open:        true,
			Cron:        "0 * * * * ?",
			LockMinutes: 10,
		},
		ModelAgentHealthCheckTask: &common.ModelAgentHealthCheckTask{
			Open:              false,
			Cron:              "0 0/3 * * * ?",
			LockMinutes:       30,
			ModelAgents:       []string{},
			Models:            []string{},
			DisableCount:      15,
			RemoveModelCount:  3,
			AutoRecover:       true,
			RecoverCount:      15,
			RecoverModelCount: 3,
			StatPeriod:        15,
			SmartCheck:        true,
			TestMethod:        1,
		},
		ModelAgentSessionKeep: &common.ModelAgentSessionKeep{
			Open:                   true,
			Mode:                   "rule",
			Ttl:                    3600,
			FailTtl:                300,
			FailSwitchThreshold:    5,
			UserLimit:              100,
			AgentLimit:             10000,
			GlobalLimit:            100000,
			EnableSystemPromptHash: true,
			Rules: []common.SessionKeepRule{
				{
					Name:       "claude_code_cli",
					PathRegex:  []string{"/v1/messages"},
					KeySources: []common.SessionKeepKeySource{{Type: "body", Key: "metadata.user_id"}},
					Transform:  "none",
				},
				{
					Name:       "codex_cli",
					PathRegex:  []string{"/v1/responses"},
					KeySources: []common.SessionKeepKeySource{{Type: "body", Key: "prompt_cache_key"}},
					Transform:  "md5",
				},
			},
		},
		ModelAgentSessionKeepTask: &common.ModelAgentSessionKeepTask{
			Open:        true,
			Cron:        "0 0/5 * * * ?",
			LockMinutes: 30,
		},
		ServiceUnavailable: &common.ServiceUnavailable{
			Open: false,
			IpWhitelist: []string{
				"127.0.0.1",
				"::1",
				"172.17.0.1",
			},
		},
		ElevenLabs: &common.ElevenLabs{
			Open:   false,
			Voices: []*common.ElevenLabsVoice{},
		},
		GeneralApi: &common.GeneralApi{
			Open:        false,
			IpWhitelist: []string{},
		},
		Test: &common.Test{
			Tests: []common.TestItem{
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"model":"{{.model}}","prompt":"A cute orange cat","n":1,"size":"1024x1024"}`,
				},
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   5,
					RequestData: `{"model":"{{.model}}","input":"The quick brown fox jumped over the lazy dog.","voice":"alloy"}`,
				},
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   7,
					RequestData: `{"model":"{{.model}}","input":"The food was delicious and the waiter...","encoding_format":"float"}`,
				},
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","prompt":"A video of a cat","size":"720x1280","seconds":4}`,
				},
				{
					Provider:    sconsts.PROVIDER_OPENAI,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_ANTHROPIC,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_ANTHROPIC,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GOOGLE,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GOOGLE,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"contents":[{"parts":[{"text":"Create a picture of a nano banana dish in a fancy restaurant with a Gemini theme"}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"],"imageConfig":{"aspectRatio":"16:9"}}}`,
				},
				{
					Provider:    sconsts.PROVIDER_GOOGLE,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GOOGLE,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","input":"A video of a cat","background":true,"response_format":{"type":"video","delivery":"uri"}}`,
				},
				{
					Provider:    sconsts.PROVIDER_ELEVENLABS,
					Model:       "all",
					ModelType:   5,
					RequestData: `{"model":"{{.model}}","input":"Hello.","voice":"alloy"}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"model":"{{.model}}","prompt":"A cute orange cat","n":1,"size":"1024x1024"}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   5,
					RequestData: `{"model":"{{.model}}","input":"The quick brown fox jumped over the lazy dog.","voice":"alloy"}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   7,
					RequestData: `{"model":"{{.model}}","input":"The food was delicious and the waiter...","encoding_format":"float"}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","prompt":"A video of a cat","size":"720x1280","seconds":4}`,
				},
				{
					Provider:    sconsts.PROVIDER_AZURE,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_DEEPSEEK,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_DEEPSEEK,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_DEEPSEEK_BAIDU,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_DEEPSEEK_BAIDU,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_BAIDU,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_BAIDU,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_ALIYUN,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","input":{"messages":[{"role":"user","content":"hi"}]},"parameters":{"resultFormat":"message"}}`,
				},
				{
					Provider:    sconsts.PROVIDER_ALIYUN,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","input":{"messages":[{"role":"user","content":"hi"}]},"parameters":{"resultFormat":"message"}}`,
				},
				{
					Provider:    sconsts.PROVIDER_XFYUN,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"payload":{"message":{"text":[{"role":"user","content":"hi"}]}}}`,
				},
				{
					Provider:    sconsts.PROVIDER_XFYUN,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"payload":{"message":{"text":[{"role":"user","content":"hi"}]}}}`,
				},
				{
					Provider:    sconsts.PROVIDER_ZHIPUAI,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_ZHIPUAI,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_VOLC_ENGINE,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_VOLC_ENGINE,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"model":"{{.model}}","prompt":"A cute orange cat","n":1,"size":"1024x1024"}`,
				},
				{
					Provider:    sconsts.PROVIDER_VOLC_ENGINE,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","content":[{"type":"text","text":"A video of a cat"}],"resolution":"720p","ratio":"16:9","duration":5}`,
				},
				{
					Provider:    sconsts.PROVIDER_VOLC_ENGINE,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_BAILIAN,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"model":"{{.model}}","input":{"messages":[{"role":"user","content":[{"text":"A cute orange cat"}]}]},"parameters":{"size":"1K","n":1,"watermark":false}}`,
				},
				{
					Provider:    sconsts.PROVIDER_BAILIAN,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","input":{"prompt":"A video of a cat"},"parameters":{"resolution":"480P","ratio":"adaptive","duration":2}}`,
				},
				{
					Provider:    sconsts.PROVIDER_MINIMAX,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","content":[{"type":"text","text":"A video of a cat"}],"resolution":"768P","duration":5,"ratio":"16:9"}`,
				},
				{
					Provider:    sconsts.PROVIDER_KLING,
					Model:       "kling-3.0-omni",
					ModelType:   8,
					RequestData: `{"contents":[{"type":"prompt","text":"A video of a cat"}],"settings":{"resolution":"720p","duration":3}}`,
				},
				{
					Provider:    sconsts.PROVIDER_KLING,
					Model:       "kling-o1",
					ModelType:   8,
					RequestData: `{"contents":[{"type":"prompt","text":"A video of a cat"}],"settings":{"resolution":"720p","duration":3}}`,
				},
				{
					Provider:    sconsts.PROVIDER_KLING,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"prompt":"A video of a cat","settings":{"resolution":"720p","duration":5}}`,
				},
				{
					Provider:    sconsts.PROVIDER_SAND,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","parts":[{"type":"text","text":"A video of a cat"}],"duration":4,"aspectRatio":"16:9"}`,
				},
				{
					Provider:    sconsts.PROVIDER_X,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_X,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"model":"{{.model}}","prompt":"A cute orange cat","n":1}`,
				},
				{
					Provider:    sconsts.PROVIDER_X,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","prompt":"A video of a cat","duration":4,"aspect_ratio":"9:16","resolution":"720p"}`,
				},
				{
					Provider:    sconsts.PROVIDER_X,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","messages":[{"role":"user","content":"hi"}],"stream":false}`,
				},
				{
					Provider:    sconsts.PROVIDER_AWS_CLAUDE,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_AWS_CLAUDE,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_CLAUDE,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_CLAUDE,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"model":"{{.model}}","stream":false,"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_GEMINI,
					Model:       "all",
					ModelType:   1,
					RequestData: `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_GEMINI,
					Model:       "all",
					ModelType:   2,
					RequestData: `{"contents":[{"parts":[{"text":"Create a picture of a nano banana dish in a fancy restaurant with a Gemini theme"}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"],"imageConfig":{"aspectRatio":"16:9"}}}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_GEMINI,
					Model:       "all",
					ModelType:   8,
					RequestData: `{"model":"{{.model}}","input":"A video of a cat","background":true,"response_format":{"type":"video","delivery":"uri"}}`,
				},
				{
					Provider:    sconsts.PROVIDER_GCP_GEMINI,
					Model:       "all",
					ModelType:   100,
					RequestData: `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
				},
				{
					Provider:    sconsts.PROVIDER_TYPESAFE,
					Model:       "all",
					ModelType:   10000,
					RequestData: `{"model":"{{.model}}","state":"The food was delicious.","questions":{"positive":{"type":"noul","instructions":"Is this review positive?"}}}`,
				},
			},
		},
		Debug: &common.Debug{
			Open: false,
		},
		Logger: &common.Logger{
			Admin: &common.LoggerConfig{
				Path:   "./log/",
				File:   "{Ymd_H}.log",
				Level:  "debug",
				Stdout: false,
			},
			Api: &common.LoggerConfig{
				Path:   "./log/",
				File:   "{Ymd_H}.log",
				Level:  "debug",
				Stdout: false,
			},
		},
	}
}
