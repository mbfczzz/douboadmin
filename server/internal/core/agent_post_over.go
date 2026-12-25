package core

import "slices"

// A finished 后期 whose own time cannot be told from its videos: the pauses
// were cut out of it (去停顿), so its 5th second is no second of theirs that
// is known here. A cut of it is made in it as it came out; so are pauses cut
// out of one with words set at their seconds, burned in with their picture.

// overDone: what a plan asks of v is done over it as it came out, not by
// making it again.
func (r *Reel) overDone(v *ReelVideo, said map[string]any) bool {
	if !r.untimed(v, said) && !(readYes(said["tight"]) && v.Edit.Input.Post().timed()) {
		return false
	}
	for _, key := range []string{"music", "narration", "subtitles", "titleText", "logo", "loud", "effects", "voice", "translate", "ratio", "erase", "texts"} {
		if _, asked := said[key]; asked { // what was laid on is to change: that takes making it again
			return false
		}
	}
	return true
}

// untimed: a plan cuts v by seconds that cannot be found in its videos.
func (r *Reel) untimed(v *ReelVideo, said map[string]any) bool {
	return v.Edit.Input.Post().Tight && slices.ContainsFunc(readPost(said).clips, func(c postCut) bool {
		return (c.video == "" || r.find(c.video) == v) && (c.from > 0 || c.to > 0)
	})
}

// timed: words are set at seconds of it.
func (p *PostEdit) timed() bool {
	return len(p.Texts) > 0 || p.Subtitles != nil && len(p.Subtitles.Lines) > 0
}

// onVideo has a plan's clips that name no video cut that one.
func onVideo(fields map[string]any, name string) {
	clips, _ := fields["clips"].([]any)
	if clips == nil {
		if fields["video"] == nil {
			fields["video"] = name
		}
		return
	}
	for _, raw := range clips {
		if c, _ := raw.(map[string]any); c != nil && readText(c["video"], 40) == "" {
			c["video"] = name
		}
	}
}

// turnsUnder: mirroring or turning what this job made comes to the same as
// having it make so, its words set upright.
func (in JobInput) turnsUnder(flip bool, turn int) bool {
	p := in.Post()
	return !p.Flip && p.Turn == 0 && (turn == 0 || in.Ratio == "")
}
