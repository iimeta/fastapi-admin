package common

import (
	"math"

	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
)

// OpenAI 30 分钟/12 小时缓存写入. 只在配置了分档价格并且上游返回了写入量时生效, 其他情况扣费不变.
// 官方目前的批处理用量只有读取量没有写入量, 上游(如中转)返回了才会计费.
func cacheTTLWrite(usage smodel.Usage, spend *common.Spend) {

	cache := spend.TextCache
	if cache == nil || cache.Pricing == nil || cache.Pricing.Write30MRatio <= 0 && cache.Pricing.Write12HRatio <= 0 {
		return
	}

	writeTokens, details := usage.InputTokensDetails.CacheWriteTokens, usage.InputTokensDetails.CacheWriteTokensDetails
	if writeTokens <= 0 && details == nil {
		writeTokens, details = usage.PromptTokensDetails.CacheWriteTokens, usage.PromptTokensDetails.CacheWriteTokensDetails
	}

	if details != nil {
		cache.Write30MTokens, cache.Write12HTokens = max(details.Ttl30MTokens, 0), max(details.Ttl12HTokens, 0)
	}

	// 明细没覆盖到的部分按官方默认的 30 分钟算
	cache.Write30MTokens += max(writeTokens-cache.Write30MTokens-cache.Write12HTokens, 0)

	cache.WriteTokens = cache.Write30MTokens + cache.Write12HTokens
	if cache.WriteTokens <= 0 {
		return
	}

	// 只配了一部分时依次用普通写入价格、30分钟写入价格代替, 和网关一致
	write30MRatio, write12HRatio := cache.Pricing.Write30MRatio, cache.Pricing.Write12HRatio
	if write30MRatio <= 0 {
		write30MRatio = cache.Pricing.WriteRatio
	}
	if write12HRatio <= 0 {
		if write12HRatio = cache.Pricing.WriteRatio; write12HRatio <= 0 {
			write12HRatio = write30MRatio
		}
	}

	cache.SpendTokens += math.Ceil(float64(cache.Write30MTokens)*write30MRatio) + math.Ceil(float64(cache.Write12HTokens)*write12HRatio)

	// 输入Token数取自总输入时包含了写入的部分, 扣掉避免重复计费
	if text := spend.Text; text != nil && text.Pricing != nil && usage.InputTokensDetails.TextTokens <= 0 && text.InputTokens >= cache.WriteTokens {
		text.SpendTokens -= math.Ceil(float64(text.InputTokens) * text.Pricing.InputRatio)
		text.InputTokens -= cache.WriteTokens
		text.SpendTokens += math.Ceil(float64(text.InputTokens) * text.Pricing.InputRatio)
	}
}
