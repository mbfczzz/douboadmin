package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func opened(t *testing.T, w *httptest.ResponseRecorder, code int) libraryItem {
	t.Helper()
	var v libraryItem
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != code {
		t.Fatal(w.Code, w.Body.String())
	}
	return v
}

func TestALibraryIsMadeFilledCutAndTidied(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store}
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "linked", Owner: "user-a", Data: core.Data(map[string]any{"key": "u/l.mp4", "type": "video/mp4", "duration": 30, "sourceVideoId": "7"})}, 0)
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "long", Owner: "user-a", Data: core.Data(map[string]any{"key": "u/long.mp4", "type": "video/mp4", "duration": 700})}, 0)
	if !strings.Contains(call(a, "GET", "/api/mix/config", "", "", nil).Body.String(), `"libraries":{`) {
		t.Fatal("not offered")
	}
	for _, bad := range []string{"", "   "} {
		if call(a, "POST", "/api/mix/libraries", user, "", map[string]any{"title": bad}).Code != 400 {
			t.Error("a library without a name")
		}
	}
	lib := opened(t, call(a, "POST", "/api/mix/libraries", user, "", map[string]any{"title": " 山脚火锅 "}), 201)
	if lib.Data.Title != "山脚火锅" || lib.Data.Piece != 2 {
		t.Fatalf("%+v", lib)
	}
	path := "/api/mix/libraries/" + lib.ID
	put := func(v map[string]any) *httptest.ResponseRecorder {
		v["version"] = lib.Version
		return call(a, "PUT", path, user, "", v)
	}
	files := func(ids ...string) (out []map[string]any) {
		for _, id := range ids {
			out = append(out, map[string]any{"asset": id})
		}
		return out
	}
	for want, v := range map[string]map[string]any{
		"有权使用":   {"files": files("clip", "linked")},
		"已经在库里":  {"files": files("clip", "clip")},
		"重新添加":   {"files": files("theirs")},
		"内容安全":   {"files": files("risky")},
		"只能放图片":  {"files": files("song")},
		"最多 300": {"files": files("long")},
		"切片时长":   {"piece": 7},
	} {
		if w := put(v); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", want, w.Code, w.Body.String())
		}
	}
	// A client's own word on when it was agreed is not taken.
	forged := []map[string]any{{"asset": "linked", "agreedAt": "2020-01-01T00:00:00Z"}}
	if put(map[string]any{"files": forged}).Code != 400 {
		t.Error("agreed to by the client's own record")
	}
	stale := lib.Version
	lib = opened(t, put(map[string]any{"files": files("clip", "linked", "pic"), "agreed": []string{"linked"}}), 200)
	// 12.5 s and 30 s by 2 s, and a picture.
	if len(lib.Files) != 3 || len(lib.Files[0].Frames) != 6 || len(lib.Files[1].Frames) != 15 || len(lib.Files[2].Frames) != 1 || lib.Data.Slices != 22 || lib.Data.Files[1].AgreedAt == nil || lib.Data.Files[0].AgreedAt != nil {
		t.Fatalf("%+v", lib)
	}
	if call(a, "PUT", path, user, "", map[string]any{"version": stale, "title": "旧的"}).Code != 409 {
		t.Error("an old copy wrote over a newer one")
	}
	marks := files("clip", "linked", "pic")
	marks[0]["off"], marks[0]["open"], marks[1]["end"] = []int{3, 1, 1, 99, -1}, []int{0, 1}, []int{14}
	lib = opened(t, put(map[string]any{"files": marks}), 200)
	if f := lib.Data.Files[0]; len(f.Off) != 2 || f.Off[0] != 1 || len(f.Open) != 1 || lib.Data.Slices != 20 || lib.Data.Files[1].AgreedAt == nil {
		t.Fatalf("%+v", lib.Data)
	}
	lib = opened(t, put(map[string]any{"piece": 3}), 200)
	if f := lib.Data.Files[0]; f.Off != nil || f.Open != nil || len(lib.Files[1].Frames) != 10 || lib.Data.Files[1].AgreedAt == nil {
		t.Fatalf("%+v", lib.Data)
	}
	// A material deleted since is left out, and does not stop a change.
	row, _ := a.Store.Get(t.Context(), "assets", "clip")
	row.Data = core.Data(map[string]any{"key": "u/v.mp4", "type": "video/mp4", "duration": 12.5, "secCheck": "risky"})
	_, _ = a.Store.Put(t.Context(), "assets", row, row.Version)
	if got := opened(t, call(a, "GET", path, user, "", nil), 200); len(got.Files) != 2 || got.Data.Slices != 11 || len(got.Data.Files) != 2 {
		t.Fatalf("%+v", got)
	}
	lib = opened(t, put(map[string]any{"title": "新名字"}), 200)
	if len(lib.Data.Files) != 2 || lib.Data.Title != "新名字" {
		t.Fatalf("%+v", lib.Data)
	}
	var list []libraryItem
	_ = json.Unmarshal(call(a, "GET", "/api/mix/libraries", user, "", nil).Body.Bytes(), &list)
	if len(list) != 1 || list[0].Data.Slices != 11 || list[0].Files != nil {
		t.Fatalf("%+v", list)
	}
	_, other, _ := setup(t)
	if call(a, "GET", path, other, "", nil).Code == 200 || call(a, "GET", path, "", "", nil).Code != 401 {
		t.Error("read by another")
	}
	if put(map[string]any{"deleted": true}).Code != 200 || call(a, "GET", path, user, "", nil).Code != 404 {
		t.Error("not deleted")
	}
	if w := call(a, "GET", "/api/mix/libraries", user, "", nil); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Error(w.Body.String())
	}
}

func TestAMixOfALibraryIsChecked(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store}
	ids := []string{}
	for i := range 30 {
		id := fmt.Sprintf("s%02d", i)
		ids = append(ids, id)
		_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"key": "u/" + id, "type": "video/mp4", "duration": 29})}, 0)
	}
	pool := func(edit func(*core.JobInput)) core.JobInput {
		return mixInput(func(in *core.JobInput) {
			in.Assets, in.Mix.Pool = ids, &mixplan.Pool{Piece: 3, Off: [][2]int{{0, 1}}, Open: [][2]int{{29, 9}}}
			if edit != nil {
				edit(in)
			}
		})
	}
	if strings.Contains(string(core.Data(mixInput(nil))), "pool") {
		t.Fatal("a mix of before has a new field")
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", pool(nil)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for want, edit := range map[string]func(*core.JobInput){
		"最多添加 10": func(in *core.JobInput) { in.Mix.Pool = nil },
		"手动混剪":    func(in *core.JobInput) { in.Mix.Style = core.AutoFilm },
		"语音转文字":   func(in *core.JobInput) { in.Mix.Arrange = true },
		"切片时长":    func(in *core.JobInput) { in.Mix.Pool.Piece = 2.5 },
		"重新打开":    func(in *core.JobInput) { in.Mix.Pool.End = [][2]int{{30, 0}} },
		"重复":      func(in *core.JobInput) { in.Assets = []string{"s00", "s00"}; in.Mix.Pool = &mixplan.Pool{Piece: 3} },
		"最多 300":  func(in *core.JobInput) { in.Mix.Pool = &mixplan.Pool{Piece: 1} },
		"只够 12 秒": func(in *core.JobInput) { in.Assets = []string{"clip"}; in.Mix.Pool = &mixplan.Pool{Piece: 3} },
		"不属于当前用户": func(in *core.JobInput) { in.Assets = append([]string{"theirs"}, ids[1:]...) },
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", pool(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", want, w.Code, w.Body.String())
		}
	}
	w := call(a, "POST", "/api/mix/variants", user, "", map[string]any{"input": pool(nil), "count": 10})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "[0,1,2,3,4,5,6,7,8,9]") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Nothing watches or scores a library's slices: only what else is on costs.
func TestAMixOfALibraryHoldsNoPlanningCall(t *testing.T) {
	a, _ := mixFixture(t, true)
	a.Vision, a.ChatReady = &vision.Client{Key: "k", Model: "m", BaseURL: "http://vision.test"}, true
	in := mixInput(nil)
	if !a.arrangeReady() || a.mixAsks(in) != 1 {
		t.Fatal("another manual mix is scored")
	}
	in.Mix.Pool = &mixplan.Pool{Piece: 2}
	if n := a.mixAsks(in); n != 0 {
		t.Fatal(n)
	}
}
