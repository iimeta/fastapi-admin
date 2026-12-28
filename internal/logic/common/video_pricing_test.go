//go:build integration

package common

import (
	"math/rand"
	"testing"

	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
)

// 增加细分条件之前的匹配算法, 用于确认旧价格配置的匹配结果不变
func legacyVideoPricing(pricings []*common.VideoGenerationPricing, query common.VideoPricingQuery) (pricing *common.VideoGenerationPricing) {

	for _, p := range pricings {

		if p.IsDefault {
			pricing = p
		}

		if isVideoResolutionPricing(p) {
			if query.Resolution != "" && normalizeVideoResolution(p.Resolution) == query.Resolution {
				pricing = p
				break
			}
			continue
		}

		if p.Width == query.Width && p.Height == query.Height {
			if query.Mode == "" || p.Mode == "" || p.Mode == "all" || p.Mode == query.Mode {
				pricing = p
				break
			}
		}
	}

	return pricing
}

func TestMatchVideoPricingKeepsLegacyResult(t *testing.T) {

	r := rand.New(rand.NewSource(1))

	pick := func(values ...string) string { return values[r.Intn(len(values))] }
	sizes := [][2]int{{0, 0}, {1280, 720}, {1920, 1080}}

	for i := 0; i < 20000; i++ {

		var pricings []*common.VideoGenerationPricing

		for n := r.Intn(6); n >= 0; n-- {
			size := sizes[r.Intn(len(sizes))]
			pricings = append(pricings, &common.VideoGenerationPricing{
				Mode: pick("", "all", "no_video_input", "has_video_input", "resolution"), Resolution: pick("", "", "720p", "1080P"),
				Width: size[0], Height: size[1], IsDefault: r.Intn(3) == 0,
			})
		}

		size := sizes[r.Intn(len(sizes))]
		query := common.VideoPricingQuery{
			Width: size[0], Height: size[1], Resolution: pick("", "720p", "1080p"), Mode: pick("", "no_video_input", "has_video_input"),
			DynamicRange: pick("", "sdr", "hdr"), Audio: pick("", "on", "off"), ServedModel: pick("", "a"),
		}

		if got, _ := MatchVideoPricing(pricings, query); got != legacyVideoPricing(pricings, query) {
			t.Fatalf("query: %+v, got: %+v, want: %+v", query, got, legacyVideoPricing(pricings, query))
		}
	}
}

func TestMatchVideoPricingConditions(t *testing.T) {

	pricings := []*common.VideoGenerationPricing{
		{Mode: "resolution", Resolution: "720p", OnceRatio: 1, IsDefault: true},
		{Mode: "resolution", Resolution: "720p", VideoInput: "has_video_input", OnceRatio: 2},
		{Mode: "resolution", Resolution: "4k", DynamicRange: "sdr", OnceRatio: 3},
		{Mode: "resolution", Resolution: "4k", DynamicRange: "hdr", OnceRatio: 4},
		{Mode: "resolution", Resolution: "1080p", Audio: "on", OnceRatio: 5},
		{Mode: "resolution", Resolution: "1080p", Audio: "off", OnceRatio: 6},
		{Mode: "resolution", Resolution: "480p", OnceRatio: 7},
		{Mode: "resolution", Resolution: "480p", ServedModel: "standard", OnceRatio: 8},
	}

	for want, query := range map[float64]common.VideoPricingQuery{
		1: {Resolution: "720P", Mode: "no_video_input"},
		2: {Resolution: "720p", Mode: "has_video_input"},
		3: {Resolution: "4K", DynamicRange: "SDR"},
		4: {Resolution: "4k", DynamicRange: "hdr"},
		5: {Resolution: "1080p", Audio: "on"},
		6: {Resolution: "1080p", Audio: "off"},
		7: {Resolution: "480p", ServedModel: "prime"},
		8: {Resolution: "480p", ServedModel: "standard"},
	} {
		if p, ok := MatchVideoPricing(pricings, query); !ok || p.OnceRatio != want {
			t.Errorf("query: %+v, got: %+v, want: %v", query, p, want)
		}
	}

	if p, ok := MatchVideoPricing(pricings, common.VideoPricingQuery{Resolution: "2k"}); ok || p.OnceRatio != 1 {
		t.Errorf("no match should use default, got: %+v", p)
	}

	if p, ok := MatchVideoPricing(pricings[1:], common.VideoPricingQuery{}); ok || p != nil {
		t.Errorf("no match and no default, got: %+v", p)
	}
}

func TestRecalcVideoSecondsSpend(t *testing.T) {
	for _, tt := range []struct {
		name    string
		pricing common.VideoGenerationPricing
		seconds int
		metrics *smodel.VideoMetrics
		want    float64
	}{
		{"旧配置向上取整且不计输入", common.VideoGenerationPricing{OnceRatio: 0.9}, 6, &smodel.VideoMetrics{InputSeconds: 10, OutputSeconds: 5.02}, 5_400_000},
		{"没有用量明细", common.VideoGenerationPricing{OnceRatio: 0.9, InputRatio: 0.5, IsExactSeconds: true}, 6, nil, 5_400_000},
		{"输入输出分别定价", common.VideoGenerationPricing{OnceRatio: 0.9, InputRatio: 0.54}, 5, &smodel.VideoMetrics{InputSeconds: 10, OutputSeconds: 5}, 9_900_000},
		{"小数秒", common.VideoGenerationPricing{OnceRatio: 0.9, InputRatio: 0.54, IsExactSeconds: true}, 6, &smodel.VideoMetrics{InputSeconds: 5.02, OutputSeconds: 5.02}, 7_228_800},
	} {
		spend := &common.Spend{VideoGeneration: &common.VideoGenerationSpend{Pricing: &tt.pricing}}
		if RecalcVideoSecondsSpend(spend, tt.seconds, tt.metrics); spend.TotalSpendTokens != tt.want {
			t.Errorf("%s: got %f, want %f", tt.name, spend.TotalSpendTokens, tt.want)
		}
	}
}

func TestRematchVideoPricing(t *testing.T) {

	yes := true

	pricings := []*common.VideoGenerationPricing{
		{Mode: "no_video_input", Width: 1280, Height: 720, OnceRatio: 70, IsDefault: true},
		{Mode: "has_video_input", Width: 1280, Height: 720, OnceRatio: 42},
		{Mode: "no_video_input", Width: 1080, Height: 1920, OnceRatio: 77},
		{Mode: "has_video_input", Width: 3840, Height: 2160, OnceRatio: 19},
		{Mode: "resolution", Resolution: "720p", ServedModel: "standard", OnceRatio: 5},
	}

	for _, tt := range []struct {
		name    string
		query   common.VideoPricingQuery
		metrics *smodel.VideoMetrics
		want    float64
	}{
		{"没有实际用量保留原档位", common.VideoPricingQuery{Width: 1920, Height: 1080}, nil, 1},
		{"实际分辨率不在档位内保留原档位", common.VideoPricingQuery{}, &smodel.VideoMetrics{Resolution: "2k", Size: "2560x1440"}, 1},
		{"adaptive 按实际比例", common.VideoPricingQuery{Mode: "no_video_input"}, &smodel.VideoMetrics{Resolution: "1080p", Size: "1080x1920"}, 77},
		{"样片第二步沿用第一步是否含视频", common.VideoPricingQuery{Mode: "has_video_input"}, &smodel.VideoMetrics{Resolution: "4k", Size: "3840x2160"}, 19},
		{"上游确认含输入视频", common.VideoPricingQuery{Width: 1280, Height: 720, Mode: "no_video_input"}, &smodel.VideoMetrics{VideoInput: &yes}, 42},
		{"按实际服务型号", common.VideoPricingQuery{Resolution: "720p"}, &smodel.VideoMetrics{ServedModel: "standard"}, 5},
	} {
		spend := &common.Spend{VideoGeneration: &common.VideoGenerationSpend{Pricing: &common.VideoGenerationPricing{OnceRatio: 1}}}
		if RematchVideoPricing(spend, &common.VideoPricingSnapshot{Pricings: pricings, Query: tt.query}, tt.metrics); spend.VideoGeneration.Pricing.OnceRatio != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, spend.VideoGeneration.Pricing.OnceRatio, tt.want)
		}
	}
}

func TestEstimateVideoTokens(t *testing.T) {

	if got := EstimateVideoTokens(nil, &smodel.VideoMetrics{Size: "1280x720"}, 5); got != 108000 {
		t.Errorf("got %d", got)
	}

	if got := EstimateVideoTokens(&common.VideoPricingSnapshot{Query: common.VideoPricingQuery{Width: 1280, Height: 720}}, &smodel.VideoMetrics{}, 5); got != 108000 {
		t.Errorf("got %d", got)
	}

	if got := EstimateVideoTokens(nil, nil, 5); got != 0 {
		t.Errorf("got %d", got)
	}
}
