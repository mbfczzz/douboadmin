package core

import (
	"slices"
	"strings"
	"testing"
)

const shopTimeline = "镜头一｜街边（0～6秒）\n镜头二｜开灯（6～12秒）\n镜头三｜擦窗（12～18秒）\n镜头四｜开门（18～24秒）"
const windowStory = "参考@视频1的场景和布光，@图片1是店员。\n【规格】竖屏，24秒。\n镜头1：店员走到店门口。\n镜头2：她拉开灯绳，说：“开灯啦。”\n镜头3：用抹布擦窗。\n镜头4：推开玻璃门，说：“早上好。”"

func sampleModel(maxRef int, allowed ...int) Model {
	return Model{Kind: "video", Published: true, Available: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}, Durations: allowed, Ratios: []string{"9:16"}, Resolutions: []string{"720p"}, Settings: ModelSettings{RefLimits: map[string]float64{"omniRef.videoSeconds": float64(maxRef), "omniRef.imageCount": 2}}}
}
func streetCard() string {
	return timedReply(map[string]any{"kind": "video", "title": "窗前", "duration": 24, "ratio": "9:16", "resolution": "720p", "prompt": windowStory, "shots": shotsAt("0-6秒", "6-12秒", "12-18秒", "18-24秒")})
}

func TestScriptedVisualSampleNeedsOneCapableModel(t *testing.T) {
	m := AgentMemory{}
	in := JobInput{Prompt: shopTimeline, AgentTurn: &AgentTurn{Film: true, Card: true}}
	source := func(name string) Original { return Original{Name: name, Seconds: 20} }
	models := []Model{sampleModel(15, 6, 12, 18, 24), sampleModel(30, 6, 12, 15)}
	card := streetCard()
	got := m.FitStoryReference(card, in, models, source)
	p, _, _ := lastFilmPlan(got)
	film, part, _ := planFilm(got)
	if part != 1 || film == nil || len(film.Parts) != 2 || film.Parts[0].Seconds != 12 || film.Parts[1].Seconds != 12 || planSeconds(p) != 12 || memoryTimeline(p) != 12 || len(p.Shots) != 2 ||
		!strings.Contains(p.Prompt, "【规格】竖屏，12秒") || !strings.Contains(p.Prompt, "开灯啦") || strings.Contains(p.Prompt, "擦窗") || !strings.Contains(film.Parts[1].Story, "早上好") ||
		!strings.Contains(p.Prompt, "@视频1") || !strings.Contains(p.Prompt, "@图片1") {
		t.Fatal(got)
	}
	if len(shotStarts(p.Prompt)) != 2 || strings.Count(strings.Join([]string{film.Parts[0].Story, film.Parts[1].Story}, ""), "开灯啦") != 1 {
		t.Error(got)
	}
	if m.FitStoryReference(got, in, models, source) != got {
		t.Error("split twice")
	}
	if s := m.FitStoryReference(card, in, append(models, sampleModel(30, 24)), source); s != card {
		t.Error("a compatible model is available", s)
	}
	for _, q := range []string{"不要分段。\n", "一镜到底。\n", "不用分段，就一条。\n"} {
		x := in
		x.Prompt = q + shopTimeline
		if s := m.FitStoryReference(card, x, models, source); strings.Contains(s, "```") || !strings.Contains(s, "24 秒") {
			t.Error(q, s)
		}
	}
	legacy := JobInput{Prompt: shopTimeline}
	if s := m.FitStoryReference(card, legacy, models, source); strings.Contains(s, "```") {
		t.Error("legacy client cannot follow a series", s)
	}
	for _, tc := range []struct{ q, p string }{
		{"只改衣服", windowStory}, {"", windowStory}, {"不要26秒", windowStory}, {shopTimeline, "编辑@视频1的镜头。"}, {shopTimeline, "沿用@视频1的完整动作和节奏。"}, {shopTimeline, "@音频1原声同步。" + windowStory},
	} {
		raw := strings.Replace(card, strings.Split(windowStory, "\n")[0], strings.Split(tc.p, "\n")[0], 1)
		test := in
		test.Prompt = tc.q
		if s := m.FitStoryReference(raw, test, models, source); s != raw {
			t.Error(tc.q, s)
		}
	}
}
func TestScriptedVisualReferenceUsesOnlyValidModels(t *testing.T) {
	base := sampleModel(30, 8, 12, 16)
	w := MemoryWork{Prompt: "人物@图片1，@图片1不变，商品@图片2。", Ratio: "9:16", Resolution: "720p"}
	if got := storyLengths([]Model{base, base}, 20, w); !slices.Equal(got, []int{8, 12, 16}) {
		t.Fatal(got)
	}
	if len(storyLengths([]Model{base}, 1.94, w)) != 0 || len(storyLengths([]Model{base}, 1.95, w)) == 0 {
		t.Fatal("reference minimum differs from job submission")
	}
	for _, change := range []func(*Model){
		func(m *Model) { m.Published = false },
		func(m *Model) { m.Available = false },
		func(m *Model) { m.Modes = []string{"video_edit"} },
		func(m *Model) { m.ReferenceTypes = []string{"image"} },
		func(m *Model) { m.ReferenceTypes = []string{"video"} },
		func(m *Model) { m.Resolutions = []string{"1080p"} },
		func(m *Model) { m.Ratios = []string{"16:9"} },
		func(m *Model) { m.Settings.OmniReferences = map[string]bool{"video": false} },
		func(m *Model) { m.Settings.OmniReferences = map[string]bool{"image": false} },
		func(m *Model) { m.Settings.RefLimits["omniRef.videoSeconds"] = 15 },
		func(m *Model) { m.Settings.RefLimits["omniRef.imageCount"] = 1 },
		func(m *Model) {
			m.Settings.ReferenceVideoTotal = true
			m.Settings.ReferenceVideoTotalSeconds = 12
		},
	} {
		md := sampleModel(30, 8, 12, 16)
		change(&md)
		if got := storyLengths([]Model{md}, 20, w); len(got) != 0 {
			t.Errorf("%+v", md)
		}
	}
	base.Settings.ReferenceVideoTotalSeconds = 12
	if len(storyLengths([]Model{base}, 20, w)) != 3 {
		t.Fatal("disabled cap was enforced")
	}
}
func TestNewTimedWorkStartsFromTheBeginning(t *testing.T) {
	names := map[string]string{"a": "图片1", "b": "图片2", "v": "视频1"}
	m := filmMemory()
	in := JobInput{Kind: "chat", Prompt: shopTimeline, Assets: []string{"a", "b", "v"}, AgentTurn: &AgentTurn{Film: true}}
	if now := m.ForTurn(in, names); now.Film != nil || !now.NewBrief(in, names) {
		t.Error("old drama selected")
	}
	stale := filmReply(map[string]any{"kind": "video", "part": 2, "duration": 12, "prompt": "接着画面继续。"})
	if strings.Contains(StandaloneScript(stale, in, names), "```") {
		t.Fatal("stale continuation survived")
	}
	for _, prefix := range []string{"接着拍上一段的内容。", "这是第二段。", "重拍第一段。", "参照上一集。"} {
		other := in
		other.Prompt = prefix + "\n" + in.Prompt
		if newStoryboard(other, names) || StandaloneScript(stale, other, names) != stale {
			t.Error(prefix)
		}
	}
	in.Assets = nil
	if newStoryboard(in, names) {
		t.Error("ordinary revision")
	}
}
