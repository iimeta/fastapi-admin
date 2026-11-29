package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorVerify(ctx context.Context, req *v1.TwoFactorVerifyReq) (res *v1.TwoFactorVerifyRes, err error) {

	err = service.TwoFactor().Verify(ctx, req.TwoFactorVerifyReq)

	return
}
