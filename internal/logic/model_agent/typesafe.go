package model_agent

import (
	"bytes"
	"context"
	"text/template"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-sdk/v2"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	"github.com/iimeta/fastapi-sdk/v2/options"
)

// 系统配置中没有 TypeSafe 测试数据时使用, 已部署的系统无需修改配置
const typeSafeTestData = `{"model":"{{.model}}","state":"The food was delicious.","questions":{"positive":{"type":"noul","instructions":"Is this review positive?"}}}`

// 测试 TypeSafe 模型
func testTypeSafe(ctx context.Context, m *entity.Model, options *options.AdapterOptions, testMethod int) (*model.ModelAgentTestModelRes, error) {

	// 自定义路径只用于代理直连
	if testMethod != 2 {
		options.Path = ""
	}

	requestDataTmpl, err := template.New("data").Parse(typeSafeRequestData(config.Cfg.Test, m))
	if err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	var data bytes.Buffer
	if err = requestDataTmpl.Execute(&data, g.MapStrStr{"model": options.Model}); err != nil {
		logger.Error(ctx, err)
		return nil, err
	}

	res := &model.ModelAgentTestModelRes{
		TraceId: gtrace.GetTraceID(ctx),
	}

	response, err := sdk.NewTypeSafeClient(ctx, options).SystemOne(ctx, data.Bytes())
	if err != nil {
		logger.Error(ctx, err)
		res.Error = err.Error()
	}

	res.Success = err == nil
	res.Result = string(response.ResponseBytes)
	res.TotalTime = response.TotalTime

	return res, nil
}

// 只取 TypeSafe 的测试数据, 不使用其它提供商的聊天数据
func typeSafeRequestData(test *common.Test, m *entity.Model) string {

	requestData := typeSafeTestData

	if test == nil {
		return requestData
	}

	for _, item := range test.Tests {

		if item.Provider != sconsts.PROVIDER_TYPESAFE || item.ModelType != m.Type || item.RequestData == "" {
			continue
		}

		if item.Model == m.Model {
			return item.RequestData
		}

		requestData = item.RequestData
	}

	return requestData
}
