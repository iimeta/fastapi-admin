package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorUnbind(ctx context.Context, req *v1.TwoFactorUnbindReq) (res *v1.TwoFactorUnbindRes, err error) {

	err = service.TwoFactor().Unbind(ctx, req.TwoFactorUnbindReq)

	return
}
