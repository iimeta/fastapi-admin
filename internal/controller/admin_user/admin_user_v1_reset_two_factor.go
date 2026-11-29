package admin_user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/admin_user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) ResetTwoFactor(ctx context.Context, req *v1.ResetTwoFactorReq) (res *v1.ResetTwoFactorRes, err error) {

	err = service.AdminUser().ResetTwoFactor(ctx, req.UserResetTwoFactorReq)

	return
}
