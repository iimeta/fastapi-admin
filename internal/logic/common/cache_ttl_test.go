//go:build integration

// 数据库连接在包初始化时建立, 运行前需要准备 MongoDB 和 Redis, 并用环境变量指定配置文件目录:
// GF_GCFG_PATH=/path/to/config go test -tags integration ./internal/logic/common/

package common

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
)

func TestBatchCacheTTLWrite(t *testing.T) {

	const (
		ttl    = `{"read_ratio":1,"write_30m_ratio":13,"write_12h_ratio":25}`
		legacy = `{"read_ratio":1,"write_ratio":13}`

		// 普通输入 5000, 写入 3000 + 4000
		mixed    = `{"prompt_tokens":12000,"completion_tokens":100,"input_tokens_details":{"cache_write_tokens":7000,"cache_write_tokens_details":{"ttl_30m_tokens":3000,"ttl_12h_tokens":4000}}}`
		noDetail = `{"prompt_tokens":12000,"completion_tokens":100,"input_tokens_details":{"cache_write_tokens":7000}}`
	)

	for _, c := range []struct {
		name, pricing, usage string
		want                 float64
	}{
		{"混合", ttl, mixed, (5000*10 + 100*50 + 3000*13 + 4000*25) / 2},
		{"无分档", ttl, noDetail, (5000*10 + 100*50 + 7000*13) / 2},
		{"没有写入", ttl, `{"prompt_tokens":12000,"completion_tokens":100}`, (12000*10 + 100*50) / 2},
		{"旧配置不变", legacy, mixed, (12000*10 + 100*50) / 2},
	} {
		for _, items := range []string{`["text","text_cache"]`, `["text_cache","text"]`} {

			spend, usage := common.Spend{}, smodel.Usage{}
			if err := json.Unmarshal([]byte(`{"billing_items":`+items+`,"text":{"pricing":{"input_ratio":10,"output_ratio":50}},"text_cache":{"pricing":`+c.pricing+`}}`), &spend); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(c.usage), &usage); err != nil {
				t.Fatal(err)
			}

			if Billing(context.Background(), usage, &spend, true); spend.TotalSpendTokens != c.want {
				t.Errorf("%s %s: spend = %v, want %v", c.name, items, spend.TotalSpendTokens, c.want)
			}
		}
	}
}

// 新价格在 价格/倍率 之间来回换算后不变, 日志详情也要换算
func TestCacheTTLPricingConvert(t *testing.T) {

	pricing := common.Pricing{
		TextCache:       []*common.CachePricing{{ReadRatio: 0.1, Write30MRatio: 2.5, Write12HRatio: 5}},
		TieredTextCache: []*common.CachePricing{{ReadRatio: 0.1, Write30MRatio: 6.25, Write12HRatio: 12.5, Lte: 272}},
	}
	before, _ := json.Marshal(pricing)

	ratio := ConvModelPricingToRatio(pricing)
	if got := ratio.TextCache[0].Write12HRatio; got != ConvRatio(5) {
		t.Errorf("write_12h_ratio = %v, want %v", got, ConvRatio(5))
	}

	spend := common.Spend{TextCache: &common.CacheSpend{Pricing: &common.CachePricing{Write30MRatio: ConvRatio(2.5), Write12HRatio: ConvRatio(5)}}}
	if p := ConvSpend(spend).TextCache.Pricing; p.Write30MRatio != 2.5 || p.Write12HRatio != 5 {
		t.Errorf("日志价格 = %+v", p)
	}

	if after, _ := json.Marshal(ConvModelPricingToPrice(ratio)); string(after) != string(before) {
		t.Errorf("%s != %s", after, before)
	}
}
