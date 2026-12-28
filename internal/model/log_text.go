package model

import (
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
)

// 文本日志详情接口响应参数
type LogTextDetailRes struct {
	*LogText
}

// 文本日志分页列表接口请求参数
type LogTextPageReq struct {
	Paging
	TraceId     string   `json:"trace_id,omitempty"`     // 日志ID
	UserId      int      `json:"user_id,omitempty"`      // 用户ID
	AppId       int      `json:"app_id,omitempty"`       // 应用ID
	Key         string   `json:"key,omitempty"`          // 密钥
	Models      []string `json:"models,omitempty"`       // 模型
	ModelAgents []string `json:"model_agents,omitempty"` // 模型代理
	Actions     []string `json:"actions,omitempty"`      // 接口
	Status      int      `json:"status,omitempty"`       // 状态[1:成功, -1:失败]
	ReqTime     []string `json:"req_time,omitempty"`     // 请求时间
}

// 文本日志分页列表接口响应参数
type LogTextPageRes struct {
	Items  []*LogText `json:"items"`
	Paging *Paging    `json:"paging"`
}

// 文本日志导出接口请求参数
type LogTextExportReq struct {
	Ids     []string `json:"ids,omitempty"`      // 主键Ids
	ReqTime []string `json:"req_time,omitempty"` // 请求时间
	UserId  int      `json:"user_id"`            // 用户ID
}

// 文本日志批量操作接口请求参数
type LogTextBatchOperateReq struct {
	Action string   `json:"action"`  // 动作
	Ids    []string `json:"ids"`     // 主键Ids
	Value  any      `json:"value"`   // 值
	UserId int      `json:"user_id"` // 用户ID
	Status []int    `json:"status"`  // 状态
}

// 文本日志详情复制字段值接口请求参数
type LogTextCopyFieldReq struct {
	Id    string `json:"id"`
	Field string `json:"field"`
}

// 文本日志详情复制字段值接口响应参数
type LogTextCopyFieldRes struct {
	Value string `json:"value"`
}

type LogText struct {
	Id                   string                 `json:"id,omitempty"`                      // ID
	TraceId              string                 `json:"trace_id,omitempty"`                // 日志ID
	UserId               int                    `json:"user_id,omitempty"`                 // 用户ID
	AppId                int                    `json:"app_id,omitempty"`                  // 应用ID
	AppName              string                 `json:"app_name,omitempty"`                // 应用名称
	KeyName              string                 `json:"key_name,omitempty"`                // 密钥名称
	ProviderId           string                 `json:"provider_id,omitempty"`             // 提供商ID
	ProviderCode         string                 `json:"provider_code,omitempty"`           // 提供商代码
	ProviderName         string                 `json:"provider_name,omitempty"`           // 提供商名称
	ModelId              string                 `json:"model_id,omitempty"`                // 模型ID
	ModelName            string                 `json:"model_name,omitempty"`              // 模型名称
	Model                string                 `json:"model,omitempty"`                   // 模型
	ModelType            int                    `json:"model_type,omitempty"`              // 模型类型
	Key                  string                 `json:"key,omitempty"`                     // 密钥
	IsEnablePresetConfig bool                   `json:"is_enable_preset_config,omitempty"` // 是否启用预设配置
	PresetConfig         common.PresetConfig    `json:"preset_config,omitempty"`           // 预设配置
	ModelAgentId         string                 `json:"model_agent_id,omitempty"`          // 模型代理ID
	ModelAgent           *ModelAgent            `json:"model_agent,omitempty"`             // 模型代理信息
	IsEnableForward      bool                   `json:"is_enable_forward,omitempty"`       // 是否启用模型转发
	ForwardConfig        *common.ForwardConfig  `json:"forward_config,omitempty"`          // 模型转发配置
	IsSmartMatch         bool                   `json:"is_smart_match,omitempty"`          // 是否智能匹配
	IsEnableFallback     bool                   `json:"is_enable_fallback,omitempty"`      // 是否启用后备
	FallbackConfig       *common.FallbackConfig `json:"fallback_config,omitempty"`         // 后备配置
	RealModelId          string                 `json:"real_model_id,omitempty"`           // 真实模型ID
	RealModelName        string                 `json:"real_model_name,omitempty"`         // 真实模型名称
	RealModel            string                 `json:"real_model,omitempty"`              // 真实模型
	Action               string                 `json:"action,omitempty"`                  // 接口
	Stream               bool                   `json:"stream,omitempty"`                  // 流式
	Messages             []common.Message       `json:"messages,omitempty"`                // 完整提示(提问)
	Prompt               string                 `json:"prompt,omitempty"`                  // 提示(提问)
	Completion           string                 `json:"completion,omitempty"`              // 补全(回答)
	ServiceTier          string                 `json:"service_tier,omitempty"`            // 服务层
	Mode                 string                 `json:"mode,omitempty"`                    // 模式
	Reasoning            string                 `json:"reasoning,omitempty"`               // 推理
	Spend                common.Spend           `json:"spend,omitempty"`                   // 花费
	ConnTime             int64                  `json:"conn_time,omitempty"`               // 连接时间
	Duration             int64                  `json:"duration,omitempty"`                // 持续时间
	TotalTime            int64                  `json:"total_time,omitempty"`              // 总时间
	InternalTime         int64                  `json:"internal_time,omitempty"`           // 内耗时间
	ReceiveTime          int64                  `json:"receive_time,omitempty"`            // 接收时间
	ReqTime              string                 `json:"req_time,omitempty"`                // 请求时间
	ReqDate              string                 `json:"req_date,omitempty"`                // 请求日期
	ClientIp             string                 `json:"client_ip,omitempty"`               // 客户端IP
	RemoteIp             string                 `json:"remote_ip,omitempty"`               // 远程IP
	LocalIp              string                 `json:"local_ip,omitempty"`                // 本地IP
	ErrMsg               string                 `json:"err_msg,omitempty"`                 // 错误信息
	IsRetry              bool                   `json:"is_retry,omitempty"`                // 是否重试
	Retry                *common.Retry          `json:"retry,omitempty"`                   // 重试
	Status               int                    `json:"status,omitempty"`                  // 状态[1:成功, 2:中止, 3:重试, -1:失败]
	Host                 string                 `json:"host,omitempty"`                    // Host
	Method               string                 `json:"method,omitempty"`                  // Method
	Path                 string                 `json:"path,omitempty"`                    // Path
	RequestIds           map[string]string      `json:"request_ids,omitempty"`             // 上游请求ID
	MsgId                string                 `json:"msg_id,omitempty"`                  // 消息ID
	Creator              string                 `json:"creator,omitempty"`                 // 创建人
	Updater              string                 `json:"updater,omitempty"`                 // 更新人
	CreatedAt            string                 `json:"created_at,omitempty"`              // 创建时间
	UpdatedAt            string                 `json:"updated_at,omitempty"`              // 更新时间
}

type LogTextExport struct {
	UserId              int    `json:"user_id,omitempty"`                // 用户ID
	AppId               int    `json:"app_id,omitempty"`                 // 应用ID
	Name                string `json:"name,omitempty"`                   // 模型名称
	Model               string `json:"model,omitempty"`                  // 模型
	Key                 string `json:"key,omitempty"`                    // 密钥
	InputTokens         int    `json:"input_tokens,omitempty"`           // 输入Token数
	OutputTokens        int    `json:"output_tokens,omitempty"`          // 输出Token数
	CacheWriteTokens    int    `json:"cache_write_tokens,omitempty"`     // 缓存写入Token数
	CacheWrite5MTokens  int    `json:"cache_write_5m_tokens,omitempty"`  // 5分钟缓存写入Token数
	CacheWrite1HTokens  int    `json:"cache_write_1h_tokens,omitempty"`  // 1小时缓存写入Token数
	CacheWrite30MTokens int    `json:"cache_write_30m_tokens,omitempty"` // OpenAI 30分钟缓存写入Token数
	CacheWrite12HTokens int    `json:"cache_write_12h_tokens,omitempty"` // OpenAI 12小时缓存写入Token数
	CacheReadTokens     int    `json:"cache_read_tokens,omitempty"`      // 缓存读取Token数
	ReasoningTokens     int    `json:"reasoning_tokens,omitempty"`       // 思考Token数
	TotalTokens         any    `json:"total_tokens,omitempty"`           // 总Token数
	ConnTime            int64  `json:"conn_time,omitempty"`              // 连接时间
	Duration            int64  `json:"duration,omitempty"`               // 持续时间
	TotalTime           int64  `json:"total_time,omitempty"`             // 总时间
	InternalTime        int64  `json:"internal_time,omitempty"`          // 内耗时间
	ReqTime             string `json:"req_time,omitempty"`               // 请求时间
	ReqDate             string `json:"req_date,omitempty"`               // 请求日期
	Creator             string `json:"creator,omitempty"`                // 创建人
}
