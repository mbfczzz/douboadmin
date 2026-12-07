package provider

import (
	"context"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 主体裁切: a wide video cut to a tall frame is cropped around its subject,
// as 视频理解 placed it in the piece's frame (sent inline); a frame of the
// cut's own shape is not asked about. Kept with the job: a render again
// asks no one.
func TestATallCutKeepsTheSubjectInFrame(t *testing.T) {
	asks := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asks++
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"x\":0.8,\"y\":0.3}"}}]}`))
	}))
	t.Cleanup(eye.Close)
	s, r := store.NewMemory(), &fakeRenderer{produced: 10, frame: [2]int{512, 288}, cut: map[string]mixplan.Piece{}}
	got := []*[2]float64{}
	seg := &focusRenderer{fakeRenderer: r, seen: &got}
	p := &Mix{Renderer: seg, Store: s, Media: &fakeMixMedia{}, Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "m"}}
	j := mixJob(t, s)
	j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Music = 10, false, ""
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] == nil || *got[0] != [2]float64{0.8, 0.3} || asks != 2 {
		t.Fatal(got, asks)
	}
	if e := execution(t, s, j.ID); !strings.Contains(string(e.MixFocus), "[0.8,0.3]") {
		t.Fatal(string(e.MixFocus))
	}
	square := &fakeRenderer{produced: 10, frame: [2]int{288, 512}}
	got, asks = nil, 0
	p2 := &Mix{Renderer: &focusRenderer{fakeRenderer: square, seen: &got}, Store: store.NewMemory(), Media: &fakeMixMedia{}, Vision: p.Vision}
	j2 := mixJob(t, p2.Store.(*store.Memory))
	j2.Input.Duration, j2.Input.Mix.Narration, j2.Input.Mix.Music = 10, false, ""
	if _, err := p2.Generate(t.Context(), j2); err != nil || asks != 0 || got[0] != nil {
		t.Fatal("asked about a frame of the right shape", asks, err)
	}
}

type focusRenderer struct {
	*fakeRenderer
	seen *[]*[2]float64
}

func (r *focusRenderer) Segment(ctx context.Context, p mixplan.Piece, j mixrender.Job, out string) (float64, error) {
	*r.seen = append(*r.seen, p.Focus)
	return r.fakeRenderer.Segment(ctx, p, j, out)
}

// 视频理解 down: the first failed answer ends the asking for this render;
// the rest are cropped in the middle and the mix is made all the same.
func TestASlowVisionDoesNotHoldTheRender(t *testing.T) {
	asks := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asks++
		w.WriteHeader(503)
	}))
	t.Cleanup(eye.Close)
	s := store.NewMemory()
	got := []*[2]float64{}
	r := &focusRenderer{fakeRenderer: &fakeRenderer{produced: 10, frame: [2]int{512, 288}}, seen: &got}
	p := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "m"}}
	j := mixJob(t, s)
	j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Music = 10, false, ""
	if _, err := p.Generate(t.Context(), j); err != nil || asks != 1 || len(got) != 2 || got[0] != nil || got[1] != nil {
		t.Fatal(err, asks, got)
	}
}

// A material's subject is asked about once: its many pieces (快节奏) are
// framed alike.
func TestEachMaterialIsAskedAboutOnce(t *testing.T) {
	asks := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asks++
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"x\":0.7,\"y\":0.5}"}}]}`))
	}))
	t.Cleanup(eye.Close)
	s := store.NewMemory()
	got := []*[2]float64{}
	r := &focusRenderer{fakeRenderer: &fakeRenderer{produced: 20, frame: [2]int{512, 288}}, seen: &got}
	p := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "m"}}
	j := mixJob(t, s)
	j.Input.Assets, j.Input.Duration, j.Input.Mix.Style, j.Input.Mix.Narration, j.Input.Mix.Music = []string{"v"}, 15, "rhythm", false, ""
	if _, err := p.Generate(t.Context(), j); err != nil || asks != 1 || len(got) < 3 {
		t.Fatal(err, asks, len(got))
	}
	for _, f := range got {
		if f == nil || *f != [2]float64{0.7, 0.5} {
			t.Fatal("framed differently", got)
		}
	}
}
