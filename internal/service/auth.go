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
	IAuth interface {
		// 注册
		Register(ctx context.Context, params model.RegisterReq, channel ...string) error
		// 登录
		Login(ctx context.Context, params model.LoginReq) (res *model.LoginRes, err error)
		// 退出登录
		Logout(ctx context.Context) error
		// 清除指定Token的会话
		RemoveSession(ctx context.Context, token string) error
		// 找回密码
		Forget(ctx context.Context, params model.ForgetReq) error
		// 生成用户Token
		GenUserToken(ctx context.Context, user *model.User, isSaveSession bool) (token string, err error)
		// 根据Token获取用户信息
		GetUserByToken(ctx context.Context, token string) (*model.User, error)
		// 根据Token更新用户信息
		UpdateUserByToken(ctx context.Context, token string, user *model.User) error
		// 生成代理商Token
		GenResellerToken(ctx context.Context, reseller *model.Reseller, isSaveSession bool) (token string, err error)
		// 根据Token获取代理商信息
		GetResellerByToken(ctx context.Context, token string) (*model.Reseller, error)
		// 根据Token更新代理商信息
		UpdateResellerByToken(ctx context.Context, token string, reseller *model.Reseller) error
		// 生成管理员Token
		GenAdminToken(ctx context.Context, admin *model.SysAdmin, isSaveSession bool) (token string, err error)
		// 根据Token获取管理员信息
		GetAdminByToken(ctx context.Context, token string) (*model.SysAdmin, error)
		// 根据Token更新管理员信息
		UpdateAdminByToken(ctx context.Context, token string, admin *model.SysAdmin) error
		// 完成二步认证后续期用户会话, 恢复为正常的会话过期时间
		RenewUserSession(ctx context.Context, token string, user *model.User) error
		// 完成二步认证后续期代理商会话, 恢复为正常的会话过期时间
		RenewResellerSession(ctx context.Context, token string, reseller *model.Reseller) error
		// 完成二步认证后续期管理员会话, 恢复为正常的会话过期时间
		RenewAdminSession(ctx context.Context, token string, admin *model.SysAdmin) error
		// 清除用户的全部会话
		RemoveUserSessions(ctx context.Context, userId int, exceptToken ...string) error
		// 清除代理商的全部会话
		RemoveResellerSessions(ctx context.Context, userId int, exceptToken ...string) error
		// 清除管理员的全部会话
		RemoveAdminSessions(ctx context.Context, id string, exceptToken ...string) error
	}
)

var (
	localAuth IAuth
)

func Auth() IAuth {
	if localAuth == nil {
		panic("implement not found for interface IAuth, forgot register?")
	}
	return localAuth
}

func RegisterAuth(i IAuth) {
	localAuth = i
}
