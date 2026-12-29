package sys_config

import (
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/iimeta/fastapi-admin/v2/internal/errors"
	"github.com/iimeta/fastapi-admin/v2/internal/model/common"
)

// 整理并校验ElevenLabs音色名单
func checkElevenLabs(cfg *common.ElevenLabs) error {

	cfg.SpeechModel = gstr.Trim(cfg.SpeechModel)
	cfg.DialogueModel = gstr.Trim(cfg.DialogueModel)
	cfg.VoiceChangerModel = gstr.Trim(cfg.VoiceChangerModel)
	cfg.SoundEffectsModel = gstr.Trim(cfg.SoundEffectsModel)

	ids := make(map[string]bool)

	for _, voice := range cfg.Voices {

		if voice == nil {
			return errors.New("音色不能为空")
		}

		voice.VoiceId = gstr.Trim(voice.VoiceId)
		voice.KeyId = gstr.Trim(voice.KeyId)

		if voice.VoiceId == "" {
			return errors.New("音色ID不能为空")
		}

		if ids[voice.VoiceId] {
			return errors.Newf("音色ID重复: %s", voice.VoiceId)
		}

		ids[voice.VoiceId] = true

		if voice.Scope == "" {
			voice.Scope = "public"
		}

		if voice.Scope != "public" && voice.Scope != "private" {
			return errors.Newf("音色 %s 的范围错误", voice.VoiceId)
		}

		// 自有音色只存在于创建它的上游账号
		if voice.Scope == "private" && len(voice.ModelAgents) == 0 {
			return errors.Newf("自有音色 %s 必须选择所属的模型代理", voice.VoiceId)
		}

		if voice.Ratio < 0 {
			return errors.Newf("音色 %s 的费率倍率不能小于0", voice.VoiceId)
		}

		aliases := make([]string, 0, len(voice.Aliases))
		for _, alias := range voice.Aliases {
			if alias = gstr.Trim(alias); alias != "" {
				aliases = append(aliases, alias)
			}
		}

		voice.Aliases = aliases
	}

	return nil
}
