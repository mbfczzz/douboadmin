package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Both modes use the bound photo directly, even if an old look is cached.
func TestRemakePersonUsesPictureWithoutVisionCall(t *testing.T) {
	a, one, _ := setup(t)
	ctx := t.Context()
	a.Media = &media.Service{Store: a.Store, Objects: &thumbnailObjects{}}
	a.Hot = &hotvideo.Service{Client: &hotvideo.Client{}, Store: a.Store}
	var calls atomic.Int32

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "圆脸，黑色长波浪卷发，下巴有一颗小痣。"}}}})
	}))
	defer model.Close()
	a.Vision = &vision.Client{BaseURL: model.URL, Key: "k", Model: "m"}
	_, _ = a.Store.Put(ctx, "users", core.Record{ID: "user-a", Data: core.Data(map[string]any{"disabled": false})}, 0)
	_, _ = a.Store.Put(ctx, "assets", core.Record{ID: "face", Owner: "user-a", Data: core.Data(map[string]any{"key": "uploads/face.png", "looks": map[string]string{"person": "旧版只描述人脸"}, "type": "image/png", "size": 1024})}, 0)
	_, _ = a.Store.Put(ctx, "assets", core.Record{ID: "theirs", Owner: "user-b", Data: core.Data(map[string]any{"key": "uploads/b.png", "type": "image/png", "size": 1024})}, 0)
	old := hotvideo.BreakdownRecord{VideoID: "7301", Model: "m", Status: "done", Result: &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "女主", Kind: "person", Look: "黑色长直发、灰色蕾丝领大衣"}},
		Shots:    []vision.Shot{{Start: 0, End: 6, Scene: "秋日街道。", Action: "【女主】向前走"}},
	}}
	_, _ = a.Store.Put(ctx, "hot_breakdowns", core.Record{ID: core.Digest("v3:m:7301")[:32], Data: core.Data(old)}, 0)
	j := core.NewJob("user-a", "remake-looks", core.JobInput{Kind: "import", Model: "hot-import", Purpose: hotvideo.RemakePurpose, SourceID: "7301", Duration: 6, Prompt: "一键复刻：秋日"})
	_, _ = a.Store.CreateJob(ctx, j)
	claimed, _ := a.Store.Claim(ctx)
	_ = a.Store.Finish(ctx, claimed, "asset:original", "")
	read := func(pictures []string, edit ...bool) string {
		t.Helper()
		body := map[string]any{"job": j.ID, "seconds": 6, "limit": 20000, "images": 1, "swaps": []map[string]any{{"name": "女主", "picture": 1}}, "pictures": pictures}
		body["edit"] = len(edit) > 0 && edit[0]
		w := call(a, "POST", "/api/remake/prompt", one, "", body)
		var v struct{ Prompt string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return v.Prompt
	}
	edited := read([]string{"face"}, true)
	for _, got := range []string{edited, read([]string{"face"}), read([]string{"theirs"}), read(nil)} {
		if !strings.Contains(got, "女主必须且只能使用@图片1中的人物") || strings.Contains(got, "圆脸") || !strings.Contains(got, core.PersonTimeline) {
			t.Fatal(got)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected person analysis")
	}
}
