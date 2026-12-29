package model_agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-sdk/v2/elevenlabs"
	"github.com/iimeta/fastapi-sdk/v2/options"
)

// 获取ElevenLabs模型列表
func elevenLabsModels(ctx context.Context, baseUrl, key string) (*model.ModelsRes, error) {

	response, err := elevenlabs.NewAdapter(ctx, &options.AdapterOptions{
		BaseUrl:  baseUrl,
		Key:      key,
		Timeout:  config.Cfg.Http.Timeout * time.Second,
		ProxyUrl: config.Cfg.Http.ProxyUrl,
	}).Do(ctx, &elevenlabs.Request{Method: http.MethodGet, Path: "/v1/models"})
	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	var items []struct {
		ModelId string `json:"model_id"`
	}

	if err = json.Unmarshal(data, &items); err != nil {
		return nil, err
	}

	res := &model.ModelsRes{}
	for _, item := range items {
		res.Data = append(res.Data, model.ModelsData{Id: item.ModelId})
	}

	return res, nil
}

// 测试ElevenLabs模型, 文本使用请求数据中的内容, 音色使用音色名单中此模型代理可用的音色
func testElevenLabs(ctx context.Context, options *options.AdapterOptions, modelAgentId string, modelType int, requestData string) *model.ModelAgentTestModelRes {

	res := &model.ModelAgentTestModelRes{TraceId: gtrace.GetTraceID(ctx)}
	now := time.Now()

	err := func() error {

		request, err := newElevenLabsTest(options.Model, modelAgentId, modelType, requestData)
		if err != nil {
			return err
		}

		response, err := elevenlabs.NewAdapter(ctx, options).Do(ctx, request)
		if err != nil {
			return err
		}

		defer response.Body.Close()
		_, err = io.Copy(io.Discard, response.Body)

		return err
	}()

	if err != nil {
		logger.Error(ctx, err)
		res.Error = err.Error()
	}

	res.Success = err == nil
	res.TotalTime = time.Since(now).Milliseconds()

	return res
}

func newElevenLabsTest(testModel, modelAgentId string, modelType int, requestData string) (*elevenlabs.Request, error) {

	if modelType == 6 {
		return newElevenLabsAudioTest("/v1/speech-to-text", "file", testModel)
	}

	if modelType != 5 {
		return nil, errors.New("ElevenLabs模型的类型应为文生语音或语音转文字")
	}

	if gstr.Contains(testModel, "text_to_sound") {
		return newElevenLabsJsonTest("/v1/sound-generation", g.Map{"text": "A short click", "model_id": testModel, "duration_seconds": 0.5})
	}

	request := struct {
		Input string `json:"input"`
		Voice string `json:"voice"`
	}{}

	if requestData != "" {
		if err := json.Unmarshal([]byte(requestData), &request); err != nil {
			return nil, err
		}
	}

	if request.Input == "" {
		request.Input = "Hello."
	}

	voiceId := elevenLabsTestVoice(request.Voice, modelAgentId)
	if voiceId == "" {
		return nil, errors.New("ElevenLabs音色名单中没有此模型代理可用的音色, 请先在系统配置中添加")
	}

	if gstr.Contains(testModel, "_sts_") || gstr.Contains(testModel, "voice_changer") {
		return newElevenLabsAudioTest("/v1/voice-changer/"+url.PathEscape(voiceId), "audio", testModel)
	}

	return newElevenLabsJsonTest("/v1/text-to-speech/"+url.PathEscape(voiceId), g.Map{"text": request.Input, "model_id": testModel})
}

func newElevenLabsJsonTest(path string, data g.Map) (*elevenlabs.Request, error) {

	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	return &elevenlabs.Request{Method: http.MethodPost, Path: path, ContentType: "application/json", Body: body}, nil
}

// 上传1秒静音
func newElevenLabsAudioTest(path, field, testModel string) (*elevenlabs.Request, error) {

	const size = 32000 // 16kHz 16位单声道

	var (
		body   bytes.Buffer
		writer = multipart.NewWriter(&body)
	)

	if err := writer.WriteField("model_id", testModel); err != nil {
		return nil, err
	}

	file, err := writer.CreateFormFile(field, "silence.wav")
	if err != nil {
		return nil, err
	}

	header := []any{
		[]byte("RIFF"), uint32(36 + size), []byte("WAVEfmt "), uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16),
		[]byte("data"), uint32(size), make([]byte, size),
	}

	for _, value := range header {
		if err = binary.Write(file, binary.LittleEndian, value); err != nil {
			return nil, err
		}
	}

	if err = writer.Close(); err != nil {
		return nil, err
	}

	return &elevenlabs.Request{Method: http.MethodPost, Path: path, ContentType: writer.FormDataContentType(), Body: body.Bytes()}, nil
}

// 优先使用请求数据中的音色, 不在名单内时使用第一个可用的音色
func elevenLabsTestVoice(name, modelAgentId string) (voiceId string) {

	if config.Cfg.ElevenLabs == nil {
		return ""
	}

	for _, voice := range config.Cfg.ElevenLabs.Voices {

		if voice == nil || (len(voice.ModelAgents) > 0 && !slices.Contains(voice.ModelAgents, modelAgentId)) {
			continue
		}

		if voice.VoiceId == name || slices.Contains(voice.Aliases, name) {
			return voice.VoiceId
		}

		if voiceId == "" {
			voiceId = voice.VoiceId
		}
	}

	return voiceId
}
