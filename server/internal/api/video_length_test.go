package api

import (
	"context"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// Lengths past 30 s (here the 45 s HappyWan makes) are quoted like any;
// a length the model is not configured with is refused naming its own; an older mini-program, which
// sends no length for a model offering only long ones, is told to update.
func TestLongVideoLengthsAreOffered(t *testing.T) {
	a, user, m := estimateFixture(t)
	m.ID, m.Key, m.Kind, m.Modes = "video-long", "video-long", "video", []string{"t2v"}
	m.Qualities, m.Durations, m.Resolutions = nil, []int{45}, []string{"720p"}
	m.Settings.PriceMatrix = map[string]map[string]float64{"45s": {"720p": 45}}
	if _, err := a.Store.Put(context.Background(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "海边日落", Resolution: "720p", Ratio: "1:1", Duration: 45}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal("45 s refused", w.Code, w.Body.String())
	}
	// Any other length is refused in the model's own terms (45 s here), not
	// the most 豆播 allows.
	for _, d := range []int{30, 60, core.MaxVideoSeconds, core.MaxVideoSeconds + 1} {
		in.Duration = d
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 || !strings.Contains(w.Body.String(), "该模型支持的视频时长为 45 秒") {
			t.Fatal(d, w.Code, w.Body.String())
		}
	}
	in.Duration = 0
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 || !strings.Contains(w.Body.String(), "更新到最新版") {
		t.Fatal("an older mini-program is not told to update", w.Code, w.Body.String())
	}
}
