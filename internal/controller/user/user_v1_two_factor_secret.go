package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorSecret(ctx context.Context, req *v1.TwoFactorSecretReq) (res *v1.TwoFactorSecretRes, err error) {

	twoFactorSecretRes, err := service.TwoFactor().Secret(ctx)
	if err != nil {
		return nil, err
	}

	res = &v1.TwoFactorSecretRes{
		TwoFactorSecretRes: twoFactorSecretRes,
	}

	return
}
