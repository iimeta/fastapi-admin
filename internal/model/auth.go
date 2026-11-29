package model

// 登录接口请求参数
type LoginReq struct {
	Account    string `json:"account,omitempty" v:"required"`                            // 账号
	Password   string `json:"password,omitempty"`                                        // 密码
	Code       string `json:"code,omitempty"`                                            // 验证码
	Terminal   string `json:"terminal,omitempty" v:"required|in:web,h5,ios,windows,mac"` // 终端
	Channel    string `json:"channel,omitempty" v:"required|in:user,reseller,admin"`     // 渠道
	Method     string `json:"method,omitempty" v:"required|in:account,code"`             // 登录方式
	Domain     string `json:"domain,omitempty"`                                          // 域名
	Path       string `json:"path,omitempty"`                                            // 路径
	InviteCode string `json:"invite_code,omitempty"`                                     // 邀请码
}

// 登录接口响应参数
type LoginRes struct {
	Type               string `json:"type,omitempty"`                 // Token 类型
	Token              string `json:"token,omitempty"`                // token
	ExpiresIn          int    `json:"expires_in,omitempty"`           // 过期时间
	NeedChangePassword bool   `json:"need_change_password,omitempty"` // 是否需要修改密码
	SkipOldPassword    bool   `json:"skip_old_password,omitempty"`    // 修改密码时是否无需输入原密码
	NeedTwoFactor      bool   `json:"need_two_factor,omitempty"`      // 是否需要验证二步认证
	NeedBindTwoFactor  bool   `json:"need_bind_two_factor,omitempty"` // 是否需要绑定二步认证
	TwoFactorForce     bool   `json:"two_factor_force,omitempty"`     // 是否强制绑定二步认证
}

// 注册接口请求参数
type RegisterReq struct {
	Account    string `json:"account,omitempty" v:"required"`                            // 账号
	Password   string `json:"password,omitempty" v:"required|min-length:6"`              // 密码
	Terminal   string `json:"terminal,omitempty" v:"required|in:web,h5,ios,windows,mac"` // 终端
	Channel    string `json:"channel,omitempty" v:"required|in:user,reseller,admin"`     // 渠道
	Code       string `json:"code,omitempty"`                                            // 验证码
	Domain     string `json:"domain,omitempty"`                                          // 域名
	Path       string `json:"path,omitempty"`                                            // 路径
	InviteCode string `json:"invite_code,omitempty"`                                     // 邀请码
}

// Token 刷新接口响应参数
type RefreshRes struct {
	Type        string `json:"type,omitempty"`
	AccessToken string `json:"access_token,omitempty"`
	ExpiresIn   int    `json:"expires_in,omitempty"`
}

// 找回密码接口请求参数
type ForgetReq struct {
	Account  string `json:"account,omitempty" v:"required"`                            // 账号
	Password string `json:"password,omitempty" v:"required|min-length:6"`              // 密码
	Terminal string `json:"terminal,omitempty" v:"required|in:web,h5,ios,windows,mac"` // 终端
	Channel  string `json:"channel,omitempty" v:"required|in:user,reseller,admin"`     // 渠道
	Code     string `json:"code,omitempty" v:"required"`                               // 验证码
	Domain   string `json:"domain,omitempty"`                                          // 域名
	Path     string `json:"path,omitempty"`                                            // 路径
}

// 二步认证信息接口响应参数
type TwoFactorInfoRes struct {
	Open    bool   `json:"open"`              // 是否生效
	Force   bool   `json:"force"`             // 是否强制绑定
	IsBind  bool   `json:"is_bind"`           // 是否已绑定
	BindAt  string `json:"bind_at,omitempty"` // 绑定时间
	Account string `json:"account,omitempty"` // 账号
}

// 二步认证生成密钥接口响应参数
type TwoFactorSecretRes struct {
	Secret string `json:"secret,omitempty"` // 密钥
	Url    string `json:"url,omitempty"`    // 二维码链接
}

// 二步认证绑定接口请求参数
type TwoFactorBindReq struct {
	Code    string `json:"code,omitempty" v:"required|length:6,6"` // 新密钥动态码
	OldCode string `json:"old_code,omitempty"`                     // 原密钥动态码, 换绑时必填
}

// 二步认证验证接口请求参数
type TwoFactorVerifyReq struct {
	Code string `json:"code,omitempty" v:"required|length:6,6"` // 动态码
}

// 二步认证解绑接口请求参数
type TwoFactorUnbindReq struct {
	Code string `json:"code,omitempty" v:"required|length:6,6"` // 动态码
}
