package common

import (
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
)

// 判断渠道是否已开启二步认证, 安全配置与对应渠道的登录配置同时开启时生效
func IsTwoFactorOpen(channel string) bool {

	if config.Cfg.TwoFactor == nil || !config.Cfg.TwoFactor.Open {
		return false
	}

	switch channel {
	case consts.USER_CHANNEL:
		return config.Cfg.UserLoginRegister != nil && config.Cfg.UserLoginRegister.TwoFactor
	case consts.RESELLER_CHANNEL:
		return config.Cfg.ResellerLoginRegister != nil && config.Cfg.ResellerLoginRegister.TwoFactor
	case consts.ADMIN_CHANNEL:
		return config.Cfg.AdminLogin != nil && config.Cfg.AdminLogin.TwoFactor
	}

	return false
}

// 判断是否强制绑定二步认证
func IsTwoFactorForce(channel string) bool {
	return IsTwoFactorOpen(channel) && config.Cfg.TwoFactor.Force
}

// 二步认证最大失败次数
func TwoFactorMaxFailures() int {

	if config.Cfg.TwoFactor == nil || config.Cfg.TwoFactor.MaxFailures <= 0 {
		return 5
	}

	return config.Cfg.TwoFactor.MaxFailures
}

// 二步认证锁定时长, 单位: 秒
func TwoFactorLockSeconds() int64 {

	if config.Cfg.TwoFactor == nil || config.Cfg.TwoFactor.LockMinutes <= 0 {
		return 30 * 60
	}

	return int64(config.Cfg.TwoFactor.LockMinutes) * 60
}
