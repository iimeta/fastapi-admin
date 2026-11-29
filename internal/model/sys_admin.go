package model

// 新建管理员接口请求参数
type SysAdminCreateReq struct {
	Name     string `json:"name,omitempty"`     // 姓名
	Avatar   string `json:"avatar,omitempty"`   // 头像
	Email    string `json:"email,omitempty"`    // 邮箱
	Phone    string `json:"phone,omitempty"`    // 手机号
	Account  string `json:"account,omitempty"`  // 账号
	Password string `json:"password,omitempty"` // 密码
	Remark   string `json:"remark,omitempty"`   // 备注
	Status   int    `json:"status,omitempty"`   // 状态[1:正常, 2:禁用, -1:删除]
}

// 更新管理员接口请求参数
type SysAdminUpdateReq struct {
	Id      string `json:"id,omitempty"`      // ID
	Name    string `json:"name,omitempty"`    // 姓名
	Avatar  string `json:"avatar,omitempty"`  // 头像
	Email   string `json:"email,omitempty"`   // 邮箱
	Phone   string `json:"phone,omitempty"`   // 手机号
	Account string `json:"account,omitempty"` // 账号
	Remark  string `json:"remark,omitempty"`  // 备注
	Status  int    `json:"status,omitempty"`  // 状态[1:正常, 2:禁用, -1:删除]
}

// 管理员详情接口响应参数
type SysAdminDetailRes struct {
	*SysAdmin
}

// 管理员分页列表接口请求参数
type SysAdminPageReq struct {
	Paging
	Id      string `json:"id,omitempty"`      // ID
	UserId  int    `json:"user_id,omitempty"` // 用户ID
	Name    string `json:"name,omitempty"`    // 姓名
	Avatar  string `json:"avatar,omitempty"`  // 头像
	Email   string `json:"email,omitempty"`   // 邮箱
	Phone   string `json:"phone,omitempty"`   // 手机号
	Account string `json:"account,omitempty"` // 账号
	Remark  string `json:"remark,omitempty"`  // 备注
	Status  int    `json:"status,omitempty"`  // 状态[1:正常, 2:禁用, -1:删除]
}

// 管理员分页列表接口响应参数
type SysAdminPageRes struct {
	Items  []*SysAdmin `json:"items"`
	Paging *Paging     `json:"paging"`
}

type SysAdmin struct {
	Id                 string `json:"id,omitempty"`                   // ID
	UserId             int    `json:"user_id,omitempty"`              // 用户ID
	Name               string `json:"name,omitempty"`                 // 姓名
	Avatar             string `json:"avatar,omitempty"`               // 头像
	Email              string `json:"email,omitempty"`                // 邮箱
	Phone              string `json:"phone,omitempty"`                // 手机号
	Account            string `json:"account,omitempty"`              // 账号
	LoginIP            string `json:"login_ip,omitempty"`             // 登录IP
	LoginTime          int64  `json:"login_time,omitempty"`           // 登录时间
	NeedChangePassword bool   `json:"need_change_password,omitempty"` // 是否需要修改密码
	PasswordExpireAt   int64  `json:"password_expire_at,omitempty"`   // 密码到期时间, 0表示不限制
	NeedTwoFactor      bool   `json:"need_two_factor,omitempty"`      // 是否需要验证二步认证
	NeedBindTwoFactor  bool   `json:"need_bind_two_factor,omitempty"` // 是否需要绑定二步认证
	IsCodeLogin        bool   `json:"is_code_login,omitempty"`        // 是否通过邮箱验证码登录
	Remark             string `json:"remark,omitempty"`               // 备注
	Status             int    `json:"status,omitempty"`               // 状态[1:正常, 2:禁用, -1:删除]
	Creator            string `json:"creator,omitempty"`              // 创建人
	Updater            string `json:"updater,omitempty"`              // 更新人
	CreatedAt          int64  `json:"created_at,omitempty"`           // 创建时间
	UpdatedAt          int64  `json:"updated_at,omitempty"`           // 更新时间
}
