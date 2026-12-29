package common

import (
	"context"
	"math"
	"slices"

	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"github.com/iimeta/fastapi-sdk/v2/xai"
)

// 计算花费
func Billing(ctx context.Context, usage smodel.Usage, spend *common.Spend, isBatch ...bool) {

	billImageGeneration, billOnce := onceBillingFlags(spend.BillingItems, spend.GroupBillingMethods, spend.AppKeyBillingMethods)

	ensureTokenSpendItems(spend)

	for _, billingItem := range spend.BillingItems {
		switch billingItem {
		case "text":
			text(ctx, usage, spend)
		case "text_cache":
			textCache(ctx, usage, spend)
		case "image":
			image(ctx, usage, spend)
		case "image_generation":
			imageGeneration(ctx, usage, spend)
		case "layer_decomp":
			layerDecomp(ctx, usage, spend)
		case "image_cache":
			imageCache(ctx, usage, spend)
		case "video_generation":
			videoGeneration(ctx, usage, spend)
		case "once":
			once(ctx, usage, spend)
		}
	}

	cacheTTLWrite(usage, spend)

	if spend.Text != nil {
		if len(isBatch) > 0 && isBatch[0] {
			spend.Text.SpendTokens *= 0.5
		}
		spend.TotalSpendTokens += spend.Text.SpendTokens
	}

	if spend.TextCache != nil {
		if len(isBatch) > 0 && isBatch[0] {
			spend.TextCache.SpendTokens *= 0.5
		}
		spend.TotalSpendTokens += spend.TextCache.SpendTokens
	}

	if spend.Image != nil {
		spend.TotalSpendTokens += spend.Image.SpendTokens
	}

	if spend.ImageCache != nil {
		spend.TotalSpendTokens += spend.ImageCache.SpendTokens
	}

	if spend.ImageGeneration != nil && billImageGeneration {
		spend.TotalSpendTokens = spend.ImageGeneration.SpendTokens
	}

	if spend.LayerDecomp != nil {
		spend.TotalSpendTokens += spend.LayerDecomp.SpendTokens
	}

	if spend.VideoGeneration != nil {
		spend.TotalSpendTokens += spend.VideoGeneration.SpendTokens
	}

	if spend.Once != nil && billOnce {
		spend.TotalSpendTokens = spend.Once.SpendTokens
	}

	applyCostTicks(spend.BillingRule, &usage, spend)

	// 模型时段折扣
	if spend.ModelTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.ModelTimeRule.Discount)
	}

	// 分组时段折扣
	if spend.GroupId != "" && spend.GroupTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.GroupTimeRule.Discount)
	}

	alignTicksOnlySpend(spend, &usage)
}

// 文本
func text(ctx context.Context, usage smodel.Usage, spend *common.Spend) {

	if spend.Text == nil {
		spend.Text = new(common.TextSpend)
	}

	if spend.Text.InputTokens = usage.InputTokensDetails.TextTokens; spend.Text.InputTokens <= 0 {
		spend.Text.InputTokens = usage.PromptTokens
	}

	if spend.Text.OutputTokens = usage.OutputTokensDetails.TextTokens; spend.Text.OutputTokens <= 0 {
		spend.Text.OutputTokens = usage.CompletionTokens
	}

	spend.Text.ReasoningTokens = usage.OutputTokensDetails.ReasoningTokens

	if spend.Text.Pricing != nil {
		spend.Text.SpendTokens = math.Ceil(float64(spend.Text.InputTokens)*spend.Text.Pricing.InputRatio) + math.Ceil(float64(spend.Text.OutputTokens)*spend.Text.Pricing.OutputRatio) + math.Ceil(float64(spend.Text.ReasoningTokens)*spend.Text.Pricing.ReasoningRatio)
	}
}

// 文本缓存
func textCache(ctx context.Context, usage smodel.Usage, spend *common.Spend) {

	if spend.TextCache == nil {
		spend.TextCache = new(common.CacheSpend)
	}

	if usage.InputTokensDetails.CachedTokens > 0 {
		spend.TextCache.ReadTokens += usage.InputTokensDetails.CachedTokens
	}

	if spend.TextCache.Pricing != nil {
		spend.TextCache.SpendTokens = math.Ceil(float64(spend.TextCache.ReadTokens) * spend.TextCache.Pricing.ReadRatio)
	}
}

// 图像
func image(ctx context.Context, usage smodel.Usage, spend *common.Spend) {

	if spend.Image == nil {
		spend.Image = new(common.ImageSpend)
	}

	if usage.InputTokensDetails.ImageTokens > 0 {
		spend.Image.InputTokens += usage.InputTokensDetails.ImageTokens
	}

	if usage.OutputTokensDetails.ImageTokens > 0 {
		spend.Image.OutputTokens += usage.OutputTokensDetails.ImageTokens
	} else if usage.CompletionTokensDetails.ImageTokens > 0 {
		spend.Image.OutputTokens += usage.CompletionTokensDetails.ImageTokens
	}

	if spend.Image.Pricing != nil {
		spend.Image.SpendTokens = math.Ceil(float64(spend.Image.InputTokens)*spend.Image.Pricing.InputRatio) + math.Ceil(float64(spend.Image.OutputTokens)*spend.Image.Pricing.OutputRatio)
	}
}

// 图像生成
func imageGeneration(ctx context.Context, usage smodel.Usage, spend *common.Spend) {
	if spend.ImageGeneration == nil || spend.ImageGeneration.Pricing == nil {
		return
	}
	spend.ImageGeneration.SpendTokens = math.Ceil(consts.QUOTA_DEFAULT_UNIT*spend.ImageGeneration.Pricing.OnceRatio) * float64(spend.ImageGeneration.N)
}

// 图层拆分
func layerDecomp(ctx context.Context, usage smodel.Usage, spend *common.Spend) {
	if spend.LayerDecomp == nil || spend.LayerDecomp.Pricing == nil {
		return
	}
	spend.LayerDecomp.SpendTokens = math.Ceil(consts.QUOTA_DEFAULT_UNIT*spend.LayerDecomp.Pricing.OnceRatio) * float64(spend.LayerDecomp.N)
}

// 图像缓存
func imageCache(ctx context.Context, usage smodel.Usage, spend *common.Spend) {

	if spend.ImageCache == nil {
		spend.ImageCache = new(common.CacheSpend)
	}

	spend.ImageCache.ReadTokens = usage.InputTokensDetails.CachedTokens

	if spend.ImageCache.Pricing != nil {
		spend.ImageCache.SpendTokens = math.Ceil(float64(spend.ImageCache.ReadTokens) * spend.ImageCache.Pricing.ReadRatio)
	}
}

// 视频生成: 按 Tokens 计费 (如火山引擎, 每百万 tokens)
func videoGeneration(ctx context.Context, usage smodel.Usage, spend *common.Spend) {

	if spend.VideoGeneration == nil || spend.VideoGeneration.Pricing == nil {
		return
	}

	tokens := usage.CompletionTokens

	if tokens <= 0 {
		tokens = usage.OutputTokens
	}

	if tokens <= 0 {
		tokens = usage.TotalTokens
	}

	if tokens <= 0 {
		return
	}

	spend.VideoGeneration.InputTokens = tokens
	spend.VideoGeneration.SpendTokens = math.Ceil(float64(tokens) * ConvRatio(spend.VideoGeneration.Pricing.OnceRatio))
}

// 按实际输出秒数重算视频生成花费: 异步任务完成后按秒补计费 (Sora/百炼/MiniMax/xAI 等)
func RecalcVideoSecondsSpend(spend *common.Spend, seconds int, metrics ...*smodel.VideoMetrics) {

	if spend == nil || spend.VideoGeneration == nil || seconds <= 0 {
		return
	}

	spend.VideoGeneration.Seconds = seconds

	if pricing := spend.VideoGeneration.Pricing; pricing != nil {

		inputSeconds, outputSeconds := 0.0, float64(seconds)

		if len(metrics) > 0 && metrics[0] != nil {

			if pricing.IsExactSeconds && metrics[0].OutputSeconds > 0 {
				outputSeconds = metrics[0].OutputSeconds
			}

			if pricing.InputRatio > 0 {
				if inputSeconds = metrics[0].InputSeconds; !pricing.IsExactSeconds {
					inputSeconds = math.Ceil(inputSeconds)
				}

				if pricing.IsInputMinOutput && inputSeconds > 0 {
					inputSeconds = max(inputSeconds, outputSeconds)
				}
			}
		}

		if pricing.IsExactSeconds || inputSeconds > 0 {
			spend.VideoGeneration.InputSeconds = inputSeconds
			spend.VideoGeneration.OutputSeconds = outputSeconds
		}

		spend.VideoGeneration.SpendTokens = ceilTokens(math.Ceil(consts.QUOTA_DEFAULT_UNIT*pricing.OnceRatio)*outputSeconds + math.Ceil(consts.QUOTA_DEFAULT_UNIT*pricing.InputRatio)*inputSeconds)
	}

	if spend.VideoGeneration.SpendTokens <= 0 {
		return
	}

	spend.TotalSpendTokens = spend.VideoGeneration.SpendTokens

	// 模型时段折扣
	if spend.ModelTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.ModelTimeRule.Discount)
	}

	// 分组时段折扣
	if spend.GroupId != "" && spend.GroupTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.GroupTimeRule.Discount)
	}
}

// 向上取整, 忽略小数秒相乘产生的浮点误差
func ceilTokens(tokens float64) float64 {
	return math.Ceil(math.Round(tokens*1000) / 1000)
}

// 一次
func once(ctx context.Context, usage smodel.Usage, spend *common.Spend) {
	spend.Once.SpendTokens = math.Ceil(consts.QUOTA_DEFAULT_UNIT * spend.Once.Pricing.OnceRatio)
}

// 按折扣计算消费 token, 全程使用整数运算, 避免浮点精度误差
func discountTokens(tokens, discount float64) float64 {

	const scale = 1_000_000 // 折扣精度: 保留 6 位小数

	// 折扣先四舍五入成整数基数, 消除小数本身的表示误差
	basis := int64(math.Round(discount * scale))

	// 整数向上取整除法: ceil(a/b) = (a + b - 1) / b (a, b 均非负)
	return float64((int64(tokens)*basis + scale - 1) / scale)
}

func RecalcImageOutputSpend(spend *common.Spend, sizes []string, pricing common.Pricing) {

	if spend == nil || len(sizes) == 0 {
		return
	}

	quality := ""
	if spend.ImageGeneration != nil && spend.ImageGeneration.Pricing != nil {
		quality = spend.ImageGeneration.Pricing.Quality
	} else if spend.LayerDecomp != nil && spend.LayerDecomp.Pricing != nil {
		quality = spend.LayerDecomp.Pricing.Quality
	}

	if spend.ImageGeneration != nil && len(pricing.ImageGeneration) > 0 {

		total := 0.0
		var last *common.ImageGenerationPricing

		for _, sz := range sizes {

			w, h := parseAdminSizeWH(sz)

			p := pickAdminImageGenerationPricing(pricing.ImageGeneration, quality, w, h)
			if p != nil {
				last = p
				total += math.Ceil(consts.QUOTA_DEFAULT_UNIT * p.OnceRatio)
			}
		}

		spend.ImageGeneration.N = len(sizes)

		if last != nil {
			spend.ImageGeneration.Pricing = last
		}

		spend.ImageGeneration.SpendTokens = total
	}

	if spend.LayerDecomp != nil && len(pricing.LayerDecomp) > 0 {

		total := 0.0
		var last *common.LayerDecompPricing

		for _, sz := range sizes {

			w, h := parseAdminSizeWH(sz)

			p := pickAdminLayerDecompPricing(pricing.LayerDecomp, quality, w, h)
			if p != nil {
				last = p
				total += math.Ceil(consts.QUOTA_DEFAULT_UNIT * p.OnceRatio)
			}
		}

		spend.LayerDecomp.N = len(sizes)

		if last != nil {
			spend.LayerDecomp.Pricing = last
		}

		spend.LayerDecomp.SpendTokens = total
	}

	spend.TotalSpendTokens = 0

	if spend.Text != nil {
		spend.TotalSpendTokens += spend.Text.SpendTokens
	}

	if spend.TextCache != nil {
		spend.TotalSpendTokens += spend.TextCache.SpendTokens
	}

	if spend.Image != nil {
		spend.TotalSpendTokens += spend.Image.SpendTokens
	}

	if spend.ImageCache != nil {
		spend.TotalSpendTokens += spend.ImageCache.SpendTokens
	}

	billImageGeneration, billOnce := onceBillingFlags(spend.BillingItems, spend.GroupBillingMethods, spend.AppKeyBillingMethods)

	if spend.ImageGeneration != nil && billImageGeneration {
		spend.TotalSpendTokens = spend.ImageGeneration.SpendTokens
	}

	if spend.LayerDecomp != nil {
		spend.TotalSpendTokens += spend.LayerDecomp.SpendTokens
	}

	if spend.VideoGeneration != nil {
		spend.TotalSpendTokens += spend.VideoGeneration.SpendTokens
	}

	if spend.Once != nil && billOnce {
		spend.TotalSpendTokens = spend.Once.SpendTokens
	}

	if spend.ModelTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.ModelTimeRule.Discount)
	}

	if spend.GroupId != "" && spend.GroupTimeRule != nil {
		spend.TotalSpendTokens = discountTokens(spend.TotalSpendTokens, spend.GroupTimeRule.Discount)
	}
}

func parseAdminSizeWH(size string) (width, height int) {
	size = gstr.Trim(size)
	if size == "" {
		return 0, 0
	}
	size = gstr.ReplaceByMap(size, map[string]string{"×": "x", "X": "x", "*": "x"})
	parts := gstr.Split(size, "x")
	if len(parts) == 2 {
		return gconv.Int(gstr.Trim(parts[0])), gconv.Int(gstr.Trim(parts[1]))
	}
	return 0, 0
}

func parseAdminPixelSize(size string) int {
	w, h := parseAdminSizeWH(size)
	if w > 0 && h > 0 {
		return w * h
	}
	return gconv.Int(gstr.Trim(size))
}

func matchAdminPixel(pixels int, gte, lte string) bool {
	if pixels <= 0 {
		return false
	}
	g := parseAdminPixelSize(gte)
	l := parseAdminPixelSize(lte)
	if g > 0 && pixels < g {
		return false
	}
	if l > 0 && pixels > l {
		return false
	}
	return true
}

func pickAdminImageGenerationPricing(pricings []*common.ImageGenerationPricing, quality string, width, height int) *common.ImageGenerationPricing {
	pixels := width * height
	var fallback *common.ImageGenerationPricing
	for _, item := range pricings {
		qualityMatch := item.Quality == quality || item.Quality == ""
		if item.Mode == "pixel" {
			if qualityMatch && matchAdminPixel(pixels, item.PixelGte, item.PixelLte) {
				return item
			}
		} else if qualityMatch && item.Width == width && item.Height == height {
			return item
		}
		if item.IsDefault {
			fallback = item
		}
	}
	return fallback
}

func pickAdminLayerDecompPricing(pricings []*common.LayerDecompPricing, quality string, width, height int) *common.LayerDecompPricing {
	pixels := width * height
	var fallback *common.LayerDecompPricing
	for _, item := range pricings {
		qualityMatch := item.Quality == quality || item.Quality == ""
		if item.Mode == "pixel" {
			if qualityMatch && matchAdminPixel(pixels, item.PixelGte, item.PixelLte) {
				return item
			}
		} else if qualityMatch && item.Width == width && item.Height == height {
			return item
		}
		if item.IsDefault {
			fallback = item
		}
	}
	return fallback
}

// 上游只给官方价格(cost_in_usd_ticks)时用 ticks 换算总花费。
// 按官方始终用 ticks；按系统若各项都算不出花费，也用 ticks，避免计费为 0。
func applyCostTicks(billingRule int, usage *smodel.Usage, spend *common.Spend) {
	if usage == nil || usage.CostInUsdTicks <= 0 {
		return
	}
	ticksSpend := float64(xai.SpendTokensFromCostTicks(usage.CostInUsdTicks))
	if billingRule == 1 || spend.TotalSpendTokens == 0 {
		spend.TotalSpendTokens = ticksSpend
	}
}

// 官方 usage 没有 token 明细时，不要留下输入/输出全是 0 的计费项。
func alignTicksOnlySpend(spend *common.Spend, usage *smodel.Usage) {
	if spend == nil || usage == nil || usage.CostInUsdTicks <= 0 || usageHasTokenBreakdown(usage) {
		return
	}
	clearEmptyTokenSpend(spend)
	total := spend.TotalSpendTokens
	switch {
	case spend.ImageGeneration != nil || spend.Image != nil:
		if spend.Image == nil {
			spend.Image = new(common.ImageSpend)
		}
		spend.Image.SpendTokens = total
		spend.ImageGeneration = nil
	case spend.LayerDecomp != nil:
		if spend.LayerDecomp.N <= 0 {
			spend.LayerDecomp.N = 1
		}
		spend.LayerDecomp.SpendTokens = total
	case spend.VideoGeneration != nil:
		spend.VideoGeneration.SpendTokens = total
	case spend.Once != nil:
		spend.Once.SpendTokens = total
	default:
		spend.Once = &common.OnceSpend{SpendTokens: total}
	}
}

func usageHasTokenBreakdown(usage *smodel.Usage) bool {
	if usage == nil {
		return false
	}
	return usage.PromptTokens > 0 || usage.CompletionTokens > 0 ||
		usage.InputTokens > 0 || usage.OutputTokens > 0 || usage.TotalTokens > 0 ||
		usage.PromptTokensDetails.TextTokens > 0 || usage.PromptTokensDetails.ImageTokens > 0 ||
		usage.PromptTokensDetails.CachedTokens > 0 || usage.PromptTokensDetails.AudioTokens > 0 ||
		usage.InputTokensDetails.TextTokens > 0 || usage.InputTokensDetails.ImageTokens > 0 ||
		usage.InputTokensDetails.CachedTokens > 0 ||
		usage.CompletionTokensDetails.TextTokens > 0 || usage.CompletionTokensDetails.ImageTokens > 0 ||
		usage.CompletionTokensDetails.ReasoningTokens > 0 || usage.CompletionTokensDetails.AudioTokens > 0 ||
		usage.OutputTokensDetails.TextTokens > 0 || usage.OutputTokensDetails.ImageTokens > 0 ||
		usage.OutputTokensDetails.ReasoningTokens > 0 ||
		usage.CacheReadInputTokens > 0
}

func clearEmptyTokenSpend(spend *common.Spend) {
	if spend.Text != nil && spend.Text.InputTokens == 0 && spend.Text.OutputTokens == 0 && spend.Text.ReasoningTokens == 0 {
		spend.Text = nil
	}
	if spend.TextCache != nil && spend.TextCache.ReadTokens == 0 && spend.TextCache.WriteTokens == 0 {
		spend.TextCache = nil
	}
	if spend.Image != nil && spend.Image.InputTokens == 0 && spend.Image.OutputTokens == 0 {
		spend.Image = nil
	}
	if spend.ImageCache != nil && spend.ImageCache.ReadTokens == 0 {
		spend.ImageCache = nil
	}
}

// 决定是否用图像生成/一次价覆盖总额.
// 模型只有按次类计费项时, 直接按模型配置; 否则: 分组只按 tokens 则跳过, 密钥没选按次则不用一次价.
func onceBillingFlags(items []string, groupMethods, appKeyMethods []int) (billImageGeneration, billOnce bool) {

	onlyOnceItems := len(items) > 0

	for _, item := range items {
		if item != "once" && item != "image_generation" {
			onlyOnceItems = false
			break
		}
	}

	if onlyOnceItems {
		return true, true
	}

	billImageGeneration = len(groupMethods) != 1 || groupMethods[0] != 1
	billOnce = billImageGeneration && (len(appKeyMethods) == 0 || slices.Contains(appKeyMethods, 2))

	return
}

func ensureTokenSpendItems(spend *common.Spend) {

	if spend == nil {
		return
	}

	for _, item := range spend.BillingItems {
		switch item {
		case "text":
			if spend.Text == nil {
				spend.Text = new(common.TextSpend)
			}
		case "text_cache":
			if spend.TextCache == nil {
				spend.TextCache = new(common.CacheSpend)
			}
		case "image":
			if spend.Image == nil {
				spend.Image = new(common.ImageSpend)
			}
		case "image_cache":
			if spend.ImageCache == nil {
				spend.ImageCache = new(common.CacheSpend)
			}
		}
	}
}

func EnsureSpendPricing(spend *common.Spend, pricing common.Pricing) {

	if spend == nil {
		return
	}

	if spend.Text != nil && spend.Text.Pricing == nil && len(pricing.Text) > 0 {
		spend.Text.Pricing = pricing.Text[0]
	}

	if spend.TextCache != nil && spend.TextCache.Pricing == nil && len(pricing.TextCache) > 0 {
		spend.TextCache.Pricing = pricing.TextCache[0]
	}

	if spend.Image != nil && spend.Image.Pricing == nil {
		spend.Image.Pricing = pricing.Image
	}

	if spend.ImageCache != nil && spend.ImageCache.Pricing == nil {
		spend.ImageCache.Pricing = pricing.ImageCache
	}

	if spend.Once != nil && spend.Once.Pricing == nil {
		spend.Once.Pricing = pricing.Once
	}
}

func SanitizeSpendForStore(spend *common.Spend) {

	if spend == nil {
		return
	}

	billImageGeneration, billOnce := onceBillingFlags(spend.BillingItems, spend.GroupBillingMethods, spend.AppKeyBillingMethods)
	if billOnce {
		return
	}

	spend.Once = nil
	if !billImageGeneration {
		spend.ImageGeneration = nil
	}

	if len(spend.BillingItems) == 0 {
		return
	}

	items := make([]string, 0, len(spend.BillingItems))
	for _, item := range spend.BillingItems {
		if item == "once" || (!billImageGeneration && item == "image_generation") {
			continue
		}
		items = append(items, item)
	}

	spend.BillingItems = items
}
