package consts

const (
	TRACE_ID                  = "Trace-Id"
	FASTAPI_REQUEST_ID        = "X-Fastapi-Request-Id"
	LOCK_LOGIN                = "lock:login:account:%s"
	LOCK_CHANGE_PASSWORD      = "lock:change_password:user:%d"
	LOCK_CODE                 = "lock:code:%s"
	LOCK_TWO_FACTOR           = "lock:two_factor:%s"
	METHOD_ACCOUNT            = "account"
	METHOD_CODE               = "code"
	SERVERS_KEY               = "CORE:SERVERS"
	HEALTH_CHECK_HEADER       = "X-Health-Check"
	MODEL_AGENT_HEADER        = "X-Model-Agent"
	CODE_NEED_CHANGE_PASSWORD = 460 // 首次登录或密码过期需先修改密码
	CODE_NEED_TWO_FACTOR      = 461 // 已绑定二步认证需先验证动态码
	CODE_NEED_BIND_TWO_FACTOR = 462 // 已开启二步认证需先绑定
)

const (
	RESELLER_TOKEN_PREFIX = "R"
	RESELLER_SESSION      = "session:reseller:%s"
	RESELLER_CHANNEL      = "reseller"

	USER_TOKEN_PREFIX = "U"
	USER_SESSION      = "session:user:%s"
	USER_CHANNEL      = "user"

	ADMIN_TOKEN_PREFIX = "A"
	ADMIN_SESSION      = "session:admin:%s"
	ADMIN_CHANNEL      = "admin"

	RESELLER_SESSION_TOKENS = "session:tokens:reseller:%d"
	USER_SESSION_TOKENS     = "session:tokens:user:%d"
	ADMIN_SESSION_TOKENS    = "session:tokens:admin:%s"

	TWO_FACTOR_SECRET = "two_factor:secret:%s"
	TWO_FACTOR_USED   = "two_factor:used:%s:%d:%s"

	TWO_FACTOR_SESSION_EXPIRE = 600 // 待完成二步认证的会话过期时间, 单位: 秒
	TWO_FACTOR_SECRET_EXPIRE  = 600 // 待绑定二步认证密钥过期时间, 单位: 秒
)

const (
	SESSION_HOST     = "host"
	SESSION_TOKEN    = "token"
	SESSION_UID      = "uid"
	SESSION_RID      = "rid"
	SESSION_USER_ID  = "user_id"
	SESSION_RESELLER = "reseller"
	SESSION_USER     = "user"
	SESSION_ADMIN    = "admin"
	SESSION_ROLE     = "role"
	SESSION_CREATOR  = "creator"
)

const (
	TASK_STATISTICS_LOCK_KEY                         = "task:statistics:lock"
	TASK_STATISTICS_END_TIME_KEY                     = "task:statistics:end_time"
	TASK_QUOTA_NOTICE_LOCK_KEY                       = "task:quota:notice:lock"
	TASK_QUOTA_NOTICE_END_TIME_KEY                   = "task:quota:notice:end_time"
	TASK_QUOTA_CLEAR_LOCK_KEY                        = "task:quota:clear:lock"
	TASK_QUOTA_CLEAR_END_TIME_KEY                    = "task:quota:clear:end_time"
	TASK_IMAGE_LOCK_KEY                              = "task:image:lock"
	TASK_IMAGE_END_TIME_KEY                          = "task:image:end_time"
	TASK_IMAGE_STORAGE_LOCK_KEY                      = "task:image:storage:lock"
	TASK_IMAGE_STORAGE_END_TIME_KEY                  = "task:image:storage:end_time"
	SAND_LIMIT_KEY                                   = "sand:limit:{%s:%s}"       // Sand.ai 渠道的上游调用次数, 与网关共用
	SAND_LIMIT_BLOCK_KEY                             = "sand:limit:{%s:%s}:block" // Sand.ai 渠道被上游限流后的退避, 与网关共用
	SAND_LIMIT_RETRY_KEY                             = "sand:limit:{%s:%s}:retry" // Sand.ai 渠道连续被上游限流的次数, 与网关共用
	SAND_POLL_KEY                                    = "sand:poll:%s"             // Sand.ai 任务的查询间隔
	TASK_VIDEO_LOCK_KEY                              = "task:video:lock"
	TASK_VIDEO_END_TIME_KEY                          = "task:video:end_time"
	TASK_FILE_LOCK_KEY                               = "task:file:lock"
	TASK_FILE_END_TIME_KEY                           = "task:file:end_time"
	TASK_BATCH_LOCK_KEY                              = "task:batch:lock"
	TASK_BATCH_END_TIME_KEY                          = "task:batch:end_time"
	TASK_RESET_LOCK_KEY                              = "task:reset:lock"
	TASK_RESET_END_TIME_KEY                          = "task:reset:end_time"
	TASK_USER_EXPIRE_LOCK_KEY                        = "task:user_expire:lock"
	TASK_USER_EXPIRE_END_TIME_KEY                    = "task:user_expire:end_time"
	TASK_MODEL_AGENT_HEALTH_CHECK_LOCK_KEY           = "task:model_agent_health_check:lock"
	TASK_MODEL_AGENT_HEALTH_CHECK_END_TIME_KEY       = "task:model_agent_health_check:end_time"
	TASK_MODEL_AGENT_HEALTH_CHECK_RESULT_KEY         = "task:model_agent_health_check:result:%s"
	TASK_MODEL_AGENT_HEALTH_CHECK_MODEL_RESULT_KEY   = "task:model_agent_health_check:model_result:%s:%s"
	TASK_MODEL_AGENT_SESSION_KEEP_CLEAN_LOCK_KEY     = "task:model_agent_session_keep_clean:lock"
	TASK_MODEL_AGENT_SESSION_KEEP_CLEAN_END_TIME_KEY = "task:model_agent_session_keep_clean:end_time"
	TASK_CHECK_LOCK_KEY                              = "task:check:lock:%s"
	TASK_CHECK_END_TIME_KEY                          = "task:check:end_time:%s"
	TASK_LOG_LOCK_KEY                                = "task:log:lock"
	TASK_LOG_END_TIME_KEY                            = "task:log:end_time"
	TASK_TICKET_LOCK_KEY                             = "task:ticket:lock"
	TASK_TICKET_END_TIME_KEY                         = "task:ticket:end_time"
)

// 会话保持Redis Key — 与 fastapi internal/consts/consts.go SESSION_KEEP_* 保持一致
const (
	SESSION_KEEP_VALUE_PREFIX     = "session:agent:v:%s"             // sk.Raw
	SESSION_KEEP_FAIL_PREFIX      = "session:agent:fail:%s:a:%s"     // sk.Raw, agentId
	SESSION_KEEP_AGENT_SET_PREFIX = "session:agent:set:%s"           // agentId
	SESSION_KEEP_USER_AGENT_SET   = "session:agent:user:set:%d:a:%s" // sk.UserId, agentId
	SESSION_KEEP_GLOBAL_SET       = "session:agent:global"
	SESSION_KEEP_ALL_PATTERN      = "session:agent:*"
)

// 会话保持Redis Key扫描模式 — 用于Keys()查找, 与 fastapi internal/consts/consts.go SESSION_KEEP_* 对应
const (
	SESSION_KEEP_FAIL_SCAN_BY_AGENT     = "session:agent:fail:*:a:%s"          // agentId — 扫描指定代理的全部失败计数
	SESSION_KEEP_KEY_FAIL_SCAN_BY_AGENT = "session:agent:key:fail:*:a:%s:k:*"  // agentId — 扫描指定代理的全部Key失败计数
	SESSION_KEEP_KEY_FAIL_SCAN_BY_ENTRY = "session:agent:key:fail:%s:a:%s:k:*" // sk.Raw, agentId — 扫描指定会话的全部Key失败计数
	SESSION_KEEP_USER_SET_SCAN_BY_AGENT = "session:agent:user:set:*:a:%s"      // agentId — 扫描指定代理的全部用户集合
	SESSION_KEEP_USER_SET_SCAN_BY_USER  = "session:agent:user:set:%d:a:*"      // userId — 扫描指定用户的全部代理集合
)

const (
	SMART_HEALTH_AGENT_SUCCESS_KEY = "smart:health:agent:%s:success"    // 代理成功计数
	SMART_HEALTH_AGENT_FAIL_KEY    = "smart:health:agent:%s:fail"       // 代理失败计数
	SMART_HEALTH_MODEL_SUCCESS_KEY = "smart:health:model:%s:%s:success" // 模型成功计数
	SMART_HEALTH_MODEL_FAIL_KEY    = "smart:health:model:%s:%s:fail"    // 模型失败计数
)

const (
	STATISTICS_LOG_TEXT_LAST_ID_KEY      = "statistics:log:text:last_id"
	STATISTICS_LOG_TEXT_LAST_TIME_KEY    = "statistics:log:text:last_time"
	STATISTICS_LOG_IMAGE_LAST_ID_KEY     = "statistics:log:image:last_id"
	STATISTICS_LOG_IMAGE_LAST_TIME_KEY   = "statistics:log:image:last_time"
	STATISTICS_LOG_AUDIO_LAST_ID_KEY     = "statistics:log:audio:last_id"
	STATISTICS_LOG_AUDIO_LAST_TIME_KEY   = "statistics:log:audio:last_time"
	STATISTICS_LOG_VIDEO_LAST_ID_KEY     = "statistics:log:video:last_id"
	STATISTICS_LOG_VIDEO_LAST_TIME_KEY   = "statistics:log:video:last_time"
	STATISTICS_LOG_FILE_LAST_ID_KEY      = "statistics:log:file:last_id"
	STATISTICS_LOG_FILE_LAST_TIME_KEY    = "statistics:log:file:last_time"
	STATISTICS_LOG_BATCH_LAST_ID_KEY     = "statistics:log:batch:last_id"
	STATISTICS_LOG_BATCH_LAST_TIME_KEY   = "statistics:log:batch:last_time"
	STATISTICS_LOG_GENERAL_LAST_ID_KEY   = "statistics:log:general:last_id"
	STATISTICS_LOG_GENERAL_LAST_TIME_KEY = "statistics:log:general:last_time"
	STATISTICS_UNGROUPED_ID              = "ungrouped"
	STATISTICS_UNGROUPED_NAME            = "未分组"
)

var MODEL_TYPES = []int{
	1,
	2,
	3,
	4,
	5,
	6,
	7,
	8,
	100,
	101,
	102,
	103,
	10000,
}

var MODEL_TYPE = map[int]string{
	1:     "文生文",
	2:     "文生图",
	3:     "图生文",
	4:     "图生图",
	5:     "文生语音",
	6:     "语音生文",
	7:     "文本向量化",
	8:     "文生视频",
	100:   "多模态",
	101:   "多模态实时",
	102:   "多模态语音",
	103:   "多模态向量化",
	10000: "通用",
}

// 额度类型
var QUOTA_TYPE = map[int]string{
	1: "充值",
	2: "扣除",
	3: "赠送",
	5: "邀请奖励",
	8: "退款",
}

const (
	INVITE_INVALID_CODE_ACTION_ALLOW_REGISTER = "allow_register"
	INVITE_INVALID_CODE_ACTION_BLOCK_REGISTER = "block_register"
)

const (
	INVITE_RELATION_STATUS_REGISTERED = 1
	INVITE_RELATION_STATUS_VALID      = 2
	INVITE_RELATION_STATUS_INVALID    = 3
	INVITE_RELATION_STATUS_CANCELLED  = 4
)

const (
	INVITE_REWARD_STATUS_PENDING   = 1
	INVITE_REWARD_STATUS_APPLYING  = 2
	INVITE_REWARD_STATUS_CREDITED  = 3
	INVITE_REWARD_STATUS_REJECTED  = 4
	INVITE_REWARD_STATUS_CANCELLED = 5
)

const (
	INVITE_REWARD_APPLY_STATUS_PENDING   = 1
	INVITE_REWARD_APPLY_STATUS_APPROVED  = 2
	INVITE_REWARD_APPLY_STATUS_CREDITED  = 3
	INVITE_REWARD_APPLY_STATUS_REJECTED  = 4
	INVITE_REWARD_APPLY_STATUS_CANCELLED = 5
)

// 工单状态
const (
	STATUS_AWAITING_REPLY = 1 // 待回复: 客户已回复, 等待工作人员回复
	STATUS_PENDING        = 2 // 待处理: 新工单, 尚未有人处理
	STATUS_PROCESSING     = 3 // 处理中: 工作人员正在处理
	STATUS_REPLIED        = 4 // 已回复: 工作人员已回复, 等待客户确认
	STATUS_RESOLVED       = 5 // 已解决: 问题已解决
	STATUS_CLOSED         = 6 // 已关闭: 工单已归档
)

const (
	VIDEO_FORMAT_OPENAI   = "openai"   // 视频任务请求数据为OpenAI格式, 提交时由适配器转换
	VIDEO_FORMAT_OFFICIAL = "official" // 视频任务请求数据为厂商官方格式, 提交时原样发送
)
