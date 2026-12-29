package statistics

import (
	"context"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
	"github.com/iimeta/fastapi-admin/v2/internal/model/do"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/db"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// 统计任务
func (s *sStatistics) StatisticsTask(ctx context.Context) {

	logger.Info(ctx, "sStatistics StatisticsTask start")

	now := gtime.TimestampMilli()

	mutex := s.statisticsRedsync.NewMutex(consts.TASK_STATISTICS_LOCK_KEY, redsync.WithExpiry(config.Cfg.Statistics.LockMinutes*time.Minute))
	if err := mutex.LockContext(ctx); err != nil {
		logger.Info(ctx, "sStatistics StatisticsTask", err)
		logger.Debugf(ctx, "sStatistics StatisticsTask end time: %d", gtime.TimestampMilli()-now)
		return
	}
	logger.Debug(ctx, "sStatistics StatisticsTask lock")

	defer func() {
		if ok, err := mutex.UnlockContext(ctx); !ok || err != nil {
			logger.Error(ctx, err)
		} else {
			logger.Debug(ctx, "sStatistics StatisticsTask unlock")
		}
		logger.Debugf(ctx, "sStatistics StatisticsTask end time: %d", gtime.TimestampMilli()-now)
	}()

	// 统计文本数据
	s.StatisticsData(ctx, dao.LOG_TEXT, "updated_at_1_is_smart_match_-1_is_retry_-1", consts.STATISTICS_LOG_TEXT_LAST_TIME_KEY, consts.STATISTICS_LOG_TEXT_LAST_ID_KEY)
	// 统计绘图数据
	s.StatisticsData(ctx, dao.LOG_IMAGE, "updated_at_1_is_smart_match_-1_is_retry_-1", consts.STATISTICS_LOG_IMAGE_LAST_TIME_KEY, consts.STATISTICS_LOG_IMAGE_LAST_ID_KEY)
	// 统计音频数据
	s.StatisticsData(ctx, dao.LOG_AUDIO, "", consts.STATISTICS_LOG_AUDIO_LAST_TIME_KEY, consts.STATISTICS_LOG_AUDIO_LAST_ID_KEY)
	// 统计视频数据
	s.StatisticsData(ctx, dao.LOG_VIDEO, "", consts.STATISTICS_LOG_VIDEO_LAST_TIME_KEY, consts.STATISTICS_LOG_VIDEO_LAST_ID_KEY)
	// 统计文件数据
	s.StatisticsData(ctx, dao.LOG_FILE, "", consts.STATISTICS_LOG_FILE_LAST_TIME_KEY, consts.STATISTICS_LOG_FILE_LAST_ID_KEY)
	// 统计批处理数据
	s.StatisticsData(ctx, dao.LOG_BATCH, "", consts.STATISTICS_LOG_BATCH_LAST_TIME_KEY, consts.STATISTICS_LOG_BATCH_LAST_ID_KEY)
	// 统计通用数据
	s.StatisticsData(ctx, dao.LOG_GENERAL, "", consts.STATISTICS_LOG_GENERAL_LAST_TIME_KEY, consts.STATISTICS_LOG_GENERAL_LAST_ID_KEY)

	if _, err := redis.Set(ctx, consts.TASK_STATISTICS_END_TIME_KEY, gtime.TimestampMilli()); err != nil {
		logger.Error(ctx, err)
	}
}

// 统计数据
func (s *sStatistics) StatisticsData(ctx context.Context, collection, index, lastTimeKey, lastIdKey string) {

	logger.Debugf(ctx, "sStatistics StatisticsData collection: %s start", collection)

	now := gtime.TimestampMilli()

	defer func() {
		logger.Debugf(ctx, "sStatistics StatisticsData collection: %s end time: %d", collection, gtime.TimestampMilli()-now)
	}()

	// 增量游标: 优先数据库(真相源), 数据库没有再回退Redis; 防御性取较大的 last_time(只进不退)
	var (
		lastTime  int64
		lastId    string
		cursorId  string
		hasCursor bool
	)

	if cursor, err := dao.StatisticsCursor.FindOne(ctx, bson.M{"collection": collection}); err == nil && cursor != nil {
		cursorId = cursor.Id
		lastTime = cursor.LastTime
		lastId = cursor.LastId
		hasCursor = true
	}

	if redisLastTime, err := redis.GetInt64(ctx, lastTimeKey); err != nil {
		logger.Error(ctx, err)
		if !hasCursor {
			// 数据库、Redis 都拿不到游标, 放弃本轮, 避免从0全量重扫导致统计翻倍
			return
		}
	} else if redisLastTime > lastTime {
		lastTime = redisLastTime
		if redisLastId, err := redis.GetStr(ctx, lastIdKey); err != nil {
			logger.Error(ctx, err)
		} else {
			lastId = redisLastId
		}
	}

	filter := bson.M{
		"updated_at": bson.M{
			"$gte": lastTime,
		},
		"is_smart_match": bson.M{"$ne": true},
		"is_retry":       bson.M{"$ne": true},
	}

	findOptions := &dao.FindOptions{
		SortFields:    []string{"updated_at"},
		Index:         index,
		IncludeFields: []string{"_id", "user_id", "app_id", "model_id", "model", "spend", "req_date", "status", "rid", "creator", "updated_at"},
	}

	results, err := dao.NewMongoDB[entity.StatisticsData](db.DefaultDatabase, collection).FindByPage(ctx, &db.Paging{Page: 1, PageSize: config.Cfg.Statistics.Limit}, filter, findOptions)
	if err != nil {
		logger.Error(ctx, err)
		return
	}

	userMap := make(map[string]map[int]*entity.StatisticsUser)                     // map[req_date][user_id]entity.StatisticsUser
	userModelStatMap := make(map[string]map[int]map[string]*common.ModelStat)      // map[req_date][user_id][model_id]common.ModelStat
	userGroupStatMap := make(map[string]map[int]map[string]*common.GroupStat)      // map[req_date][user_id][group_id]common.GroupStat
	appMap := make(map[string]map[int]*entity.StatisticsApp)                       // map[req_date][app_id]entity.StatisticsApp
	appModelStatMap := make(map[string]map[int]map[string]*common.ModelStat)       // map[req_date][app_id][model_id]common.ModelStat
	appGroupStatMap := make(map[string]map[int]map[string]*common.GroupStat)       // map[req_date][app_id][group_id]common.GroupStat
	appKeyMap := make(map[string]map[string]*entity.StatisticsAppKey)              // map[req_date][app_key]entity.StatisticsAppKey
	appKeyModelStatMap := make(map[string]map[string]map[string]*common.ModelStat) // map[req_date][app_key][model_id]common.ModelStat
	appKeyGroupStatMap := make(map[string]map[string]map[string]*common.GroupStat) // map[req_date][app_key][group_id]common.GroupStat

	for _, result := range results {

		if result.Id == lastId && result.UpdatedAt == lastTime {
			continue
		}

		lastTime = result.UpdatedAt
		lastId = result.Id

		tokenStat := spendTokenStat(result.Spend)

		if userMap[result.ReqDate] == nil {
			userMap[result.ReqDate] = make(map[int]*entity.StatisticsUser)
			userModelStatMap[result.ReqDate] = make(map[int]map[string]*common.ModelStat)
			userGroupStatMap[result.ReqDate] = make(map[int]map[string]*common.GroupStat)
		}

		user := userMap[result.ReqDate][result.UserId]
		if user == nil {

			if user, err = dao.StatisticsUser.FindOne(ctx, bson.M{"stat_date": result.ReqDate, "user_id": result.UserId}); err != nil {
				user = &entity.StatisticsUser{
					UserId:   result.UserId,
					StatDate: result.ReqDate,
					StatTime: gtime.NewFromStrFormat(result.ReqDate, time.DateOnly).TimestampMilli(),
					Rid:      result.Rid,
				}
			}

			userMap[result.ReqDate][result.UserId] = user

			if userModelStatMap[result.ReqDate][result.UserId] == nil {
				userModelStatMap[result.ReqDate][result.UserId] = make(map[string]*common.ModelStat)
			}
			if userGroupStatMap[result.ReqDate][result.UserId] == nil {
				userGroupStatMap[result.ReqDate][result.UserId] = make(map[string]*common.GroupStat)
			}

			for _, modelStat := range user.ModelStats {
				userModelStatMap[result.ReqDate][result.UserId][modelStat.ModelId] = modelStat
			}
			for _, groupStat := range user.GroupStats {
				userGroupStatMap[result.ReqDate][result.UserId][groupStat.GroupId] = groupStat
			}
		}

		userModelStat := userModelStatMap[result.ReqDate][result.UserId][result.ModelId]
		if userModelStat == nil {
			userModelStat = &common.ModelStat{
				ModelId: result.ModelId,
				Model:   result.Model,
			}
			userModelStatMap[result.ReqDate][result.UserId][result.ModelId] = userModelStat
		}

		user.Total += 1
		user.Tokens += int(result.Spend.TotalSpendTokens)
		user.InputTokens += tokenStat.InputTokens
		user.OutputTokens += tokenStat.OutputTokens
		user.ReasoningTokens += tokenStat.ReasoningTokens
		user.CacheReadTokens += tokenStat.CacheReadTokens
		user.CacheWriteTokens += tokenStat.CacheWriteTokens
		userModelStat.Total += 1
		userModelStat.Tokens += result.Spend.TotalSpendTokens
		userModelStat.InputTokens += tokenStat.InputTokens
		userModelStat.OutputTokens += tokenStat.OutputTokens
		userModelStat.ReasoningTokens += tokenStat.ReasoningTokens
		userModelStat.CacheReadTokens += tokenStat.CacheReadTokens
		userModelStat.CacheWriteTokens += tokenStat.CacheWriteTokens

		if result.Status != 1 {
			user.Abnormal += 1
			user.AbnormalTokens += int(result.Spend.TotalSpendTokens)
			userModelStat.Abnormal += 1
			userModelStat.AbnormalTokens += result.Spend.TotalSpendTokens
		}

		incrGroupStat(userGroupStatMap[result.ReqDate][result.UserId], result.Spend, tokenStat, result.Status)

		if appMap[result.ReqDate] == nil {
			appMap[result.ReqDate] = make(map[int]*entity.StatisticsApp)
			appModelStatMap[result.ReqDate] = make(map[int]map[string]*common.ModelStat)
			appGroupStatMap[result.ReqDate] = make(map[int]map[string]*common.GroupStat)
		}

		app := appMap[result.ReqDate][result.AppId]
		if app == nil {

			if app, err = dao.StatisticsApp.FindOne(ctx, bson.M{"stat_date": result.ReqDate, "app_id": result.AppId}); err != nil {
				app = &entity.StatisticsApp{
					UserId:   result.UserId,
					AppId:    result.AppId,
					StatDate: result.ReqDate,
					StatTime: gtime.NewFromStrFormat(result.ReqDate, time.DateOnly).TimestampMilli(),
					Rid:      result.Rid,
				}
			}

			appMap[result.ReqDate][result.AppId] = app

			if appModelStatMap[result.ReqDate][result.AppId] == nil {
				appModelStatMap[result.ReqDate][result.AppId] = make(map[string]*common.ModelStat)
			}
			if appGroupStatMap[result.ReqDate][result.AppId] == nil {
				appGroupStatMap[result.ReqDate][result.AppId] = make(map[string]*common.GroupStat)
			}

			for _, modelStat := range app.ModelStats {
				appModelStatMap[result.ReqDate][result.AppId][modelStat.ModelId] = modelStat
			}
			for _, groupStat := range app.GroupStats {
				appGroupStatMap[result.ReqDate][result.AppId][groupStat.GroupId] = groupStat
			}
		}

		appModelStat := appModelStatMap[result.ReqDate][result.AppId][result.ModelId]
		if appModelStat == nil {
			appModelStat = &common.ModelStat{
				ModelId: result.ModelId,
				Model:   result.Model,
			}
			appModelStatMap[result.ReqDate][result.AppId][result.ModelId] = appModelStat
		}

		app.Total += 1
		app.Tokens += int(result.Spend.TotalSpendTokens)
		app.InputTokens += tokenStat.InputTokens
		app.OutputTokens += tokenStat.OutputTokens
		app.ReasoningTokens += tokenStat.ReasoningTokens
		app.CacheReadTokens += tokenStat.CacheReadTokens
		app.CacheWriteTokens += tokenStat.CacheWriteTokens
		appModelStat.Total += 1
		appModelStat.Tokens += result.Spend.TotalSpendTokens
		appModelStat.InputTokens += tokenStat.InputTokens
		appModelStat.OutputTokens += tokenStat.OutputTokens
		appModelStat.ReasoningTokens += tokenStat.ReasoningTokens
		appModelStat.CacheReadTokens += tokenStat.CacheReadTokens
		appModelStat.CacheWriteTokens += tokenStat.CacheWriteTokens

		if result.Status != 1 {
			app.Abnormal += 1
			app.AbnormalTokens += int(result.Spend.TotalSpendTokens)
			appModelStat.Abnormal += 1
			appModelStat.AbnormalTokens += result.Spend.TotalSpendTokens
		}

		incrGroupStat(appGroupStatMap[result.ReqDate][result.AppId], result.Spend, tokenStat, result.Status)

		if appKeyMap[result.ReqDate] == nil {
			appKeyMap[result.ReqDate] = make(map[string]*entity.StatisticsAppKey)
			appKeyModelStatMap[result.ReqDate] = make(map[string]map[string]*common.ModelStat)
			appKeyGroupStatMap[result.ReqDate] = make(map[string]map[string]*common.GroupStat)
		}

		appKey := appKeyMap[result.ReqDate][result.Creator]
		if appKey == nil {

			if appKey, err = dao.StatisticsAppKey.FindOne(ctx, bson.M{"stat_date": result.ReqDate, "app_key": result.Creator}); err != nil {
				appKey = &entity.StatisticsAppKey{
					UserId:   result.UserId,
					AppId:    result.AppId,
					AppKey:   result.Creator,
					StatDate: result.ReqDate,
					StatTime: gtime.NewFromStrFormat(result.ReqDate, time.DateOnly).TimestampMilli(),
					Rid:      result.Rid,
				}
			}

			appKeyMap[result.ReqDate][result.Creator] = appKey

			if appKeyModelStatMap[result.ReqDate][result.Creator] == nil {
				appKeyModelStatMap[result.ReqDate][result.Creator] = make(map[string]*common.ModelStat)
			}
			if appKeyGroupStatMap[result.ReqDate][result.Creator] == nil {
				appKeyGroupStatMap[result.ReqDate][result.Creator] = make(map[string]*common.GroupStat)
			}

			for _, modelStat := range appKey.ModelStats {
				appKeyModelStatMap[result.ReqDate][result.Creator][modelStat.ModelId] = modelStat
			}
			for _, groupStat := range appKey.GroupStats {
				appKeyGroupStatMap[result.ReqDate][result.Creator][groupStat.GroupId] = groupStat
			}
		}

		appKeyModelStat := appKeyModelStatMap[result.ReqDate][result.Creator][result.ModelId]
		if appKeyModelStat == nil {
			appKeyModelStat = &common.ModelStat{
				ModelId: result.ModelId,
				Model:   result.Model,
			}
			appKeyModelStatMap[result.ReqDate][result.Creator][result.ModelId] = appKeyModelStat
		}

		appKey.Total += 1
		appKey.Tokens += int(result.Spend.TotalSpendTokens)
		appKey.InputTokens += tokenStat.InputTokens
		appKey.OutputTokens += tokenStat.OutputTokens
		appKey.ReasoningTokens += tokenStat.ReasoningTokens
		appKey.CacheReadTokens += tokenStat.CacheReadTokens
		appKey.CacheWriteTokens += tokenStat.CacheWriteTokens
		appKeyModelStat.Total += 1
		appKeyModelStat.Tokens += result.Spend.TotalSpendTokens
		appKeyModelStat.InputTokens += tokenStat.InputTokens
		appKeyModelStat.OutputTokens += tokenStat.OutputTokens
		appKeyModelStat.ReasoningTokens += tokenStat.ReasoningTokens
		appKeyModelStat.CacheReadTokens += tokenStat.CacheReadTokens
		appKeyModelStat.CacheWriteTokens += tokenStat.CacheWriteTokens

		if result.Status != 1 {
			appKey.Abnormal += 1
			appKey.AbnormalTokens += int(result.Spend.TotalSpendTokens)
			appKeyModelStat.Abnormal += 1
			appKeyModelStat.AbnormalTokens += result.Spend.TotalSpendTokens
		}

		incrGroupStat(appKeyGroupStatMap[result.ReqDate][result.Creator], result.Spend, tokenStat, result.Status)
	}

	for reqDate, data := range userMap {
		for userId, user := range data {

			modelStats := make([]*common.ModelStat, 0)
			for _, modelStat := range userModelStatMap[reqDate][userId] {
				modelStats = append(modelStats, modelStat)
			}

			statisticsUser := &do.StatisticsUser{
				UserId:           user.UserId,
				StatDate:         user.StatDate,
				StatTime:         user.StatTime,
				Total:            user.Total,
				Tokens:           user.Tokens,
				Abnormal:         user.Abnormal,
				AbnormalTokens:   user.AbnormalTokens,
				InputTokens:      user.InputTokens,
				OutputTokens:     user.OutputTokens,
				ReasoningTokens:  user.ReasoningTokens,
				CacheReadTokens:  user.CacheReadTokens,
				CacheWriteTokens: user.CacheWriteTokens,
				ModelStats:       modelStats,
				GroupStats:       collectGroupStats(userGroupStatMap[reqDate][userId]),
				Rid:              user.Rid,
				Creator:          user.Creator,
				CreatedAt:        user.CreatedAt,
			}

			if user.Id != "" {
				if err = dao.StatisticsUser.UpdateById(ctx, user.Id, statisticsUser); err != nil {
					logger.Error(ctx, err)
				}
			} else {
				if _, err = dao.StatisticsUser.Insert(ctx, statisticsUser); err != nil {
					logger.Error(ctx, err)
				}
			}
		}
	}

	for reqDate, data := range appMap {
		for appId, app := range data {

			modelStats := make([]*common.ModelStat, 0)
			for _, modelStat := range appModelStatMap[reqDate][appId] {
				modelStats = append(modelStats, modelStat)
			}

			statisticsApp := &do.StatisticsApp{
				UserId:           app.UserId,
				AppId:            app.AppId,
				StatDate:         app.StatDate,
				StatTime:         app.StatTime,
				Total:            app.Total,
				Tokens:           app.Tokens,
				Abnormal:         app.Abnormal,
				AbnormalTokens:   app.AbnormalTokens,
				InputTokens:      app.InputTokens,
				OutputTokens:     app.OutputTokens,
				ReasoningTokens:  app.ReasoningTokens,
				CacheReadTokens:  app.CacheReadTokens,
				CacheWriteTokens: app.CacheWriteTokens,
				ModelStats:       modelStats,
				GroupStats:       collectGroupStats(appGroupStatMap[reqDate][appId]),
				Rid:              app.Rid,
				Creator:          app.Creator,
				CreatedAt:        app.CreatedAt,
			}

			if app.Id != "" {
				if err = dao.StatisticsApp.UpdateById(ctx, app.Id, statisticsApp); err != nil {
					logger.Error(ctx, err)
				}
			} else {
				if _, err = dao.StatisticsApp.Insert(ctx, statisticsApp); err != nil {
					logger.Error(ctx, err)
				}
			}
		}
	}

	for reqDate, data := range appKeyMap {
		for app_key, appKey := range data {

			modelStats := make([]*common.ModelStat, 0)
			for _, modelStat := range appKeyModelStatMap[reqDate][app_key] {
				modelStats = append(modelStats, modelStat)
			}

			statisticsAppKey := &do.StatisticsAppKey{
				UserId:           appKey.UserId,
				AppId:            appKey.AppId,
				AppKey:           appKey.AppKey,
				StatDate:         appKey.StatDate,
				StatTime:         appKey.StatTime,
				Total:            appKey.Total,
				Tokens:           appKey.Tokens,
				Abnormal:         appKey.Abnormal,
				AbnormalTokens:   appKey.AbnormalTokens,
				InputTokens:      appKey.InputTokens,
				OutputTokens:     appKey.OutputTokens,
				ReasoningTokens:  appKey.ReasoningTokens,
				CacheReadTokens:  appKey.CacheReadTokens,
				CacheWriteTokens: appKey.CacheWriteTokens,
				ModelStats:       modelStats,
				GroupStats:       collectGroupStats(appKeyGroupStatMap[reqDate][app_key]),
				Rid:              appKey.Rid,
				Creator:          appKey.Creator,
				CreatedAt:        appKey.CreatedAt,
			}

			if appKey.Id != "" {
				if err = dao.StatisticsAppKey.UpdateById(ctx, appKey.Id, statisticsAppKey); err != nil {
					logger.Error(ctx, err)
				}
			} else {
				if _, err = dao.StatisticsAppKey.Insert(ctx, statisticsAppKey); err != nil {
					logger.Error(ctx, err)
				}
			}
		}
	}

	// 写入数据库游标(真相源, 统一雪花ID: 有则更新, 无则插入)
	statisticsCursor := &do.StatisticsCursor{
		Collection: collection,
		LastId:     lastId,
		LastTime:   lastTime,
	}

	if cursorId != "" {
		if err = dao.StatisticsCursor.UpdateById(ctx, cursorId, statisticsCursor); err != nil {
			logger.Error(ctx, err)
		}
	} else {
		if _, err = dao.StatisticsCursor.Insert(ctx, statisticsCursor); err != nil {
			logger.Error(ctx, err)
		}
	}

	// 同步写入Redis(保留兼容)
	if _, err = redis.Set(ctx, lastTimeKey, lastTime); err != nil {
		logger.Error(ctx, err)
	}

	if _, err = redis.Set(ctx, lastIdKey, lastId); err != nil {
		logger.Error(ctx, err)
	}

	if int64(len(results)) == config.Cfg.Statistics.Limit {
		s.StatisticsData(ctx, collection, index, lastTimeKey, lastIdKey)
	}
}

// 计费项 token 用量分类汇总
type tokenStat struct {
	InputTokens      int64 // 输入Token数
	OutputTokens     int64 // 输出Token数
	ReasoningTokens  int64 // 思考Token数
	CacheReadTokens  int64 // 缓存读取Token数
	CacheWriteTokens int64 // 缓存写入Token数
}

// 将各计费项的 token 用量按同类合并归集
func spendTokenStat(spend common.Spend) tokenStat {

	var stat tokenStat

	if spend.Text != nil {
		stat.InputTokens += int64(spend.Text.InputTokens)
		stat.OutputTokens += int64(spend.Text.OutputTokens)
		stat.ReasoningTokens += int64(spend.Text.ReasoningTokens)
	}

	if spend.TieredText != nil {
		stat.InputTokens += int64(spend.TieredText.InputTokens)
		stat.OutputTokens += int64(spend.TieredText.OutputTokens)
		stat.ReasoningTokens += int64(spend.TieredText.ReasoningTokens)
	}

	if spend.Image != nil {
		stat.InputTokens += int64(spend.Image.InputTokens)
		stat.OutputTokens += int64(spend.Image.OutputTokens)
	}

	if spend.Audio != nil {
		stat.InputTokens += int64(spend.Audio.InputTokens)
		stat.OutputTokens += int64(spend.Audio.OutputTokens)
	}

	if spend.Video != nil {
		stat.InputTokens += int64(spend.Video.InputTokens)
		stat.OutputTokens += int64(spend.Video.OutputTokens)
	}

	if spend.VideoGeneration != nil {
		stat.InputTokens += int64(spend.VideoGeneration.InputTokens)
	}

	if spend.Once != nil {
		stat.InputTokens += int64(spend.Once.InputTokens)
		stat.OutputTokens += int64(spend.Once.OutputTokens)
	}

	stat.CacheReadTokens += cacheReadTokens(spend.TextCache)
	stat.CacheWriteTokens += cacheWriteTokens(spend.TextCache)

	stat.CacheReadTokens += cacheReadTokens(spend.TieredTextCache)
	stat.CacheWriteTokens += cacheWriteTokens(spend.TieredTextCache)

	stat.CacheReadTokens += cacheReadTokens(spend.ImageCache)

	stat.CacheReadTokens += cacheReadTokens(spend.AudioCache)

	return stat
}

// 取缓存读取Token数
func cacheReadTokens(cache *common.CacheSpend) int64 {
	if cache == nil {
		return 0
	}
	return int64(cache.ReadTokens)
}

// 取缓存写入Token数(普通写入 + 5分钟写入 + 1小时写入), OpenAI 的 30分钟/12小时写入已包含在普通写入里
func cacheWriteTokens(cache *common.CacheSpend) int64 {
	if cache == nil {
		return 0
	}
	return int64(cache.WriteTokens) + int64(cache.Write5MTokens) + int64(cache.Write1HTokens)
}

// 取日志分组键: 无分组时记为未分组
func spendGroupKey(spend common.Spend) (string, string) {

	groupId := spend.GroupId
	groupName := spend.GroupName
	if groupId == "" {
		groupId = consts.STATISTICS_UNGROUPED_ID
		if groupName == "" {
			groupName = consts.STATISTICS_UNGROUPED_NAME
		}
	} else if groupName == "" {
		groupName = groupId
	}

	return groupId, groupName
}

// 累加分组统计
func incrGroupStat(statMap map[string]*common.GroupStat, spend common.Spend, token tokenStat, status int) {

	if statMap == nil {
		return
	}

	groupId, groupName := spendGroupKey(spend)
	groupStat := statMap[groupId]
	if groupStat == nil {
		groupStat = &common.GroupStat{
			GroupId:   groupId,
			GroupName: groupName,
		}
		statMap[groupId] = groupStat
	} else if groupName != "" {
		groupStat.GroupName = groupName
	}

	groupStat.Total += 1
	groupStat.Tokens += spend.TotalSpendTokens
	groupStat.InputTokens += token.InputTokens
	groupStat.OutputTokens += token.OutputTokens
	groupStat.ReasoningTokens += token.ReasoningTokens
	groupStat.CacheReadTokens += token.CacheReadTokens
	groupStat.CacheWriteTokens += token.CacheWriteTokens

	if status != 1 {
		groupStat.Abnormal += 1
		groupStat.AbnormalTokens += spend.TotalSpendTokens
	}
}

// 将分组统计 map 转为切片
func collectGroupStats(m map[string]*common.GroupStat) []*common.GroupStat {

	stats := make([]*common.GroupStat, 0, len(m))
	for _, s := range m {
		stats = append(stats, s)
	}

	return stats
}
