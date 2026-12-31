package core

import (
	"regexp"
	"slices"
	"strings"
)

// What a relay sound model (Seed Audio) can do, as the relay names it.
const (
	SoundDub       = "omni_dubbing"      // music, effects or a whole track from words, with or without the video
	SoundSpeak     = "tts"               // needs a voice id the relay does not list: not used
	SoundTranslate = "video_translation" // the video spoken in another language
	SoundSeparate  = "audio_separation"  // one part of the video's sound
)

var SoundModes = []string{SoundDub, SoundSpeak, SoundTranslate, SoundSeparate}

// SoundLanguage is a language of 视频翻译: as shown, and as the relay takes it.
type SoundLanguage struct{ Name, Code string }

// The first ones are those the voice models read too (api soundLanguages).
var SoundLanguages = []SoundLanguage{
	{"普通话", "zh"}, {"英语", "en"}, {"日语", "ja"}, {"韩语", "ko"}, {"法语", "fr"}, {"西班牙语", "es-ES"}, {"德语", "de"}, {"泰语", "th"},
	{"葡萄牙语", "pt-BR"}, {"意大利语", "it"}, {"俄语", "ru"}, {"阿拉伯语", "ar"}, {"越南语", "vi"}, {"印尼语", "id"}, {"马来语", "ms"},
}

func SoundLanguageCode(name string) string {
	for _, l := range SoundLanguages {
		if l.Name == name {
			return l.Code
		}
	}
	return ""
}

// Sounds reports a relay sound model: one that lists sound modes, or Seed
// Audio by its key (a relay may offer it under another).
func (m Model) Sounds() bool {
	if m.Kind != "audio" || ArkDirect(m.Key) || strings.HasPrefix(m.Key, "tts-") {
		return false
	}
	return strings.Contains(strings.ToLower(m.Key), "seed-audio") || slices.ContainsFunc(m.Modes, IsSoundMode)
}

// MakesSound: with no modes listed, all of them.
func (m Model) MakesSound(mode string) bool {
	return m.Sounds() && (len(m.Modes) == 0 || slices.Contains(m.Modes, mode))
}

func IsSoundMode(mode string) bool { return slices.Contains(SoundModes, mode) }

// SoundVideoBytes is the most of a video that a sound model takes.
const SoundVideoBytes = 200 << 20

// SoundVideo: a sound model takes videos of 4–360 seconds, 200 MB at most.
func SoundVideo(seconds float64, size int64) bool {
	return seconds >= 4 && seconds <= 360 && size <= SoundVideoBytes
}

// ByPicture: effects that name no sound but leave them to the picture
// (按画面里的动作和环境配上声音): only a model that sees the video can make them.
func ByPicture(effects string) bool { return soundUnsaid.ReplaceAllString(effects, "") == "" }

var soundUnsaid = regexp.MustCompile(`按照?|根据|跟着|照着?|看着|画面|视频|内容|剧情|里面?|动作声?|环境[声音]*|背景|声音|音效|[给把让它]|配[上好]?|加[上些点]?|自动|合适|自然|真实|匹配|对[应准]|贴合|相应|生成|一[下些段]|[的和与、，。,.\s]`)

// SoundMode is what a sound edit asks of its SoundModel.
func (t SoundTrack) SoundMode() string {
	switch t.Action {
	case "translate":
		return SoundTranslate
	case "separate":
		return SoundSeparate
	}
	return SoundDub
}
