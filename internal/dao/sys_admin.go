package dao

import (
	"context"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/crypto"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var SysAdmin = NewSysAdminDao()

type SysAdminDao struct {
	*MongoDB[entity.SysAdmin]
}

func NewSysAdminDao(database ...string) *SysAdminDao {

	if len(database) == 0 {
		database = append(database, db.DefaultDatabase)
	}

	return &SysAdminDao{
		MongoDB: NewMongoDB[entity.SysAdmin](database[0], SYS_ADMIN),
	}
}

func (d *SysAdminDao) ChangePassword(ctx context.Context, uid string, password string) error {

	salt := grand.Letters(8)
	if err := SysAdmin.UpdateById(ctx, uid, bson.M{
		"password":            crypto.EncryptPassword(password + salt),
		"salt":                salt,
		"password_updated_at": gtime.TimestampMilli(),
	}); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}

func (d *SysAdminDao) ChangeTwoFactor(ctx context.Context, uid string, secret string) error {

	update := bson.M{
		"two_factor_secret":  secret,
		"two_factor_bind_at": gtime.TimestampMilli(),
	}

	if secret == "" {
		update = bson.M{
			"$unset": bson.M{
				"two_factor_secret":  1,
				"two_factor_bind_at": 1,
			},
		}
	}

	if err := SysAdmin.UpdateById(ctx, uid, update); err != nil {
		logger.Error(ctx, err)
		return err
	}

	return nil
}
