package core

import "strings"

// AI混剪 cuts the user's own pictures and videos into one video on this
// server (FFmpeg, mixrender); nothing is generated and no third party is
// called. Users reach it only through /api/jobs (kind "mix"); its 配音 is
// made by a relay tts-* model. The relay catalog sync never lists, changes
// or hides its row.
const (
	MixKey     = "local:mix"
	MixModelID = "ai-mix"
	// MixMaxMaterials: at most this many pictures and videos per mix.
	MixMaxMaterials = 10
	// MixScriptLimit: the 旁白 / 字幕 text, in characters.
	MixScriptLimit = 1000
)

// MixModel reports the fixed AI混剪 row.
func MixModel(key string) bool { return key == MixKey }

// RetiredMix: a mix job of the removed local engine (model "local-mix"),
// never retried, resumed or cut again.
func RetiredMix(in JobInput) bool { return in.Kind == "mix" && in.Model != MixModelID }

// MixStyles: 自然剪辑, 快节奏, 电影色调 (mixplan.Styles).
var MixStyles = []string{"clean", "rhythm", "cinematic"}

// MixInput is a mix job's choices besides the shared fields (Prompt is the
// 旁白 / 字幕 text, Assets the pictures and videos in order, Duration the
// target length, Voice the 配音 voice).
type MixInput struct {
	Style string `json:"style"`
	// KeepOriginalAudio keeps the videos' own sound (under any 配音 / music).
	KeepOriginalAudio bool `json:"keepOriginalAudio"`
	// Narration reads Prompt aloud with TTSModel (a relay tts-* model).
	Narration bool   `json:"narration"`
	TTSModel  string `json:"ttsModel,omitempty"`
	// Captions shows Prompt as subtitles.
	Captions bool `json:"captions"`
	// Music is the user's own audio file ("asset:<id>"), looped under the cut.
	Music       string  `json:"music,omitempty"`
	MusicVolume float64 `json:"musicVolume"` // 0–1
}

// MusicAsset is the music file's asset id, "" for none.
func (m *MixInput) MusicAsset() string {
	if m == nil {
		return ""
	}
	id, _ := strings.CutPrefix(m.Music, "asset:")
	return id
}

// MixSize is the cut's frame: 720p / 1080p on the short side, in the ratio.
func MixSize(resolution, ratio string) (width, height int) {
	short := 720
	if resolution == "1080p" {
		short = 1080
	}
	switch ratio {
	case "16:9":
		return short * 16 / 9, short
	case "1:1":
		return short, short
	}
	return short, short * 16 / 9 // 9:16
}
