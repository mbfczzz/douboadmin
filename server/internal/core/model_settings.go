package core

import (
	"slices"
	"strings"
)

type ModelBadge struct {
	Text string `json:"text"`
	Tone string `json:"tone"`
}
type ErrorHint struct {
	Contains string `json:"contains"`
	Message  string `json:"message"`
}
type ModelSettings struct {
	Description       string             `json:"description,omitempty"`
	Icon              string             `json:"icon,omitempty"`
	CostUSD           string             `json:"costUsd,omitempty"`
	EstSeconds        int                `json:"estSeconds,omitempty"`
	Badges            []ModelBadge       `json:"badges,omitempty"`
	Modes             []string           `json:"modes,omitempty"`
	Resolutions       []string           `json:"resolutions,omitempty"`
	Ratios            []string           `json:"ratios,omitempty"`
	Qualities         []string           `json:"qualities,omitempty"`
	HideQuality       bool               `json:"hideQuality,omitempty"`
	HideResolution    bool               `json:"hideResolution,omitempty"`
	Durations         []int              `json:"durations,omitempty"`
	MaxRefImages      int                `json:"maxRefImages,omitempty"`
	MaxRefImageSizeMB float64            `json:"maxRefImageSizeMB,omitempty"`
	RefLimits         map[string]float64 `json:"refLimits,omitempty"`
	OmniReferences    map[string]bool    `json:"omniReferences,omitempty"`
	DefaultPrompt     string             `json:"defaultPrompt,omitempty"`
	Ideas             []string           `json:"ideas,omitempty"`
	MaxPromptChars    int                `json:"maxPromptChars,omitempty"`
	VideoBillingMode  string             `json:"videoBillingMode,omitempty"`
	// Configured in model management; zero restores the route default.
	VideoTimeoutMinutes *int `json:"videoTimeoutMinutes,omitempty"`

	// Existing video models keep reference remakes unless explicitly disabled.
	RemakeReference *bool `json:"remakeReferenceEnabled,omitempty"`
	// Only explicitly selected models may be used for remake edits.
	RemakeVideoEdit *bool `json:"remakeVideoEditEnabled,omitempty"`
	// Prefer this model within its active remake mode, after compatibility filtering.
	RemakePreferred *bool `json:"remakePreferred,omitempty"`
	// ReferenceVideoBilling charges each 全能参考 video on top of the
	// generation (FlowLight 参考视频计费); see ReferenceVideoUnits.
	ReferenceVideoBilling bool `json:"referenceVideoBillingEnabled,omitempty"`
	// ReferenceVideoPricePercent discounts only the reference-video charge.
	// Nil keeps legacy records at 100%; configured values are 1–100.
	ReferenceVideoPricePercent *float64 `json:"referenceVideoPricePercent,omitempty"`
	// ReferenceVideoTotal caps all of a job's reference videos together at
	// ReferenceVideoTotalSeconds (模型管理 → 生成能力 → 参考视频总时长限制),
	// checked on every quote and submission while on; off by default.
	ReferenceVideoTotal        bool `json:"referenceVideoTotalEnabled,omitempty"`
	ReferenceVideoTotalSeconds int  `json:"referenceVideoTotalSeconds,omitempty"`
	// VideoTokenPrices: 火山方舟 Seedance (arkvideo:) is billed on the video
	// tokens it reports; points per million tokens by output resolution.
	VideoTokenPrices map[string]VideoTokenPrice `json:"videoTokenPrices,omitempty"`
	// RefImagePrice: 火山方舟 Seedream (arkimage:) also charges each input
	// (reference) picture; points per picture on top of the per-image price.
	RefImagePrice *float64 `json:"refImagePrice,omitempty"`
	// SoundPrices: a sound model's points per second by SoundPriceDefaults' keys.
	SoundPrices map[string]float64 `json:"soundPrices,omitempty"`
	// 按量计费 for chat: points per 1,000 input / output tokens.
	TokenInputPrice  float64 `json:"tokenInputPrice,omitempty"`
	TokenOutputPrice float64 `json:"tokenOutputPrice,omitempty"`
	// Input tokens the provider read from its cache (unset: the input price).
	TokenCachedPrice *float64 `json:"tokenCachedPrice,omitempty"`
	// Peak-hour multiplier on all three prices (DeepSeek: 2); 0 or 1 = none.
	PeakPriceRate               float64                       `json:"peakPriceRate,omitempty"`
	MaxOutputTokens             int                           `json:"maxOutputTokens,omitempty"`
	PriceMatrix                 map[string]map[string]float64 `json:"priceMatrix,omitempty"`
	PricePerRequestByResolution map[string]float64            `json:"pricePerRequestByResolution,omitempty"`
	ErrorHints                  []ErrorHint                   `json:"errorHints,omitempty"`
	AvailabilityStatus          string                        `json:"availabilityStatus,omitempty"`
}

func (m Model) RemakeEditEnabled() bool {
	return m.Kind == "video" && !ArkDirect(m.Key) && m.Settings.RemakeVideoEdit != nil && *m.Settings.RemakeVideoEdit
}

// Modes retain their protocol restrictions; parameter overrides are authoritative.
func selection[T comparable](upstream, configured []T) []T {
	if len(configured) == 0 {
		return upstream
	}
	out := []T{}
	for _, v := range upstream {
		if slices.Contains(configured, v) {
			out = append(out, v)
		}
	}
	return out
}

func parameterSelection[T comparable](upstream, configured []T) []T {
	if len(configured) > 0 {
		return slices.Clone(configured)
	}
	return upstream
}

func (m Model) Effective() Model {
	s := m.Settings
	m.Modes = NormalizeGenerationModes(m.Modes)
	s.Modes = NormalizeGenerationModes(s.Modes)
	m.Settings.Modes = s.Modes
	beforeModes := len(m.Modes)
	m.Modes = selection(m.Modes, s.Modes)
	official := m // 火山方舟 Seedance / Seedream take only their own values: narrowed, never widened
	m.Resolutions = parameterSelection(m.Resolutions, s.Resolutions)
	m.Ratios = parameterSelection(m.Ratios, s.Ratios)
	m.Qualities = parameterSelection(m.Qualities, s.Qualities)
	m.Durations = parameterSelection(m.Durations, s.Durations)
	if ArkDirect(m.Key) {
		m.Resolutions = selection(official.Resolutions, s.Resolutions)
		m.Ratios = selection(official.Ratios, s.Ratios)
		m.Durations = selection(official.Durations, s.Durations)
		m.Qualities = selection(official.Qualities, s.Qualities) // none: a quality would change nothing
	}
	m = m.fixedParameters()
	if beforeModes > 0 && len(m.Modes) == 0 {
		m.Available = false
	}
	refs := []string{}
	for _, typ := range m.ReferenceTypes {
		keep := true
		if m.Kind == "image" {
			keep = slices.Contains(m.Modes, "i2i")
		}
		if m.Kind == "video" {
			omni := slices.Contains(m.Modes, "omni_ref") || slices.Contains(m.Modes, VideoEdit)
			if enabled, ok := s.OmniReferences[typ]; ok && !enabled {
				omni = false
			}
			keep = omni || (typ == "image" && (slices.Contains(m.Modes, "i2v") || slices.Contains(m.Modes, "keyframe")))
		}
		if keep {
			refs = append(refs, typ)
		}
	}
	m.ReferenceTypes = refs
	return m
}

func (s ModelSettings) ErrorMessage(cause, fallback string) string {
	for _, rule := range s.ErrorHints {
		if rule.Contains != "" && strings.Contains(strings.ToLower(cause), strings.ToLower(rule.Contains)) {
			return rule.Message
		}
	}
	return fallback
}
