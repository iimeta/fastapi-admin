package common

import (
	"math"
	"strings"

	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
)

// MatchVideoPricing 选择视频生成的价格档位, 没有匹配的档位时返回默认档位.
// 细分条件只有在档位配置了才参与匹配, 没有配置时与只按尺寸或分辨率匹配的结果相同
func MatchVideoPricing(pricings []*common.VideoGenerationPricing, query common.VideoPricingQuery) (pricing *common.VideoGenerationPricing, isMatched bool) {

	var (
		matched  *common.VideoGenerationPricing
		maxScore = -1
	)

	for _, p := range pricings {

		if p == nil {
			continue
		}

		if p.IsDefault {
			pricing = p
		}

		if !isVideoSizeMatched(p, query) {
			continue
		}

		if score, ok := videoConditionScore(p, query); ok && score > maxScore {
			matched, maxScore = p, score
		}
	}

	if matched != nil {
		return matched, true
	}

	return pricing, false
}

func isVideoSizeMatched(p *common.VideoGenerationPricing, query common.VideoPricingQuery) bool {

	if isVideoResolutionPricing(p) {
		resolution := normalizeVideoResolution(query.Resolution)
		return resolution != "" && normalizeVideoResolution(p.Resolution) == resolution
	}

	return p.Width == query.Width && p.Height == query.Height &&
		(query.Mode == "" || p.Mode == "" || p.Mode == "all" || p.Mode == query.Mode)
}

// 满足档位的全部细分条件时返回条件数量
func videoConditionScore(p *common.VideoGenerationPricing, query common.VideoPricingQuery) (score int, ok bool) {

	for _, condition := range [][2]string{
		{p.VideoInput, query.Mode},
		{p.DynamicRange, query.DynamicRange},
		{p.Audio, query.Audio},
		{p.ServedModel, query.ServedModel},
	} {

		if condition[0] == "" {
			continue
		}

		if !strings.EqualFold(condition[0], condition[1]) {
			return 0, false
		}

		score++
	}

	return score, true
}

func isVideoResolutionPricing(p *common.VideoGenerationPricing) bool {
	return p.Mode == "resolution" || p.Resolution != ""
}

func normalizeVideoResolution(resolution string) string {
	return strings.ToLower(strings.TrimSpace(resolution))
}

// RematchVideoPricing 任务完成后按上游返回的实际分辨率、是否含输入视频等重新选择价格档位.
// 创建时只能按请求参数推测; 上游没有返回的项沿用创建时的条件, 没有匹配的档位时保留原档位
func RematchVideoPricing(spend *common.Spend, snapshot *common.VideoPricingSnapshot, metrics *smodel.VideoMetrics) {

	if spend.VideoGeneration == nil || snapshot == nil || metrics == nil {
		return
	}

	query := snapshot.Query

	if metrics.Resolution != "" {
		query.Resolution = metrics.Resolution
	}

	if width, height := splitVideoSize(metrics.Size); width > 0 && height > 0 {
		query.Width, query.Height = width, height
	}

	if metrics.VideoInput != nil {
		if query.Mode = "no_video_input"; *metrics.VideoInput {
			query.Mode = "has_video_input"
		}
	}

	if metrics.DynamicRange != "" {
		query.DynamicRange = metrics.DynamicRange
	}

	if metrics.Audio != nil {
		if query.Audio = "off"; *metrics.Audio {
			query.Audio = "on"
		}
	}

	if metrics.ServedModel != "" {
		query.ServedModel = metrics.ServedModel
	}

	if pricing, isMatched := MatchVideoPricing(snapshot.Pricings, query); isMatched {
		spend.VideoGeneration.Pricing = pricing
	}
}

func splitVideoSize(size string) (width, height int) {
	if values := gstr.Split(size, "x"); len(values) == 2 {
		return gconv.Int(values[0]), gconv.Int(values[1])
	}
	return 0, 0
}

// EstimateVideoTokens 上游没有返回 Token 用量时, 按火山官方公式 时长 × 宽 × 高 × 帧率 / 1024 估算.
// 输入视频时长未知时无法计入, 估算值会偏低
func EstimateVideoTokens(snapshot *common.VideoPricingSnapshot, metrics *smodel.VideoMetrics, seconds int) int {

	const fps = 24

	width, height, inputSeconds := 0, 0, 0.0

	if metrics != nil {
		width, height = splitVideoSize(metrics.Size)
		inputSeconds = metrics.InputSeconds
	}

	if (width <= 0 || height <= 0) && snapshot != nil {
		width, height = snapshot.Query.Width, snapshot.Query.Height
	}

	return int(math.Ceil((float64(seconds) + inputSeconds) * float64(width) * float64(height) * fps / 1024))
}

func HasVideoPrice(spend *common.Spend) bool {
	return spend.VideoGeneration != nil && spend.VideoGeneration.Pricing != nil && spend.VideoGeneration.Pricing.OnceRatio > 0
}
