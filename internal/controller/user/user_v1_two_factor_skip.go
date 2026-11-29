package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorSkip(ctx context.Context, req *v1.TwoFactorSkipReq) (res *v1.TwoFactorSkipRes, err error) {

	err = service.TwoFactor().Skip(ctx)

	return
}
