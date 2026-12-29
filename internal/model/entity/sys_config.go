package entity

import (
	"github.com/gogf/gf/v2/util/gmeta"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
)

type SysConfig struct {
	gmeta.Meta                `role:"admin" bson:"-"`
	Id                        string                            `bson:"_id,omitempty"`                           // ID
	Core                      *common.Core                      `bson:"core,omitempty"`                          // 核心
	Http                      *common.Http                      `bson:"http,omitempty"`                          // HTTP
	Email                     *common.Email                     `bson:"email,omitempty"`                         // 邮箱
	Statistics                *common.Statistics                `bson:"statistics,omitempty"`                    // 统计
	Base                      *common.Base                      `bson:"base,omitempty"`                          // 基础
	Api                       *common.Api                       `bson:"api,omitempty"`                           // API接口
	Log                       *common.Log                       `bson:"log,omitempty"`                           // 日志
	UserLoginRegister         *common.UserLoginRegister         `bson:"user_login_register,omitempty"`           // 用户登录注册
	UserShieldError           *common.UserShieldError           `bson:"user_shield_error,omitempty"`             // 用户屏蔽错误
	ResellerLoginRegister     *common.ResellerLoginRegister     `bson:"reseller_login_register,omitempty"`       // 代理商登录注册
	ResellerShieldError       *common.ResellerShieldError       `bson:"reseller_shield_error,omitempty"`         // 代理商屏蔽错误
	AdminLogin                *common.AdminLogin                `bson:"admin_login,omitempty"`                   // 管理员登录
	TwoFactor                 *common.TwoFactor                 `bson:"two_factor,omitempty"`                    // 二步认证
	IpBlacklist               *common.IpBlacklist               `bson:"ip_blacklist,omitempty"`                  // IP黑名单
	TrustedProxy              *common.TrustedProxy              `bson:"trusted_proxy,omitempty"`                 // 可信代理
	AutoDisabledError         *common.AutoDisabledError         `bson:"auto_disabled_error,omitempty"`           // 自动禁用错误
	AutoEnableError           *common.AutoEnableError           `bson:"auto_enable_error,omitempty"`             // 自动启用错误
	AutoRetryError            *common.AutoRetryError            `bson:"auto_retry_error,omitempty"`              // 自动重试错误
	NotRetryError             *common.NotRetryError             `bson:"not_retry_error,omitempty"`               // 不重试错误
	NotShieldError            *common.NotShieldError            `bson:"not_shield_error,omitempty"`              // 不屏蔽错误
	Notice                    *common.Notice                    `bson:"notice,omitempty"`                        // 通知
	Quota                     *common.Quota                     `bson:"quota,omitempty"`                         // 额度
	Ticket                    *common.Ticket                    `bson:"ticket,omitempty"`                        // 工单
	QuotaTask                 *common.QuotaTask                 `bson:"quota_task,omitempty"`                    // 额度任务
	ImageTask                 *common.ImageTask                 `bson:"image_task,omitempty"`                    // 绘图任务
	ImageStorage              *common.ImageStorage              `bson:"image_storage,omitempty"`                 // 绘图转储
	ImageUrl                  *common.ImageUrl                  `bson:"image_url,omitempty"`                     // 图像URL
	VideoUrl                  *common.VideoUrl                  `bson:"video_url,omitempty"`                     // 视频URL
	VideoTask                 *common.VideoTask                 `bson:"video_task,omitempty"`                    // 视频任务
	FileTask                  *common.FileTask                  `bson:"file_task,omitempty"`                     // 文件任务
	BatchTask                 *common.BatchTask                 `bson:"batch_task,omitempty"`                    // 批处理任务
	ResetTask                 *common.ResetTask                 `bson:"reset_task,omitempty"`                    // 重置任务
	UserExpireTask            *common.UserExpireTask            `bson:"user_expire_task,omitempty"`              // 用户过期任务
	ModelAgentHealthCheckTask *common.ModelAgentHealthCheckTask `bson:"model_agent_health_check_task,omitempty"` // 模型代理健康检查任务
	ModelAgentSessionKeep     *common.ModelAgentSessionKeep     `bson:"model_agent_session_keep,omitempty"`      // 会话保持
	ModelAgentSessionKeepTask *common.ModelAgentSessionKeepTask `bson:"model_agent_session_keep_task,omitempty"` // 会话保持清理任务
	ServiceUnavailable        *common.ServiceUnavailable        `bson:"service_unavailable,omitempty"`           // 暂停服务
	ElevenLabs                *common.ElevenLabs                `bson:"elevenlabs,omitempty"`                    // ElevenLabs官方接口
	GeneralApi                *common.GeneralApi                `bson:"general_api,omitempty"`                   // 通用API
	Test                      *common.Test                      `bson:"test,omitempty"`                          // 测试
	Debug                     *common.Debug                     `bson:"debug,omitempty"`                         // 调试
	Logger                    *common.Logger                    `bson:"logger,omitempty"`                        // 日志组件
	Creator                   string                            `bson:"creator,omitempty"`                       // 创建人
	Updater                   string                            `bson:"updater,omitempty"`                       // 更新人
	CreatedAt                 int64                             `bson:"created_at,omitempty"`                    // 创建时间
	UpdatedAt                 int64                             `bson:"updated_at,omitempty"`                    // 更新时间
}
