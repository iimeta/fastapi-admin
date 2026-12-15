package common

import (
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
)

type PresetConfig struct {
	IsSupportSystemRole bool   `bson:"is_support_system_role" json:"is_support_system_role,omitempty"` // 是否支持system角色
	SystemRolePrompt    string `bson:"system_role_prompt"     json:"system_role_prompt,omitempty"`     // system角色预设提示词
	MinTokens           int    `bson:"min_tokens"             json:"min_tokens,omitempty"`             // max_tokens取值的最小值
	MaxTokens           int    `bson:"max_tokens"             json:"max_tokens,omitempty"`             // max_tokens取值的最大值
	IsSupportStream     bool   `bson:"is_support_stream"      json:"is_support_stream,omitempty"`      // 是否支持流式
}

type ForwardConfig struct {
	ForwardRule       int      `bson:"forward_rule,omitempty"   json:"forward_rule,omitempty"`        // 转发规则[1:全部转发, 2:按关键字, 3:内容长度, 4:已用额度]
	ForwardMode       int      `bson:"forward_mode,omitempty"   json:"forward_mode,omitempty"`        // 转发模式[1:固定, 2:轮询]
	MatchRule         []int    `bson:"match_rule,omitempty"     json:"match_rule,omitempty"`          // 转发规则为2时的匹配规则[1:智能匹配, 2:正则匹配]
	TargetModel       string   `bson:"target_model,omitempty"   json:"target_model,omitempty"`        // 转发规则为[1,3,4]时的目标模型
	DecisionModel     string   `bson:"decision_model,omitempty" json:"decision_model,omitempty"`      // 转发规则为2时并且匹配规则为1时的判定模型
	Keywords          []string `bson:"keywords,omitempty"       json:"keywords,omitempty"`            // 转发规则为2时的关键字
	TargetModels      []string `bson:"target_models,omitempty"  json:"target_models,omitempty"`       // 转发规则为[1,2]时的目标模型
	ContentLength     int      `bson:"content_length,omitempty" json:"content_length,omitempty"`      // 转发规则为3时的内容长度
	UsedQuota         float64  `bson:"used_quota,omitempty"     json:"used_quota,omitempty"`          // 转发规则为4时的已用额度
	TargetModelName   string   `bson:"-"                        json:"target_model_name,omitempty"`   // 转发规则为[1,3,4]时的目标模型名称
	DecisionModelName string   `bson:"-"                        json:"decision_model_name,omitempty"` // 转发规则为2时并且匹配规则为1时的判定模型名称
	TargetModelNames  []string `bson:"-"                        json:"target_model_names,omitempty"`  // 转发规则为[1,2]时的目标模型名称
}

type FallbackConfig struct {
	ModelAgent     string `bson:"model_agent,omitempty"      json:"model_agent,omitempty"`      // 后备模型代理
	ModelAgentName string `bson:"model_agent_name,omitempty" json:"model_agent_name,omitempty"` // 后备模型代理名称
	Model          string `bson:"model,omitempty"            json:"model,omitempty"`            // 后备模型
	ModelName      string `bson:"model_name,omitempty"       json:"model_name,omitempty"`       // 后备模型名称
}

type Message struct {
	Role         string               `bson:"role,omitempty"          json:"role,omitempty"`    // 角色
	Content      string               `bson:"content,omitempty"       json:"content,omitempty"` // 内容
	Refusal      string               `bson:"refusal,omitempty"       json:"refusal,omitempty"`
	Name         string               `bson:"name,omitempty"          json:"name,omitempty"`
	FunctionCall *smodel.FunctionCall `bson:"function_call,omitempty" json:"function_call,omitempty"`
	ToolCalls    []smodel.ToolCall    `bson:"tool_calls,omitempty"    json:"tool_calls,omitempty"`
	ToolCallId   string               `bson:"tool_call_id,omitempty"  json:"tool_call_id,omitempty"`
	Audio        *smodel.Audio        `bson:"audio,omitempty"         json:"audio,omitempty"`
}

type Retry struct {
	IsRetry    bool   `bson:"is_retry,omitempty"    json:"is_retry,omitempty"`    // 是否重试
	RetryCount int    `bson:"retry_count,omitempty" json:"retry_count,omitempty"` // 重试次数
	ErrMsg     string `bson:"err_msg,omitempty"     json:"err_msg,omitempty"`     // 错误信息
}

type ImageData struct {
	URL           string `bson:"url,omitempty"`
	B64JSON       string `bson:"b64_json,omitempty"`
	RevisedPrompt string `bson:"revised_prompt,omitempty"`
	FilePath      string `bson:"file_path,omitempty"`
}

type ModelStat struct {
	ModelId          string  `bson:"model_id,omitempty"           json:"model_id,omitempty"`           // 模型ID
	Model            string  `bson:"model,omitempty"              json:"model,omitempty"`              // 模型
	Total            int     `bson:"total,omitempty"              json:"total,omitempty"`              // 总数
	Tokens           float64 `bson:"tokens,omitempty"             json:"tokens,omitempty"`             // 令牌数
	Abnormal         int     `bson:"abnormal,omitempty"           json:"abnormal,omitempty"`           // 异常数
	AbnormalTokens   float64 `bson:"abnormal_tokens,omitempty"    json:"abnormal_tokens,omitempty"`    // 异常令牌数
	InputTokens      int64   `bson:"input_tokens,omitempty"       json:"input_tokens,omitempty"`       // 输入Token数
	OutputTokens     int64   `bson:"output_tokens,omitempty"      json:"output_tokens,omitempty"`      // 输出Token数
	ReasoningTokens  int64   `bson:"reasoning_tokens,omitempty"   json:"reasoning_tokens,omitempty"`   // 思考Token数
	CacheReadTokens  int64   `bson:"cache_read_tokens,omitempty"  json:"cache_read_tokens,omitempty"`  // 缓存读取Token数
	CacheWriteTokens int64   `bson:"cache_write_tokens,omitempty" json:"cache_write_tokens,omitempty"` // 缓存写入Token数
}

type GroupStat struct {
	GroupId          string  `bson:"group_id,omitempty"           json:"group_id,omitempty"`           // 分组ID
	GroupName        string  `bson:"group_name,omitempty"         json:"group_name,omitempty"`         // 分组名称
	Total            int     `bson:"total,omitempty"              json:"total,omitempty"`              // 总数
	Tokens           float64 `bson:"tokens,omitempty"             json:"tokens,omitempty"`             // 令牌数
	Abnormal         int     `bson:"abnormal,omitempty"           json:"abnormal,omitempty"`           // 异常数
	AbnormalTokens   float64 `bson:"abnormal_tokens,omitempty"    json:"abnormal_tokens,omitempty"`    // 异常令牌数
	InputTokens      int64   `bson:"input_tokens,omitempty"       json:"input_tokens,omitempty"`       // 输入Token数
	OutputTokens     int64   `bson:"output_tokens,omitempty"      json:"output_tokens,omitempty"`      // 输出Token数
	ReasoningTokens  int64   `bson:"reasoning_tokens,omitempty"   json:"reasoning_tokens,omitempty"`   // 思考Token数
	CacheReadTokens  int64   `bson:"cache_read_tokens,omitempty"  json:"cache_read_tokens,omitempty"`  // 缓存读取Token数
	CacheWriteTokens int64   `bson:"cache_write_tokens,omitempty" json:"cache_write_tokens,omitempty"` // 缓存写入Token数
}

type Carousel struct {
	ImageUrl string `bson:"image_url,omitempty" json:"image_url,omitempty"` // 图像URL
	JumpUrl  string `bson:"jump_url,omitempty"  json:"jump_url,omitempty"`  // 跳转URL
}

type Announcement struct {
	Content string `bson:"content,omitempty"  json:"content,omitempty"`  // 公告内容
	JumpUrl string `bson:"jump_url,omitempty" json:"jump_url,omitempty"` // 跳转URL
}

type Document struct {
	Title   string `bson:"title,omitempty"    json:"title,omitempty"`    // 文档标题
	JumpUrl string `bson:"jump_url,omitempty" json:"jump_url,omitempty"` // 跳转URL
}

type InviteConfig struct {
	RewardQuota                 int     `bson:"reward_quota,omitempty"                   json:"reward_quota,omitempty"`                   // 邀请人收益额度
	GrantQuota                  int     `bson:"grant_quota,omitempty"                    json:"grant_quota,omitempty"`                    // 被邀请人额外赠送额度
	MinApplyQuota               int     `bson:"min_apply_quota,omitempty"                json:"min_apply_quota,omitempty"`                // 最低申请入账额度
	DailyLimit                  int     `bson:"daily_limit,omitempty"                    json:"daily_limit,omitempty"`                    // 单日邀请收益次数上限
	TotalLimit                  int     `bson:"total_limit,omitempty"                    json:"total_limit,omitempty"`                    // 累计邀请收益次数上限
	IpDailyLimit                int     `bson:"ip_daily_limit,omitempty"                 json:"ip_daily_limit,omitempty"`                 // 同IP每日邀请注册上限
	IpTotalLimit                int     `bson:"ip_total_limit,omitempty"                 json:"ip_total_limit,omitempty"`                 // 同IP累计邀请注册上限
	IpPerInviterLimit           int     `bson:"ip_per_inviter_limit,omitempty"           json:"ip_per_inviter_limit,omitempty"`           // 同IP+同邀请人注册上限
	IpLimitAction               string  `bson:"ip_limit_action,omitempty"                json:"ip_limit_action,omitempty"`                // IP限制触发动作[block:拒绝注册, silent:允许注册但不发放额度]
	RuleText                    string  `bson:"rule_text,omitempty"                      json:"rule_text,omitempty"`                      // 邀请规则说明
	InvalidCodeAction           string  `bson:"invalid_code_action,omitempty"            json:"invalid_code_action,omitempty"`            // 无效邀请码处理方式
	RechargeRebateEnabled       bool    `bson:"recharge_rebate_enabled,omitempty"        json:"recharge_rebate_enabled,omitempty"`        // 是否开启邀请充值返利
	RechargeRebateFirstEnabled  bool    `bson:"recharge_rebate_first_enabled,omitempty"  json:"recharge_rebate_first_enabled,omitempty"`  // 首次充值返利是否开启
	RechargeRebateFirstType     string  `bson:"recharge_rebate_first_type,omitempty"     json:"recharge_rebate_first_type,omitempty"`     // 首次充值返利类型[percent:百分比, fixed:固定额度]
	RechargeRebateFirstRate     float64 `bson:"recharge_rebate_first_rate,omitempty"     json:"recharge_rebate_first_rate,omitempty"`     // 首次充值返利比例
	RechargeRebateFirstQuota    int     `bson:"recharge_rebate_first_quota,omitempty"    json:"recharge_rebate_first_quota,omitempty"`    // 首次充值固定返利额度
	RechargeRebateSecondEnabled bool    `bson:"recharge_rebate_second_enabled,omitempty" json:"recharge_rebate_second_enabled,omitempty"` // 后续充值返利是否开启
	RechargeRebateSecondType    string  `bson:"recharge_rebate_second_type,omitempty"    json:"recharge_rebate_second_type,omitempty"`    // 后续充值返利类型[percent:百分比, fixed:固定额度]
	RechargeRebateSecondRate    float64 `bson:"recharge_rebate_second_rate,omitempty"    json:"recharge_rebate_second_rate,omitempty"`    // 后续充值返利比例
	RechargeRebateSecondQuota   int     `bson:"recharge_rebate_second_quota,omitempty"   json:"recharge_rebate_second_quota,omitempty"`   // 后续充值固定返利额度
}

type UserPrivacy struct {
	IsConfigured       bool     `bson:"is_configured"        json:"is_configured"`        // 是否已配置
	LogRequestContent  bool     `bson:"log_request_content"  json:"log_request_content"`  // 记录请求内容
	LogResponseContent bool     `bson:"log_response_content" json:"log_response_content"` // 记录响应内容
	LogResourceUrl     bool     `bson:"log_resource_url"     json:"log_resource_url"`     // 记录资源链接
	LogClientIp        bool     `bson:"log_client_ip"        json:"log_client_ip"`        // 记录客户端IP
	LogRequestFields   []string `bson:"log_request_fields"   json:"log_request_fields"`   // 请求内容字段
	LogResponseFields  []string `bson:"log_response_fields"  json:"log_response_fields"`  // 响应内容字段
	LogResourceFields  []string `bson:"log_resource_fields"  json:"log_resource_fields"`  // 资源链接字段
	LogNetworkFields   []string `bson:"log_network_fields"   json:"log_network_fields"`   // 网络信息字段
}

type LogPrivacy struct {
	IsEnableRequest         bool                    `bson:"is_enable_request"           json:"is_enable_request"`          // 是否开放请求内容用户配置
	IsDefaultEnableRequest  bool                    `bson:"is_default_enable_request"   json:"is_default_enable_request"`  // 是否默认记录请求内容
	RequestPrivacyFields    []PrivacyLogFieldOption `bson:"request_privacy_fields"      json:"request_privacy_fields"`     // 请求内容字段
	IsEnableResponse        bool                    `bson:"is_enable_response"          json:"is_enable_response"`         // 是否开放响应内容用户配置
	IsDefaultEnableResponse bool                    `bson:"is_default_enable_response"  json:"is_default_enable_response"` // 是否默认记录响应内容
	ResponsePrivacyFields   []PrivacyLogFieldOption `bson:"response_privacy_fields"     json:"response_privacy_fields"`    // 响应内容字段
	IsEnableResource        bool                    `bson:"is_enable_resource"          json:"is_enable_resource"`         // 是否开放资源链接用户配置
	IsDefaultEnableResource bool                    `bson:"is_default_enable_resource"  json:"is_default_enable_resource"` // 是否默认记录资源链接
	ResourcePrivacyFields   []PrivacyLogFieldOption `bson:"resource_privacy_fields"     json:"resource_privacy_fields"`    // 资源链接字段
	IsEnableNetwork         bool                    `bson:"is_enable_network"           json:"is_enable_network"`          // 是否开放网络信息用户配置
	IsDefaultEnableNetwork  bool                    `bson:"is_default_enable_network"   json:"is_default_enable_network"`  // 是否默认记录网络信息
	NetworkPrivacyFields    []PrivacyLogFieldOption `bson:"network_privacy_fields"      json:"network_privacy_fields"`     // 网络信息字段
}

type PrivacyLogFieldOption struct {
	Key         string   `bson:"key"         json:"key"`                   // 字段标识
	Label       string   `bson:"label"       json:"label"`                 // 展示名称
	Description string   `bson:"description" json:"description,omitempty"` // 描述
	LogTypes    []string `bson:"log_types"   json:"log_types,omitempty"`   // 日志类型
	Enabled     bool     `bson:"enabled"     json:"enabled"`               // 是否启用
	Sort        int      `bson:"sort"        json:"sort,omitempty"`        // 排序
}

// 绑定分组信息
type BindGroup struct {
	Id        string      `json:"id,omitempty"`         // 分组ID
	Name      string      `json:"name,omitempty"`       // 分组名称
	TimeRules []*TimeRule `json:"time_rules,omitempty"` // 分组时段规则
	Status    int         `json:"status,omitempty"`     // 状态[1:正常, 2:禁用]
	ExpiresAt string      `json:"expires_at,omitempty"` // 过期时间
}
