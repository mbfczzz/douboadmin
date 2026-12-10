package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"strings"
	"testing"
	"time"
)

// 跨任务去重: the user's next mix of the same video shows another part of
// it; the first, rendered again, is cut as it was.
func TestTheNextMixShowsOtherParts(t *testing.T) {
	s := store.NewMemory()
	render := func(j core.Job) mixplan.Piece {
		r := &fakeRenderer{produced: 10}
		if _, err := (&Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}}).Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		for _, p := range r.pieces {
			if strings.HasSuffix(p.Clip.Path, "/v") {
				return p
			}
		}
		t.Fatal("no video piece")
		return mixplan.Piece{}
	}
	first := mixJob(t, s)
	first.Input.Duration, first.Input.Mix.Narration, first.Input.Mix.Music = 10, false, ""
	a := render(first)
	second := mixJob(t, s)
	second.Input.Duration, second.Input.Mix.Narration, second.Input.Mix.Music = 10, false, ""
	b := render(second)
	// 7 s of a 20 s video twice: at most the bit that cannot be helped.
	if shared := min(a.Out, b.Out) - max(a.In, b.In); shared > 1 {
		t.Fatal("shown again", a, b)
	}
	if again := (&Mix{Store: s}).used(t.Context(), first, "v"); len(again) != 0 {
		t.Fatal("the first mix sees itself or a later one", again)
	}
}

// MySQL keeps microseconds: a completed mix and the next job can share one
// timestamp. The existing history is still earlier from the reader's view.
func TestMixUsageAtTheSameTimestampCounts(t *testing.T) {
	s, at := store.NewMemory(), time.Now().UTC()
	data := struct {
		Uses []mixUse `json:"uses"`
	}{[]mixUse{{Job: "before", At: at, Spans: [][2]float64{{1, 2}}}}}
	if _, err := s.Put(t.Context(), "mix_usage", core.Record{ID: usageID("u", "v"), Owner: "u", Data: core.Data(data)}, 0); err != nil {
		t.Fatal(err)
	}
	job := core.Job{ID: "now", UserID: "u", CreatedAt: at}
	if used := (&Mix{Store: s}).used(t.Context(), job, "v"); len(used) != 1 {
		t.Fatal(used)
	}
}

// A video listed twice in one mix: every part it showed is remembered.
func TestAVideoListedTwiceIsRememberedWhole(t *testing.T) {
	s := store.NewMemory()
	r := &fakeRenderer{produced: 10}
	j := mixJob(t, s)
	j.Input.Assets, j.Input.Duration, j.Input.Mix.Style, j.Input.Mix.Narration, j.Input.Mix.Music = []string{"v", "v"}, 15, "rhythm", false, ""
	if _, err := (&Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}}).Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	later := j
	later.ID, later.CreatedAt = "later", j.CreatedAt.Add(time.Hour)
	if used := (&Mix{Store: s}).used(t.Context(), later, "v"); len(used) != len(r.pieces) {
		t.Fatal("remembered", len(used), "of", len(r.pieces))
	}
}
