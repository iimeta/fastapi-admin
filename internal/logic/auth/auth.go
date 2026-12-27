package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/grand"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/core"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/model/do"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/cache"
	"github.com/iimeta/fastapi-admin/v2/utility/crypto"
	"github.com/iimeta/fastapi-admin/v2/utility/email"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"github.com/iimeta/fastapi-sdk/v2/mask"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sAuth struct {
	tokenCache *cache.Cache // [token]User
}

func init() {
	service.RegisterAuth(New())
}

func New() service.IAuth {
	return &sAuth{
		tokenCache: cache.New(),
	}
}

// 注册
func (s *sAuth) Register(ctx context.Context, params model.RegisterReq, channel ...string) error {

	if len(channel) == 0 {
		channel = []string{consts.SCENE_REGISTER}
	}

	// 是否验证邮箱
	verifyEmail := true
	if params.Channel == consts.USER_CHANNEL {
		verifyEmail = config.Cfg.UserLoginRegister.VerifyEmail
	} else if params.Channel == consts.RESELLER_CHANNEL {
		verifyEmail = config.Cfg.ResellerLoginRegister.VerifyEmail
	}

	if channel[0] == consts.SCENE_REGISTER && !verifyEmail {
		// 未开启验证邮箱, 仅正则校验邮箱格式
		if err := email.Verify(params.Account); err != nil {
			return errors.New(params.Account + " 邮箱格式不正确")
		}
	} else {
		// 验证验证码是否正确
		if !service.Common().VerifyCode(ctx, channel[0], params.Account, params.Code) {
			return errors.New("验证码填写错误")
		}
	}

	if params.Channel == consts.USER_CHANNEL && !config.Cfg.UserLoginRegister.EmailRegister {
		return errors.New("未开启用户注册, 请联系管理员")
	}

	if params.Channel == consts.RESELLER_CHANNEL && !config.Cfg.ResellerLoginRegister.EmailRegister {
		return errors.New("未开启代理商注册, 请联系管理员")
	}

	siteConfig := service.SiteConfig().GetSiteConfigByDomainOrDefault(ctx, params.Domain)

	siteRid := 0
	if siteConfig != nil {
		siteRid = siteConfig.Rid
	}

	if channel[0] != consts.SCENE_REGISTER || verifyEmail {
		if !service.Common().VerifyCodeRid(ctx, channel[0], params.Account, params.Code, siteRid) {
			return errors.New("验证码填写错误")
		}
	}

	if siteConfig != nil {

		if siteConfig.RegisterTips != "" {
			return errors.New(siteConfig.RegisterTips)
		}

		if len(siteConfig.SupportEmailSuffix) > 0 {

			isSupport := false
			for _, emailSuffix := range siteConfig.SupportEmailSuffix {
				if isSupport = gstr.HasSuffix(params.Account, emailSuffix); isSupport {
					break
				}
			}

			if !isSupport {
				return errors.Newf("邮箱仅支持 %s 后缀", siteConfig.SupportEmailSuffix)
			}
		}
	}

	var inviterUserId int
	var inviterRid int
	inviteCode := gstr.Trim(params.InviteCode)

	if params.Channel == consts.USER_CHANNEL {
		inviteCodeRequired := siteConfig != nil && siteConfig.InviteCodeRequired
		if inviteCode == "" {
			if inviteCodeRequired {
				return errors.New("邀请码不能为空")
			}
		} else {
			inviteUserId, err := service.Invite().ResolveInviteCode(ctx, inviteCode)
			if err == nil {
				inviter, err := dao.User.FindUserByUserId(ctx, inviteUserId)
				if err == nil && inviter != nil && inviter.Status == 1 && inviter.Rid == siteRid && (siteConfig == nil || siteConfig.InviteEnabled) {
					inviterUserId = inviter.UserId
					inviterRid = inviter.Rid
				}
			}
			if inviterUserId == 0 && (inviteCodeRequired || siteConfig != nil && siteConfig.InviteConfig.InvalidCodeAction == consts.INVITE_INVALID_CODE_ACTION_BLOCK_REGISTER) {
				return errors.New("邀请码无效, 无法注册")
			}
		}
	}

	if params.Channel == consts.USER_CHANNEL && dao.User.IsAccountExist(ctx, params.Account) {
		return errors.New(params.Account + " 账号已存在")
	}

	if params.Channel == consts.RESELLER_CHANNEL && dao.Reseller.IsAccountExist(ctx, params.Account) {
		return errors.New(params.Account + " 账号已存在")
	}

	groups, err := service.Group().PublicGroups(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if params.Channel == consts.USER_CHANNEL {

		salt := grand.Letters(8)
		id := util.GenerateId()

		userId := core.IncrUserId(ctx)

		userInviteCode, err := service.Invite().GenerateInviteCode(ctx)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		user := &do.User{
			Id:         id,
			UserId:     userId,
			Name:       params.Account,
			Email:      params.Account,
			Groups:     groups,
			InviteCode: userInviteCode,
			Status:     1,
			Creator:    id,
		}

		// 代理商站点赠送的额度累计不能超过该代理商的待分配额度
		var expense *model.Expense
		canAllocate := func(quota int) bool {

			if user.Rid == 0 {
				return true
			}

			if expense == nil {

				tmpCtx := gctx.New()
				tmpCtx = context.WithValue(tmpCtx, consts.SESSION_RID, user.Rid)
				tmpCtx = context.WithValue(tmpCtx, consts.SESSION_USER_ID, user.Rid)
				tmpCtx = context.WithValue(tmpCtx, consts.SESSION_ROLE, consts.SESSION_RESELLER)
				tmpCtx = context.WithValue(tmpCtx, consts.SESSION_CREATOR, siteConfig.Creator)

				var err error
				if expense, err = service.Dashboard().Expense(tmpCtx); err != nil {
					logger.Error(ctx, err)
				}
			}

			return expense != nil && expense.ToBeAllocatedQuota >= common.ConvQuotaUnitReverse(quota)
		}

		if siteConfig != nil {

			user.Rid = siteConfig.Rid

			if siteConfig.GrantQuota > 0 && canAllocate(siteConfig.GrantQuota) {
				user.Quota = siteConfig.GrantQuota
				if siteConfig.QuotaExpiresAt > 0 {
					user.QuotaExpiresAt = gtime.Now().Add(time.Duration(siteConfig.QuotaExpiresAt) * time.Minute).TimestampMilli()
				}
			}
		}

		// IP限制检查: 防止恶意邀请注册套取额度
		ipLimited := false
		registerIps := util.GetClientIpsFromCtx(ctx)

		if inviterUserId != 0 && siteConfig != nil {
			if service.Invite().CheckInviteIpLimit(ctx, registerIps, inviterUserId, siteConfig) {
				if siteConfig.InviteConfig.IpLimitAction == "block" {
					return errors.New("注册过于频繁, 请稍后再试")
				}
				ipLimited = true
			}
		}

		if inviterUserId != 0 && !ipLimited && siteConfig != nil && siteConfig.InviteConfig.GrantQuota > 0 && canAllocate(user.Quota+siteConfig.InviteConfig.GrantQuota) {
			user.Quota += siteConfig.InviteConfig.GrantQuota
		}

		if inviterUserId != 0 {
			user.InviterUserId = inviterUserId
		}

		uid, err := dao.User.Insert(ctx, user)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if _, err = dao.User.CreateAccount(ctx, &do.Account{
			Uid:               uid,
			UserId:            user.UserId,
			Account:           params.Account,
			Password:          crypto.EncryptPassword(params.Password + salt),
			Salt:              salt,
			Status:            1,
			Rid:               user.Rid,
			PasswordUpdatedAt: gtime.TimestampMilli(),
			Creator:           uid,
		}); err != nil {
			logger.Error(ctx, err)
			return err
		}

		_ = service.Common().DelCode(ctx, consts.SCENE_REGISTER, params.Account)

		if inviterUserId != 0 {
			now := gtime.TimestampMilli()
			rewardQuota := 0
			relationStatus := consts.INVITE_RELATION_STATUS_REGISTERED
			if ipLimited {
				relationStatus = consts.INVITE_RELATION_STATUS_INVALID
			} else if siteConfig != nil && siteConfig.InviteConfig.RewardQuota > 0 {
				rewardQuota = siteConfig.InviteConfig.RewardQuota
			}
			relation := &do.InviteRelation{Id: util.GenerateId(), InviteCode: inviteCode, InviterUserId: inviterUserId, InviteeUserId: user.UserId, Rid: inviterRid, Domain: params.Domain, Terminal: params.Terminal, Channel: params.Channel, Account: params.Account, Ip: strings.Join(registerIps, ", "), Ips: registerIps, Status: relationStatus, RewardQuota: rewardQuota, CreatedAt: now, UpdatedAt: now}
			if _, err = dao.InviteRelation.Insert(ctx, relation); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}

		if user.Quota != 0 {

			// 交易记录
			if _, err = dao.DealRecord.Insert(ctx, &do.DealRecord{
				UserId: user.UserId,
				Quota:  user.Quota,
				Type:   3,
				Status: 1,
				Rid:    user.Rid,
			}); err != nil {
				logger.Error(ctx, err)
				return err
			}

			if _, err = redis.HIncrBy(ctx, fmt.Sprintf(consts.API_USER_USAGE_KEY, user.UserId), consts.USER_QUOTA_FIELD, int64(user.Quota)); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}

		r := g.RequestFromCtx(ctx)
		r.SetCtxVar(consts.SESSION_USER_ID, user.UserId)
		r.SetCtxVar(consts.SESSION_RID, user.Rid)

		// 创建默认应用
		if _, err = service.App().Create(r.GetCtx(), model.AppCreateReq{
			Name:        "默认应用",
			IsCreateKey: true,
			Status:      1,
		}); err != nil {
			logger.Error(ctx, err)
		}

		// 发送欢迎邮件
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			if noticeTemplate, err := service.NoticeTemplate().GetNoticeTemplateByScene(ctx, consts.SCENE_NOTICE_REGISTER, []string{consts.NOTICE_CHANNEL_WEB, consts.NOTICE_CHANNEL_EMAIL}); err != nil {
				logger.Error(ctx, err)
			} else {

				if user, err := dao.User.FindById(ctx, user.Id); err != nil {
					logger.Error(ctx, err)
				} else {

					dialer := email.NewDefaultDialer()

					if user.Rid > 0 {

						isConfigEmail := false

						if siteConfig != nil && siteConfig.Host != "" {
							dialer = email.NewDialer(siteConfig.Host, siteConfig.Port, siteConfig.UserName, siteConfig.Password, siteConfig.FromName)
							isConfigEmail = true
						}

						if !isConfigEmail {
							siteConfigs := service.SiteConfig().GetSiteConfigsByRid(ctx, user.Rid)
							for _, siteConfig = range siteConfigs {
								if siteConfig != nil && siteConfig.Host != "" {
									dialer = email.NewDialer(siteConfig.Host, siteConfig.Port, siteConfig.UserName, siteConfig.Password, siteConfig.FromName)
									isConfigEmail = true
									break
								}
							}
						}

						if !isConfigEmail {
							logger.Infof(ctx, "sAuth Register 因代理商: %d, 所有站点未配置邮箱, 不发送欢迎邮件", user.Rid)
							return
						}

					} else {
						if siteConfig != nil && siteConfig.Host != "" {
							dialer = email.NewDialer(siteConfig.Host, siteConfig.Port, siteConfig.UserName, siteConfig.Password, siteConfig.FromName)
						} else {
							logger.Infof(ctx, "sAuth Register 因站点 %s 未配置邮箱, 默认使用系统配置邮箱", params.Domain)
						}
					}

					currencySymbol := "$"
					if siteConfig != nil && siteConfig.CurrencySymbol != "" {
						currencySymbol = siteConfig.CurrencySymbol
					}

					data := common.GetVariableData(ctx, user, nil, siteConfig, noticeTemplate.Variables)

					data["name"] = user.Name
					data["account"] = params.Account
					data["quota"] = fmt.Sprintf("%s%f", currencySymbol, common.ConvQuotaUnitReverse(user.Quota))
					data["quota_expires_at"] = "永久有效"
					if user.QuotaExpiresAt > 0 {
						data["quota_expires_at"] = util.FormatDateTime(user.QuotaExpiresAt)
					}

					if title, content, err := util.RenderTemplate(noticeTemplate.Title, noticeTemplate.Content, data); err != nil {
						logger.Error(ctx, err)
					} else {
						if err = email.SendMail(email.NewMessage([]string{user.Email}, title, content), dialer); err != nil {
							logger.Errorf(ctx, "sAuth Register user: %d, email: %s, SendMail %s error: %v", user.UserId, user.Email, title, err)
						}
					}
				}
			}
		}, nil); err != nil {
			logger.Error(ctx, err)
		}

	} else if params.Channel == consts.RESELLER_CHANNEL {

		salt := grand.Letters(8)
		id := util.GenerateId()

		reseller := &do.Reseller{
			Id:      id,
			UserId:  core.IncrResellerId(ctx),
			Name:    params.Account,
			Email:   params.Account,
			Groups:  groups,
			Status:  1,
			Creator: id,
		}

		if siteConfig != nil && siteConfig.GrantQuota > 0 && siteConfig.Rid == 0 {
			reseller.Quota = siteConfig.GrantQuota
			if siteConfig.QuotaExpiresAt > 0 {
				reseller.QuotaExpiresAt = gtime.Now().Add(time.Duration(siteConfig.QuotaExpiresAt) * time.Minute).TimestampMilli()
			}
		}

		uid, err := dao.Reseller.Insert(ctx, reseller)
		if err != nil {
			logger.Error(ctx, err)
			return err
		}

		if _, err = dao.Reseller.CreateAccount(ctx, &do.ResellerAccount{
			Uid:               uid,
			UserId:            reseller.UserId,
			Account:           params.Account,
			Password:          crypto.EncryptPassword(params.Password + salt),
			Salt:              salt,
			Status:            1,
			PasswordUpdatedAt: gtime.TimestampMilli(),
			Creator:           uid,
		}); err != nil {
			logger.Error(ctx, err)
			return err
		}

		_ = service.Common().DelCode(ctx, consts.SCENE_REGISTER, params.Account)

		if reseller.Quota != 0 {

			// 交易记录
			if _, err = dao.DealRecord.Insert(ctx, &do.DealRecord{
				UserId: reseller.UserId,
				Quota:  reseller.Quota,
				Type:   3,
				Status: 1,
				Rid:    reseller.UserId,
			}); err != nil {
				logger.Error(ctx, err)
				return err
			}

			if _, err = redis.HIncrBy(ctx, fmt.Sprintf(consts.API_RESELLER_USAGE_KEY, reseller.UserId), consts.RESELLER_QUOTA_FIELD, int64(reseller.Quota)); err != nil {
				logger.Error(ctx, err)
				return err
			}
		}

		// 发送欢迎邮件
		if err := grpool.AddWithRecover(gctx.NeverDone(ctx), func(ctx context.Context) {

			if noticeTemplate, err := service.NoticeTemplate().GetNoticeTemplateByScene(ctx, consts.SCENE_NOTICE_REGISTER, []string{consts.NOTICE_CHANNEL_WEB, consts.NOTICE_CHANNEL_EMAIL}); err != nil {
				logger.Error(ctx, err)
			} else {

				if reseller, err := dao.Reseller.FindById(ctx, reseller.Id); err != nil {
					logger.Error(ctx, err)
				} else {

					dialer := email.NewDefaultDialer()

					if siteConfig != nil && siteConfig.Host != "" {
						dialer = email.NewDialer(siteConfig.Host, siteConfig.Port, siteConfig.UserName, siteConfig.Password, siteConfig.FromName)
					} else {
						logger.Infof(ctx, "sAuth Register 因站点 %s 未配置邮箱, 默认使用系统配置邮箱", params.Domain)
					}

					currencySymbol := "$"
					if siteConfig != nil && siteConfig.CurrencySymbol != "" {
						currencySymbol = siteConfig.CurrencySymbol
					}

					data := common.GetVariableData(ctx, nil, reseller, siteConfig, noticeTemplate.Variables)

					data["name"] = reseller.Name
					data["account"] = params.Account
					data["quota"] = fmt.Sprintf("%s%f", currencySymbol, common.ConvQuotaUnitReverse(reseller.Quota))
					data["quota_expires_at"] = "永久有效"
					if reseller.QuotaExpiresAt > 0 {
						data["quota_expires_at"] = util.FormatDateTime(reseller.QuotaExpiresAt)
					}

					if title, content, err := util.RenderTemplate(noticeTemplate.Title, noticeTemplate.Content, data); err != nil {
						logger.Error(ctx, err)
					} else {
						if err = email.SendMail(email.NewMessage([]string{reseller.Email}, title, content), dialer); err != nil {
							logger.Errorf(ctx, "sAuth Register reseller: %d, email: %s, SendMail %s error: %v", reseller.UserId, reseller.Email, title, err)
						}
					}
				}
			}
		}, nil); err != nil {
			logger.Error(ctx, err)
		}
	}

	return nil
}

// 登录
func (s *sAuth) Login(ctx context.Context, params model.LoginReq) (res *model.LoginRes, err error) {

	defer func() {
		if err != nil {
			if val, _ := redis.Incr(ctx, fmt.Sprintf(consts.LOCK_LOGIN, params.Account)); val == 1 {
				_, _ = redis.Expire(ctx, fmt.Sprintf(consts.LOCK_LOGIN, params.Account), 30*60) // 锁定30分钟
			}
		} else {
			_, _ = redis.Del(ctx, fmt.Sprintf(consts.LOCK_LOGIN, params.Account))
		}
	}()

	if val, err := redis.GetInt(ctx, fmt.Sprintf(consts.LOCK_LOGIN, params.Account)); err == nil && val >= 5 {
		return nil, errors.New("登录失败次数过多, 请稍后再试")
	}

	if params.Method == consts.METHOD_CODE {

		// 验证验证码是否正确
		if !service.Common().VerifyCode(ctx, consts.SCENE_LOGIN, params.Account, params.Code) {
			return nil, errors.New("验证码填写错误")
		}

		if params.Channel == consts.USER_CHANNEL && !config.Cfg.UserLoginRegister.EmailLogin {
			return nil, errors.New("未开启邮箱登录, 请联系管理员")
		}

		if params.Channel == consts.RESELLER_CHANNEL && !config.Cfg.ResellerLoginRegister.EmailLogin {
			return nil, errors.New("未开启邮箱登录, 请联系管理员")
		}

		if params.Channel == consts.ADMIN_CHANNEL && !config.Cfg.AdminLogin.EmailLogin {
			return nil, errors.New("未开启邮箱登录, 请联系作者")
		}

	} else {
		if params.Channel == consts.USER_CHANNEL && !config.Cfg.UserLoginRegister.AccountLogin {
			return nil, errors.New("未开启账密登录, 请联系管理员")
		}

		if params.Channel == consts.RESELLER_CHANNEL && !config.Cfg.ResellerLoginRegister.AccountLogin {
			return nil, errors.New("未开启账密登录, 请联系管理员")
		}

		if params.Channel == consts.ADMIN_CHANNEL && !config.Cfg.AdminLogin.AccountLogin {
			return nil, errors.New("未开启账密登录, 请联系作者")
		}
	}

	r := g.RequestFromCtx(ctx)
	ip := util.GetClientIp(r)
	token := ""
	needChangePassword := false
	needTwoFactor := false
	needBindTwoFactor := false
	isTwoFactorOpen := common.IsTwoFactorOpen(params.Channel)

	if params.Channel == consts.USER_CHANNEL {

		account, err := dao.User.FindAccount(ctx, params.Account)

		if params.Method == consts.METHOD_ACCOUNT {

			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return nil, errors.New("账号或密码不正确")
				}
				logger.Error(ctx, err)
				return nil, err
			}

			if !crypto.VerifyPassword(account.Password, params.Password+account.Salt) {
				return nil, errors.New("账号或密码不正确")
			}

			if account.Status == 2 {
				return nil, errors.New("账号已被禁用")
			}

		} else if params.Method == consts.METHOD_CODE {

			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {

					if err = s.Register(ctx, model.RegisterReq{
						Account:    params.Account,
						Password:   grand.Letters(8),
						Terminal:   params.Terminal,
						Channel:    params.Channel,
						Code:       params.Code,
						Domain:     params.Domain,
						Path:       params.Path,
						InviteCode: params.InviteCode,
					}, consts.SCENE_LOGIN); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

					if account, err = dao.User.FindAccount(ctx, params.Account); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

				} else {
					logger.Error(ctx, err)
					return nil, err
				}

			} else if account.Status == 2 {
				return nil, errors.New("账号已被禁用")
			}

		} else {
			return nil, errors.New("账号或密码不正确")
		}

		user, err := dao.User.FindOne(ctx, bson.M{"_id": account.Uid, "status": 1})
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return nil, errors.New("用户不存在或已被禁用")
			}
			logger.Error(ctx, err)
			return nil, err
		}

		if params.Method == consts.METHOD_CODE && !service.Common().VerifyCodeRid(ctx, consts.SCENE_LOGIN, params.Account, params.Code, user.Rid) {
			return nil, errors.New("验证码填写错误")
		}

		if user.ExpiresAt != 0 && user.ExpiresAt < gtime.TimestampMilli() {
			return nil, errors.New("账号已过期")
		}

		r.SetCtxVar("uid", user.Id)

		// 记录登录IP和登录时间
		if err = dao.Account.UpdateById(r.GetCtx(), account.Id, bson.M{
			"login_ip":     ip,
			"login_time":   gtime.TimestampMilli(),
			"login_domain": params.Domain,
		}); err != nil {
			logger.Error(ctx, err)
		}

		// 首次登录激活邀请关系并创建注册奖励
		if user.InviterUserId != 0 {
			service.Invite().ActivateInviteRelation(ctx, user.UserId)
		}

		passwordExpireAt := common.PasswordExpireAt(account.PasswordUpdatedAt, user.CreatedAt, config.Cfg.UserLoginRegister.PasswordExpireDays)

		// 已绑定需先验证动态码, 未绑定需先完成修改密码再绑定
		if isTwoFactorOpen {
			needTwoFactor = account.TwoFactorSecret != ""
			needBindTwoFactor = account.TwoFactorSecret == ""
		}

		if token, err = s.GenUserToken(ctx, &model.User{
			Id:                 user.Id,
			UserId:             user.UserId,
			Name:               user.Name,
			Avatar:             user.Avatar,
			Email:              user.Email,
			Phone:              user.Phone,
			Quota:              common.ConvQuotaUnitReverse(user.Quota),
			UsedQuota:          common.ConvQuotaUnitReverse(user.UsedQuota),
			Groups:             user.Groups,
			Rid:                user.Rid,
			Account:            account.Account,
			NeedChangePassword: account.NeedChangePassword,
			PasswordExpireAt:   passwordExpireAt,
			NeedTwoFactor:      needTwoFactor,
			NeedBindTwoFactor:  needBindTwoFactor,
			IsCodeLogin:        params.Method == consts.METHOD_CODE,
			CreatedAt:          util.FormatDateTime(user.CreatedAt),
			ExpiresAt:          util.FormatDateTime(user.ExpiresAt),
			UpdatedAt:          util.FormatDateTime(user.UpdatedAt),
		}, true); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		needChangePassword = account.NeedChangePassword || common.IsPasswordExpired(passwordExpireAt)

	} else if params.Channel == consts.RESELLER_CHANNEL {

		accountInfo, err := dao.Reseller.FindAccount(ctx, params.Account)

		if params.Method == consts.METHOD_ACCOUNT {

			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return nil, errors.New("账号或密码不正确")
				}
				logger.Error(ctx, err)
				return nil, err
			}

			if !crypto.VerifyPassword(accountInfo.Password, params.Password+accountInfo.Salt) {
				return nil, errors.New("账号或密码不正确")
			}

			if accountInfo.Status == 2 {
				return nil, errors.New("账号已被禁用")
			}

		} else if params.Method == consts.METHOD_CODE {

			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {

					if err = s.Register(ctx, model.RegisterReq{
						Account:  params.Account,
						Password: grand.Letters(8),
						Terminal: params.Terminal,
						Channel:  params.Channel,
						Code:     params.Code,
						Domain:   params.Domain,
					}, consts.SCENE_LOGIN); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

					if accountInfo, err = dao.Reseller.FindAccount(ctx, params.Account); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

				} else {
					logger.Error(ctx, err)
					return nil, err
				}

			} else if accountInfo.Status == 2 {
				return nil, errors.New("账号已被禁用")
			} else if !service.Common().VerifyCodeRid(ctx, consts.SCENE_LOGIN, params.Account, params.Code, accountInfo.UserId) {
				return nil, errors.New("验证码填写错误")
			}

		} else {
			return nil, errors.New("账号或密码不正确")
		}

		reseller, err := dao.Reseller.FindOne(ctx, bson.M{"_id": accountInfo.Uid, "status": 1})
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return nil, errors.New("用户不存在或已被禁用")
			}
			logger.Error(ctx, err)
			return nil, err
		}

		r.SetCtxVar("uid", reseller.Id)

		// 记录登录IP和时间
		if err = dao.ResellerAccount.UpdateById(r.GetCtx(), accountInfo.Id, bson.M{
			"login_ip":     ip,
			"login_time":   gtime.TimestampMilli(),
			"login_domain": params.Domain,
		}); err != nil {
			logger.Error(ctx, err)
		}

		passwordExpireAt := common.PasswordExpireAt(accountInfo.PasswordUpdatedAt, reseller.CreatedAt, config.Cfg.ResellerLoginRegister.PasswordExpireDays)

		// 已绑定需先验证动态码, 未绑定需先完成修改密码再绑定
		if isTwoFactorOpen {
			needTwoFactor = accountInfo.TwoFactorSecret != ""
			needBindTwoFactor = accountInfo.TwoFactorSecret == ""
		}

		if token, err = s.GenResellerToken(ctx, &model.Reseller{
			Id:                 reseller.Id,
			UserId:             reseller.UserId,
			Name:               reseller.Name,
			Avatar:             reseller.Avatar,
			Email:              reseller.Email,
			Phone:              reseller.Phone,
			Quota:              common.ConvQuotaUnitReverse(reseller.Quota),
			UsedQuota:          common.ConvQuotaUnitReverse(reseller.UsedQuota),
			Groups:             reseller.Groups,
			Account:            accountInfo.Account,
			NeedChangePassword: accountInfo.NeedChangePassword,
			PasswordExpireAt:   passwordExpireAt,
			NeedTwoFactor:      needTwoFactor,
			NeedBindTwoFactor:  needBindTwoFactor,
			IsCodeLogin:        params.Method == consts.METHOD_CODE,
			CreatedAt:          util.FormatDateTime(reseller.CreatedAt),
			UpdatedAt:          util.FormatDateTime(reseller.UpdatedAt),
		}, true); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		needChangePassword = accountInfo.NeedChangePassword || common.IsPasswordExpired(passwordExpireAt)

	} else if params.Channel == consts.ADMIN_CHANNEL {

		if config.Cfg.AdminLogin.Path != "" && gstr.TrimLeftStr(params.Path, "/") != config.Cfg.AdminLogin.Path {
			return nil, errors.New("账号或密码不正确")
		}

		if params.Method == consts.METHOD_CODE && !service.Common().VerifyCodeRid(ctx, consts.SCENE_LOGIN, params.Account, params.Code, 0) {
			return nil, errors.New("验证码填写错误")
		}

		admin, err := dao.SysAdmin.FindOne(ctx, bson.M{
			"$or": bson.A{
				bson.M{"account": params.Account},
				bson.M{"email": params.Account},
			},
		})
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {

				count, err := dao.SysAdmin.EstimatedDocumentCount(ctx)
				if err != nil {
					logger.Error(ctx, err)
					return nil, err
				}

				// 首次登录自动创建账号
				if count == 0 {

					if err = service.SysAdmin().Create(ctx, model.SysAdminCreateReq{
						Name:     params.Account,
						Account:  params.Account,
						Password: params.Password,
						Status:   1,
					}); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

					if admin, err = dao.SysAdmin.FindOne(ctx, bson.M{"account": params.Account}); err != nil {
						logger.Error(ctx, err)
						return nil, err
					}

				} else {
					return nil, errors.New("账号或密码不正确")
				}

			} else {
				logger.Error(ctx, err)
				return nil, err
			}
		}

		if params.Method == consts.METHOD_ACCOUNT && !crypto.VerifyPassword(admin.Password, params.Password+admin.Salt) {
			return nil, errors.New("账号或密码不正确")
		}

		if admin.Status == 2 {
			return nil, errors.New("账号已被禁用")
		}

		r.SetCtxVar("uid", admin.Id)

		// 记录登录IP和登录时间
		if err = dao.SysAdmin.UpdateById(r.GetCtx(), admin.Id, bson.M{
			"login_ip":     ip,
			"login_time":   gtime.TimestampMilli(),
			"login_domain": params.Domain,
		}); err != nil {
			logger.Error(ctx, err)
		}

		passwordExpireAt := common.PasswordExpireAt(admin.PasswordUpdatedAt, admin.CreatedAt, config.Cfg.AdminLogin.PasswordExpireDays)

		// 已绑定需先验证动态码, 未绑定需先完成修改密码再绑定
		if isTwoFactorOpen {
			needTwoFactor = admin.TwoFactorSecret != ""
			needBindTwoFactor = admin.TwoFactorSecret == ""
		}

		if token, err = s.GenAdminToken(ctx, &model.SysAdmin{
			Id:                 admin.Id,
			UserId:             admin.UserId,
			Name:               admin.Name,
			Avatar:             admin.Avatar,
			Email:              admin.Email,
			Phone:              admin.Phone,
			Account:            admin.Account,
			Remark:             admin.Remark,
			Status:             admin.Status,
			NeedChangePassword: admin.NeedChangePassword,
			PasswordExpireAt:   passwordExpireAt,
			NeedTwoFactor:      needTwoFactor,
			NeedBindTwoFactor:  needBindTwoFactor,
			IsCodeLogin:        params.Method == consts.METHOD_CODE,
			CreatedAt:          admin.CreatedAt,
			UpdatedAt:          admin.UpdatedAt,
		}, true); err != nil {
			logger.Error(ctx, err)
			return nil, err
		}

		needChangePassword = admin.NeedChangePassword || common.IsPasswordExpired(passwordExpireAt)
	}

	time.Sleep(time.Duration(grand.N(150, 220)) * time.Millisecond)

	loginRes := &model.LoginRes{
		Type:               "Bearer",
		Token:              token,
		ExpiresIn:          config.Cfg.UserLoginRegister.SessionExpire,
		NeedChangePassword: needChangePassword,
		SkipOldPassword:    params.Method == consts.METHOD_CODE && needChangePassword,
		NeedTwoFactor:      needTwoFactor,
		NeedBindTwoFactor:  needBindTwoFactor,
		TwoFactorForce:     common.IsTwoFactorForce(params.Channel),
	}

	if params.Channel == consts.ADMIN_CHANNEL {
		loginRes.ExpiresIn = config.Cfg.AdminLogin.SessionExpire
	} else if params.Channel == consts.RESELLER_CHANNEL {
		loginRes.ExpiresIn = config.Cfg.ResellerLoginRegister.SessionExpire
	}

	return loginRes, nil
}

// 退出登录
func (s *sAuth) Logout(ctx context.Context) error {

	token := g.RequestFromCtx(ctx).GetHeader("Authorization")
	token = strings.TrimSpace(strings.TrimPrefix(token, "Bearer"))

	return s.RemoveSession(ctx, token)
}

// 清除指定Token的会话
func (s *sAuth) RemoveSession(ctx context.Context, token string) error {

	if token == "" {
		return nil
	}

	key := fmt.Sprintf(consts.USER_SESSION, token)

	if gstr.HasPrefix(token, consts.RESELLER_TOKEN_PREFIX) {
		key = fmt.Sprintf(consts.RESELLER_SESSION, token)
	} else if gstr.HasPrefix(token, consts.ADMIN_TOKEN_PREFIX) {
		key = fmt.Sprintf(consts.ADMIN_SESSION, token)
	}

	if _, err := redis.Del(ctx, key); err != nil {
		logger.Error(ctx, err)
		return err
	}

	if _, err := s.tokenCache.Remove(ctx, key); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

// 找回密码
func (s *sAuth) Forget(ctx context.Context, params model.ForgetReq) error {

	// 验证验证码是否正确
	if !service.Common().VerifyCode(ctx, consts.SCENE_FORGET_PASSWORD, params.Account, params.Code) {
		return errors.New("验证码填写错误")
	}

	if params.Channel == consts.USER_CHANNEL {

		if !config.Cfg.UserLoginRegister.EmailRetrieve {
			return errors.New("未开启找回密码, 请联系管理员")
		}

		account, err := dao.User.FindAccount(ctx, params.Account)
		if err != nil || account.Id == "" {
			return errors.New(params.Account + " 账号不存在")
		}

		user, err := dao.User.FindUserByUserId(ctx, account.UserId)
		if err != nil {
			logger.Error(ctx, err)
			return errors.New(params.Account + " 账号不存在")
		}

		if !service.Common().VerifyCodeRid(ctx, consts.SCENE_FORGET_PASSWORD, params.Account, params.Code, user.Rid) {
			return errors.New("验证码填写错误")
		}

		if err = dao.User.ChangePasswordByUserId(ctx, account.UserId, params.Password); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		// 用户自行设置的新密码, 清除强制修改密码标记
		if err = dao.Account.UpdateMany(ctx, bson.M{"user_id": account.UserId}, bson.M{
			"need_change_password": false,
		}); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		if err = s.RemoveUserSessions(ctx, account.UserId); err != nil {
			logger.Error(ctx, err)
		}
	}

	if params.Channel == consts.RESELLER_CHANNEL {

		if !config.Cfg.ResellerLoginRegister.EmailRetrieve {
			return errors.New("未开启找回密码, 请联系管理员")
		}

		account, err := dao.Reseller.FindAccount(ctx, params.Account)
		if err != nil || account.Id == "" {
			return errors.New(params.Account + " 账号不存在")
		}

		if !service.Common().VerifyCodeRid(ctx, consts.SCENE_FORGET_PASSWORD, params.Account, params.Code, account.UserId) {
			return errors.New("验证码填写错误")
		}

		if err = dao.Reseller.ChangePasswordByUserId(ctx, account.UserId, params.Password); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		// 代理商自行设置的新密码, 清除强制修改密码标记
		if err = dao.ResellerAccount.UpdateMany(ctx, bson.M{"user_id": account.UserId}, bson.M{
			"need_change_password": false,
		}); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		if err = s.RemoveResellerSessions(ctx, account.UserId); err != nil {
			logger.Error(ctx, err)
		}
	}

	if params.Channel == consts.ADMIN_CHANNEL {

		if !config.Cfg.AdminLogin.EmailRetrieve {
			return errors.New("未开启找回密码, 请联系作者")
		}

		if !service.Common().VerifyCodeRid(ctx, consts.SCENE_FORGET_PASSWORD, params.Account, params.Code, 0) {
			return errors.New("验证码填写错误")
		}

		admin, err := dao.SysAdmin.FindOne(ctx, bson.M{"email": params.Account})
		if err != nil {
			return errors.New(params.Account + " 账号不存在")
		}

		if err = dao.SysAdmin.ChangePassword(ctx, admin.Id, params.Password); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		// 管理员自行设置的新密码, 清除强制修改密码标记
		if err = dao.SysAdmin.UpdateById(ctx, admin.Id, bson.M{
			"need_change_password": false,
		}); err != nil {
			logger.Error(ctx, err)
			return errors.New("找回密码失败")
		}

		if err = s.RemoveAdminSessions(ctx, admin.Id); err != nil {
			logger.Error(ctx, err)
		}
	}

	_ = service.Common().DelCode(ctx, consts.SCENE_FORGET_PASSWORD, params.Account)
	_, _ = redis.Del(ctx, fmt.Sprintf(consts.LOCK_LOGIN, params.Account))

	return nil
}

// 生成用户Token
func (s *sAuth) GenUserToken(ctx context.Context, user *model.User, isSaveSession bool) (token string, err error) {

	token = util.NewKey(consts.USER_TOKEN_PREFIX, 32, gconv.String(user.UserId))
	sessionExpire := twoFactorSessionExpire(config.Cfg.UserLoginRegister.SessionExpire, user.NeedTwoFactor || user.NeedBindTwoFactor)

	if isSaveSession {

		if err = redis.SetEX(ctx, fmt.Sprintf(consts.USER_SESSION, token), gjson.MustEncodeString(user), sessionExpire); err != nil {
			logger.Errorf(ctx, "GenUserToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}

		if err = saveSessionToken(ctx, fmt.Sprintf(consts.USER_SESSION_TOKENS, user.UserId), token, sessionExpire); err != nil {
			logger.Errorf(ctx, "GenUserToken userId: %d, error: %v", user.UserId, err)
			return
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.USER_SESSION, token), user, sessionCacheTTL(sessionExpire)); err != nil {
			logger.Errorf(ctx, "GenUserToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}
	}

	return token, err
}

// 根据Token获取用户信息
func (s *sAuth) GetUserByToken(ctx context.Context, token string) (*model.User, error) {

	if tokenCache := s.tokenCache.GetVal(ctx, fmt.Sprintf(consts.USER_SESSION, token)); tokenCache != nil {
		user := tokenCache.(*model.User)
		if err := checkUserExpired(user); err != nil {
			return nil, err
		}
		return user, nil
	}

	reply, err := redis.Get(ctx, fmt.Sprintf(consts.USER_SESSION, token))
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if reply == nil || reply.IsNil() {
		return nil, errors.New("session is nil")
	}

	user := new(model.User)
	if err = reply.Struct(&user); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.USER_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.USER_SESSION, token), user, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "GetUserByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		}
	}

	if err := checkUserExpired(user); err != nil {
		return nil, err
	}

	return user, nil
}

func checkUserExpired(user *model.User) error {
	if user == nil || user.ExpiresAt == "" {
		return nil
	}
	expireTime := gtime.NewFromStr(user.ExpiresAt)
	if expireTime != nil && expireTime.TimestampMilli() < gtime.TimestampMilli() {
		return errors.New("账号已过期")
	}
	return nil
}

// 根据Token更新用户信息
func (s *sAuth) UpdateUserByToken(ctx context.Context, token string, user *model.User) error {

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.USER_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = redis.SetEX(ctx, fmt.Sprintf(consts.USER_SESSION, token), gjson.MustEncodeString(user), ttl); err != nil {
			logger.Errorf(ctx, "UpdateUserByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.USER_SESSION, token), user, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "UpdateUserByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}
	}

	return nil
}

// 生成代理商Token
func (s *sAuth) GenResellerToken(ctx context.Context, reseller *model.Reseller, isSaveSession bool) (token string, err error) {

	token = util.NewKey(consts.RESELLER_TOKEN_PREFIX, 32, gconv.String(reseller.UserId))
	sessionExpire := twoFactorSessionExpire(config.Cfg.ResellerLoginRegister.SessionExpire, reseller.NeedTwoFactor || reseller.NeedBindTwoFactor)

	if isSaveSession {

		if err = redis.SetEX(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), gjson.MustEncodeString(reseller), sessionExpire); err != nil {
			logger.Errorf(ctx, "GenResellerToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}

		if err = saveSessionToken(ctx, fmt.Sprintf(consts.RESELLER_SESSION_TOKENS, reseller.UserId), token, sessionExpire); err != nil {
			logger.Errorf(ctx, "GenResellerToken userId: %d, error: %v", reseller.UserId, err)
			return
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), reseller, sessionCacheTTL(sessionExpire)); err != nil {
			logger.Errorf(ctx, "GenResellerToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}
	}

	return token, err
}

// 根据Token获取代理商信息
func (s *sAuth) GetResellerByToken(ctx context.Context, token string) (*model.Reseller, error) {

	if tokenCache := s.tokenCache.GetVal(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token)); tokenCache != nil {
		return tokenCache.(*model.Reseller), nil
	}

	reply, err := redis.Get(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token))
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if reply == nil || reply.IsNil() {
		return nil, errors.New("session is nil")
	}

	reseller := new(model.Reseller)
	if err = reply.Struct(&reseller); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), reseller, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "GetResellerByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		}
	}

	return reseller, nil
}

// 根据Token更新代理商信息
func (s *sAuth) UpdateResellerByToken(ctx context.Context, token string, reseller *model.Reseller) error {

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = redis.SetEX(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), gjson.MustEncodeString(reseller), ttl); err != nil {
			logger.Errorf(ctx, "UpdateResellerByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), reseller, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "UpdateResellerByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}
	}

	return nil
}

// 生成管理员Token
func (s *sAuth) GenAdminToken(ctx context.Context, admin *model.SysAdmin, isSaveSession bool) (token string, err error) {

	token = util.NewKey(consts.ADMIN_TOKEN_PREFIX, 32, admin.Id)
	sessionExpire := twoFactorSessionExpire(config.Cfg.AdminLogin.SessionExpire, admin.NeedTwoFactor || admin.NeedBindTwoFactor)

	if isSaveSession {

		if err = redis.SetEX(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), gjson.MustEncodeString(admin), sessionExpire); err != nil {
			logger.Errorf(ctx, "GenAdminToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}

		if err = saveSessionToken(ctx, fmt.Sprintf(consts.ADMIN_SESSION_TOKENS, admin.Id), token, sessionExpire); err != nil {
			logger.Errorf(ctx, "GenAdminToken id: %s, error: %v", admin.Id, err)
			return
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), admin, sessionCacheTTL(sessionExpire)); err != nil {
			logger.Errorf(ctx, "GenAdminToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return
		}
	}

	return token, err
}

// 根据Token获取管理员信息
func (s *sAuth) GetAdminByToken(ctx context.Context, token string) (*model.SysAdmin, error) {

	if tokenCache := s.tokenCache.GetVal(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token)); tokenCache != nil {
		return tokenCache.(*model.SysAdmin), nil
	}

	reply, err := redis.Get(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token))
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if reply == nil || reply.IsNil() {
		return nil, errors.New("session is nil")
	}

	admin := new(model.SysAdmin)
	if err = reply.Struct(&admin); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), admin, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "GetAdminByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		}
	}

	return admin, nil
}

// 根据Token更新管理员信息
func (s *sAuth) UpdateAdminByToken(ctx context.Context, token string, admin *model.SysAdmin) error {

	if ttl, err := redis.TTL(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token)); err != nil {
		logger.Error(ctx, err)
	} else {
		if err = redis.SetEX(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), gjson.MustEncodeString(admin), ttl); err != nil {
			logger.Errorf(ctx, "UpdateAdminByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}

		if err = s.tokenCache.Set(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), admin, sessionCacheTTL(ttl)); err != nil {
			logger.Errorf(ctx, "UpdateAdminByToken token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
			return err
		}
	}

	return nil
}

// 完成二步认证后续期用户会话, 恢复为正常的会话过期时间
func (s *sAuth) RenewUserSession(ctx context.Context, token string, user *model.User) error {

	sessionExpire := int64(config.Cfg.UserLoginRegister.SessionExpire)

	if err := redis.SetEX(ctx, fmt.Sprintf(consts.USER_SESSION, token), gjson.MustEncodeString(user), sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewUserSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	if err := saveSessionToken(ctx, fmt.Sprintf(consts.USER_SESSION_TOKENS, user.UserId), token, sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewUserSession userId: %d, error: %v", user.UserId, err)
		return err
	}

	if err := s.tokenCache.Set(ctx, fmt.Sprintf(consts.USER_SESSION, token), user, sessionCacheTTL(sessionExpire)); err != nil {
		logger.Errorf(ctx, "RenewUserSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	return nil
}

// 完成二步认证后续期代理商会话, 恢复为正常的会话过期时间
func (s *sAuth) RenewResellerSession(ctx context.Context, token string, reseller *model.Reseller) error {

	sessionExpire := int64(config.Cfg.ResellerLoginRegister.SessionExpire)

	if err := redis.SetEX(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), gjson.MustEncodeString(reseller), sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewResellerSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	if err := saveSessionToken(ctx, fmt.Sprintf(consts.RESELLER_SESSION_TOKENS, reseller.UserId), token, sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewResellerSession userId: %d, error: %v", reseller.UserId, err)
		return err
	}

	if err := s.tokenCache.Set(ctx, fmt.Sprintf(consts.RESELLER_SESSION, token), reseller, sessionCacheTTL(sessionExpire)); err != nil {
		logger.Errorf(ctx, "RenewResellerSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	return nil
}

// 完成二步认证后续期管理员会话, 恢复为正常的会话过期时间
func (s *sAuth) RenewAdminSession(ctx context.Context, token string, admin *model.SysAdmin) error {

	sessionExpire := int64(config.Cfg.AdminLogin.SessionExpire)

	if err := redis.SetEX(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), gjson.MustEncodeString(admin), sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewAdminSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	if err := saveSessionToken(ctx, fmt.Sprintf(consts.ADMIN_SESSION_TOKENS, admin.Id), token, sessionExpire); err != nil {
		logger.Errorf(ctx, "RenewAdminSession id: %s, error: %v", admin.Id, err)
		return err
	}

	if err := s.tokenCache.Set(ctx, fmt.Sprintf(consts.ADMIN_SESSION, token), admin, sessionCacheTTL(sessionExpire)); err != nil {
		logger.Errorf(ctx, "RenewAdminSession token: %s, error: %v", mask.Key(token), mask.Secret(err.Error(), token))
		return err
	}

	return nil
}

// 清除用户的全部会话
func (s *sAuth) RemoveUserSessions(ctx context.Context, userId int, exceptToken ...string) error {
	return s.removeSessions(ctx, fmt.Sprintf(consts.USER_SESSION_TOKENS, userId), consts.USER_SESSION, exceptToken...)
}

// 清除代理商的全部会话
func (s *sAuth) RemoveResellerSessions(ctx context.Context, userId int, exceptToken ...string) error {
	return s.removeSessions(ctx, fmt.Sprintf(consts.RESELLER_SESSION_TOKENS, userId), consts.RESELLER_SESSION, exceptToken...)
}

// 清除管理员的全部会话
func (s *sAuth) RemoveAdminSessions(ctx context.Context, id string, exceptToken ...string) error {
	return s.removeSessions(ctx, fmt.Sprintf(consts.ADMIN_SESSION_TOKENS, id), consts.ADMIN_SESSION, exceptToken...)
}

func (s *sAuth) removeSessions(ctx context.Context, tokensKey, sessionKey string, exceptToken ...string) error {

	tokens, err := redis.ZRange(ctx, tokensKey, 0, -1)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	for _, token := range tokens {

		if len(exceptToken) > 0 && token == exceptToken[0] {
			continue
		}

		key := fmt.Sprintf(sessionKey, token)

		if _, err = redis.Del(ctx, key); err != nil {
			logger.Error(ctx, err)
			return err
		}

		if _, err = s.tokenCache.Remove(ctx, key); err != nil {
			logger.Error(ctx, err)
		}

		if _, err = redis.ZRem(ctx, tokensKey, token); err != nil {
			logger.Error(ctx, err)
		}
	}

	return nil
}

// 记录账号名下的会话Token, 用于后续按账号清除会话
func saveSessionToken(ctx context.Context, tokensKey, token string, expire int64) error {

	now := gtime.Timestamp()

	// 清理已过期的Token
	if _, err := redis.ZRemRangeByScore(ctx, tokensKey, "-inf", gconv.String(now)); err != nil {
		return err
	}

	if _, err := redis.ZAdd(ctx, tokensKey, now+expire, token); err != nil {
		return err
	}

	// 只延长不缩短, 避免待完成二步认证的短期会话缩短了账号下其它正常会话记录的有效期
	if ttl, err := redis.TTL(ctx, tokensKey); err == nil && ttl >= expire {
		return nil
	}

	if _, err := redis.Expire(ctx, tokensKey, expire); err != nil {
		return err
	}

	return nil
}

// 会话在本地缓存的最长时间, 超过后回源Redis, 保证会话被清除后其它实例最迟在该时间内失效
const sessionCacheMaxTTL = time.Minute

func sessionCacheTTL[T int | int64](seconds T) time.Duration {

	ttl := time.Duration(seconds) * time.Second
	if ttl > sessionCacheMaxTTL {
		return sessionCacheMaxTTL
	}

	return ttl
}

// 待完成二步认证的会话使用较短的过期时间, 完成认证后再恢复为正常的会话过期时间
func twoFactorSessionExpire(sessionExpire int, isPending bool) int64 {

	if isPending && sessionExpire > consts.TWO_FACTOR_SESSION_EXPIRE {
		return consts.TWO_FACTOR_SESSION_EXPIRE
	}

	return int64(sessionExpire)
}
