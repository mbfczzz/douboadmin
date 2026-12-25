package provider

import (
	"context"
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// swapStory is a project whose last card, in 编辑模式, puts @图片1 into 视频1.
func swapStory(t *testing.T) (*projectStory, func(photo, notes string) string, func(prompt string, assets ...string) core.Job) {
	s := story(t)
	reply := func(photo, notes string) string {
		return "好的\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，主体替换。", "editNotes": notes,
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []map[string]string{{"role": "女主", "image": "@" + photo}}}})) + "\n```"
	}
	ask := func(prompt string, assets ...string) core.Job {
		j := s.turn(prompt, assets...)
		j.Input.AgentTurn = &core.AgentTurn{Editors: []string{"剪辑模型"}, EditVideos: []string{"视频1"}}
		return j
	}
	first := ask("女主换成图片1，不要字幕", "old", "oldpic")
	card := markedPlan(t.Context(), s, first, reply("图片1", ""))
	if !strings.Contains(card, `"editMode":true`) {
		t.Fatal(card)
	}
	s.save(first, card)
	return s, reply, ask
}

// However little the next message says, the card is another version of the
// last: both ways to make it stay, and so does what was asked before.
func TestShortWishKeepsTheSwap(t *testing.T) {
	s, reply, ask := swapStory(t)
	for wish, want := range map[string]string{
		"戴墨镜": "戴墨镜", "女主戴墨镜": "戴墨镜", "加个墨镜": "墨镜", "穿红色裙子": "穿红色裙子", "背景换成海边": "背景换成海边", "静音": "静音",
		"人物不变，背景换成海边": "背景换成海边", "女主保持原样，加上墨镜": "加上墨镜", "只换背景，换成海边": "换成海边", "做成竖屏": "主体替换为@图片1", "好看一点": "主体替换为@图片1",
	} {
		for _, notes := range []string{"", wish} {
			got := markedPlan(t.Context(), s, ask(wish), reply("图片1", notes))
			if !strings.Contains(got, `"editMode":true`) || !strings.Contains(got, want) || !strings.Contains(got, "画面中不出现字幕") {
				t.Errorf("%s, noted %q:\n%s", wish, notes, got)
			}
		}
	}
	// Not when it asks for another way, or to keep the original's person.
	for _, other := range []string{"用参考模式重新做", "不要编辑模式，戴墨镜"} {
		if got := markedPlan(t.Context(), s, ask(other), reply("图片1", "")); strings.Contains(got, `"editMode":true`) {
			t.Errorf("%s:\n%s", other, got)
		}
	}
	if got := markedPlan(t.Context(), s, ask("保留原人物，背景换成海边"), reply("图片1", "")); strings.Contains(got, "```plan") {
		t.Error(got)
	}
	// Turn after turn.
	for _, wish := range []string{"戴墨镜", "背景换成海边", "静音"} {
		j := ask(wish)
		s.save(j, markedPlan(t.Context(), s, j, reply("图片1", "")))
	}
	got := markedPlan(t.Context(), s, ask("镜头推近"), reply("图片1", ""))
	for _, want := range []string{`"editMode":true`, "戴墨镜", "背景换成海边", "静音", "镜头推近"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s:\n%s", want, got)
		}
	}
}

// What the user said a photo is for counts on every turn after, in the check
// of the card and in the review of it.
func TestPhotoLendsOnLaterTurns(t *testing.T) {
	s, reply, ask := swapStory(t)
	_, _ = s.Put(t.Context(), "picture_notes", core.Record{ID: "oldpic", Owner: "u", Data: core.Data(pictureNote{Status: "done", Kind: "人物照", Note: "年轻女性，发型：黑色长直发，穿着：白色毛衣"})}, 0)
	first := ask("女主换成图片1，手里的产品用图片1里的，背景也用图片1的", "oldpic")
	s.save(first, markedPlan(t.Context(), s, first, reply("图片1", "")))
	review := func(_ context.Context, _, input string) (string, error) {
		return `{"conflict":{"kind":"material","asset":"图片1","fragment":"背景也用@图片1的","use":"背景"}}`, nil
	}
	for _, check := range []reviewCall{nil, review} {
		got := finishAgentPlan(t.Context(), s, ask("戴墨镜"), reply("图片1", ""), check)
		for _, want := range []string{"```plan", "手里的产品用@图片1里的", "背景也用@图片1的", "戴墨镜"} {
			if !strings.Contains(got, want) {
				t.Errorf("no %s, reviewed %v:\n%s", want, check != nil, got)
			}
		}
	}
}

// A new picture is for that video, with its photo, and the model is shown
// what was said before. Work of its own starts anew, on that picture alone.
func TestNewPictureGoesOnWithTheSwap(t *testing.T) {
	s, reply, ask := swapStory(t)
	said := func(j core.Job) bool {
		body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
		if err := chatHistory(t.Context(), s, j, body, nil); err != nil {
			t.Fatal(err)
		}
		all := string(core.Data(body))
		return strings.Contains(all, "女主换成图片1") && !strings.Contains(all, "【本轮图片】")
	}
	for wish, want := range map[string]string{
		"给女主穿这件衣服": "穿@图片2里的衣服", "穿这件": "穿@图片2", "背景用这张": "背景用@图片2", "把这个产品放桌上": "把@图片2里的产品放桌上", "参考这张图的风格": "参考@图片2的风格", "手里拿第一张图的包": "手里拿@图片2的包",
	} {
		j := ask(wish, "actor")
		if got := markedPlan(t.Context(), s, j, reply("图片1", "")); !said(j) || !strings.Contains(got, `"editMode":true`) || !strings.Contains(got, want) || !strings.Contains(got, "主体替换为@图片1") {
			t.Errorf("%s:\n%s", wish, got)
		}
	}
	for _, wish := range []string{"用这张更清楚的", "女主用这张照片", "换个清楚的照片", "用我的脸", "换成这个人"} {
		j := ask(wish, "actor")
		if got := markedPlan(t.Context(), s, j, reply("图片2", "")); !said(j) || !strings.Contains(got, `"editMode":true`) || !strings.Contains(got, "主体替换为@图片2") || strings.Count(got, "【修改】") != 1 { // the edit's own
			t.Errorf("%s:\n%s", wish, got)
		}
	}
	if got := markedPlan(t.Context(), s, ask("换成这个人", "actor"), reply("图片1", "")); !strings.Contains(got, "主体替换为@图片2") || strings.Contains(got, "@图片1") {
		t.Error("the last photo again:\n" + got)
	}
	for _, other := range []string{"用这张图做一条视频", "给这个产品写文案", "设计一张海报", "把这张图变成动漫风格", "分析一下这张图", "重新开始，用这张"} {
		if j := ask(other, "actor"); said(j) {
			t.Errorf("%s goes on with the swap", other)
		} else if got := markedPlan(t.Context(), s, j, reply("图片1", "")); strings.Contains(got, "```plan") {
			t.Errorf("%s:\n%s", other, got)
		}
	}
	if j := ask("女主穿这件衣服", "source"); said(j) {
		t.Error("another video goes on with the swap")
	}
}

// Everyone put in is on every card, whomever the model's plan forgets, until
// the user takes them out. Two photos change places when asked to.
func TestEveryoneStaysOnEveryCard(t *testing.T) {
	s, _, ask := swapStory(t)
	plan := func(notes string, people ...string) string { // "女主1"
		var faces []map[string]string
		for _, p := range people {
			faces = append(faces, map[string]string{"role": p[:len(p)-1], "image": "@图片" + p[len(p)-1:]})
		}
		return "好的\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，主体替换。", "editNotes": notes,
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": faces}})) + "\n```"
	}
	for _, turn := range []struct {
		wish    string
		planned []string
		want    string // of both prompts, then what neither has
	}{
		{"男主也换成图片2", []string{"男主2"}, "女主主体替换为@图片1 男主主体替换为@图片2 | 保留原片服装"},
		{"女主戴墨镜", []string{"女主1"}, "女主主体替换为@图片1 男主主体替换为@图片2 女主戴墨镜"},
		{"去掉字幕", []string{"女主1"}, "女主主体替换为@图片1 男主主体替换为@图片2 女主戴墨镜"},
		{"改成10秒", []string{"男主2"}, "女主主体替换为@图片1 男主主体替换为@图片2 女主戴墨镜 | 10秒"},
		{"没换脸，这次一定要换脸", []string{"女主1"}, "女主主体替换为@图片1 男主主体替换为@图片2 | 保留原片服装 没换脸"},
		{"照片弄反了，换过来", []string{"女主1", "男主2"}, "女主主体替换为@图片2 男主主体替换为@图片1 女主戴墨镜 | 弄反 换过来"},
		{"背景换成海边", []string{"女主2"}, "女主主体替换为@图片2 男主主体替换为@图片1 女主戴墨镜 背景换成海边"},
		{"男主不换了", []string{"女主2", "男主1"}, "女主主体替换为@图片2 女主戴墨镜 背景换成海边 | 男主主体 不换"},
	} {
		var with []string
		if strings.Contains(turn.wish, "图片2") {
			with = append(with, "actor")
		}
		j := ask(turn.wish, with...)
		card := markedPlan(t.Context(), s, j, plan(turn.wish, turn.planned...))
		has, not, _ := strings.Cut(turn.want, " | ")
		for _, text := range strings.Fields(has) {
			if strings.Count(card, text) != 2 {
				t.Errorf("%s: no %s\n%s", turn.wish, text, card)
			}
		}
		for _, text := range strings.Fields(not) {
			if strings.Contains(card, text) {
				t.Errorf("%s: %s\n%s", turn.wish, text, card)
			}
		}
		if !strings.Contains(card, `"editMode":true`) {
			t.Errorf("%s: no edit\n%s", turn.wish, card)
		}
		s.save(j, card)
	}
}
