package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// 批量生成封面: one free image job per template on a placeholder cover, its
// prompt the template's own scene with no text or face; a finished picture
// becomes the cover, a failure is redone by pressing again, and a cover the
// administrator changed meanwhile is left alone.
func TestTemplateCoversAreDrawnForPlaceholders(t *testing.T) {
	a, user, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	put := func(id, cover string) {
		tp := core.Template{Kind: "video", Title: "头疗·" + id, Category: "美业", Cover: cover, Family: "style",
			Prompt: "【场景与光线】安静的头疗包间，暖黄壁灯。\n【角色】{{image:1}}=探店体验者，躺在头疗床上；技师只露双手。"}
		if _, err := a.Store.Put(t.Context(), "templates", core.Record{ID: id, Data: core.Data(tp)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	put("p1", "https://mbygkj.com/api/ui-art/tpl-b01")
	put("p2", "https://mbygkj.com/api/ui-art/tpl-b02")
	put("p3", "https://mbygkj.com/api/ui-art/tpl-b03")
	put("real", "https://cdn.example/real.jpg")
	if w := call(a, "POST", "/api/admin/templates/covers", user, "", map[string]string{"model": "demo-image"}); w.Code < 400 {
		t.Fatal("a user started covers")
	}
	if w := call(a, "POST", "/api/admin/templates/covers", admin, "", map[string]string{"model": "missing"}); w.Code != 400 {
		t.Fatal("unknown model accepted", w.Code)
	}
	var started struct{ Started, Total int }
	w := call(a, "POST", "/api/admin/templates/covers", admin, "", map[string]string{"model": "demo-image"})
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &started) != nil || started.Started != 3 || started.Total != 3 {
		t.Fatal(w.Code, w.Body.String())
	}
	_ = json.Unmarshal(call(a, "POST", "/api/admin/templates/covers", admin, "", map[string]string{"model": "demo-image"}).Body.Bytes(), &started)
	if started.Started != 0 {
		t.Fatal("drawn twice while drawing", started)
	}
	template := map[string]string{} // job → template, from the cover records
	for _, id := range []string{"p1", "p2", "p3"} {
		row, err := a.Store.Get(t.Context(), "template_cover_jobs", id)
		var c templateCoverJob
		if err != nil || json.Unmarshal(row.Data, &c) != nil || c.JobID == "" || c.Model != "demo-image" {
			t.Fatal(id, err, c)
		}
		template[c.JobID] = id
	}
	claimed := map[string]core.Job{} // as the worker does
	for range 3 {
		j, err := a.Store.Claim(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		claimed[template[j.ID]] = j
	}
	p1 := claimed["p1"]
	if p1.CostUnits != 0 || p1.Input.Kind != "image" || p1.Input.Purpose != core.TemplateCoverPurpose || strings.Contains(p1.Input.Prompt, "{{image") ||
		!strings.Contains(p1.Input.Prompt, "安静的头疗包间") || !strings.Contains(p1.Input.Prompt, "不出现任何文字") || !strings.Contains(p1.Input.Prompt, "人物：探店体验者") {
		t.Fatalf("%+v", p1.Input)
	}
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "drawn", Owner: p1.UserID, Data: core.Data(map[string]any{"key": "results/c.png", "type": "image/png", "size": 9})}, 0)
	_ = a.Store.Finish(t.Context(), p1, "asset:drawn", "")
	_ = a.Store.Finish(t.Context(), claimed["p2"], "", "上游拒绝")
	// p3 drew, but its cover was changed by hand meanwhile.
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "drawn3", Owner: p1.UserID, Data: core.Data(map[string]any{"key": "results/c3.png", "type": "image/png"})}, 0)
	_ = a.Store.Finish(t.Context(), claimed["p3"], "asset:drawn3", "")
	row, _ := a.Store.Get(t.Context(), "templates", "p3")
	var p3 core.Template
	_ = json.Unmarshal(row.Data, &p3)
	p3.Cover = "https://cdn.example/by-hand.jpg"
	_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "p3", Data: core.Data(p3)}, row.Version)
	var status struct{ Placeholders, Generating, Failed int }
	if w = call(a, "GET", "/api/admin/templates/covers", admin, "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if status.Placeholders != 1 || status.Generating != 0 || status.Failed != 1 {
		t.Fatal("status", status)
	}
	get := func(id string) core.Template {
		row, _ := a.Store.Get(t.Context(), "templates", id)
		var tp core.Template
		_ = json.Unmarshal(row.Data, &tp)
		return tp
	}
	if p := get("p1"); p.CoverAssetID != "drawn" || p.Cover != "" {
		t.Fatalf("p1 %+v", p)
	}
	if p := get("p3"); p.CoverAssetID != "" || p.Cover != "https://cdn.example/by-hand.jpg" {
		t.Fatalf("a hand-set cover was replaced %+v", p)
	}
	if p := get("real"); p.CoverAssetID != "" || p.Cover != "https://cdn.example/real.jpg" {
		t.Fatal("a real cover was drawn over")
	}
	// Again: only the failed one.
	_ = json.Unmarshal(call(a, "POST", "/api/admin/templates/covers", admin, "", map[string]string{"model": "demo-image"}).Body.Bytes(), &started)
	if started.Started != 1 || started.Total != 1 {
		t.Fatal("redraw", started)
	}
}

// A template written with 【环境】 and 【光线】 (the massage pack) is drawn from
// those, leaving out what follows a given picture: none is given here.
func TestCoverPromptReadsEnvironmentAndLight(t *testing.T) {
	got := coverPrompt(core.Template{Title: "头疗·指腹ASMR特写", Description: "美业 · 头疗 · 15秒竖屏",
		Prompt: "【人物】顾客严格以{{image:1}} 面部生成。\n【环境】严格按{{image:2}} 还原空间、配色和陈设，原有文字不改字；有{{image:4}} 时用于穿插的空镜。整体干净、安静、温暖：香薰机细雾、木质与米白色调。\n【规格】15秒，竖屏9:16。【运镜】慢、稳、柔。\n【光线】暖色柔光（约3000K），侧逆光勾出发丝的光边。\n【角色】{{image:1}}=顾客，仰躺在头疗床上，闭眼。"})
	want := "画面：整体干净、安静、温暖：香薰机细雾、木质与米白色调。暖色柔光（约3000K），侧逆光勾出发丝的光边。\n人物：顾客，仰躺在头疗床上，闭眼。"
	if !strings.Contains(got, want) || strings.Contains(got, "严格按") || strings.Contains(got, "15秒竖屏") || strings.Contains(got, "{{") {
		t.Fatal(got)
	}
}
