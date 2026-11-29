package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	logiccommon "github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
)

func (c *ControllerV1) Info(ctx context.Context, req *v1.InfoReq) (res *v1.InfoRes, err error) {

	if service.Session().IsResellerRole(ctx) {

		reseller := service.Session().GetReseller(ctx)
		if reseller == nil {
			return nil, errors.New("Unauthorized")
		}

		res = &v1.InfoRes{
			UserInfoRes: &model.UserInfoRes{
				UserId:             reseller.UserId,
				Name:               reseller.Name,
				Avatar:             reseller.Avatar,
				Email:              reseller.Email,
				Phone:              reseller.Phone,
				Account:            reseller.Account,
				Role:               consts.RESELLER_CHANNEL,
				CreatedAt:          reseller.CreatedAt,
				NeedChangePassword: reseller.NeedChangePassword || logiccommon.IsPasswordExpired(reseller.PasswordExpireAt),
				SkipOldPassword:    logiccommon.IsSkipOldPassword(reseller.IsCodeLogin, reseller.NeedChangePassword, reseller.PasswordExpireAt),
				NeedTwoFactor:      reseller.NeedTwoFactor && logiccommon.IsTwoFactorOpen(consts.RESELLER_CHANNEL),
				NeedBindTwoFactor:  reseller.NeedBindTwoFactor && logiccommon.IsTwoFactorOpen(consts.RESELLER_CHANNEL),
				TwoFactorForce:     logiccommon.IsTwoFactorForce(consts.RESELLER_CHANNEL),
			},
		}

	} else if service.Session().IsUserRole(ctx) {

		user := service.Session().GetUser(ctx)
		if user == nil {
			return nil, errors.New("Unauthorized")
		}

		res = &v1.InfoRes{
			UserInfoRes: &model.UserInfoRes{
				UserId:             user.UserId,
				Name:               user.Name,
				Avatar:             user.Avatar,
				Email:              user.Email,
				Phone:              user.Phone,
				Account:            user.Account,
				Role:               consts.USER_CHANNEL,
				CreatedAt:          user.CreatedAt,
				ExpiresAt:          user.ExpiresAt,
				Rid:                user.Rid,
				NeedChangePassword: user.NeedChangePassword || logiccommon.IsPasswordExpired(user.PasswordExpireAt),
				SkipOldPassword:    logiccommon.IsSkipOldPassword(user.IsCodeLogin, user.NeedChangePassword, user.PasswordExpireAt),
				NeedTwoFactor:      user.NeedTwoFactor && logiccommon.IsTwoFactorOpen(consts.USER_CHANNEL),
				NeedBindTwoFactor:  user.NeedBindTwoFactor && logiccommon.IsTwoFactorOpen(consts.USER_CHANNEL),
				TwoFactorForce:     logiccommon.IsTwoFactorForce(consts.USER_CHANNEL),
			},
		}

	} else {

		admin := service.Session().GetAdmin(ctx)
		if admin == nil {
			return nil, errors.New("Unauthorized")
		}

		res = &v1.InfoRes{
			UserInfoRes: &model.UserInfoRes{
				UserId:             admin.UserId,
				Name:               admin.Name,
				Avatar:             admin.Avatar,
				Email:              admin.Email,
				Phone:              admin.Phone,
				Account:            admin.Account,
				Role:               consts.ADMIN_CHANNEL,
				CreatedAt:          util.FormatDateTime(admin.CreatedAt),
				NeedChangePassword: admin.NeedChangePassword || logiccommon.IsPasswordExpired(admin.PasswordExpireAt),
				SkipOldPassword:    logiccommon.IsSkipOldPassword(admin.IsCodeLogin, admin.NeedChangePassword, admin.PasswordExpireAt),
				NeedTwoFactor:      admin.NeedTwoFactor && logiccommon.IsTwoFactorOpen(consts.ADMIN_CHANNEL),
				NeedBindTwoFactor:  admin.NeedBindTwoFactor && logiccommon.IsTwoFactorOpen(consts.ADMIN_CHANNEL),
				TwoFactorForce:     logiccommon.IsTwoFactorForce(consts.ADMIN_CHANNEL),
			},
		}
	}

	return
}
