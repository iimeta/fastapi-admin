package model

import "github.com/iimeta/fastapi-admin/v2/internal/model/common"

// 更新配置接口请求参数
type SysConfigUpdateReq struct {
	Action                    string                            `json:"action,omitempty"`                        // 动作
	Core                      *common.Core                      `json:"core,omitempty"`                          // 核心
	Http                      *common.Http                      `json:"http,omitempty"`                          // HTTP
	Email                     *common.Email                     `json:"email,omitempty"`                         // 邮箱
	Statistics                *common.Statistics                `json:"statistics,omitempty"`                    // 统计
	Base                      *common.Base                      `json:"base,omitempty"`                          // 基础
	Api                       *common.Api                       `json:"api,omitempty"`                           // API接口
	Log                       *common.Log                       `json:"log,omitempty"`                           // 日志
	UserLoginRegister         *common.UserLoginRegister         `json:"user_login_register,omitempty"`           // 用户登录注册
	UserShieldError           *common.UserShieldError           `json:"user_shield_error,omitempty"`             // 用户屏蔽错误
	ResellerLoginRegister     *common.ResellerLoginRegister     `json:"reseller_login_register,omitempty"`       // 代理商登录注册
	ResellerShieldError       *common.ResellerShieldError       `json:"reseller_shield_error,omitempty"`         // 代理商屏蔽错误
	AdminLogin                *common.AdminLogin                `json:"admin_login,omitempty"`                   // 管理员登录
	TwoFactor                 *common.TwoFactor                 `json:"two_factor,omitempty"`                    // 二步认证
	IpBlacklist               *common.IpBlacklist               `json:"ip_blacklist,omitempty"`                  // IP黑名单
	TrustedProxy              *common.TrustedProxy              `json:"trusted_proxy,omitempty"`                 // 可信代理
	AutoDisabledError         *common.AutoDisabledError         `json:"auto_disabled_error,omitempty"`           // 自动禁用错误
	AutoEnableError           *common.AutoEnableError           `json:"auto_enable_error,omitempty"`             // 自动启用错误
	AutoRetryError            *common.AutoRetryError            `json:"auto_retry_error,omitempty"`              // 自动重试错误
	NotRetryError             *common.NotRetryError             `json:"not_retry_error,omitempty"`               // 不重试错误
	NotShieldError            *common.NotShieldError            `json:"not_shield_error,omitempty"`              // 不屏蔽错误
	Notice                    *common.Notice                    `json:"notice,omitempty"`                        // 通知
	Quota                     *common.Quota                     `json:"quota,omitempty"`                         // 额度
	Ticket                    *common.Ticket                    `json:"ticket,omitempty"`                        // 工单
	QuotaTask                 *common.QuotaTask                 `json:"quota_task,omitempty"`                    // 额度任务
	ImageTask                 *common.ImageTask                 `json:"image_task,omitempty"`                    // 绘图任务
	ImageStorage              *common.ImageStorage              `json:"image_storage,omitempty"`                 // 绘图转储
	ImageUrl                  *common.ImageUrl                  `json:"image_url,omitempty"`                     // 图像URL
	VideoUrl                  *common.VideoUrl                  `json:"video_url,omitempty"`                     // 视频URL
	VideoTask                 *common.VideoTask                 `json:"video_task,omitempty"`                    // 视频任务
	FileTask                  *common.FileTask                  `json:"file_task,omitempty"`                     // 文件任务
	BatchTask                 *common.BatchTask                 `json:"batch_task,omitempty"`                    // 批处理任务
	ResetTask                 *common.ResetTask                 `json:"reset_task,omitempty"`                    // 重置任务
	UserExpireTask            *common.UserExpireTask            `json:"user_expire_task,omitempty"`              // 用户过期任务
	ModelAgentHealthCheckTask *common.ModelAgentHealthCheckTask `json:"model_agent_health_check_task,omitempty"` // 模型代理健康检查任务
	ModelAgentSessionKeep     *common.ModelAgentSessionKeep     `json:"model_agent_session_keep,omitempty"`      // 会话保持
	ModelAgentSessionKeepTask *common.ModelAgentSessionKeepTask `json:"model_agent_session_keep_task,omitempty"` // 会话保持清理任务
	ServiceUnavailable        *common.ServiceUnavailable        `json:"service_unavailable,omitempty"`           // 暂停服务
	ElevenLabs                *common.ElevenLabs                `json:"elevenlabs,omitempty"`                    // ElevenLabs官方接口
	GeneralApi                *common.GeneralApi                `json:"general_api,omitempty"`                   // 通用API
	Test                      *common.Test                      `json:"test,omitempty"`                          // 测试
	Debug                     *common.Debug                     `json:"debug,omitempty"`                         // 调试
	Logger                    *common.Logger                    `json:"logger,omitempty"`                        // 日志组件
}

// 更改配置状态接口请求参数
type SysConfigChangeStatusReq struct {
	Action string `json:"action,omitempty"` // 动作
	Open   bool   `json:"open,omitempty"`   // 开关
}

// 重置配置接口请求参数
type SysConfigResetReq struct {
	Action string `json:"action,omitempty"` // 动作
}

// 刷新配置接口请求参数
type SysConfigRefreshReq struct {
	Action string `json:"action,omitempty"` // 动作
}

// 配置详情接口响应参数
type SysConfigDetailRes struct {
	*SysConfig
}

type SysConfig struct {
	Id                        string                            `json:"id,omitempty"`                            // ID
	Core                      *common.Core                      `json:"core,omitempty"`                          // 核心
	Http                      *common.Http                      `json:"http,omitempty"`                          // HTTP
	Email                     *common.Email                     `json:"email,omitempty"`                         // 邮箱
	Statistics                *common.Statistics                `json:"statistics,omitempty"`                    // 统计
	Base                      *common.Base                      `json:"base,omitempty"`                          // 基础
	Api                       *common.Api                       `json:"api,omitempty"`                           // API接口
	Log                       *common.Log                       `json:"log,omitempty"`                           // 日志
	UserLoginRegister         *common.UserLoginRegister         `json:"user_login_register,omitempty"`           // 用户登录注册
	UserShieldError           *common.UserShieldError           `json:"user_shield_error,omitempty"`             // 用户屏蔽错误
	ResellerLoginRegister     *common.ResellerLoginRegister     `json:"reseller_login_register,omitempty"`       // 代理商登录注册
	ResellerShieldError       *common.ResellerShieldError       `json:"reseller_shield_error,omitempty"`         // 代理商屏蔽错误
	AdminLogin                *common.AdminLogin                `json:"admin_login,omitempty"`                   // 管理员登录
	TwoFactor                 *common.TwoFactor                 `json:"two_factor,omitempty"`                    // 二步认证
	IpBlacklist               *common.IpBlacklist               `json:"ip_blacklist,omitempty"`                  // IP黑名单
	TrustedProxy              *common.TrustedProxy              `json:"trusted_proxy,omitempty"`                 // 可信代理
	AutoDisabledError         *common.AutoDisabledError         `json:"auto_disabled_error,omitempty"`           // 自动禁用错误
	AutoEnableError           *common.AutoEnableError           `json:"auto_enable_error,omitempty"`             // 自动启用错误
	AutoRetryError            *common.AutoRetryError            `json:"auto_retry_error,omitempty"`              // 自动重试错误
	NotRetryError             *common.NotRetryError             `json:"not_retry_error,omitempty"`               // 不重试错误
	NotShieldError            *common.NotShieldError            `json:"not_shield_error,omitempty"`              // 不屏蔽错误
	Notice                    *common.Notice                    `json:"notice,omitempty"`                        // 通知
	Quota                     *common.Quota                     `json:"quota,omitempty"`                         // 额度
	Ticket                    *common.Ticket                    `json:"ticket,omitempty"`                        // 工单
	QuotaTask                 *common.QuotaTask                 `json:"quota_task,omitempty"`                    // 额度任务
	ImageTask                 *common.ImageTask                 `json:"image_task,omitempty"`                    // 绘图任务
	ImageStorage              *common.ImageStorage              `json:"image_storage,omitempty"`                 // 绘图转储
	ImageUrl                  *common.ImageUrl                  `json:"image_url,omitempty"`                     // 图像URL
	VideoUrl                  *common.VideoUrl                  `json:"video_url,omitempty"`                     // 视频URL
	VideoTask                 *common.VideoTask                 `json:"video_task,omitempty"`                    // 视频任务
	FileTask                  *common.FileTask                  `json:"file_task,omitempty"`                     // 文件任务
	BatchTask                 *common.BatchTask                 `json:"batch_task,omitempty"`                    // 批处理任务
	ResetTask                 *common.ResetTask                 `json:"reset_task,omitempty"`                    // 重置任务
	UserExpireTask            *common.UserExpireTask            `json:"user_expire_task,omitempty"`              // 用户过期任务
	ModelAgentHealthCheckTask *common.ModelAgentHealthCheckTask `json:"model_agent_health_check_task,omitempty"` // 模型代理健康检查任务
	ModelAgentSessionKeep     *common.ModelAgentSessionKeep     `json:"model_agent_session_keep,omitempty"`      // 会话保持
	ModelAgentSessionKeepTask *common.ModelAgentSessionKeepTask `json:"model_agent_session_keep_task,omitempty"` // 会话保持清理任务
	ServiceUnavailable        *common.ServiceUnavailable        `json:"service_unavailable,omitempty"`           // 暂停服务
	ElevenLabs                *common.ElevenLabs                `json:"elevenlabs,omitempty"`                    // ElevenLabs官方接口
	GeneralApi                *common.GeneralApi                `json:"general_api,omitempty"`                   // 通用API
	Test                      *common.Test                      `json:"test,omitempty"`                          // 测试
	Debug                     *common.Debug                     `json:"debug,omitempty"`                         // 调试
	Logger                    *common.Logger                    `json:"logger,omitempty"`                        // 日志组件
	Creator                   string                            `json:"creator,omitempty"`                       // 创建人
	Updater                   string                            `json:"updater,omitempty"`                       // 更新人
	CreatedAt                 string                            `json:"created_at,omitempty"`                    // 创建时间
	UpdatedAt                 string                            `json:"updated_at,omitempty"`                    // 更新时间
}
