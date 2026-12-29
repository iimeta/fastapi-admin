package task_video

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"regexp"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	serrors "github.com/iimeta/fastapi-sdk/v2/errors"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"github.com/iimeta/fastapi-sdk/v2/sand"
	sutil "github.com/iimeta/fastapi-sdk/v2/util"
	goredis "github.com/redis/go-redis/v9"
)

// Sand.ai 按上游组织限速: 每60秒内创建、查询各20次, 原生接口和方舟兼容接口共用.
// 计数与网关共用, 键名、脚本和退避规则需要与网关的 internal/logic/common/sand_limit.go 保持一致

const (
	sandLimitCreate = "create"
	sandLimitQuery  = "query"

	sandDefaultRateLimit = 20
	sandCreatePercent    = 90
	sandPollPercent      = 75 // 剩余的查询次数留给网关刷新视频链接

	sandMinSeconds = 4 // 官方支持的最短时长
)

const sandLimitScript = `
local blocked = redis.call('PTTL', KEYS[2])
if blocked > 0 then return blocked end
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
local window = 63000
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now - window)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then
	local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
	return math.max(oldest[2] + window - now, 1)
end
redis.call('ZADD', KEYS[1], now, ARGV[2])
redis.call('PEXPIRE', KEYS[1], window)
return 0`

func isSand(provider *entity.Provider) bool {
	return provider != nil && provider.Code == sconsts.PROVIDER_SAND
}

// 查询和重新提交使用创建时的接口, OpenAI 格式的任务通过方舟兼容接口创建
func sandPath(taskVideo *entity.TaskVideo) string {
	if isOfficialVideoRequest(taskVideo) {
		return sand.TaskPath(taskVideo.RequestData)
	}
	return sand.ARK_PATH
}

func sandLimit(percent int) int {

	limit := sandDefaultRateLimit
	if config.Cfg.VideoTask.SandRateLimit > 0 {
		limit = config.Cfg.VideoTask.SandRateLimit
	}

	return max(limit*percent/100, 1)
}

// 申请一次上游调用, 次数用完或退避期间返回 false, 等下一轮再试
func acquireSandLimit(ctx context.Context, modelAgentId, kind string, percent int) bool {

	keys := []string{fmt.Sprintf(consts.SAND_LIMIT_KEY, modelAgentId, kind), fmt.Sprintf(consts.SAND_LIMIT_BLOCK_KEY, modelAgentId, kind)}

	wait, err := redis.UniversalClient.Eval(ctx, sandLimitScript, keys, sandLimit(percent), grand.S(16)).Int64()
	if err != nil {
		// 后台任务可以等, 计数不可用时不调用上游
		logger.Error(ctx, err)
		return false
	}

	return wait == 0
}

// 上游返回 429 时该渠道的同类调用按 10、20、40、60 秒退避
func observeSandLimit(ctx context.Context, modelAgentId, kind string, err error) {

	retryKey := fmt.Sprintf(consts.SAND_LIMIT_RETRY_KEY, modelAgentId, kind)

	if err == nil {
		if _, e := redis.Del(ctx, retryKey); e != nil {
			logger.Error(ctx, e)
		}
		return
	}

	if !isSandRateLimited(err) {
		return
	}

	count, e := redis.Incr(ctx, retryKey)
	if e == nil {
		_, e = redis.Expire(ctx, retryKey, 300)
	}

	if e == nil {
		delay := min(10*time.Second<<min(max(count-1, 0), 3), 60*time.Second) + rand.N(3*time.Second)
		e = redis.UniversalClient.Set(ctx, fmt.Sprintf(consts.SAND_LIMIT_BLOCK_KEY, modelAgentId, kind), 1, delay).Err()
	}

	if e != nil {
		logger.Error(ctx, e)
	}
}

func videoCreatedAge(taskVideo *entity.TaskVideo) time.Duration {
	return time.Duration(gtime.TimestampMilli()-taskVideo.CreatedAt) * time.Millisecond
}

func isSandRateLimited(err error) bool {
	upstream := &serrors.UpstreamError{}
	return errors.As(err, &upstream) && upstream.HttpStatusCode == http.StatusTooManyRequests
}

// 是否可以查询一次上游: 同一任务按间隔查询, 任务多时间隔随任务数拉长, 使每个任务都能轮到
func (s *sTaskVideo) acquireSandPoll(ctx context.Context, taskVideo *entity.TaskVideo) bool {

	active := 0
	if value, ok := s.sandActive.Load(taskVideo.ModelAgentId); ok {
		active = value.(int)
	}

	key := fmt.Sprintf(consts.SAND_POLL_KEY, taskVideo.Id)

	err := redis.UniversalClient.SetArgs(ctx, key, 1, goredis.SetArgs{Mode: "NX", TTL: sandPollInterval(videoSubmittedAge(taskVideo), active, sandLimit(sandPollPercent))}).Err()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			logger.Error(ctx, err)
		}
		return false
	}

	if acquireSandLimit(ctx, taskVideo.ModelAgentId, sandLimitQuery, sandPollPercent) {
		return true
	}

	// 没有轮到的任务下一轮继续参与
	if _, err = redis.Del(ctx, key); err != nil {
		logger.Error(ctx, err)
	}

	return false
}

func sandPollInterval(age time.Duration, active, limit int) time.Duration {

	interval := 15 * time.Second

	switch {
	case age >= 2*time.Hour:
		interval = 5 * time.Minute
	case age >= 30*time.Minute:
		interval = time.Minute
	case age >= 10*time.Minute:
		interval = 30 * time.Second
	}

	// 后台按固定周期执行, 间隔略短于周期的整数倍, 避免因误差多等一轮
	return max(interval, time.Duration(active)*time.Minute/time.Duration(limit)-5*time.Second)
}

// 统计各渠道需要轮询的任务数
func (s *sTaskVideo) countSandActive(taskVideos []*entity.TaskVideo) {

	active := make(map[string]int)
	for _, taskVideo := range taskVideos {
		if taskVideo.ProviderCode == sconsts.PROVIDER_SAND && videoPollHandle(taskVideo) != "" {
			active[taskVideo.ModelAgentId]++
		}
	}

	s.sandActive.Clear()
	for modelAgentId, count := range active {
		s.sandActive.Store(modelAgentId, count)
	}
}

// 直接下载查询响应中的链接, 不再占用上游的查询次数. 失败后由下一轮重新查询取得新链接
func downloadSandVideo(ctx context.Context, videoUrl string) ([]byte, error) {

	content, _, err := sutil.HttpQuiet(ctx, http.MethodGet, videoUrl, nil, nil, videoHTTPTimeout(), config.Cfg.Http.ProxyUrl, nil)
	if err == nil && len(content) == 0 {
		err = errors.New("downloaded video content is empty")
	}

	return content, err
}

// 上游没有返回时长, 且请求中也没有固定时长(duration 为 -1)时, 按视频文件的实际时长计费.
// 文件也无法读取时按官方最短时长计费并标记为估算, 不能算成0
func sandVideoSeconds(ctx context.Context, taskVideo *entity.TaskVideo, retrieve smodel.VideoJobResponse, filePath string) (seconds int, isEstimated bool) {

	var content []byte

	if filePath != "" {
		content = gfile.GetBytes(filePath)
	} else if retrieve.VideoUrl != "" {
		var err error
		if content, err = downloadSandVideo(ctx, retrieve.VideoUrl); err != nil {
			logger.Error(ctx, err)
		}
	}

	// 5 秒的视频实际是 5.04 秒, 取整得到官方的计费秒数
	if seconds = int(math.Round(sutil.Mp4Seconds(content))); seconds > 0 {
		return seconds, false
	}

	logger.Errorf(ctx, "sTaskVideo sandVideoSeconds task: %s duration unknown, billed as %d seconds", taskVideo.Id, sandMinSeconds)

	return sandMinSeconds, true
}

var sandAssetRegexp = regexp.MustCompile(`(?i)"assetId":|"url":"asset:`)

func hasSandAsset(taskVideo *entity.TaskVideo) bool {
	return taskVideo.ProviderCode == sconsts.PROVIDER_SAND && sandAssetRegexp.Match(gjson.MustEncode(taskVideo.RequestData))
}
