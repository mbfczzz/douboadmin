package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"fmt"
	"math"
	"testing"
)

// Pieces of a chosen length may be many: they are joined on the frames they
// are laid on, as long as asked in all, and fade into each other only where
// they are long enough to be seen between. A mix without one is joined as ever.
func TestPiecesOfAChosenLengthAreLaidOnFrames(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(*core.MixInput)
		laid  bool
		fades float64
	}{
		{"film style, 2 s of a library", func(m *core.MixInput) { m.Style, m.Pool = "cinematic", &mixplan.Pool{Piece: 2} }, true, 0.4},
		{"film style, 1 s of a library", func(m *core.MixInput) { m.Style, m.Pool = "cinematic", &mixplan.Pool{Piece: 1} }, true, 0},
		{"film style, 3 s each", func(m *core.MixInput) { m.Style, m.Vary = "cinematic", &mixplan.Vary{Piece: 3} }, true, 0.6},
		{"fast, 1.5 s each", func(m *core.MixInput) { m.Style, m.Vary = "rhythm", &mixplan.Vary{Piece: 1.5} }, true, 0},
		{"film style as ever", func(m *core.MixInput) { m.Style = "cinematic" }, false, 0},
		{"fast, mirrored", func(m *core.MixInput) { m.Style, m.Vary = "rhythm", &mixplan.Vary{Flip: true} }, false, 0},
	} {
		s := store.NewMemory()
		j := mixJob(t, s)
		j.Input.Assets, j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Music = []string{"v", "w"}, 10, false, ""
		c.edit(j.Input.Mix)
		r := &fakeRenderer{produced: 10, cut: map[string]mixplan.Piece{}}
		if _, err := (&Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}}).Generate(t.Context(), j); err != nil {
			t.Fatal(c.name, err)
		}
		if got := len(r.got.Seams) > 0; got != c.laid || c.laid && len(r.got.Seams) != len(r.cut) {
			t.Fatalf("%s: %d of %d laid", c.name, len(r.got.Seams), len(r.cut))
		}
		if !c.laid {
			continue
		}
		total := 0.0
		for k := range len(r.cut) {
			p := r.cut[fmt.Sprintf("seg%03d.mp4", k)]
			total += p.Seconds()
			if p.Frames == 0 || (p.Enter == "fade") != (k > 0 && c.fades > 0) || p.Tail > c.fades || k+2 < len(r.cut) && p.Tail < c.fades || math.Abs(p.Rest-p.Tail) > 0.001 {
				t.Errorf("%s, piece %d: %+v", c.name, k, p)
			}
		}
		if math.Abs(total-10) > 0.61 || math.Abs(r.got.CutDuration-total) > 0.01 {
			t.Errorf("%s: %.2f s of 10, said to be %.2f", c.name, total, r.got.CutDuration)
		}
	}
}
