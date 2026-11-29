package user

import (
	"context"

	"github.com/iimeta/fastapi-admin/v2/api/user/v1"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
)

func (c *ControllerV1) TwoFactorInfo(ctx context.Context, req *v1.TwoFactorInfoReq) (res *v1.TwoFactorInfoRes, err error) {

	twoFactorInfoRes, err := service.TwoFactor().Info(ctx)
	if err != nil {
		return nil, err
	}

	res = &v1.TwoFactorInfoRes{
		TwoFactorInfoRes: twoFactorInfoRes,
	}

	return
}
