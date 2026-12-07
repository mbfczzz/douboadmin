package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 视频理解 splits the 20 s video into a blurry start, a good middle and an
// ordinary end.
const threeShots = `{"choices":[{"message":{"content":"{\"summary\":\"门店探访\",\"shots\":[{\"start\":0,\"end\":6,\"scene\":\"模糊的地面\",\"action\":\"镜头晃动\"},{\"start\":6,\"end\":12,\"scene\":\"门头招牌\",\"action\":\"推近\"},{\"start\":12,\"end\":20,\"scene\":\"店内\",\"action\":\"顾客喝奶茶\"}]}"}}]}`

func lookFixture(t *testing.T, reply string) (*Mix, *store.Memory, *fakeRenderer, *int, *int) {
	t.Helper()
	watches, asks := 0, 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, _ := io.ReadAll(r.Body); strings.Contains(string(body), "image_url") { // the picture: what it shows
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"一杯奶茶摆在柜台上"}}]}`))
			return
		}
		watches++
		_, _ = w.Write([]byte(threeShots))
	}))
	t.Cleanup(eye.Close)
	s, r := store.NewMemory(), &fakeRenderer{produced: 10}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]any{"type": "video/mp4", "size": 1 << 20, "duration": 20})}, 0)
	p := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"},
		Ask: func(_ context.Context, system, user string) (string, error) {
			asks++
			if !strings.Contains(system, "0–10 分") || !strings.Contains(user, "视频1：\n1. 0–6秒 模糊的地面，镜头晃动") || !strings.Contains(user, "文案：春天来了") {
				t.Errorf("asked %q", user)
			}
			return reply, nil
		}}
	return p, s, r, &watches, &asks
}

func lookJob(t *testing.T, s *store.Memory) core.Job {
	j := mixJob(t, s)
	j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Music = 10, false, ""
	return j
}

// The video's best shot is cut (自然剪辑: its middle), decided once per job:
// a later round asks no one again; the video is watched once, for good.
func TestTheBestShotIsCut(t *testing.T) {
	p, s, r, watches, asks := lookFixture(t, "好的：\n```json\n{\"videos\":[{\"video\":1,\"scores\":[1,9,6]}]}\n```")
	j := lookJob(t, s)
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	piece := r.pieces[0]
	if math.Abs((piece.In+piece.Out)/2-9) > 0.01 || piece.Clip.Shots[1].Score != 9 {
		t.Fatal("the middle of the 6–12 s shot", piece)
	}
	if p.Media.(*fakeMixMedia).coverAt <= 0 {
		t.Fatal("the cover is not the best shot")
	}
	if e := execution(t, s, j.ID); !strings.Contains(string(e.MixShots), `"Score":9`) || *watches != 1 || *asks != 1 {
		t.Fatal(string(e.MixShots), *watches, *asks)
	}
	// Another round (say the render slot was busy): decided already.
	row, _ := s.Get(t.Context(), "executions", j.ID)
	e := execution(t, s, j.ID)
	e.Phase = "preparing"
	_, _ = s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(e)}, row.Version)
	r.pieces = nil
	if _, err := p.Generate(t.Context(), j); err != nil || *asks != 1 || *watches != 1 || len(r.pieces) == 0 {
		t.Fatal("asked again", *asks, *watches, err)
	}
	if piece := r.pieces[0]; math.Abs((piece.In+piece.Out)/2-9) > 0.01 {
		t.Fatal("the same cut", piece)
	}
}

// Nothing to go on (a reply that is not JSON, a wrong number of scores, no
// 视频理解): the video is cut by length, from its middle.
func TestWithoutScoresTheVideoIsCutByLength(t *testing.T) {
	for _, reply := range []string{"抱歉，我无法判断", `{"videos":[{"video":1,"scores":[9,1]}]}`} {
		p, s, r, _, _ := lookFixture(t, reply)
		if _, err := p.Generate(t.Context(), lookJob(t, s)); err != nil {
			t.Fatal(err)
		}
		if piece := r.pieces[0]; math.Abs((piece.In+piece.Out)/2-10) > 0.01 {
			t.Fatal(reply, piece)
		}
	}
	p, s, r, watches, asks := lookFixture(t, "")
	p.Vision = nil
	if _, err := p.Generate(t.Context(), lookJob(t, s)); err != nil || *watches+*asks != 0 || len(r.pieces) == 0 {
		t.Fatal("no 视频理解: no one asked", err, *watches, *asks)
	}
	if got := scores(`{"videos":[{"video":1,"scores":[12,-3,6.6]}]}`, []int{0}, map[int][]mixplanShot{0: make([]mixplanShot, 3)}); got[0][0].Score != 10 || got[0][1].Score != 0 || got[0][2].Score != 7 {
		t.Fatal("scores kept to 0–10", got)
	}
}

// A note kept before shots were stored gives them back from its lines.
func TestAnOlderNoteStillGivesItsShots(t *testing.T) {
	got := shotsOf(videoNote{Note: "概要：门店\n0–6秒 模糊的地面，镜头晃动\n6.5–12秒 门头招牌，推近（台词：欢迎光临）"})
	if len(got) != 2 || got[1].Start != 6.5 || got[1].End != 12 || !strings.HasPrefix(got[1].Scene, "门头招牌") {
		t.Fatal(got)
	}
}

// The round ends while the videos are watched: nothing is decided yet.
func TestARoundEndingWhileLookingDecidesNothing(t *testing.T) {
	p, s, r, _, _ := lookFixture(t, `{"videos":[{"video":1,"scores":[1,9,6]}]}`)
	j := lookJob(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	p.Ask = func(context.Context, string, string) (string, error) {
		cancel() // the round ends meanwhile
		return "", ctx.Err()
	}
	if _, err := p.Generate(ctx, j); err != ErrRetryLater || len(execution(t, s, j.ID).MixShots) != 0 || len(r.pieces) != 0 {
		t.Fatal(err, string(execution(t, s, j.ID).MixShots), len(r.pieces))
	}
}
