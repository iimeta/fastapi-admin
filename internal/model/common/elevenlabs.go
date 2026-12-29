package common

// ElevenLabs 官方接口, 未开启时网关行为与接入前一致
type ElevenLabs struct {
	Open              bool               `bson:"open"                            json:"open"`                          // 开关
	SpeechModel       string             `bson:"speech_model,omitempty"          json:"speech_model,omitempty"`        // 语音合成默认模型, 请求未传 model_id 时使用, 为空时用官方默认值
	DialogueModel     string             `bson:"dialogue_model,omitempty"        json:"dialogue_model,omitempty"`      // 对话体默认模型
	VoiceChangerModel string             `bson:"voice_changer_model,omitempty"   json:"voice_changer_model,omitempty"` // 变声默认模型
	SoundEffectsModel string             `bson:"sound_effects_model,omitempty"   json:"sound_effects_model,omitempty"` // 音效默认模型
	Voices            []*ElevenLabsVoice `bson:"voices,omitempty"                json:"voices,omitempty"`              // 音色白名单, 不在名单内的音色一律拒绝
}

type ElevenLabsVoice struct {
	VoiceId     string            `bson:"voice_id"               json:"voice_id"`               // 官方音色ID
	Name        string            `bson:"name,omitempty"         json:"name,omitempty"`         // 名称
	Aliases     []string          `bson:"aliases,omitempty"      json:"aliases,omitempty"`      // 别名, 用于 OpenAI 格式接口的 voice 参数, 如: alloy
	Scope       string            `bson:"scope,omitempty"        json:"scope,omitempty"`        // 范围[public:公共音色, private:上游账号自有音色], 为空视为 public
	ModelAgents []string          `bson:"model_agents,omitempty" json:"model_agents,omitempty"` // 适用的模型代理, 自有音色必填
	KeyId       string            `bson:"key_id,omitempty"       json:"key_id,omitempty"`       // 指定的密钥ID, 模型代理下有多个上游账号时填写
	UserIds     []int             `bson:"user_ids,omitempty"     json:"user_ids,omitempty"`     // 可用的用户ID, 为空表示所有用户
	Ratio       float64           `bson:"ratio,omitempty"        json:"ratio,omitempty"`        // 音色费率倍率, 小于等于 0 按 1 计算, 上游返回实际用量时不使用
	Category    string            `bson:"category,omitempty"     json:"category,omitempty"`     // 分类, 如: premade, professional, cloned
	Description string            `bson:"description,omitempty"  json:"description,omitempty"`  // 描述
	Labels      map[string]string `bson:"labels,omitempty"       json:"labels,omitempty"`       // 标签
	PreviewUrl  string            `bson:"preview_url,omitempty"  json:"preview_url,omitempty"`  // 试听地址
}
