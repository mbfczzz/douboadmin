package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"strings"
	"testing"
)

func TestReferenceVideoAspectIsRefusedBeforeSubmission(t *testing.T) {
	a, user, _ := setup(t)
	a.Objects = &countingObjects{}
	ctx := context.Background()
	model := core.Model{ID: "aspect-video", Key: "seedance-2.5", Name: "比例模型", Kind: "video", Published: true, Available: true,
		Modes: []string{"omni_ref"}, ReferenceTypes: []string{"video"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}}
	_, _ = a.Store.Put(ctx, "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0)
	asset := map[string]any{"key": "uploads/user-a/narrow.mp4", "type": "video/mp4", "size": 1000, "duration": 2.0, "width": 352, "height": 960}
	row, _ := a.Store.Put(ctx, "assets", core.Record{ID: "narrow", Owner: "user-a", Data: core.Data(asset)}, 0)
	quote := func() (int, string) {
		input := core.JobInput{Kind: "video", Model: model.ID, Prompt: "参考视频", Resolution: "720p", Ratio: "9:16", Duration: 5, Mode: "omni_ref", Assets: []string{"narrow"}}
		w := call(a, "POST", "/api/jobs/quote", user, "", input)
		return w.Code, w.Body.String()
	}
	if code, body := quote(); code != 400 || !strings.Contains(body, "参考视频1 的画面太窄长（352×960）") {
		t.Fatal(code, body)
	}
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects, FitsVideos: true} // this server cuts the bars off, or adds some
	if code, body := quote(); code != 200 {
		t.Fatal("one that can be fitted is refused", code, body)
	}
	asset["width"] = 100
	row.Data = core.Data(asset)
	row, _ = a.Store.Put(ctx, "assets", row, row.Version)
	if code, body := quote(); code != 400 || !strings.Contains(body, "太窄长") {
		t.Fatal("nothing would be left to see", code, body)
	}
	a.Media.FitsVideos = false
	asset["width"], asset["height"] = 540, 960
	row.Data = core.Data(asset)
	_, _ = a.Store.Put(ctx, "assets", row, row.Version)
	if code, body := quote(); code != 200 {
		t.Fatal("valid 9:16 reference refused", code, body)
	}
}
