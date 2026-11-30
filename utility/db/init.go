package db

import (
	"fmt"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

var (
	client          *mongo.Client
	DefaultDatabase string
)

func init() {

	ctx := gctx.New()
	var err error

	uri, err := config.Get(ctx, "mongodb.uri")
	if err != nil {
		logger.Error(ctx, err)
	}

	if client, err = mongo.Connect(options.Client().ApplyURI(uri.String())); err != nil {
		panic(err)
	}

	if err = client.Ping(ctx, readpref.Primary()); err != nil {
		panic(fmt.Sprint("MongoDB", err))
	}

	logger.Info(ctx, "MongoDB Successfully connected and pinged.")

	database, err := config.Get(ctx, "mongodb.database")
	if err != nil {
		logger.Error(ctx, err)
	}

	DefaultDatabase = database.String()

	if _, err = client.Database(DefaultDatabase).Collection("reseller").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"user_id": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("reseller_account").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"account": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("user").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"user_id": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("user").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"invite_code": 1},
		Options: options.Index().SetUnique(true).SetSparse(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("account").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"account": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("app").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"app_id": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_text").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "req_time", Value: -1}, bson.E{Key: "model_id", Value: 1}, bson.E{Key: "user_id", Value: 1}, bson.E{Key: "status", Value: 1}, bson.E{Key: "created_at", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_text").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "model_agent_id", Value: 1}, bson.E{Key: "req_time", Value: -1}, bson.E{Key: "status", Value: 1}, bson.E{Key: "created_at", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_text").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "created_at", Value: 1}, bson.E{Key: "is_smart_match", Value: -1}, bson.E{Key: "is_retry", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_text").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "updated_at", Value: 1}, bson.E{Key: "is_smart_match", Value: -1}, bson.E{Key: "is_retry", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_image").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "req_time", Value: -1}, bson.E{Key: "model_id", Value: 1}, bson.E{Key: "user_id", Value: 1}, bson.E{Key: "status", Value: 1}, bson.E{Key: "created_at", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_image").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "created_at", Value: 1}, bson.E{Key: "is_smart_match", Value: -1}, bson.E{Key: "is_retry", Value: -1}},
	}); err != nil {
		panic(err)
	}

	if _, err = client.Database(DefaultDatabase).Collection("log_image").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{bson.E{Key: "updated_at", Value: 1}, bson.E{Key: "is_smart_match", Value: -1}, bson.E{Key: "is_retry", Value: -1}},
	}); err != nil {
		panic(err)
	}

	// 日志搜索ID索引: 日志ID、消息ID、上游请求ID值
	for _, collection := range []string{"log_text", "log_image", "log_audio", "log_video", "log_file", "log_batch", "log_general"} {
		if _, err = client.Database(DefaultDatabase).Collection(collection).Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.M{"trace_id": 1}},
			{Keys: bson.M{"msg_id": 1}, Options: options.Index().SetSparse(true)},
			{Keys: bson.M{"request_id_values": 1}, Options: options.Index().SetSparse(true)},
		}); err != nil {
			panic(err)
		}
	}

	if _, err = client.Database(DefaultDatabase).Collection("statistics_cursor").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.M{"collection": 1},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		panic(err)
	}
}
