// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
)

type IUserV1 interface {
	Info(ctx context.Context, req *v1.InfoReq) (res *v1.InfoRes, err error)
	ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error)
	ChangeEmail(ctx context.Context, req *v1.ChangeEmailReq) (res *v1.ChangeEmailRes, err error)
	UpdateInfo(ctx context.Context, req *v1.UpdateInfoReq) (res *v1.UpdateInfoRes, err error)
	ChangeAvatar(ctx context.Context, req *v1.ChangeAvatarReq) (res *v1.ChangeAvatarRes, err error)
	Privacy(ctx context.Context, req *v1.PrivacyReq) (res *v1.PrivacyRes, err error)
	UpdatePrivacy(ctx context.Context, req *v1.UpdatePrivacyReq) (res *v1.UpdatePrivacyRes, err error)
	TwoFactorInfo(ctx context.Context, req *v1.TwoFactorInfoReq) (res *v1.TwoFactorInfoRes, err error)
	TwoFactorSecret(ctx context.Context, req *v1.TwoFactorSecretReq) (res *v1.TwoFactorSecretRes, err error)
	TwoFactorBind(ctx context.Context, req *v1.TwoFactorBindReq) (res *v1.TwoFactorBindRes, err error)
	TwoFactorVerify(ctx context.Context, req *v1.TwoFactorVerifyReq) (res *v1.TwoFactorVerifyRes, err error)
	TwoFactorSkip(ctx context.Context, req *v1.TwoFactorSkipReq) (res *v1.TwoFactorSkipRes, err error)
	TwoFactorUnbind(ctx context.Context, req *v1.TwoFactorUnbindReq) (res *v1.TwoFactorUnbindRes, err error)
}
