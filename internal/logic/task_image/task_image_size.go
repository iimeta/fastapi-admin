package task_image

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	stdimage "image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sort"
	"time"

	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/dao"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model/entity"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	sconsts "github.com/iimeta/fastapi-sdk/v2/consts"
	smodel "github.com/iimeta/fastapi-sdk/v2/model"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func loadImageSizeCheckGroup(ctx context.Context, logImage *entity.LogImage) *entity.Group {

	if logImage == nil || logImage.Spend.GroupId == "" {
		return nil
	}

	group, err := dao.Group.FindById(ctx, logImage.Spend.GroupId)
	if err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			logger.Error(ctx, err)
		}
		return nil
	}

	return group
}

func imageSizeCheckEnabled(group *entity.Group) bool {
	return group != nil && group.IsEnableImageSizeCheck
}

func imageSizeCheckMaxRetry(group *entity.Group, agentTotal int) int {

	if group != nil && group.ImageSizeCheckRetry > 0 {
		return group.ImageSizeCheckRetry
	}

	errRetry := 0
	if config.Cfg != nil && config.Cfg.Base != nil {
		errRetry = config.Cfg.Base.ErrRetry
	}

	if errRetry > 0 {
		return errRetry
	}
	if errRetry < 0 {
		return agentTotal
	}

	return 0
}

// 期望的图像宽高
type imageWH struct {
	W int
	H int
}

// 解析任务的期望宽高候选; 多个候选(未传比例)时, 校验时每张图取比例最接近的一个作为期望.
func expectedSizeFromTask(taskImage *entity.TaskImage) (candidates []imageWH, ok bool) {

	if taskImage == nil {
		return nil, false
	}

	if w, h := parseSizeWH(taskImage.Size); w > 0 && h > 0 {
		return []imageWH{{W: w, H: h}}, true
	}

	quality, aspectRatio := qualityRatioFromTask(taskImage)

	// Size 不是 WxH 时, 回退到入队时计费解析出的宽高, 避免 1K/空 size 直接跳过校验
	if taskImage.Width > 0 && taskImage.Height > 0 {
		// 未传比例时计费默认按 1:1 解析宽高, 但上游会按参考图比例出图, 改为取该档位下全部比例的候选
		if aspectRatio == "" {
			if tier := resolutionTierOf1x1(taskImage.Width, taskImage.Height); tier != "" {
				return expectedGoogleImageSize(tier, "")
			}
		}
		return []imageWH{{W: taskImage.Width, H: taskImage.Height}}, true
	}

	return expectedGoogleImageSize(quality, aspectRatio)
}

// 从任务的 Size/Quality/RequestData 解析分辨率档位和比例
func qualityRatioFromTask(taskImage *entity.TaskImage) (quality, aspectRatio string) {

	quality, aspectRatio = splitQualityRatio(taskImage.Size)
	if quality == "" {
		quality = taskImage.Quality
	}
	if taskImage.RequestData != nil {
		if quality == "" {
			if v, _ := taskImage.RequestData["quality"].(string); v != "" {
				quality = v
			}
			if v, _ := taskImage.RequestData["size"].(string); gstr.HasSuffix(v, "K") {
				quality = v
			}
		}
		if aspectRatio == "" {
			if v, _ := taskImage.RequestData["aspect_ratio"].(string); v != "" {
				aspectRatio = v
			}
		}
	}

	return quality, aspectRatio
}

// 从 Google imageSize(1K/2K/4K/8K) + aspectRatio 解析期望宽高候选, 与网关 common.ExpectedGoogleImageSize 口径一致.
// 分辨率和比例都未传时 ok=false, 调用方应跳过校验.
// 传了比例: 返回 档位+比例 对应的 1 个候选(未传档位默认 1K).
// 未传比例: 上游会按参考图比例出图, 返回该档位下所有比例的候选, 校验时取比例最接近实际图的一个.
func expectedGoogleImageSize(imageSize, aspectRatio string) (candidates []imageWH, ok bool) {

	imageSize = gstr.Trim(imageSize)
	aspectRatio = gstr.Trim(aspectRatio)

	if imageSize == "" && aspectRatio == "" {
		return nil, false
	}

	if imageSize == "" {
		imageSize = "1K"
	}
	if !gstr.HasSuffix(imageSize, "K") {
		return nil, false
	}

	if aspectRatio != "" {
		width, height := parseSizeWH(sconsts.IMAGE_RESOLUTION_RATIO[imageSize+aspectRatio])
		if width > 0 && height > 0 {
			return []imageWH{{W: width, H: height}}, true
		}
		return nil, false
	}

	// 排序保证候选顺序稳定
	keys := make([]string, 0, len(sconsts.IMAGE_RESOLUTION_RATIO))
	for key := range sconsts.IMAGE_RESOLUTION_RATIO {
		if gstr.HasPrefix(key, imageSize) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		if width, height := parseSizeWH(sconsts.IMAGE_RESOLUTION_RATIO[key]); width > 0 && height > 0 {
			candidates = append(candidates, imageWH{W: width, H: height})
		}
	}

	return candidates, len(candidates) > 0
}

// 宽高恰好是某档位的 1:1 尺寸时返回该档位(如 8K), 否则返回空.
// 用于识别计费在未传比例时按 1:1 默认算出的宽高.
func resolutionTierOf1x1(width, height int) string {

	for key, size := range sconsts.IMAGE_RESOLUTION_RATIO {

		if !gstr.HasSuffix(key, "1:1") {
			continue
		}

		tier := key[:len(key)-len("1:1")]
		if tier == "" || !gstr.HasSuffix(tier, "K") {
			continue
		}

		if w, h := parseSizeWH(size); w == width && h == height {
			return tier
		}
	}

	return ""
}

// 多个候选时取比例最接近实际图的一个; 用 |ln(实际比例/候选比例)| 衡量, 横竖对称.
func pickExpectedImageSize(candidates []imageWH, actualW, actualH int) imageWH {

	if len(candidates) == 1 || actualW <= 0 || actualH <= 0 {
		return candidates[0]
	}

	actual := float64(actualW) / float64(actualH)
	best, bestDiff := candidates[0], math.MaxFloat64

	for _, c := range candidates {
		if c.W <= 0 || c.H <= 0 {
			continue
		}
		if diff := math.Abs(math.Log(actual / (float64(c.W) / float64(c.H)))); diff < bestDiff {
			best, bestDiff = c, diff
		}
	}

	return best
}

// 解析 Size 中的 "档位 比例": "8K 3:4" / "8K "(只传档位) / " 3:4"(只传比例) / "8K".
func splitQualityRatio(size string) (quality, aspectRatio string) {

	size = gstr.Trim(size)
	if size == "" {
		return "", ""
	}

	parts := gstr.Split(size, " ")
	if len(parts) == 2 {
		return gstr.Trim(parts[0]), gstr.Trim(parts[1])
	}

	if gstr.HasSuffix(size, "K") {
		return size, ""
	}

	// 只传比例时 Size 为 " 3:4", Trim 后只剩比例
	if gstr.Contains(size, ":") {
		return "", size
	}

	return "", ""
}

func parseSizeWH(size string) (width, height int) {

	size = gstr.Trim(size)
	if size == "" {
		return 0, 0
	}

	size = gstr.ReplaceByMap(size, map[string]string{
		"×": "x",
		"X": "x",
		"*": "x",
	})

	parts := gstr.Split(size, "x")
	if len(parts) == 2 {
		return gconv.Int(gstr.Trim(parts[0])), gconv.Int(gstr.Trim(parts[1]))
	}

	return 0, 0
}

func imageSizeMatches(expectedW, expectedH, actualW, actualH int) bool {
	if (actualW == expectedW && actualH == expectedH) || (actualW == expectedH && actualH == expectedW) {
		return true
	}
	return int64(actualW)*int64(actualH) >= int64(expectedW)*int64(expectedH)
}

func (s *sTaskImage) checkGeneratedImageSize(ctx context.Context, taskImage *entity.TaskImage, response smodel.ImageResponse, timeout time.Duration) error {

	candidates, ok := expectedSizeFromTask(taskImage)
	if !ok || len(candidates) == 0 {
		return nil
	}

	data := imageDataForSizeCheck(response)
	if len(data) == 0 {
		return errors.New("Generated image size mismatch: no image in response.")
	}

	for i, item := range data {

		imageBytes, err := s.imageBytesFromData(ctx, item, timeout)
		if err != nil {
			logger.Errorf(ctx, "sTaskImage checkGeneratedImageSize image[%d] read error: %v", i, err)
			return errors.Newf("Generated image size mismatch: failed to read image %d: %s.", i, err.Error())
		}

		actualW, actualH, err := decodeImageDimension(imageBytes)
		if err != nil {
			logger.Errorf(ctx, "sTaskImage checkGeneratedImageSize image[%d] decode error: %v", i, err)
			return errors.Newf("Generated image size mismatch: failed to decode image %d: %s.", i, err.Error())
		}

		expected := pickExpectedImageSize(candidates, actualW, actualH)

		if imageSizeMatches(expected.W, expected.H, actualW, actualH) {
			continue
		}

		expectedDesc := fmt.Sprintf("%dx%d", expected.W, expected.H)
		if len(candidates) > 1 {
			expectedDesc += " (ratio auto, closest)"
		}

		logger.Infof(ctx, "sTaskImage checkGeneratedImageSize image[%d] mismatch: expected %s, got %dx%d", i, expectedDesc, actualW, actualH)
		return errors.Newf("Generated image size mismatch: expected %s, got %dx%d.", expectedDesc, actualW, actualH)
	}

	return nil
}

func imageDataForSizeCheck(response smodel.ImageResponse) []smodel.ImageResponseData {

	if len(response.Data) > 0 {
		return response.Data
	}

	if len(response.ResponseBytes) == 0 {
		return nil
	}

	var job smodel.ImageJobResponse
	if err := json.Unmarshal(response.ResponseBytes, &job); err != nil {
		return nil
	}

	if len(job.Data) > 0 {
		return job.Data
	}

	var data []smodel.ImageResponseData
	if len(job.ImageUrls) > 0 {
		for _, u := range job.ImageUrls {
			if u != "" {
				data = append(data, smodel.ImageResponseData{Url: u})
			}
		}
	} else if job.ImageUrl != "" {
		data = append(data, smodel.ImageResponseData{Url: job.ImageUrl})
	}

	return data
}

func (s *sTaskImage) imageBytesFromData(ctx context.Context, item smodel.ImageResponseData, timeout time.Duration) ([]byte, error) {

	if payload := gstr.Trim(item.B64Json); payload != "" {
		if isHTTPURL(payload) {
			body, _, err := s.downloadImage(ctx, payload, timeout)
			return body, err
		}
		return decodeImagePayload(payload)
	}

	if payload := gstr.Trim(item.Url); payload != "" {
		if gstr.HasPrefix(payload, "data:") {
			return decodeImagePayload(payload)
		}
		if isHTTPURL(payload) {
			body, _, err := s.downloadImage(ctx, payload, timeout)
			return body, err
		}
		return decodeImagePayload(payload)
	}

	return nil, errors.New("image url and b64_json are empty")
}

func decodeImagePayload(payload string) ([]byte, error) {

	if gstr.HasPrefix(payload, "data:") {
		return decodeDataURI(payload)
	}

	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err == nil {
		return decoded, nil
	}

	compact := gstr.ReplaceByMap(payload, map[string]string{
		"\n": "",
		"\r": "",
		" ":  "",
	})
	return base64.StdEncoding.DecodeString(compact)
}

func isHTTPURL(s string) bool {
	return gstr.HasPrefix(s, "http://") || gstr.HasPrefix(s, "https://")
}

func decodeImageDimension(imageBytes []byte) (width, height int, err error) {

	cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(imageBytes))
	if err == nil {
		return cfg.Width, cfg.Height, nil
	}

	if w, h, ok := decodeWebPConfig(imageBytes); ok {
		return w, h, nil
	}

	return 0, 0, err
}

func decodeWebPConfig(b []byte) (width, height int, ok bool) {

	if len(b) < 30 {
		return 0, 0, false
	}

	if string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, false
	}

	switch string(b[12:16]) {
	case "VP8X":
		width = 1 + int(b[24]) + int(b[25])<<8 + int(b[26])<<16
		height = 1 + int(b[27]) + int(b[28])<<8 + int(b[29])<<16
		return width, height, width > 0 && height > 0
	case "VP8 ":
		width = int(b[26]) | int(b[27]&0x3f)<<8
		height = int(b[28]) | int(b[29]&0x3f)<<8
		return width, height, width > 0 && height > 0
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0, false
		}
		bits := uint32(b[21]) | uint32(b[22])<<8 | uint32(b[23])<<16 | uint32(b[24])<<24
		width = int(bits&0x3fff) + 1
		height = int((bits>>14)&0x3fff) + 1
		return width, height, width > 0 && height > 0
	default:
		return 0, 0, false
	}
}
