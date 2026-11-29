package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorBind(ctx context.Context, req *v1.TwoFactorBindReq) (res *v1.TwoFactorBindRes, err error) {

	err = service.TwoFactor().Bind(ctx, req.TwoFactorBindReq)

	return
}
