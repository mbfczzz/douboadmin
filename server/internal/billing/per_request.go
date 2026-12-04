package billing

import "doubo/server/internal/core"

// PerRequestVideo reports a video model whose every length is priced 按次 (a
// flat or per-request price, never the duration table): a longer video costs
// no more, so the mini-program's editor starts at its longest length. It asks
// QuoteDetail itself, so it can never disagree with the price shown.
func PerRequestVideo(m core.Model) bool {
	if _, ark := core.ArkVideo(m.Key); ark || m.Kind != "video" || len(m.Durations) == 0 {
		return false // 火山方舟 Seedance is 按量 (by usage)
	}
	resolutions := append([]string{""}, m.Resolutions...)
	for _, d := range m.Durations {
		for _, r := range resolutions {
			if _, perSecond, err := QuoteDetail(m, core.JobInput{Kind: "video", Duration: d, Resolution: r}); err != nil || perSecond {
				return false
			}
		}
	}
	return true
}
