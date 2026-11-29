package admin_reseller

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/admin_reseller/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) ResetTwoFactor(ctx context.Context, req *v1.ResetTwoFactorReq) (res *v1.ResetTwoFactorRes, err error) {

	err = service.AdminReseller().ResetTwoFactor(ctx, req.ResellerResetTwoFactorReq)

	return
}
