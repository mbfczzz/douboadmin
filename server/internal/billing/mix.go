package billing

import (
	"doubo/server/internal/core"
	"math"
	"time"
)

// AI混剪 is charged only for the models it calls: its 配音 by the voice
// model's price, its planning by the chat model's (按量). Cutting the user's
// own materials on this server is free.
const (
	// AskInput bounds what one planning call (provider.Ask) sends: the
	// materials' notes, the script and the instructions, well under this.
	AskInput = 16000
	// AskOutput is provider.Ask's reply cap.
	AskOutput = 2000
)

// AskHold is the most calls planning calls can cost on chat: nothing
// cached, the longest reply, at the peak price. A chat model priced 按次
// costs its price a call.
func AskHold(chat core.Model, calls int) (int64, error) {
	if calls <= 0 {
		return 0, nil
	}
	s := chat.Settings
	if !s.TokenPriced() {
		units, err := core.PointUnits(chat.Points)
		return units * int64(calls), err
	}
	if s.TokenCachedPrice != nil && *s.TokenCachedPrice > s.TokenInputPrice {
		s.TokenInputPrice = *s.TokenCachedPrice
	}
	return TokenUnits(s, Tokens{Input: AskInput * calls, Output: AskOutput * calls}, s.PeakPriceRate > 1)
}

// AskUnits is what one call made at at cost, by the usage reported.
func AskUnits(chat core.Model, used Tokens, at time.Time) int64 {
	if !chat.Settings.TokenPriced() {
		units, _ := core.PointUnits(chat.Points)
		return units
	}
	units, _ := TokenUnits(chat.Settings, used, Peak(at))
	return units
}

// VoiceUnits is one 配音 by a voice model (按次, its price).
func VoiceUnits(voice core.Model) (int64, error) {
	return Quote(voice, core.JobInput{Kind: "audio", Model: voice.ID})
}

// SoundUnits is seconds of a sound model's work of a kind by the supplier's
// rule: the actual seconds, each sound rounded up to 1 分 (0.1 积分). The
// price itself is the operator's (core.SoundPriceDefaults).
func SoundUnits(m core.Model, kind string, seconds float64) (int64, error) {
	const fen = float64(core.PointScale) / 10
	units, err := core.PointUnits(m.SoundPrice(kind) * seconds)
	return int64(math.Ceil(float64(units)/fen) * fen), err
}
