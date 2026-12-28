package mixrender

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"doubo/server/internal/mixplan"
)

// All that may vary at once renders to the planned length, over every kind
// of material, with its subtitles wherever they are put.
func TestAVariedCutRendersAsPlanned(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg / ffprobe not installed")
	}
	dir, clips, _, music := fixtures(t, tools)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	for i, c := range []struct {
		style, place string
		piece        float64
	}{{"clean", "top", 1.5}, {"rhythm", "middle", 1.5}, {"cinematic", "bottom", 2}} {
		vary := &mixplan.Vary{Piece: c.piece, Order: true, Transitions: true, Filter: true, Zoom: true, Flip: true}
		seed, style := uint64(i+3), vary.Styled(mixplan.Styles[c.style])
		pieces, length := mixplan.Cut(clips, 9, style, seed)
		pieces = vary.Dressed(mixplan.Laid(vary.Ordered(pieces, seed), style.Fade), style.Fade, seed)
		if !mixplan.OnFrames(pieces) || c.style == "cinematic" && pieces[1].Enter != "fade" {
			t.Fatal(c.style, "transitions")
		}
		j := Job{Pieces: pieces, Width: 360, Height: 640, Style: c.style, KeepOriginal: true, Music: music, MusicVolume: 0.3, CaptionPlace: c.place, Tint: vary.Tint(seed), Dir: t.TempDir()}
		j.Captions = mixplan.Captions([]string{"春天来了", "一起去散步"}, 0, length)
		out := filepath.Join(dir, "varied-"+c.style+".mp4")
		got, err := tools.Render(ctx, j, out)
		if err != nil {
			t.Fatal(c.style, err)
		}
		if planned := mixplan.Length(pieces, 0); math.Abs(got-planned) > 0.1 || math.Abs(got-length) > 0.6 || !tools.HasAudio(ctx, out) {
			t.Errorf("%s: %.2f s, planned %.2f", c.style, got, length)
		}
	}
	for _, name := range mixplan.Filters[1:] {
		if len(tint(name)) == 0 {
			t.Error("no such colour", name)
		}
	}
}
