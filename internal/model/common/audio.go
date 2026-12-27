package common

// 音频用量, 用于计费和日志
type AudioUsage struct {
	VoiceIds      []string `bson:"voice_ids,omitempty"      json:"voice_ids,omitempty"`      // 音色ID
	OutputFormat  string   `bson:"output_format,omitempty"  json:"output_format,omitempty"`  // 输出格式
	Characters    int      `bson:"characters,omitempty"     json:"characters,omitempty"`     // 请求文本的字符数(Unicode)
	CharacterCost float64  `bson:"character_cost,omitempty" json:"character_cost,omitempty"` // 上游返回的字符费用(character-cost)
	Seconds       float64  `bson:"seconds,omitempty"        json:"seconds,omitempty"`        // 音频时长, 单位: 秒
	Channels      int      `bson:"channels,omitempty"       json:"channels,omitempty"`       // 计费声道数
	VoiceRatio    float64  `bson:"voice_ratio,omitempty"    json:"voice_ratio,omitempty"`    // 音色费率倍率
	Addons        []string `bson:"addons,omitempty"         json:"addons,omitempty"`         // 附加项
	Unit          string   `bson:"unit,omitempty"           json:"unit,omitempty"`           // 计费单位[character:字符, second:秒]
	Source        string   `bson:"source,omitempty"         json:"source,omitempty"`         // 用量来源[upstream:上游返回, request:请求内容, estimated:估算]
}

// 附加项定价
type AudioAddonPricing struct {
	Name       string  `bson:"name"                  json:"name"`                  // 附加项名称, 与官方字段名一致, 如: keyterms, transcript_edit
	Ratio      float64 `bson:"ratio"                 json:"ratio"`                 // 每分钟倍率, 单位与输出倍率相同
	MinSeconds float64 `bson:"min_seconds,omitempty" json:"min_seconds,omitempty"` // 最低计费时长, 单位: 秒
}
