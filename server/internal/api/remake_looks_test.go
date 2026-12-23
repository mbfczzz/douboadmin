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

// Both modes use the bound photo directly, even if an old look is cached. A
// note the Agent kept on the user's own photo is said too; nothing is looked at.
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
		if !strings.Contains(got, "女主主体替换为@图片1中的人物") || strings.Contains(got, "圆脸") || !strings.Contains(got, core.PersonTimeline) {
			t.Fatal(got)
		}
	}
	for _, id := range []string{"face", "theirs"} {
		owner := "user-a"
		if id == "theirs" {
			owner = "user-b"
		}
		if _, err := a.Store.Put(ctx, "picture_notes", core.Record{ID: id, Owner: owner, Data: core.Data(map[string]string{"status": "done", "kind": "商品图", "note": "白色香薰蜡烛"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for _, edit := range []bool{true, false} {
		body := map[string]any{"job": j.ID, "seconds": 6, "limit": 2000, "images": 2, "pictures": []string{"theirs", "face"}, "swaps": []hotvideo.Swap{{Name: "女主", Picture: 2}}, "edit": edit}
		if w := call(a, "POST", "/api/remake/prompt", one, "", body); w.Code != 400 || !strings.Contains(w.Body.String(), "@图片2") {
			t.Fatal(w.Code, w.Body.String())
		}
		body["note"] = "@图片2 是女主照片"
		if w := call(a, "POST", "/api/remake/prompt", one, "", body); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if got := read([]string{"theirs"}, edit); !strings.Contains(got, "女主主体替换为@图片1") {
			t.Fatal(got)
		}
	}
	for _, id := range []string{"mine", "stranger"} {
		owner := map[string]string{"mine": "user-a", "stranger": "user-b"}[id]
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: owner, Data: core.Data(map[string]any{"key": "uploads/" + id + ".png", "type": "image/png", "size": 1024})}, 0)
		_, _ = a.Store.Put(ctx, "picture_notes", core.Record{ID: id, Owner: owner, Data: core.Data(map[string]string{"status": "done", "kind": "人物照", "note": "年轻女性，发型：棕色卷发，穿着：米色风衣"})}, 0)
	}
	for _, edit := range []bool{true, false} {
		if got := read([]string{"mine"}, edit); strings.Count(got, "人物图里的样子（棕色卷发，米色风衣）。") != 1 || strings.Contains(got, "灰色蕾丝领大衣") {
			t.Fatal(got)
		}
		if got := read([]string{"stranger"}, edit); strings.Contains(got, "风衣") || !strings.Contains(got, "人物图里的样子。") {
			t.Fatal(got)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected person analysis")
	}
}
