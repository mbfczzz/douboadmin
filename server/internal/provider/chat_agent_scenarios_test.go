package provider

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// Run a deliberately wrong suggestion through the same turn and saving
// checks as a real response. The store and all model metadata are local.
func checkedExample(t *testing.T, d *drama, q, reply string, files ...string) string {
	t.Helper()
	j := d.ask(q, files...)
	j.Input.AgentTurn.Card = true
	return markedPlan(t.Context(), d, filmTurn(t.Context(), d, j, false), reply)
}

func TestCastAndScheduleUseThisTurnsPhotosInUploadOrder(t *testing.T) {
	for _, q := range []string{
		"女主用第二张，男主用第三张，猫用第一张",
		"图二是女主，图三是男主，图一是小猫",
		"女主男主分别用图2和3，小猫用图1",
		"图2给女主 图3给男主 图1给猫",
		"@图片4是女主，@图片3是男主，@图片5是小猫",
	} {
		d := filmProjectOf(t)
		for _, id := range []string{"third", "fourth", "fifth"} {
			d.put("assets", id, "u", map[string]string{"type": "image/jpeg"})
			d.session.Assets = append(d.session.Assets, id)
		}
		record, e := d.Get(t.Context(), "agent_sessions", "proj")
		if e != nil {
			t.Fatal(e)
		}
		record.Data = core.Data(d.session)
		if _, e = d.Put(t.Context(), "agent_sessions", record, record.Version); e != nil {
			t.Fatal(e)
		}
		sketch := core.Film{Title: "风筝", Cast: []core.FilmRole{
			{Name: "女主", Image: "图片5"}, {Name: "男主", Image: "图片4"}, {Name: "小猫", Image: "图片3"},
		}, Parts: []core.FilmPart{
			{Title: "起风", Seconds: 30}, {Title: "风停", Seconds: 30}, {Title: "收线", Seconds: 30},
		}}
		const prompt = "【约束】女主为@图片5，男主为@图片4，小猫为@图片3。\n【主体】女主（@图片5）举起风筝，男主（@图片4）抱起小猫（@图片3）。\n镜头1：女主抬手。"
		raw := filmPlan(map[string]any{"prompt": prompt, "part": 1, "film": sketch})
		files := []string{"fifth", "fourth", "third"}
		for _, tc := range []struct {
			ask     string
			lengths []int
		}{
			{"总长45秒，三段各15秒。", []int{15, 15, 15}},
			{"分三段，每段10秒，第二段再改成5秒。", []int{10, 5, 10}},
		} {
			got := checkedExample(t, d, tc.ask+q, raw, files...)
			n, parts, p := storyCard(t, got)
			if n != tc.lengths[0] || !slices.Equal(parts, tc.lengths) || !strings.Contains(p, "女主为@图片4，男主为@图片3，小猫为@图片5") ||
				!strings.Contains(p, "女主（@图片4）举起风筝，男主（@图片3）抱起小猫（@图片5）") {
				t.Error(q, got)
			}
		}
		if got := checkedExample(t, d, "分三段，每段10秒，女主用第四张", raw, files...); planBlock.MatchString(got) || !strings.Contains(got, "第4张") {
			t.Error(got)
		}
	}
}

func TestOnlyTextDoesNotOfferAnUnwantedGeneration(t *testing.T) {
	raw := filmPlan(map[string]any{"prompt": "海边起风了，远处的风筝在云层前轻轻摇摆。"})
	for _, q := range []string{
		"暂停生成，先把台词写出来", "先发纯文字脚本给我看，不要生成卡片", "我想先听听你对这个脚本的建议",
		"先别拍，先说你听懂了没有", "先别生成，光给我看看提示词", "只给我提示词，不用生成视频",
	} {
		got := checkedExample(t, filmProjectOf(t), q, raw)
		if planBlock.MatchString(got) || !strings.Contains(got, "海边起风了") {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"不要出图，直接让图片中的女生说话", "把文案压缩，再出视频方案", "确认，就按这个出视频方案"} {
		if got := checkedExample(t, filmProjectOf(t), q, raw); core.PlanKind(got) != "video" {
			t.Error(q, got)
		}
	}
}

func TestStaticImageNeverDefaultsToAVideoForAnInvalidKind(t *testing.T) {
	const prompt = "窗光从花瓶的左边落下，在桌面留下一道窄影。"
	for _, kind := range []any{nil, "", "Image", "IMAGE", "image", "图片", "video", "视频", "photo", "picture", "static", " image ", 0} {
		fields := map[string]any{"prompt": prompt}
		if kind != nil {
			fields["kind"] = kind
		}
		raw := "```plan\n" + string(core.Data(fields)) + "\n```"
		got := checkedExample(t, filmProjectOf(t), "改成一张图", raw)
		if core.PlanKind(got) != "image" || core.PlanPrompt(got) != prompt {
			t.Errorf("kind %v: %s", kind, got)
		}
	}
}

func TestCorrectionToPictureDoesNotCarryVideoSettings(t *testing.T) {
	const still = "窗边的女孩手握一只风筝，暖色窗光留在指尖。"
	raw := filmPlan(map[string]any{"prompt": still, "duration": 30, "resolution": "1080p", "ratio": "16:9"})
	d := filmProjectOf(t)
	d.save(d.ask("出一条30秒的片子"), raw)
	for _, q := range []string{"改成一张图", "这次只做图片，不要动起来", "我要的是照片", "上次广告只借风格，这次只做头像"} {
		got := checkedExample(t, d, q, raw)
		at := planBlock.FindStringSubmatch(got)
		var v map[string]any
		if len(at) < 3 || json.Unmarshal([]byte(at[2]), &v) != nil || v["kind"] != "image" || v["prompt"] != still || v["duration"] != nil || v["resolution"] == "1080p" || v["shots"] != nil {
			t.Error(q, got)
		}
	}
	for _, unsafe := range []map[string]any{
		{"prompt": "@视频1的女生看向海面。"}, {"prompt": "镜头1：女孩抬头。\n镜头2：女孩转身。"},
		{"prompt": still, "editVideo": "@视频1"}, {"prompt": still, "shots": []map[string]string{{"line": "风停了吗？"}}},
	} {
		if got := checkedExample(t, d, "改成一张图", filmPlan(unsafe)); planBlock.MatchString(got) {
			t.Error(got)
		}
	}
	if got := checkedExample(t, d, "我要的是视频", filmPlan(map[string]any{"kind": "image", "prompt": still})); planBlock.MatchString(got) {
		t.Error(got)
	}
}

func TestSeveralViewsOfOneActorStayTogetherEvenWithoutModelLabels(t *testing.T) {
	d := filmProjectOf(t)
	film := core.Film{Title: "阳台", Cast: []core.FilmRole{{Name: "橘猫", Image: "图片2"}}, Parts: []core.FilmPart{
		{Title: "抬头", Seconds: 15}, {Title: "走近", Seconds: 15},
	}}
	for _, body := range []string{"橘猫抬头。", "橘猫（@图片2）抬头。", "橘猫用@图片1和@图片2。"} {
		raw := filmPlan(map[string]any{"duration": 15, "part": 1, "film": film, "prompt": "镜头1：" + body})
		got := checkedExample(t, d, "拍两集，每集15秒，图1和图2是橘猫", raw, "oldpic", "actor")
		_, _, prompt := storyCard(t, got)
		if !slices.Equal(core.AgentReferencedNames(prompt, ""), []string{"图片1", "图片2"}) ||
			strings.Count(prompt, "@图片1") != 1 || strings.Count(prompt, "@图片2") != 1 {
			t.Error(body, prompt)
		}
	}
}
