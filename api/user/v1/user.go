package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
)

// 用户信息接口请求参数
type InfoReq struct {
	g.Meta `path:"/info" method:"get" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户信息接口"`
}

// 用户信息接口响应参数
type InfoRes struct {
	g.Meta `mime:"application/json" example:"json"`
	*model.UserInfoRes
}

// 用户修改密码接口请求参数
type ChangePasswordReq struct {
	g.Meta `path:"/change/password" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户修改密码接口"`
	model.UserChangePasswordReq
}

// 用户修改密码接口响应参数
type ChangePasswordRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 用户修改邮箱接口请求参数
type ChangeEmailReq struct {
	g.Meta `path:"/change/email" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户修改邮箱接口"`
	model.UserChangeEmailReq
}

// 用户修改邮箱接口响应参数
type ChangeEmailRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 用户更新信息接口请求参数
type UpdateInfoReq struct {
	g.Meta `path:"/update/info" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户更新信息接口"`
	model.UserUpdateInfoReq
}

// 用户更新信息接口响应参数
type UpdateInfoRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 用户更改头像接口请求参数
type ChangeAvatarReq struct {
	g.Meta `path:"/change/avatar" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户更改头像接口"`
	File   *ghttp.UploadFile `json:"file" type:"file"`
}

// 用户更改头像接口响应参数
type ChangeAvatarRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 用户隐私设置接口请求参数
type PrivacyReq struct {
	g.Meta `path:"/privacy" method:"get" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户隐私设置接口"`
}

// 用户隐私设置接口响应参数
type PrivacyRes struct {
	g.Meta `mime:"application/json" example:"json"`
	*model.UserPrivacyRes
}

// 用户更新隐私设置接口请求参数
type UpdatePrivacyReq struct {
	g.Meta `path:"/privacy" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"用户更新隐私设置接口"`
	model.UserPrivacyReq
}

// 用户更新隐私设置接口响应参数
type UpdatePrivacyRes struct {
	g.Meta `mime:"application/json" example:"json"`
	*model.UserPrivacyRes
}

// 二步认证信息接口请求参数
type TwoFactorInfoReq struct {
	g.Meta `path:"/two/factor/info" method:"get" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证信息接口"`
}

// 二步认证信息接口响应参数
type TwoFactorInfoRes struct {
	g.Meta `mime:"application/json" example:"json"`
	*model.TwoFactorInfoRes
}

// 二步认证生成密钥接口请求参数
type TwoFactorSecretReq struct {
	g.Meta `path:"/two/factor/secret" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证生成密钥接口"`
}

// 二步认证生成密钥接口响应参数
type TwoFactorSecretRes struct {
	g.Meta `mime:"application/json" example:"json"`
	*model.TwoFactorSecretRes
}

// 二步认证绑定接口请求参数
type TwoFactorBindReq struct {
	g.Meta `path:"/two/factor/bind" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证绑定接口"`
	model.TwoFactorBindReq
}

// 二步认证绑定接口响应参数
type TwoFactorBindRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 二步认证验证接口请求参数
type TwoFactorVerifyReq struct {
	g.Meta `path:"/two/factor/verify" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证验证接口"`
	model.TwoFactorVerifyReq
}

// 二步认证验证接口响应参数
type TwoFactorVerifyRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 二步认证跳过绑定接口请求参数
type TwoFactorSkipReq struct {
	g.Meta `path:"/two/factor/skip" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证跳过绑定接口"`
}

// 二步认证跳过绑定接口响应参数
type TwoFactorSkipRes struct {
	g.Meta `mime:"application/json" example:"json"`
}

// 二步认证解绑接口请求参数
type TwoFactorUnbindReq struct {
	g.Meta `path:"/two/factor/unbind" method:"post" auth:"true" role:"user,reseller,admin" tags:"user" summary:"二步认证解绑接口"`
	model.TwoFactorUnbindReq
}

// 二步认证解绑接口响应参数
type TwoFactorUnbindRes struct {
	g.Meta `mime:"application/json" example:"json"`
}
