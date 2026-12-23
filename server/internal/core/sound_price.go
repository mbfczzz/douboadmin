package core

// A sound model is priced by the second, one price for each thing it does,
// as its supplier bills it.
const SoundDubVideo = "omni_dubbing_video" // SoundDub shown the video

// SoundPriceDefaults are the supplier's list prices (2026-12: ¥0.005, 0.024,
// 0.02 and 0.002 a second) at 1 元 = 10 积分; operators set their own.
var SoundPriceDefaults = map[string]float64{SoundDub: 0.05, SoundDubVideo: 0.24, SoundTranslate: 0.2, SoundSeparate: 0.02}

// What a single effect and a 转场音效 may last, and are charged as.
const (
	EffectSeconds = 10
	CutSeconds    = 5
)

// SoundPrice is points a second for kind (a mode, or SoundDubVideo).
func (m Model) SoundPrice(kind string) float64 {
	if price, ok := m.Settings.SoundPrices[kind]; ok {
		return price
	}
	return SoundPriceDefaults[kind]
}

func validSoundPrices(prices map[string]float64) bool {
	for kind, price := range prices {
		if _, known := SoundPriceDefaults[kind]; !known || !validRate(price) || price <= 0 || price > 1000 {
			return false
		}
	}
	return true
}

// SoundKind is what a sound edit of a video this long and large is priced
// as, and for how many seconds.
func (t SoundTrack) SoundKind(seconds float64, size int64) (string, float64) {
	switch {
	case t.SoundMode() != SoundDub:
		return t.SoundMode(), seconds
	case t.Full && SoundVideo(seconds, size):
		return SoundDubVideo, seconds
	case t.Action == "effects" && !t.Full:
		return SoundDub, EffectSeconds
	}
	return SoundDub, seconds - t.Start
}
