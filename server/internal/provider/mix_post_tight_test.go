package provider

import (
	"doubo/server/internal/core"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// 剪掉停顿: each clip comes in the pieces between its pauses, heard once a
// video, and the subtitles follow what stays.
func TestAPostJobCutsThePauses(t *testing.T) {
	p, s, r, f := postFixture(t, "")
	r.pauses = map[string][][2]float64{"v": {{4, 7}}}
	j := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Tight: true, Subtitles: &core.PostSubtitles{}}, 20, "v"))
	err := ErrPending
	for range 4 { // what is said is listened to first
		if _, err = p.Generate(t.Context(), j); !errors.Is(err, ErrPending) {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	clips := r.post.Clips
	if len(clips) != 2 || clips[0].From != 0 || clips[0].To <= 4 || clips[0].To > 4.5 || clips[1].From < 6.5 || clips[1].From >= 7 || filepath.Base(clips[1].Path) != "v" {
		t.Fatalf("%+v", clips)
	}
	gone := clips[1].From - clips[0].To // "欢迎光临" is said at 9–10 s of v
	if len(r.post.Captions) != 1 || math.Abs(r.post.Captions[0].In-(9-gone)) > 0.01 || f.submits != 1 {
		t.Fatalf("%+v, %d heard", r.post.Captions, f.submits)
	}
}

func TestAPostJobFindsNoPauses(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	only := core.PostEdit{Clips: []core.PostClip{{}}, Tight: true}
	j := claimMix(t, s, postJob(only, 20, "v"))
	if _, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "没听到明显的停顿") || r.renders != 0 {
		t.Fatal(err, r.renders)
	}
	only.Flip, only.Clean = true, true // with more to do it is made, and what was left out is said
	j = claimMix(t, s, postJob(only, 20, "v"))
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || !r.post.Flip || !r.post.Clips[0].Clean {
		t.Fatalf("%v %+v", err, r.post)
	}
	if row, err := s.Get(t.Context(), "job_progress", j.ID); err != nil || !strings.Contains(string(row.Data), "停顿") {
		t.Fatal(string(row.Data), err)
	}
}

// Everything that needs no model gets to the renderer as it was asked.
func TestThePostMovesReachTheRenderer(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	texts := []core.PostText{{Text: "限时5折", At: 1, To: 3, Position: "top"}}
	j := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}, {Asset: 1}}, Joint: core.PostSlide, Reverse: true, Turn: 90, Fades: "both", Texts: texts}, 30, "v", "w"))
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if g := r.post; g.Joint != core.PostSlide || !g.Reverse || g.Turn != 90 || g.Fades != "both" || len(g.Texts) != 1 || g.Texts[0].Text != "限时5折" {
		t.Fatalf("%+v", g)
	}
}
