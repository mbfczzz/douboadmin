package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/core"
	"doubo/server/internal/relay"
)

// 我的作品 as materials: one per picture (a work of several gives each) or
// video (AI混剪 included), newest first, by type; never a deleted work, one
// 内容安全 took down, a refused file or another user's. A work taken down
// is refused as a material too, and works taken down before are marked at
// start.
func TestFinishedWorksAreMaterials(t *testing.T) {
	a, user, _ := setup(t)
	ctx := t.Context()
	file := func(id, owner, typ string, extra map[string]any) {
		data := map[string]any{"key": "results/" + id, "type": typ}
		for k, v := range extra {
			data[k] = v
		}
		if _, err := a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: owner, Data: core.Data(data)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	work := func(owner, kind, prompt, result string) core.Job {
		j, err := a.Store.CreateJob(ctx, core.NewJob(owner, core.NewID(), core.JobInput{Kind: kind, Model: "m", Prompt: prompt, Resolution: "720p", Ratio: "9:16"}))
		if err == nil {
			j, err = a.Store.Claim(ctx)
		}
		if err != nil || a.Store.Finish(ctx, j, result, "") != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
		return j
	}
	file("pic1", "user-a", "image/png", nil)
	file("pic2", "user-a", "image/png", nil)
	file("clip", "user-a", "video/mp4", map[string]any{"duration": 12.5})
	file("cut", "user-a", "video/mp4", map[string]any{"duration": 30})
	file("gone-pic", "user-a", "image/png", nil)
	file("bad", "user-a", "image/png", map[string]any{"secCheck": "risky"})
	file("down", "user-a", "image/png", nil)
	file("theirs", "user-b", "image/png", nil)
	pair, _ := json.Marshal([]string{"asset:pic1", "asset:pic2"})
	work("user-a", "image", "春日咖啡店门口的海报设计", string(pair))
	work("user-a", "video", "海边日落", "asset:clip")
	work("user-a", "mix", "", "asset:cut")
	deleted := work("user-a", "image", "删掉的", "asset:gone-pic")
	work("user-a", "image", "违规", "asset:bad")
	down := work("user-a", "image", "下架的", "asset:down")
	work("user-b", "image", "别人的", "asset:theirs")
	if w := call(a, "DELETE", "/api/works/"+deleted.ID, user, "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := a.Store.Put(ctx, "work_meta", core.Record{ID: down.ID, Owner: "user-a", Data: core.Data(map[string]any{"blocked": true, "blockReason": "违规"})}, 0); err != nil {
		t.Fatal(err)
	}
	list := func(query string) (ids []string, more bool) {
		w := call(a, "GET", "/api/works/materials?page=1&size=20"+query, user, "", nil)
		var out struct {
			Items []core.Record
			More  bool
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, r := range out.Items {
			ids = append(ids, r.ID)
		}
		return ids, out.More
	}
	if ids, _ := list(""); strings.Join(ids, ",") != "cut,clip,pic1,pic2" {
		t.Fatal(ids)
	}
	if ids, _ := list("&kind=image"); strings.Join(ids, ",") != "pic1,pic2" {
		t.Fatal(ids)
	}
	if ids, _ := list("&kind=video"); strings.Join(ids, ",") != "cut,clip" {
		t.Fatal("AI混剪 is a video too", ids)
	}
	if w := call(a, "GET", "/api/works/materials?page=1&size=20&kind=audio", user, "", nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call(a, "GET", "/api/works/materials?page=1&size=2", user, "", nil); !strings.Contains(w.Body.String(), `"more":true`) {
		t.Fatal("more pages not said", w.Body.String())
	}
	w := call(a, "GET", "/api/works/materials?page=1&size=20&kind=image", user, "", nil)
	if !strings.Contains(w.Body.String(), `"name":"春日咖啡店门口的海报设计"`) {
		t.Fatal("named by its prompt", w.Body.String())
	}
	// Taken down before the files were marked: marked at start, then refused.
	if n, err := a.BlockTakenDownWorkFiles(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	a.Relay, a.Objects = relay.New("http://relay.test", "k"), &countingObjects{} // reach the materials check
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "参考它", Resolution: "1K", Ratio: "1:1", Assets: []string{"down"}}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 || !strings.Contains(w.Body.String(), "内容安全") {
		t.Fatal("a taken-down work used as a material", w.Code, w.Body.String())
	}
}
