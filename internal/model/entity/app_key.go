package entity

import "github.com/gogf/gf/v2/util/gmeta"

type AppKey struct {
	gmeta.Meta          `role:"*" bson:"-"`
	Id                  string   `bson:"_id,omitempty"`                  // ID
	UserId              int      `bson:"user_id,omitempty"`              // 用户ID
	AppId               int      `bson:"app_id,omitempty"`               // 应用ID
	Name                string   `bson:"name,omitempty"`                 // 密钥名称
	Key                 string   `bson:"key,omitempty"`                  // 应用密钥
	BillingMethods      []int    `bson:"billing_methods,omitempty"`      // 计费方式[1:按Tokens, 2:按次]
	Models              []string `bson:"models,omitempty"`               // 模型权限
	IsLimitQuota        bool     `bson:"is_limit_quota,omitempty"`       // 是否限制额度
	Quota               int      `bson:"quota,omitempty"`                // 剩余额度
	UsedQuota           int      `bson:"used_quota,omitempty"`           // 已用额度
	QuotaExpiresRule    int      `bson:"quota_expires_rule,omitempty"`   // 额度过期规则[1:固定, 2:时长]
	QuotaExpiresAt      int64    `bson:"quota_expires_at,omitempty"`     // 额度过期时间
	QuotaExpiresMinutes int64    `bson:"quota_expires_minutes"`          // 额度过期分钟数
	IsCycleResetQuota   bool     `bson:"is_cycle_reset_quota,omitempty"` // 是否循环重置额度
	ResetQuota          int      `bson:"reset_quota,omitempty"`          // 重置额度
	CyclePeriod         int      `bson:"cycle_period,omitempty"`         // 循环周期
	PeriodUnit          string   `bson:"period_unit,omitempty"`          // 周期单位[hour:小时, day:天]
	ResetMode           string   `bson:"reset_mode,omitempty"`           // 重置模式[natural:自然周期, relative:相对周期]
	ResetAt             int64    `bson:"reset_at,omitempty"`             // 重置时间
	NextResetAt         int64    `bson:"next_reset_at,omitempty"`        // 下次重置时间
	IsBindGroup         bool     `bson:"is_bind_group,omitempty"`        // 是否绑定分组
	Group               string   `bson:"group,omitempty"`                // 绑定分组
	Groups              []string `bson:"groups,omitempty"`               // 绑定分组(多个, 按顺序重试)
	IpWhitelist         []string `bson:"ip_whitelist,omitempty"`         // IP白名单
	IpBlacklist         []string `bson:"ip_blacklist,omitempty"`         // IP黑名单
	Remark              string   `bson:"remark,omitempty"`               // 备注
	Status              int      `bson:"status,omitempty"`               // 状态[1:正常, 2:禁用, -1:删除]
	Rid                 int      `bson:"rid,omitempty"`                  // 代理商ID
	Creator             string   `bson:"creator,omitempty"`              // 创建人
	Updater             string   `bson:"updater,omitempty"`              // 更新人
	CreatedAt           int64    `bson:"created_at,omitempty"`           // 创建时间
	UpdatedAt           int64    `bson:"updated_at,omitempty"`           // 更新时间
}
