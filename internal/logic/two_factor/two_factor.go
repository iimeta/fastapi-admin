package two_factor

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/crypto"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
)

type sTwoFactor struct{}

func init() {
	service.RegisterTwoFactor(New())
}

func New() service.ITwoFactor {
	return &sTwoFactor{}
}

// 二步认证信息
func (s *sTwoFactor) Info(ctx context.Context) (*model.TwoFactorInfoRes, error) {

	role := service.Session().GetRole(ctx)

	secret, bindAt, err := s.getSecret(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	res := &model.TwoFactorInfoRes{
		Open:    common.IsTwoFactorOpen(role),
		Force:   common.IsTwoFactorForce(role),
		IsBind:  secret != "",
		Account: s.getAccount(ctx),
	}

	if secret != "" {
		res.BindAt = util.FormatDateTime(bindAt)
	}

	return res, nil
}

// 二步认证生成密钥
func (s *sTwoFactor) Secret(ctx context.Context) (*model.TwoFactorSecretRes, error) {

	secret, err := crypto.GenTotpSecret()
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	// 待绑定的密钥暂存在Redis, 确认绑定时校验动态码后再落库, 避免请求方自行指定密钥
	if err = redis.SetEX(ctx, s.secretKey(ctx), secret, consts.TWO_FACTOR_SECRET_EXPIRE); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	return &model.TwoFactorSecretRes{
		Secret: secret,
		Url:    crypto.TotpUrl(s.getIssuer(ctx), s.getAccount(ctx), secret),
	}, nil
}

// 二步认证绑定
func (s *sTwoFactor) Bind(ctx context.Context, params model.TwoFactorBindReq) (err error) {

	if err = s.acquireAttempt(ctx); err != nil {
		return err
	}

	defer func() {
		s.recordResult(ctx, err)
	}()

	oldSecret, _, err := s.getSecret(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	// 已绑定时为换绑, 需先校验原密钥动态码
	if oldSecret != "" {

		if params.OldCode == "" {
			return errors.New("请输入原验证器的动态码")
		}

		if !s.verify(ctx, oldSecret, params.OldCode) {
			return errors.New("原验证器的动态码不正确")
		}
	}

	reply, err := redis.Get(ctx, s.secretKey(ctx))
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if reply == nil || reply.IsNil() || reply.String() == "" {
		return errors.New("二维码已过期, 请刷新后重新扫码")
	}

	secret := reply.String()

	if !s.verify(ctx, secret, params.Code) {
		return errors.New("动态码不正确")
	}

	if err = s.changeSecret(ctx, secret); err != nil {
		logger.Error(ctx, err)
		return errors.New("绑定失败")
	}

	_, _ = redis.Del(ctx, s.secretKey(ctx))

	return s.complete(ctx)
}

// 二步认证验证
func (s *sTwoFactor) Verify(ctx context.Context, params model.TwoFactorVerifyReq) (err error) {

	if err = s.acquireAttempt(ctx); err != nil {
		return err
	}

	defer func() {
		s.recordResult(ctx, err)
	}()

	secret, _, err := s.getSecret(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if secret == "" {
		return errors.New("未绑定二步认证")
	}

	if !s.verify(ctx, secret, params.Code) {
		return errors.New("动态码不正确")
	}

	return s.complete(ctx)
}

// 二步认证跳过绑定
func (s *sTwoFactor) Skip(ctx context.Context) error {

	if common.IsTwoFactorForce(service.Session().GetRole(ctx)) {
		return errors.New("已开启强制绑定二步认证, 无法跳过")
	}

	secret, _, err := s.getSecret(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	// 已绑定的需验证动态码, 不允许跳过
	if secret != "" {
		return errors.New("已绑定二步认证, 请输入动态码")
	}

	return s.complete(ctx)
}

// 二步认证解绑
func (s *sTwoFactor) Unbind(ctx context.Context, params model.TwoFactorUnbindReq) (err error) {

	if common.IsTwoFactorForce(service.Session().GetRole(ctx)) {
		return errors.New("已开启强制绑定二步认证, 仅支持换绑")
	}

	if err = s.acquireAttempt(ctx); err != nil {
		return err
	}

	defer func() {
		s.recordResult(ctx, err)
	}()

	secret, _, err := s.getSecret(ctx)
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	if secret == "" {
		return errors.New("未绑定二步认证")
	}

	if !s.verify(ctx, secret, params.Code) {
		return errors.New("动态码不正确")
	}

	if err = s.changeSecret(ctx, ""); err != nil {
		logger.Error(ctx, err)
		return errors.New("解绑失败")
	}

	return nil
}

// 校验动态码, 同一时间窗口的动态码只能使用一次
func (s *sTwoFactor) verify(ctx context.Context, secret, code string) bool {

	counter, ok := crypto.VerifyTotp(secret, code)
	if !ok {
		return false
	}

	ex := int64(consts.TWO_FACTOR_SECRET_EXPIRE)

	reply, err := redis.Set(ctx, fmt.Sprintf(consts.TWO_FACTOR_USED, s.subject(ctx), counter, code), 1, gredis.SetOption{
		TTLOption: gredis.TTLOption{EX: &ex},
		NX:        true,
	})
	if err != nil {
		logger.Error(ctx, err)
		return false
	}

	return reply != nil && !reply.IsNil()
}

// 占用一次尝试次数, 先计数再校验, 避免并发请求同时通过锁定检查
func (s *sTwoFactor) acquireAttempt(ctx context.Context) error {

	val, err := redis.Incr(ctx, s.lockKey(ctx))
	if err != nil {
		logger.Error(ctx, err)
		return err
	}

	// 首次计数或计数后设置过期失败(无过期时间)时设置过期时间, 避免永久锁定, 已有过期时间的不延长
	if val == 1 {
		if _, err = redis.Expire(ctx, s.lockKey(ctx), common.TwoFactorLockSeconds()); err != nil {
			logger.Error(ctx, err)
		}
	} else if ttl, err := redis.TTL(ctx, s.lockKey(ctx)); err == nil && ttl < 0 {
		_, _ = redis.Expire(ctx, s.lockKey(ctx), common.TwoFactorLockSeconds())
	}

	if int(val) > common.TwoFactorMaxFailures() {
		return errors.New("失败次数过多, 请稍后再试")
	}

	return nil
}

// 记录验证结果, 成功后清除计数, 失败次数达到上限后待完成二步认证的会话同时失效
func (s *sTwoFactor) recordResult(ctx context.Context, err error) {

	if err == nil {
		_, _ = redis.Del(ctx, s.lockKey(ctx))
		return
	}

	if val, _ := redis.GetInt(ctx, s.lockKey(ctx)); val >= common.TwoFactorMaxFailures() && s.isPending(ctx) {
		if err := service.Auth().RemoveSession(ctx, service.Session().GetToken(ctx)); err != nil {
			logger.Error(ctx, err)
		}
	}
}

// 完成二步认证, 清除会话中的待认证标记并恢复正常的会话过期时间
func (s *sTwoFactor) complete(ctx context.Context) error {

	if !s.isPending(ctx) {
		return nil
	}

	token := service.Session().GetToken(ctx)

	if service.Session().IsUserRole(ctx) {

		user := service.Session().GetUser(ctx)
		user.NeedTwoFactor = false
		user.NeedBindTwoFactor = false

		return service.Auth().RenewUserSession(ctx, token, user)
	}

	if service.Session().IsResellerRole(ctx) {

		reseller := service.Session().GetReseller(ctx)
		reseller.NeedTwoFactor = false
		reseller.NeedBindTwoFactor = false

		return service.Auth().RenewResellerSession(ctx, token, reseller)
	}

	if service.Session().IsAdminRole(ctx) {

		admin := service.Session().GetAdmin(ctx)
		admin.NeedTwoFactor = false
		admin.NeedBindTwoFactor = false

		return service.Auth().RenewAdminSession(ctx, token, admin)
	}

	return nil
}

// 当前会话是否待完成二步认证
func (s *sTwoFactor) isPending(ctx context.Context) bool {

	if service.Session().IsUserRole(ctx) {
		if user := service.Session().GetUser(ctx); user != nil {
			return user.NeedTwoFactor || user.NeedBindTwoFactor
		}
	} else if service.Session().IsResellerRole(ctx) {
		if reseller := service.Session().GetReseller(ctx); reseller != nil {
			return reseller.NeedTwoFactor || reseller.NeedBindTwoFactor
		}
	} else if service.Session().IsAdminRole(ctx) {
		if admin := service.Session().GetAdmin(ctx); admin != nil {
			return admin.NeedTwoFactor || admin.NeedBindTwoFactor
		}
	}

	return false
}

// 获取当前账号的密钥和绑定时间
func (s *sTwoFactor) getSecret(ctx context.Context) (string, int64, error) {

	if service.Session().IsUserRole(ctx) {

		account, err := dao.User.FindAccountByUserId(ctx, service.Session().GetUserId(ctx))
		if err != nil {
			return "", 0, err
		}

		return account.TwoFactorSecret, account.TwoFactorBindAt, nil
	}

	if service.Session().IsResellerRole(ctx) {

		account, err := dao.Reseller.FindAccountByUserId(ctx, service.Session().GetUserId(ctx))
		if err != nil {
			return "", 0, err
		}

		return account.TwoFactorSecret, account.TwoFactorBindAt, nil
	}

	if service.Session().IsAdminRole(ctx) {

		admin, err := dao.SysAdmin.FindById(ctx, service.Session().GetUid(ctx))
		if err != nil {
			return "", 0, err
		}

		return admin.TwoFactorSecret, admin.TwoFactorBindAt, nil
	}

	return "", 0, errors.ERR_UNAUTHORIZED
}

// 更新当前账号的密钥, 密钥为空时解绑
func (s *sTwoFactor) changeSecret(ctx context.Context, secret string) error {

	if service.Session().IsUserRole(ctx) {
		return dao.User.ChangeTwoFactorByUserId(ctx, service.Session().GetUserId(ctx), secret)
	}

	if service.Session().IsResellerRole(ctx) {
		return dao.Reseller.ChangeTwoFactorByUserId(ctx, service.Session().GetUserId(ctx), secret)
	}

	if service.Session().IsAdminRole(ctx) {
		return dao.SysAdmin.ChangeTwoFactor(ctx, service.Session().GetUid(ctx), secret)
	}

	return errors.ERR_UNAUTHORIZED
}

// 获取当前账号, 用于验证器中显示
func (s *sTwoFactor) getAccount(ctx context.Context) string {

	if service.Session().IsUserRole(ctx) {
		if user := service.Session().GetUser(ctx); user != nil {
			return user.Account
		}
	} else if service.Session().IsResellerRole(ctx) {
		if reseller := service.Session().GetReseller(ctx); reseller != nil {
			return reseller.Account
		}
	} else if service.Session().IsAdminRole(ctx) {
		if admin := service.Session().GetAdmin(ctx); admin != nil {
			return admin.Account
		}
	}

	return ""
}

// 获取验证器中显示的发行方, 按当前访问域名取站点名称
func (s *sTwoFactor) getIssuer(ctx context.Context) string {

	if siteConfig := service.SiteConfig().GetSiteConfigByDomainOrDefault(ctx, g.RequestFromCtx(ctx).GetHost()); siteConfig != nil && siteConfig.Title != "" {
		return siteConfig.Title
	}

	if config.Cfg.Email != nil && config.Cfg.Email.FromName != "" {
		return config.Cfg.Email.FromName
	}

	return "Fast API"
}

func (s *sTwoFactor) secretKey(ctx context.Context) string {
	return fmt.Sprintf(consts.TWO_FACTOR_SECRET, s.subject(ctx))
}

func (s *sTwoFactor) lockKey(ctx context.Context) string {
	return fmt.Sprintf(consts.LOCK_TWO_FACTOR, s.subject(ctx))
}

// 当前账号标识, 用户和代理商使用用户ID, 管理员的用户ID可能重复, 使用主键ID
func (s *sTwoFactor) subject(ctx context.Context) string {

	if service.Session().IsAdminRole(ctx) {
		return consts.SESSION_ADMIN + ":" + service.Session().GetUid(ctx)
	}

	return fmt.Sprintf("%s:%d", service.Session().GetRole(ctx), service.Session().GetUserId(ctx))
}
