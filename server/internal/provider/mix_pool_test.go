package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"fmt"
	"slices"
	"testing"
)

// The videos of one batch of a 素材库 show other slices each, though those
// before it are finished and remembered; a retry is the same cut; and no
// model is asked to watch the library.
func TestABatchOfALibraryDealsItsSlicesOut(t *testing.T) {
	s, seen := store.NewMemory(), map[string]int{}
	watched := 0
	render := func(j core.Job) (names []string) {
		r := &fakeRenderer{produced: 10, beats: []float64{0.7, 1.9, 3.3}, cut: map[string]mixplan.Piece{}}
		m := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}}
		if _, err := m.Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		if out, _, ok := m.look(t.Context(), j, nil, nil); !ok || len(out) > 0 {
			watched++
		}
		for k := range len(r.cut) {
			p := r.cut[fmt.Sprintf("seg%03d.mp4", k)]
			if p.Seconds() != 2 {
				t.Error("a slice is not as long as chosen:", p.In, p.Out)
			}
			names = append(names, fmt.Sprintf("%s@%.1f", p.Clip.Path[len(p.Clip.Path)-1:], p.In))
		}
		return names
	}
	for v := range 3 {
		j := mixJob(t, s)
		j.Input.Assets, j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Style = []string{"v", "w"}, 10, false, "clean"
		j.Input.Mix.Batch, j.Input.Mix.Variant, j.Input.Mix.Pool = "lib-1", v, &mixplan.Pool{Piece: 2}
		for _, name := range render(j) {
			seen[name]++
		}
	}
	if len(seen) != 15 { // 20 s and 10 s by 2 s: three videos of five
		t.Fatal(len(seen), seen)
	}
	if watched > 0 {
		t.Fatal("a library was watched")
	}
	alone := mixJob(t, s)
	alone.Input.Assets, alone.Input.Duration, alone.Input.Mix.Narration, alone.Input.Mix.Style = []string{"v", "w"}, 10, false, "clean"
	alone.Input.Mix.Pool = &mixplan.Pool{Piece: 2, Open: [][2]int{{0, 3}}, End: [][2]int{{1, 4}}}
	got := render(alone)
	if got[0] != "v@6.0" || got[len(got)-1] != "w@8.0" || len(got) != 5 || slices.Contains(got[1:], "v@6.0") {
		t.Fatal(got)
	}
}
