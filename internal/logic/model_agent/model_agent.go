package model_agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/gogf/gf/v2/container/gset"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/model/do"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	sdk "github.com/iimeta/fastapi-sdk/v2"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	"github.com/iimeta/fastapi-sdk/v2/general"
	"github.com/iimeta/fastapi-sdk/v2/kling"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"github.com/iimeta/fastapi-sdk/v2/options"
	sutil "github.com/iimeta/fastapi-sdk/v2/util"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sModelAgent struct {
	healthCheckRedsync *redsync.Redsync
}

func init() {
	service.RegisterModelAgent(New())
}

func New() service.IModelAgent {
	return &sModelAgent{
		healthCheckRedsync: redsync.New(goredis.NewPool(redis.UniversalClient)),
	}
}

// 新建模型代理
func (s *sModelAgent) Create(ctx context.Context, params model.ModelAgentCreateReq) (string, error) {

	if s.IsNameExist(ctx, params.Name) {
		return "", errors.Newf("模型代理名称 \"%s\" 已存在", params.Name)
	}

	id, err := dao.ModelAgent.Insert(ctx, &do.ModelAgent{
		ProviderId:               params.ProviderId,
		Name:                     gstr.Trim(params.Name),
		BaseUrl:                  gstr.Trim(params.BaseUrl),
		Path:                     gstr.Trim(params.Path),
		Endpoints:                params.Endpoints,
		Weight:                   params.Weight,
		Tags:                     params.Tags,
		BillingMethods:           params.BillingMethods,
		Models:                   params.Models,
		IsEnableModelReplace:     params.IsEnableModelReplace,
		ReplaceModels:            params.ReplaceModels,
		TargetModels:             params.TargetModels,
		IsEnableHealthCheck:      params.IsEnableHealthCheck,
		IsEnableSessionKeep:      params.IsEnableSessionKeep,
		SessionKeepConfig:        params.SessionKeepConfig,
		IsRemoveAbnormalModel:    params.IsRemoveAbnormalModel,
		AbnormalModels:           []string{},
		IsNeverDisable:           params.IsNeverDisable,
		LbStrategy:               params.LbStrategy,
		IsEnableDataPassthrough:  params.IsEnableDataPassthrough,
		IsDisableReasoning:       params.IsDisableReasoning,
		ReqPassthroughParams:     params.ReqPassthroughParams,
		ReqHeaderPassthroughMode: params.ReqHeaderPassthroughMode,
		ReqHeaderPassthroughList: params.ReqHeaderPassthroughList,
		ResPassthroughParams:     params.ResPassthroughParams,
		ResHeaderPassthroughMode: params.ResHeaderPassthroughMode,
		ResHeaderPassthroughList: params.ResHeaderPassthroughList,
		Remark:                   params.Remark,
		Status:                   params.Status,
	})

	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	if params.Key != "" {
		if err = service.Key().Create(ctx, model.KeyCreateReq{
			ProviderId:     params.ProviderId,
			Key:            params.Key,
			Weight:         params.Weight,
			ModelAgents:    []string{id},
			IsNeverDisable: params.IsNeverDisableKey,
			Remark:         params.Remark,
			Status:         params.Status,
		}, true); err != nil {
			logger.Error(ctx, err)
			return "", err
		}
	}

	modelAgent, err := s.Detail(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_AGENT, model.PubMessage{
		Action:  consts.ACTION_CREATE,
		NewData: modelAgent,
	}); err != nil {
		logger.Error(ctx, err)
		return "", err
	}

	if len(params.Groups) > 0 {
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			for _, groupId := range params.Groups {

				oldData, err := dao.Group.FindById(ctx, groupId)
				if err != nil {
					logger.Error(ctx, err)
					continue
				}

				newData, err := dao.Group.FindOneAndUpdateById(ctx, groupId, bson.M{
					"$push": bson.M{
						"model_agents": id,
					},
				})
				if err != nil {
					logger.Error(ctx, err)
					continue
				}

				if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_GROUP, model.PubMessage{
					Action:  consts.ACTION_UPDATE,
					OldData: oldData,
					NewData: newData,
				}); err != nil {
					logger.Error(ctx, err)
				}
			}

		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	if modelAgent.IsEnableHealthCheck {

		if err = dao.SysConfig.UpdateOne(ctx, bson.M{}, bson.M{
			"$push": bson.M{
				"model_agent_health_check_task.model_agents": id,
			},
		}); err != nil {
			logger.Error(ctx, err)
		} else {
			if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
				Action: consts.ACTION_UPDATE,
			}); err != nil {
				logger.Error(ctx, err)
			}
		}
	}

	return id, nil
}

// 更新模型代理
func (s *sModelAgent) Update(ctx context.Context, params model.ModelAgentUpdateReq) error {

	if s.IsNameExist(ctx, params.Name, params.Id) {
		return errors.Newf("模型代理名称 \"%s\" 已存在", params.Name)
	}

	oldData, err := s.Detail(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	update := &do.ModelAgent{
		ProviderId:               params.ProviderId,
		Name:                     gstr.Trim(params.Name),
		BaseUrl:                  gstr.Trim(params.BaseUrl),
		Path:                     gstr.Trim(params.Path),
		Endpoints:                params.Endpoints,
		Weight:                   params.Weight,
		Tags:                     params.Tags,
		BillingMethods:           params.BillingMethods,
		Models:                   params.Models,
		IsEnableModelReplace:     params.IsEnableModelReplace,
		ReplaceModels:            params.ReplaceModels,
		TargetModels:             params.TargetModels,
		IsEnableHealthCheck:      params.IsEnableHealthCheck,
		IsEnableSessionKeep:      params.IsEnableSessionKeep,
		SessionKeepConfig:        params.SessionKeepConfig,
		IsRemoveAbnormalModel:    params.IsRemoveAbnormalModel,
		AbnormalModels:           oldData.AbnormalModels,
		IsNeverDisable:           params.IsNeverDisable,
		LbStrategy:               params.LbStrategy,
		IsEnableDataPassthrough:  params.IsEnableDataPassthrough,
		IsDisableReasoning:       params.IsDisableReasoning,
		ReqPassthroughParams:     params.ReqPassthroughParams,
		ReqHeaderPassthroughMode: params.ReqHeaderPassthroughMode,
		ReqHeaderPassthroughList: params.ReqHeaderPassthroughList,
		ResPassthroughParams:     params.ResPassthroughParams,
		ResHeaderPassthroughMode: params.ResHeaderPassthroughMode,
		ResHeaderPassthroughList: params.ResHeaderPassthroughList,
		Remark:                   params.Remark,
		Status:                   params.Status,
		IsAutoDisabled:           oldData.IsAutoDisabled,
		AutoDisabledReason:       oldData.AutoDisabledReason,
	}

	if !slices.Equal(oldData.Models, update.Models) || update.AbnormalModels == nil {
		update.AbnormalModels = []string{}
	}

	if err = dao.ModelAgent.UpdateById(ctx, params.Id, update); err != nil {
		logger.Error(ctx, err)
		return err
	}

	var oldKeyList []*entity.Key

	if oldData.Key != "" {

		oldKeys := gstr.Split(gstr.Trim(oldData.Key), "\n")

		oldKeyList, err = service.Key().DetailListByKey(ctx, oldKeys)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}
	}

	if err = dao.Key.UpdateMany(ctx, bson.M{"model_agents": bson.M{"$in": []string{params.Id}}}, bson.M{
		"$pull": bson.M{
			"model_agents": params.Id,
		},
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if params.Key != "" {
		if err = service.Key().Create(ctx, model.KeyCreateReq{
			ProviderId:     params.ProviderId,
			Key:            params.Key,
			Weight:         params.Weight,
			ModelAgents:    []string{params.Id},
			IsNeverDisable: params.IsNeverDisableKey,
			Remark:         params.Remark,
			Status:         params.Status,
		}, true); err != nil {
			logger.Error(ctx, err)
			return err
		}
	}

	if oldKeyList != nil && len(oldKeyList) > 0 {

		oldKeyMap := util.ToMap(oldKeyList, func(t *entity.Key) string {
			return t.Key
		})

		newKeys := gstr.Split(gstr.Trim(params.Key), "\n")
		newKeyMap := util.ToMap(newKeys, func(t string) string {
			return t
		})

		updateKeys := make([]string, 0)
		for _, key := range oldKeyList {
			if newKeyMap[key.Key] == "" {
				updateKeys = append(updateKeys, key.Key)
			}
		}

		if len(updateKeys) > 0 {

			keys, err := service.Key().DetailListByKey(ctx, updateKeys)
			if err != nil {
				logger.Error(ctx, err)
				return err
			}

			for _, key := range keys {
				if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_KEY, model.PubMessage{
					Action:  consts.ACTION_UPDATE,
					OldData: oldKeyMap[key.Key],
					NewData: key,
				}); err != nil {
					logger.Error(ctx, err)
					return err
				}
			}
		}
	}

	modelAgent, err := s.Detail(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_AGENT, model.PubMessage{
		Action:  consts.ACTION_UPDATE,
		OldData: oldData,
		NewData: modelAgent,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	oldGroups := gset.NewStrSetFrom(oldData.Groups)
	newGroups := gset.NewStrSetFrom(params.Groups)

	if !oldGroups.Equal(newGroups) {
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			allGroups := gset.NewStrSet()
			allGroups.Add(oldGroups.Slice()...)
			allGroups.Add(newGroups.Slice()...)

			for _, group := range allGroups.Slice() {

				// 新的有, 旧的没有, 说明新增了
				if newGroups.Contains(group) && !oldGroups.Contains(group) {

					oldData, err := dao.Group.FindById(ctx, group)
					if err != nil {
						logger.Error(ctx, err)
						continue
					}

					newData, err := dao.Group.FindOneAndUpdateById(ctx, group, bson.M{
						"$push": bson.M{
							"model_agents": params.Id,
						},
					})
					if err != nil {
						logger.Error(ctx, err)
						continue
					}

					if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_GROUP, model.PubMessage{
						Action:  consts.ACTION_UPDATE,
						OldData: oldData,
						NewData: newData,
					}); err != nil {
						logger.Error(ctx, err)
					}

				} else if oldGroups.Contains(group) && !newGroups.Contains(group) { // 旧的有, 新的没有, 说明移除了

					oldData, err := dao.Group.FindById(ctx, group)
					if err != nil {
						logger.Error(ctx, err)
						continue
					}

					newData, err := dao.Group.FindOneAndUpdateById(ctx, group, bson.M{
						"$pull": bson.M{
							"model_agents": params.Id,
						},
					})
					if err != nil {
						logger.Error(ctx, err)
						continue
					}

					if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_GROUP, model.PubMessage{
						Action:  consts.ACTION_UPDATE,
						OldData: oldData,
						NewData: newData,
					}); err != nil {
						logger.Error(ctx, err)
					}
				}
			}

		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	if oldData.IsEnableHealthCheck && !update.IsEnableHealthCheck {

		if err = dao.SysConfig.UpdateOne(ctx, bson.M{}, bson.M{
			"$pull": bson.M{
				"model_agent_health_check_task.model_agents": params.Id,
			},
		}); err != nil {
			logger.Error(ctx, err)
		} else {
			if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
				Action: consts.ACTION_UPDATE,
			}); err != nil {
				logger.Error(ctx, err)
			}
		}

	} else if !oldData.IsEnableHealthCheck && update.IsEnableHealthCheck {

		if err = dao.SysConfig.UpdateOne(ctx, bson.M{}, bson.M{
			"$push": bson.M{
				"model_agent_health_check_task.model_agents": params.Id,
			},
		}); err != nil {
			logger.Error(ctx, err)
		} else {
			if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
				Action: consts.ACTION_UPDATE,
			}); err != nil {
				logger.Error(ctx, err)
			}
		}
	}

	return nil
}

// 更改模型代理状态
func (s *sModelAgent) ChangeStatus(ctx context.Context, params model.ModelAgentChangeStatusReq) (err error) {

	var oldData *entity.ModelAgent

	if params.Status == 1 {
		if oldData, err = dao.ModelAgent.FindById(ctx, params.Id); err != nil {
			logger.Error(ctx, err)
			return err
		}
	}

	if err = dao.ModelAgent.UpdateById(ctx, params.Id, bson.M{
		"status":               params.Status,
		"is_auto_disabled":     false,
		"auto_disabled_reason": "",
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	modelAgent, err := s.Detail(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_AGENT, model.PubMessage{
		Action:  consts.ACTION_STATUS,
		NewData: modelAgent,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if oldData != nil && oldData.IsAutoDisabled {

		keys, err := dao.Key.Find(ctx, bson.M{
			"status":           2,
			"is_auto_disabled": true,
			"model_agents": bson.M{
				"$in": []string{oldData.Id},
			},
		})
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if len(keys) == 1 {

			key, err := dao.Key.FindOneAndUpdateById(ctx, keys[0].Id, bson.M{
				"status":               1,
				"is_auto_disabled":     false,
				"auto_disabled_reason": "",
			})
			if err != nil {
				logger.Error(ctx, err)
				return err
			}

			if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_KEY, model.PubMessage{
				Action:  consts.ACTION_STATUS,
				NewData: key,
			}); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}
	}

	return nil
}

// 更改模型代理权重
func (s *sModelAgent) ChangeWeight(ctx context.Context, params model.ModelAgentChangeWeightReq) error {

	oldData, err := s.Detail(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if err = dao.ModelAgent.UpdateById(ctx, params.Id, bson.M{
		"weight": params.Weight,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	modelAgent, err := s.Detail(ctx, params.Id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_AGENT, model.PubMessage{
		Action:  consts.ACTION_UPDATE,
		OldData: oldData,
		NewData: modelAgent,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 删除模型代理
func (s *sModelAgent) Delete(ctx context.Context, id string, deleteKeys bool) error {

	modelAgent, err := s.Detail(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = dao.ModelAgent.DeleteById(ctx, id); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if deleteKeys {
		keys, findErr := dao.Key.Find(ctx, bson.M{"model_agents": bson.M{"$in": []string{id}}})
		if findErr != nil {
			logger.Error(ctx, findErr)
			return findErr
		}
		for _, key := range keys {
			if !isKeyExclusiveToAgent(key.ModelAgents, id) {
				continue
			}
			if err = service.Key().Delete(ctx, key.Id); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}
	}

	if err = dao.Key.UpdateMany(ctx, bson.M{"model_agents": bson.M{"$in": []string{id}}}, bson.M{
		"$pull": bson.M{
			"model_agents": id,
		},
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_AGENT, model.PubMessage{
		Action:  consts.ACTION_DELETE,
		OldData: modelAgent,
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if len(modelAgent.Groups) > 0 {
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			for _, group := range modelAgent.Groups {

				oldData, err := dao.Group.FindById(ctx, group)
				if err != nil {
					logger.Error(ctx, err)
					continue
				}

				newData, err := dao.Group.FindOneAndUpdateById(ctx, group, bson.M{
					"$pull": bson.M{
						"model_agents": id,
					},
				})
				if err != nil {
					logger.Error(ctx, err)
					continue
				}

				if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_GROUP, model.PubMessage{
					Action:  consts.ACTION_UPDATE,
					OldData: oldData,
					NewData: newData,
				}); err != nil {
					logger.Error(ctx, err)
				}
			}

		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	if modelAgent.IsEnableHealthCheck {

		if err = dao.SysConfig.UpdateOne(ctx, bson.M{}, bson.M{
			"$pull": bson.M{
				"model_agent_health_check_task.model_agents": id,
			},
		}); err != nil {
			logger.Error(ctx, err)
		} else {
			if _, err = redis.Publish(ctx, consts.CHANGE_CHANNEL_CONFIG, model.PubMessage{
				Action: consts.ACTION_UPDATE,
			}); err != nil {
				logger.Error(ctx, err)
			}
		}
	}

	return nil
}

// 模型代理详情
func (s *sModelAgent) Detail(ctx context.Context, id string) (*model.ModelAgent, error) {

	modelAgent, err := dao.ModelAgent.FindById(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	providerName := modelAgent.ProviderId
	if provider, err := dao.Provider.FindById(ctx, modelAgent.ProviderId); err == nil && provider != nil {
		providerName = provider.Name
	}

	modelNames := make([]string, 0)

	if len(modelAgent.Models) > 0 {

		modelList, err := dao.Model.Find(ctx, bson.M{"_id": bson.M{"$in": modelAgent.Models}}, &dao.FindOptions{SortFields: []string{"-updated_at", "name"}})
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		for _, model := range modelList {
			modelNames = append(modelNames, model.Name)
		}
	}

	fallbackModelList, err := dao.Model.Find(ctx, bson.M{"fallback_config.model_agent": id}, &dao.FindOptions{SortFields: []string{"-updated_at", "name"}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	fallbackModels := make([]string, 0)
	fallbackModelNames := make([]string, 0)

	for _, model := range fallbackModelList {
		fallbackModels = append(fallbackModels, model.Id)
		fallbackModelNames = append(fallbackModelNames, model.Name)
	}

	keyList, err := dao.Key.Find(ctx, bson.M{"model_agents": bson.M{"$in": []string{id}}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	keys := make([]string, 0)
	var latestAvailableKey, latestKey *entity.Key

	for _, key := range keyList {

		keys = append(keys, key.Key)

		if latestKey == nil || key.UpdatedAt > latestKey.UpdatedAt {
			latestKey = key
		}

		if key.Status == 1 && (latestAvailableKey == nil || key.UpdatedAt > latestAvailableKey.UpdatedAt) {
			latestAvailableKey = key
		}
	}

	// 密钥永不禁用状态: 优先取最新更新的可用密钥, 无可用密钥时退回到最新更新的密钥
	isNeverDisableKey := false
	if latestAvailableKey != nil {
		isNeverDisableKey = latestAvailableKey.IsNeverDisable
	} else if latestKey != nil {
		isNeverDisableKey = latestKey.IsNeverDisable
	}

	groups, err := dao.Group.Find(ctx, bson.M{"model_agents": bson.M{"$in": []string{id}}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	groupIds := make([]string, 0)
	groupNames := make([]string, 0)
	for _, group := range groups {
		groupIds = append(groupIds, group.Id)
		groupNames = append(groupNames, group.Name)
	}

	abnormalModelNames := make([]string, 0)

	if len(modelAgent.AbnormalModels) > 0 {

		modelList, err := dao.Model.Find(ctx, bson.M{"_id": bson.M{"$in": modelAgent.AbnormalModels}}, &dao.FindOptions{SortFields: []string{"-updated_at", "name"}})
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		for _, model := range modelList {
			abnormalModelNames = append(abnormalModelNames, model.Name)
		}
	}

	sessionKeepCount, err := s.SessionKeepCount(ctx, id)
	if err != nil {
		logger.Error(ctx, err)
	}

	return &model.ModelAgent{
		Id:                       modelAgent.Id,
		ProviderId:               modelAgent.ProviderId,
		ProviderName:             providerName,
		Name:                     modelAgent.Name,
		BaseUrl:                  modelAgent.BaseUrl,
		Path:                     modelAgent.Path,
		Endpoints:                modelAgent.Endpoints,
		Weight:                   modelAgent.Weight,
		Tags:                     modelAgent.Tags,
		BillingMethods:           modelAgent.BillingMethods,
		Groups:                   groupIds,
		GroupNames:               groupNames,
		Models:                   modelAgent.Models,
		ModelNames:               modelNames,
		FallbackModels:           fallbackModels,
		FallbackModelNames:       fallbackModelNames,
		IsEnableModelReplace:     modelAgent.IsEnableModelReplace,
		ReplaceModels:            modelAgent.ReplaceModels,
		TargetModels:             modelAgent.TargetModels,
		IsEnableHealthCheck:      modelAgent.IsEnableHealthCheck,
		IsEnableSessionKeep:      modelAgent.IsEnableSessionKeep,
		SessionKeepConfig:        modelAgent.SessionKeepConfig,
		SessionKeepCount:         sessionKeepCount,
		IsRemoveAbnormalModel:    modelAgent.IsRemoveAbnormalModel,
		AbnormalModels:           modelAgent.AbnormalModels,
		AbnormalModelNames:       abnormalModelNames,
		IsNeverDisable:           modelAgent.IsNeverDisable,
		LbStrategy:               modelAgent.LbStrategy,
		IsEnableDataPassthrough:  modelAgent.IsEnableDataPassthrough,
		IsDisableReasoning:       modelAgent.IsDisableReasoning,
		ReqPassthroughParams:     modelAgent.ReqPassthroughParams,
		ReqHeaderPassthroughMode: modelAgent.ReqHeaderPassthroughMode,
		ReqHeaderPassthroughList: modelAgent.ReqHeaderPassthroughList,
		ResPassthroughParams:     modelAgent.ResPassthroughParams,
		ResHeaderPassthroughMode: modelAgent.ResHeaderPassthroughMode,
		ResHeaderPassthroughList: modelAgent.ResHeaderPassthroughList,
		Key:                      gstr.Join(keys, "\n"),
		IsNeverDisableKey:        isNeverDisableKey,
		Remark:                   modelAgent.Remark,
		Status:                   modelAgent.Status,
		IsAutoDisabled:           modelAgent.IsAutoDisabled,
		AutoDisabledReason:       modelAgent.AutoDisabledReason,
		Creator:                  modelAgent.Creator,
		Updater:                  modelAgent.Updater,
		CreatedAt:                util.FormatDateTime(modelAgent.CreatedAt),
		UpdatedAt:                util.FormatDateTime(modelAgent.UpdatedAt),
	}, nil
}

// 模型代理分页列表
func (s *sModelAgent) Page(ctx context.Context, params model.ModelAgentPageReq) (*model.ModelAgentPageRes, error) {

	paging := &db.Paging{
		Page:     params.Page,
		PageSize: params.PageSize,
	}

	filter := bson.M{}

	if params.ProviderId != "" {
		filter["provider_id"] = params.ProviderId
	}

	if params.Name != "" {
		filter["name"] = bson.M{
			"$regex": regexp.QuoteMeta(params.Name),
		}
	}

	if params.BaseUrl != "" {
		filter["base_url"] = bson.M{
			"$regex": regexp.QuoteMeta(params.BaseUrl),
		}
	}

	if len(params.Tags) > 0 {
		filter["tags"] = bson.M{
			"$in": params.Tags,
		}
	}

	// 绑定分组和绑定模型均按代理ID过滤, 多条件时取交集
	var idSet *gset.StrSet

	if len(params.Groups) > 0 {

		groups, err := dao.Group.Find(ctx, bson.M{"_id": bson.M{"$in": params.Groups}})
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		groupAgentIds := gset.NewStrSet()
		for _, group := range groups {
			groupAgentIds.Add(group.ModelAgents...)
		}

		idSet = groupAgentIds
	}

	if len(params.Models) > 0 {

		modelAgents, err := dao.ModelAgent.Find(ctx, bson.M{"models": bson.M{"$in": params.Models}})
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		modelAgentIds := gset.NewStrSet()
		for _, modelAgent := range modelAgents {
			modelAgentIds.Add(modelAgent.Id)
		}

		if idSet != nil {
			idSet = idSet.Intersect(modelAgentIds)
		} else {
			idSet = modelAgentIds
		}
	}

	if idSet != nil {

		if idSet.Size() == 0 {
			return nil, nil
		}

		filter["_id"] = bson.M{
			"$in": idSet.Slice(),
		}
	}

	if params.Status != 0 {
		filter["status"] = params.Status
	}

	if params.Remark != "" {
		filter["remark"] = bson.M{
			"$regex": regexp.QuoteMeta(params.Remark),
		}
	}

	results, err := dao.ModelAgent.FindByPage(ctx, paging, filter, &dao.FindOptions{SortFields: []string{"status", "-created_at"}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	providers, err := dao.Provider.Find(ctx, bson.M{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	providerMap := util.ToMap(providers, func(t *entity.Provider) string {
		return t.Id
	})

	groups, err := service.Group().List(ctx, model.GroupListReq{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	items := make([]*model.ModelAgent, 0)
	for _, result := range results {

		providerName := result.ProviderId
		providerCode := result.ProviderId
		if providerMap[result.ProviderId] != nil {
			providerName = providerMap[result.ProviderId].Name
			providerCode = providerMap[result.ProviderId].Code
		}

		groupIds := make([]string, 0)
		groupNames := make([]string, 0)
		for _, group := range groups {
			if slices.Contains(group.ModelAgents, result.Id) {
				groupIds = append(groupIds, group.Id)
				groupNames = append(groupNames, group.Name)
			}
		}

		items = append(items, &model.ModelAgent{
			Id:             result.Id,
			ProviderId:     result.ProviderId,
			ProviderCode:   providerCode,
			ProviderName:   providerName,
			Name:           result.Name,
			Weight:         result.Weight,
			Tags:           result.Tags,
			BillingMethods: result.BillingMethods,
			LbStrategy:     result.LbStrategy,
			Groups:         groupIds,
			GroupNames:     groupNames,
			Models:         result.Models,
			Remark:         result.Remark,
			Status:         result.Status,
			CreatedAt:      util.FormatDateTime(result.CreatedAt),
			UpdatedAt:      util.FormatDateTime(result.UpdatedAt),
		})
	}

	return &model.ModelAgentPageRes{
		Items: items,
		Paging: &model.Paging{
			Page:     paging.Page,
			PageSize: paging.PageSize,
			Total:    paging.Total,
		},
	}, nil
}

// 模型代理列表
func (s *sModelAgent) List(ctx context.Context, params model.ModelAgentListReq) ([]*model.ModelAgent, error) {

	filter := bson.M{}

	results, err := dao.ModelAgent.Find(ctx, filter, &dao.FindOptions{SortFields: []string{"-updated_at"}})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	items := make([]*model.ModelAgent, 0)
	for _, result := range results {
		items = append(items, &model.ModelAgent{
			Id:         result.Id,
			ProviderId: result.ProviderId,
			Name:       result.Name,
			Tags:       result.Tags,
			Remark:     result.Remark,
			Status:     result.Status,
		})
	}

	return items, nil
}

// 模型代理标签列表
func (s *sModelAgent) TagList(ctx context.Context) ([]string, error) {

	results, err := dao.ModelAgent.Find(ctx, bson.M{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	tagSet := gset.NewStrSet()
	for _, result := range results {
		for _, tag := range result.Tags {
			if tag = gstr.Trim(tag); tag != "" {
				tagSet.Add(tag)
			}
		}
	}

	tags := tagSet.Slice()
	slices.Sort(tags)

	return tags, nil
}

// 模型代理批量操作
func (s *sModelAgent) BatchOperate(ctx context.Context, params model.ModelAgentBatchOperateReq) error {

	switch params.Action {
	case consts.ACTION_STATUS:
		for _, id := range params.Ids {
			if err := s.ChangeStatus(ctx, model.ModelAgentChangeStatusReq{
				Id:     id,
				Status: gconv.Int(params.Value),
			}); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}
	case consts.ACTION_DELETE:
		for _, id := range params.Ids {
			if err := s.Delete(ctx, id, params.DeleteKeys); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}
	}

	return nil
}

// 模型代理名称是否存在
func (s *sModelAgent) IsNameExist(ctx context.Context, name string, id ...string) bool {

	modelAgent, err := dao.ModelAgent.FindOne(ctx, bson.M{"name": gstr.Trim(name)})
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return false
		}
		logger.Error(ctx, err)
		return true
	}

	if modelAgent != nil {
		if len(id) > 0 && modelAgent.Id == id[0] {
			return false
		}
		return true
	}

	return false
}

// 快速填入模型
func (s *sModelAgent) QuickFillModel(ctx context.Context, params model.ModelAgentQuickFillModelReq) ([]string, error) {

	if params.BaseUrl == "" {
		return nil, errors.New("请输入代理地址后重试")
	}

	keys := gstr.Split(gstr.Trim(params.Key), "\n")
	if len(keys) == 0 || keys[0] == "" {
		return nil, errors.New("请输入密钥后重试")
	}

	baseUrl, err := url.Parse(params.BaseUrl)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	isElevenLabs := false
	if params.ProviderId != "" {
		provider, err := dao.Provider.FindById(ctx, params.ProviderId)
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}
		isElevenLabs = provider.Code == sconsts.PROVIDER_ELEVENLABS
	}

	result := &model.ModelsRes{}
	if isElevenLabs {
		if result, err = elevenLabsModels(ctx, params.BaseUrl, keys[0]); err != nil {
			logger.Error(ctx, err)
			return nil, errors.New("获取数据异常, 请手动选择模型")
		}
	} else if _, _, err := sutil.HttpGet(ctx, fmt.Sprintf("%s://%s/v1/models", baseUrl.Scheme, baseUrl.Host), g.MapStrStr{"Authorization": "Bearer " + keys[0]}, nil, &result, config.Cfg.Http.Timeout*time.Second, config.Cfg.Http.ProxyUrl, nil); err != nil {
		logger.Error(ctx, err)
		return nil, errors.New("获取数据异常, 请手动选择模型")
	}

	if len(result.Data) == 0 {
		return nil, errors.New("获取数据为空, 请手动选择模型")
	}

	list, err := service.Model().List(ctx, model.ModelListReq{})
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	models := make([]string, 0)

	for _, data := range result.Data {
		for _, model := range list {
			if data.Id == model.Model {
				models = append(models, model.Id)
			}
		}
	}

	return models, nil
}

// 测试模型
func (s *sModelAgent) TestModel(ctx context.Context, params model.ModelAgentTestModelReq) (*model.ModelAgentTestModelRes, error) {

	modelAgent, err := dao.ModelAgent.FindById(ctx, params.ModelAgentId)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	m, err := dao.Model.FindById(ctx, params.ModelId)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	provider, err := dao.Provider.FindById(ctx, modelAgent.ProviderId)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	requestModel := m.Model

	if params.TestMethod == 2 && modelAgent.IsEnableModelReplace {
		for i, replaceModel := range modelAgent.ReplaceModels {
			if replaceModel == requestModel {
				logger.Infof(ctx, "sModelAgent TestModel request.Model: %s replaced %s", requestModel, modelAgent.TargetModels[i])
				requestModel = modelAgent.TargetModels[i]
				break
			}
		}
	}

	options := &options.AdapterOptions{
		Provider: provider.Code,
		Model:    requestModel,
		Key:      params.Key,
		Path:     modelAgent.Path,
		Header:   g.MapStrStr{consts.HEALTH_CHECK_HEADER: params.ModelAgentId},
		Timeout:  config.Cfg.Base.ShortTimeout * time.Second,
		ProxyUrl: config.Cfg.Http.ProxyUrl,
	}

	if provider.Code != sconsts.PROVIDER_OPENAI {
		options.ReqPassthroughParams = []string{"req_data"}
	}

	if params.TestMethod == 2 {

		keys, err := dao.Key.Find(ctx, bson.M{"model_agents": bson.M{"$in": []string{params.ModelAgentId}}})
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		isAvailable := false
		for _, key := range keys {
			if key.Status == 1 {
				options.Key = key.Key
				isAvailable = true
			}
		}

		if !isAvailable {
			return nil, errors.New("此模型代理无可用密钥")
		}

		options.BaseUrl = modelAgent.BaseUrl

	} else if params.TestMethod == 3 {

		options.BaseUrl = params.BaseUrl

	} else if options.BaseUrl == "" {

		address, err := redis.HGetStr(ctx, consts.SERVERS_KEY, fmt.Sprintf("api:%s", util.GetLocalIp()))
		if err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		if provider.Code == sconsts.PROVIDER_GOOGLE {
			options.BaseUrl = fmt.Sprintf("http://%s%s/v1beta", util.GetLocalIp(), address)
		} else if provider.Code == sconsts.PROVIDER_TYPESAFE {
			options.BaseUrl = fmt.Sprintf("http://%s%s/typesafe", util.GetLocalIp(), address)
		} else {
			options.BaseUrl = fmt.Sprintf("http://%s%s/v1", util.GetLocalIp(), address)
		}
	}

	// TypeSafe 不是聊天模型, 用 SystemOne 接口测试
	if provider.Code == sconsts.PROVIDER_TYPESAFE {
		return testTypeSafe(ctx, m, options, params.TestMethod)
	}

	adapter := sdk.NewAdapter(ctx, options)

	if general, isGeneral := adapter.(*general.General); isGeneral {
		if general.Path == "" {
			switch m.Type {
			case 1, 100:
				general.Path = "/chat/completions"
			case 2:
				general.Path = "/images/generations"
			case 5:
				general.Path = "/audio/speech"
			case 7:
				general.Path = "/embeddings"
			case 8:
				general.Path = "/videos"
			default:
				general.Path = "/chat/completions"
			}
		}
	}

	var requestData string

	for _, test := range config.Cfg.Test.Tests {

		if test.Provider == provider.Code && test.ModelType == m.Type && test.Model == m.Model {
			requestData = test.RequestData
			break
		}

		if test.Provider == provider.Code && test.ModelType == m.Type {
			requestData = test.RequestData
		}

		if requestData == "" && test.Provider == sconsts.PROVIDER_OPENAI && test.ModelType == m.Type {
			requestData = test.RequestData
		}
	}

	if provider.Code == sconsts.PROVIDER_ELEVENLABS {
		return testElevenLabs(ctx, options, params.ModelAgentId, m.Type, requestData), nil
	}

	if requestData == "" {
		return nil, errors.New("未找到此模型类型对应的请求数据, 请先配置相应的模型类型请求数据")
	}

	requestDataTmpl, err := template.New("data").Parse(requestData)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	var data bytes.Buffer
	if err = requestDataTmpl.Execute(&data, g.MapStrStr{"model": requestModel}); err != nil {
		return nil, err
	}

	modelAgentTestModelRes := &model.ModelAgentTestModelRes{
		TraceId: gtrace.GetTraceID(ctx),
	}

	switch m.Type {
	case 1, 100:

		response, err := adapter.ChatCompletions(ctx, data.Bytes())
		if err != nil {
			logger.Error(ctx, err)
			modelAgentTestModelRes.Error = err.Error()
		}

		modelAgentTestModelRes.Success = err == nil
		modelAgentTestModelRes.Result = string(response.ResponseBytes)
		modelAgentTestModelRes.TotalTime = response.TotalTime

		if response.Error != nil && modelAgentTestModelRes.Error == "" {
			modelAgentTestModelRes.Success = false
			modelAgentTestModelRes.Error = response.Error.Error()
		}

	case 2:

		response, err := adapter.ImageGenerations(ctx, data.Bytes())
		if err != nil {
			logger.Error(ctx, err)
			modelAgentTestModelRes.Error = err.Error()
		}

		modelAgentTestModelRes.Success = err == nil
		modelAgentTestModelRes.TotalTime = response.TotalTime

	case 5:

		response, err := adapter.AudioSpeech(ctx, data.Bytes())
		if err != nil {
			logger.Error(ctx, err)
			modelAgentTestModelRes.Error = err.Error()
		}

		modelAgentTestModelRes.Success = err == nil
		modelAgentTestModelRes.TotalTime = response.TotalTime

	case 7:

		response, err := adapter.TextEmbeddings(ctx, data.Bytes())
		if err != nil {
			logger.Error(ctx, err)
			modelAgentTestModelRes.Error = err.Error()
		}

		modelAgentTestModelRes.Success = err == nil
		modelAgentTestModelRes.Result = gconv.String(response.Data)
		modelAgentTestModelRes.TotalTime = response.TotalTime

	case 8:

		switch provider.Code {
		case sconsts.PROVIDER_GOOGLE, sconsts.PROVIDER_GCP_GEMINI, sconsts.PROVIDER_VOLC_ENGINE, sconsts.PROVIDER_BAILIAN, sconsts.PROVIDER_MINIMAX, sconsts.PROVIDER_X, sconsts.PROVIDER_KLING, sconsts.PROVIDER_SAND:

			// 可灵的能力和模型在路径里
			if provider.Code == sconsts.PROVIDER_KLING {
				capability := kling.CAPABILITY_TEXT_TO_VIDEO
				if kling.GetVideoModel(capability, m.Model) == nil {
					capability = kling.CAPABILITY_OMNI_VIDEO
				}
				options.Path = kling.VideoPath(capability, requestModel)
			}

			now := time.Now()
			responseBytes, _, err := sdk.NewAdapterOfficial(ctx, options).VideoCreateOfficial(ctx, data.Bytes())
			if err != nil {
				logger.Error(ctx, err)
				modelAgentTestModelRes.Error = err.Error()
			}

			modelAgentTestModelRes.Success = err == nil
			modelAgentTestModelRes.Result = string(responseBytes)
			modelAgentTestModelRes.TotalTime = time.Since(now).Milliseconds()

		default:

			request := smodel.VideoCreateRequest{}
			if err := json.Unmarshal(data.Bytes(), &request); err != nil {
				logger.Error(ctx, err)
				return nil, err
			}

			response, err := adapter.VideoCreate(ctx, request)
			if err != nil {
				logger.Error(ctx, err)
				modelAgentTestModelRes.Error = err.Error()
			}

			modelAgentTestModelRes.Success = err == nil
			modelAgentTestModelRes.Result = string(response.ResponseBytes)
			modelAgentTestModelRes.TotalTime = response.TotalTime
		}

	default:

		response, err := adapter.ChatCompletions(ctx, data.Bytes())
		if err != nil {
			logger.Error(ctx, err)
			modelAgentTestModelRes.Error = err.Error()
		}

		modelAgentTestModelRes.Success = err == nil
		modelAgentTestModelRes.Result = string(response.ResponseBytes)
		modelAgentTestModelRes.TotalTime = response.TotalTime

		if response.Error != nil && modelAgentTestModelRes.Error == "" {
			modelAgentTestModelRes.Success = false
			modelAgentTestModelRes.Error = response.Error.Error()
		}
	}

	return modelAgentTestModelRes, nil
}

// 会话保持缓存数量
func (s *sModelAgent) SessionKeepCount(ctx context.Context, id string) (int64, error) {
	return redis.ZCard(ctx, fmt.Sprintf(consts.SESSION_KEEP_AGENT_SET_PREFIX, id))
}

// 会话保持缓存清空
func (s *sModelAgent) SessionKeepClear(ctx context.Context, id string) (int64, error) {

	keys, err := redis.Keys(ctx, fmt.Sprintf(consts.SESSION_KEEP_VALUE_PREFIX, "*"))
	if err != nil {
		return 0, err
	}

	var deleteKeys []string
	for _, key := range keys {
		value, getErr := redis.GetStr(ctx, key)
		if getErr != nil {
			return 0, getErr
		}
		agentId := value
		if idx := strings.Index(value, ":"); idx > 0 {
			agentId = value[:idx]
		}
		if agentId == id {
			deleteKeys = append(deleteKeys, key)
		}
	}

	failKeys, err := redis.Keys(ctx, fmt.Sprintf(consts.SESSION_KEEP_FAIL_SCAN_BY_AGENT, id))
	if err == nil && len(failKeys) > 0 {
		deleteKeys = append(deleteKeys, failKeys...)
	}

	keyFailKeys, err := redis.Keys(ctx, fmt.Sprintf(consts.SESSION_KEEP_KEY_FAIL_SCAN_BY_AGENT, id))
	if err == nil && len(keyFailKeys) > 0 {
		deleteKeys = append(deleteKeys, keyFailKeys...)
	}

	indexKeys, err := redis.Keys(ctx, fmt.Sprintf(consts.SESSION_KEEP_AGENT_SET_PREFIX, id))
	if err == nil && len(indexKeys) > 0 {
		deleteKeys = append(deleteKeys, indexKeys...)
	}

	userSetKeys, err := redis.Keys(ctx, fmt.Sprintf(consts.SESSION_KEEP_USER_SET_SCAN_BY_AGENT, id))
	if err == nil && len(userSetKeys) > 0 {
		deleteKeys = append(deleteKeys, userSetKeys...)
	}

	if len(deleteKeys) == 0 {
		return 0, nil
	}

	return redis.Del(ctx, deleteKeys...)
}

// 会话保持缓存清空全部
func (s *sModelAgent) SessionKeepClearAll(ctx context.Context) (int64, error) {

	keys, err := redis.Keys(ctx, consts.SESSION_KEEP_ALL_PATTERN)
	if err != nil {
		return 0, err
	}

	if len(keys) == 0 {
		return 0, nil
	}

	return redis.Del(ctx, keys...)
}

// 密钥是否仅绑定该模型代理
func isKeyExclusiveToAgent(modelAgents []string, agentId string) bool {
	if len(modelAgents) == 0 {
		return false
	}
	for _, id := range modelAgents {
		if id != agentId {
			return false
		}
	}
	return true
}
