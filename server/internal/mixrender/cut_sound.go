package mixrender

import (
	"doubo/server/internal/mixplan"
	"fmt"
)

const (
	cutSoundGap  = 1.5  // seconds: fast cuts do not each get one
	cutSoundLead = 0.05 // it starts just before the picture changes

	leadIn = ",silenceremove=start_periods=1:start_threshold=-45dB,asetpts=N/SR/TB" // drops a made sound's silent start; count samples again after a delay
)

// CutTimes are the cuts a 转场音效 is laid on: none at the very start or
// end, nor right after another.
func CutTimes(pieces []mixplan.Piece, fade float64) []float64 {
	var out []float64
	total, last := mixplan.Length(pieces, fade), -cutSoundGap
	for i := 1; i < len(pieces); i++ {
		at := mixplan.Length(pieces[:i], fade) - fade // a cross-fade starts here
		if at < 0.5 || at > total-0.5 || at-last < cutSoundGap {
			continue
		}
		out, last = append(out, at), at
	}
	return out
}

// cutSounds lays input n on every cut as [cuts]: its lead-in silence
// dropped, a second at most, softer when someone speaks.
func cutSounds(j Job, n int) []string {
	volume := 0.6
	if j.Narration != "" {
		volume = 0.35
	}
	k := len(j.CutAt)
	split, laid := "", ""
	graph := []string{}
	for i, at := range j.CutAt {
		ms := int(max(0, at-cutSoundLead) * 1000)
		split += fmt.Sprintf("[cut%d]", i)
		laid += fmt.Sprintf("[laid%d]", i)
		graph = append(graph, fmt.Sprintf("[cut%d]adelay=%d|%d,asetpts=N/SR/TB[laid%d]", i, ms, ms, i))
	}
	source := fmt.Sprintf("[%d:a:0]%s%s,atrim=0:1,afade=t=out:st=0.7:d=0.3,volume=%s,asplit=%d%s",
		n, stereo, leadIn, num(volume), k, split)
	return append([]string{source}, append(graph, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0[cuts]", laid, k))...)
}
