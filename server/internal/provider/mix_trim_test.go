package provider

import (
	"strings"
	"testing"
)

// 去停顿和口癖: the video says 欢迎光临 at 9–10 s; the cut keeps just that
// (with a little air), then the picture fills its place; the subtitles say it.
func TestATalkingVideoIsCutToWhatIsSaid(t *testing.T) {
	f := &fakeSpeech{}
	p, s, r := listenFixture(t, f)
	j := listenJob(t, s)
	j.Input.Mix.Trim, j.Input.Mix.Captions = true, true
	_, _ = p.Generate(t.Context(), j) // sent
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	var talk []float64
	for _, piece := range r.pieces {
		if strings.HasSuffix(piece.Clip.Path, "/v") {
			talk = append(talk, piece.In, piece.Out)
		}
	}
	if len(talk) != 2 || talk[0] != 8.9 || talk[1] != 10.15 || len(r.pieces) != 2 {
		t.Fatal(r.pieces)
	}
	if caps := r.got.Captions; len(caps) != 1 || caps[0].Text != "欢迎光临" {
		t.Fatal(caps)
	}
}
