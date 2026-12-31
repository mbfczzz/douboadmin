package core

import (
	"math"
	"slices"
	"strings"
)

// Public upload constraints contain no provider credentials or pricing rules.
type ReferenceRule struct {
	MinCount  int     `json:"minCount,omitempty"`
	MaxCount  int     `json:"maxCount"`
	MaxSizeMB float64 `json:"maxSizeMB"`
	// MaxSeconds: the longest reference video the model takes (全能参考 video
	// only); 一键复刻 cuts the original to it.
	MaxSeconds int `json:"maxSeconds,omitempty"`
	// MinSeconds: the shortest reference audio or video the model takes (全能参考
	// audio: 2 s); MaxSeconds is then also the audio's total.
	MinSeconds int `json:"minSeconds,omitempty"`
	// WithOthers: audio only beside a picture or video (火山方舟 Seedance 2.0).
	WithOthers bool `json:"withOthers,omitempty"`
}

// MinRefAudioSeconds: 火山方舟 Seedance takes no reference audio shorter.
const MinRefAudioSeconds = 2

// MinRefVideoSeconds: nor a reference video shorter (官方：参考视频 2–15 秒):
// it would be quoted, held and then fail at the supplier.
const MinRefVideoSeconds = 2

// RefAudioSeconds is how long the reference audio may be for this model,
// each and all together: the operator's setting (模型配置 → 全能参考 · 参考
// 音频时长), else the official limit of the family (火山方舟: Seedance 2.5
// 30 s, 2.0 15 s), else 15 s.
func RefAudioSeconds(m Model) int {
	if n := m.Settings.RefLimits["omniRef.audioSeconds"]; n > 0 {
		return int(n)
	}
	if seedance25(m) {
		return 30
	}
	return 15
}

// RefVideoSeconds is how long a reference video may be for this model: the
// operator's setting (模型配置 → 全能参考 · 参考视频时长), else the official
// limit of the family (火山方舟: Seedance 2.5 takes up to 30 s, 2.0 up to 15 s),
// or 15 s for other cards. Edit-only HappyWan cards take the full original,
// and so do 原片复刻 cards: as long a one as they list (30 s, Lite 15 s).
func RefVideoSeconds(m Model) int {
	if n := m.Settings.RefLimits["omniRef.videoSeconds"]; n > 0 {
		return int(n)
	}
	if happyWanEdit(m) {
		return 45
	}
	if len(m.RecastModes()) > 0 && len(m.Durations) > 0 {
		return slices.Max(m.Durations)
	}
	if seedance25(m) {
		return 30
	}
	return 15
}

func happyWanEdit(m Model) bool { return m.Key == "happywan-edit" || m.Key == "happywan-prime-edit" }

// ChecksRate: the model takes only videos of some numbers of pictures a second.
func ChecksRate(m Model) bool { return happyWanEdit(m) || len(m.RecastModes()) > 0 || m.Sounds() }

// TakesRate: this is one of them. HappyWan's edits failed every video of 23.98
// or 23.9995 ("Reference video frame rate does not meet model requirements") and
// none of 23, 24, 25 or 30; 原片复刻 is said to take 24 to 60, and Seed Audio
// refuses the rest ("帧率须在 24 至 60 fps 之间"): a film of HappyWan's own, at
// 23.9998, could never be translated.
func TakesRate(m Model, rate float64) bool {
	if happyWanEdit(m) {
		return rate == math.Trunc(rate)
	}
	return !ChecksRate(m) || rate >= 24 && rate <= 60
}

// seedance25: a Seedance 2.5 model, by its name or key (方舟 ids: …-2-5-…).
func seedance25(m Model) bool { return seedance(m, "2.5") }

func seedance(m Model, version string) bool {
	name := strings.ToLower(m.Name + " " + m.Key)
	return (strings.Contains(name, version) || strings.Contains(name, strings.ReplaceAll(version, ".", "-"))) && (strings.Contains(name, "seedance") || strings.Contains(name, "sd"))
}
