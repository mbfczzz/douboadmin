package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/objectstore"
	"strings"
	"testing"
)

// Kling 4.5 begins with the first picture and ends with the second. Four videos of
// one user failed in two minutes, each told so by the supplier only when it was made.
func TestTwoPicturesOfOneShapeForAFrameModel(t *testing.T) {
	a, _, _ := setup(t)
	ctx := t.Context()
	a.Objects = objectstore.New("cn-hangzhou", "test-bucket", "test-key", "test-secret")
	for id, shape := range map[string][2]int{"wide": {1702, 1276}, "tall": {1276, 1702}, "taller": {720, 1280}, "tall2": {1080, 1440}} {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/jpeg", "size": 1024, "width": shape[0], "height": shape[1]})}, 0)
	}
	for _, key := range []string{"kling-4.5", "kling-4.5-per-call", "seedance-2.5"} {
		m := core.Model{ID: key, Key: key, Kind: "video", Published: true, Available: true, Modes: []string{"t2v", "omni_ref"}, ReferenceTypes: []string{"image"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}}
		if _, err := a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
		for ids, fits := range map[string]bool{"wide tall": false, "tall taller": false, "tall tall2": true, "wide": true, "tall": true} {
			in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "团队到家里拜年", Resolution: "720p", Ratio: "9:16", Duration: 5, Assets: strings.Fields(ids)}
			err := a.validateJob(ctx, "user-a", &in)
			if fits = fits || key == "seedance-2.5"; (err == nil) != fits {
				t.Errorf("%s with %s: %v", key, ids, err)
			} else if err != nil && !strings.Contains(err.Error(), "开头和结尾") {
				t.Error(err)
			}
		}
	}
}
