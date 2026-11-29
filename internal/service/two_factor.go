// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/internal/model"
)

type (
	ITwoFactor interface {
		// 二步认证信息
		Info(ctx context.Context) (*model.TwoFactorInfoRes, error)
		// 二步认证生成密钥
		Secret(ctx context.Context) (*model.TwoFactorSecretRes, error)
		// 二步认证绑定
		Bind(ctx context.Context, params model.TwoFactorBindReq) (err error)
		// 二步认证验证
		Verify(ctx context.Context, params model.TwoFactorVerifyReq) (err error)
		// 二步认证跳过绑定
		Skip(ctx context.Context) error
		// 二步认证解绑
		Unbind(ctx context.Context, params model.TwoFactorUnbindReq) (err error)
	}
)

var (
	localTwoFactor ITwoFactor
)

func TwoFactor() ITwoFactor {
	if localTwoFactor == nil {
		panic("implement not found for interface ITwoFactor, forgot register?")
	}
	return localTwoFactor
}

func RegisterTwoFactor(i ITwoFactor) {
	localTwoFactor = i
}
