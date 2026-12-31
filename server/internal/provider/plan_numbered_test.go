package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

func titledPlan(title, prompt string) string {
	return "写好了。\n\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": title, "prompt": prompt, "duration": 15, "ratio": "9:16", "resolution": "720p"})) + "\n```"
}

const (
	dawnPlan = "镜头1（0-7秒）：清晨的海边，@图片1的老人把渔网收上船。\n镜头2（7-15秒）：老人抬头看海鸥飞过。"
	cityPlan = "镜头1（0-7秒）：夜里的便利店，@图片2的店员擦着玻璃门。\n镜头2（7-15秒）：店员把最后一盏灯关掉。"
)

// A project whose cards say 方案 #1, #2 and #4: a talk without a plan counts as well.
func numberedStory(t *testing.T) *projectStory {
	s := story(t)
	s.save(s.turn("做一条海边老人的视频", "oldpic"), titledPlan("海边收网", dawnPlan))
	s.save(s.turn("换成便利店的故事", "actor"), titledPlan("深夜便利店", cityPlan))
	s.save(s.turn("为什么要关灯"), "关灯是一天结束的意思。")
	s.save(s.turn("关灯前加一个回头"), titledPlan("便利店回头", cityPlan+"\n镜头3：店员回头看一眼。"))
	return s
}

func messagesOf(t *testing.T, s *projectStory, j core.Job) (out []string) {
	t.Helper()
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
	if err := chatHistory(t.Context(), s, j, body, nil); err != nil {
		t.Fatal(err)
	}
	for _, m := range body["messages"].([]any) {
		switch m := m.(type) {
		case map[string]string:
			out = append(out, m["content"])
		case map[string]any:
			out = append(out, m["content"].(string))
		}
	}
	return out
}

func TestAPlanIsTakenUpAgainByItsNumber(t *testing.T) {
	s := numberedStory(t)
	for _, q := range []string{"用方案一，老人换成穿蓝衣服的", "方案#1，背景改成黄昏", "还是按方案1来做，再慢一点"} {
		j := s.turn(q)
		told := messagesOf(t, s, j)
		if plan, last := told[len(told)-2], told[len(told)-1]; !strings.Contains(plan, "清晨的海边") || !strings.Contains(last, "「方案 #1」") || !strings.Contains(last, "《海边收网》") || strings.Contains(strings.Join(told[1:], "\n"), "店员把最后一盏灯") {
			t.Errorf("%s: %q", q, told[len(told)-2:])
		}
		m := projectMemory(t.Context(), s, j, map[string]string{"oldpic": "图片1", "actor": "图片2"})
		if !strings.Contains(m.Active().Prompt, "清晨的海边") || m.Files["图片1"] != "oldpic" || m.Files["图片2"] != "" {
			t.Errorf("%s: %s %v", q, m.Active().Prompt, m.Files)
		}
	}
	// what comes after goes on from there
	s.save(s.turn("用方案一，老人换成穿蓝衣服的"), titledPlan("海边收网", strings.Replace(dawnPlan, "的老人", "的老人（穿蓝衣服）", 1)))
	m := projectMemory(t.Context(), s, s.turn("再慢一点"), map[string]string{"oldpic": "图片1", "actor": "图片2"})
	if !strings.Contains(m.Active().Prompt, "蓝衣服") || m.Files["图片2"] != "" {
		t.Error(m.Active().Prompt, m.Files)
	}
}

func TestAPlanPickedByItsNumberComesAsItIs(t *testing.T) {
	s := numberedStory(t)
	for _, q := range []string{"按照方案2来", "方案#2", "按照方案二生成", "用方案二的提示词"} {
		for _, reply := range []string{titledPlan("便利店回头", "镜头1：店员把门推开，走进来一只猫。"), "你说的方案 2 是指哪一版？"} {
			got := markedPlan(t.Context(), s, s.turn(q), reply)
			if !strings.Contains(got, "店员擦着玻璃门") || !strings.Contains(got, "深夜便利店") || strings.Contains(got, "一只猫") || strings.Contains(got, "店员回头") {
				t.Errorf("%s: %s", q, got)
			}
		}
	}
}

// "用方案二，店员换成老人", answered with another plan, then "用方案二的提示词": the person is
// to be changed all the same.
func TestAPlanPickedAgainKeepsWhatWasAskedOfIt(t *testing.T) {
	s := numberedStory(t)
	s.save(s.turn("用方案二，店员换成老人"), titledPlan("便利店回头", cityPlan+"\n镜头3：店员回头看一眼。"))
	j := s.turn("用方案二的提示词")
	told := messagesOf(t, s, j)
	if last := told[len(told)-1]; !strings.Contains(last, "店员换成老人") || !strings.Contains(last, "只加上那处改动") || !strings.Contains(told[len(told)-2], "店员擦着玻璃门") {
		t.Errorf("%q", told[len(told)-2:])
	}
	if got := markedPlan(t.Context(), s, j, titledPlan("深夜便利店", strings.ReplaceAll(cityPlan, "店员", "老人"))); !strings.Contains(got, "老人擦着玻璃门") {
		t.Error(got)
	}
}

func TestAPartOfANumberedPlan(t *testing.T) {
	s := numberedStory(t)
	j := s.turn("台词不要变，参考方案1的背景")
	told := messagesOf(t, s, j)
	if last := told[len(told)-1]; !strings.Contains(last, "清晨的海边") || !strings.Contains(last, "只取用户点名要的那部分") || !strings.Contains(strings.Join(told[1:len(told)-1], "\n"), "店员回头") {
		t.Errorf("%q", told[1:])
	}
	if m := projectMemory(t.Context(), s, j, map[string]string{"oldpic": "图片1", "actor": "图片2"}); !strings.Contains(m.Active().Prompt, "店员回头") {
		t.Error(m.Active().Prompt)
	}
}

func TestANumberOnNoCard(t *testing.T) {
	s := numberedStory(t)
	said := func(s *projectStory, q string) string {
		told := messagesOf(t, s, s.turn(q))
		return told[len(told)-1]
	}
	// the third turn gave no plan: the user has counted the cards, and means the third
	if got := said(s, "用方案3，换个背景"); !strings.Contains(got, "第 3 张方案卡，卡片编号 #4，指《便利店回头》") {
		t.Error(got)
	}
	if got := said(s, "用方案九，换个背景"); !strings.Contains(got, "没有这张卡片") || !strings.Contains(got, "#1《海边收网》、#2《深夜便利店》、#4《便利店回头》") {
		t.Error(got)
	}
	if got := said(story(t), "按方案3来"); !strings.Contains(got, "还没有出过方案") {
		t.Error(got)
	}
}

// A line that changed with something else comes back whole: the model is shown no more
// than the title of the plan that had it.
func TestTheLinesOfThePlanBeforeComeBack(t *testing.T) {
	s := story(t)
	with := func(line, scene string) string {
		return "好的。\n\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "柴火鸡", "prompt": "镜头1：" + scene + "，老王开口说：“" + line + "”\n镜头2：老王挥手说：“走的时候再带一盒。”", "duration": 10,
			"shots": []map[string]string{{"time": "0-5秒", "scene": scene, "line": line}, {"time": "5-10秒", "scene": "挥手", "line": "走的时候再带一盒。"}}})) + "\n```"
	}
	s.save(s.turn("做一条柴火鸡的视频"), with("一排柴火灶，锅锅都炖着鸡，炖足两个钟头才敢掀盖。", "灶前"))
	s.save(s.turn("衣服换成黑色厨师服"), with("出锅就换精美餐盘。", "灶前，黑色厨师服"))
	for _, q := range []string{"台词用回上一版的", "用回上一版的台词", "口播改回前一版"} {
		told := messagesOf(t, s, s.turn(q))
		if last := told[len(told)-1]; !strings.Contains(last, "第1镜「一排柴火灶，锅锅都炖着鸡，炖足两个钟头才敢掀盖。」") || !strings.Contains(last, "再前一版") {
			t.Errorf("%s: %s", q, last)
		}
	}
	for _, q := range []string{"台词不变，背景换成夜晚", "用上一版的背景", "再来一版"} {
		if core.WantsLinesBack(q) {
			t.Error(q)
		}
	}
}

// pagesRead counts how often the jobs of a project are read.
type pagesRead struct {
	store.Store
	pages int
}

func (r *pagesRead) JobPage(ctx context.Context, q core.JobQuery) (core.JobPage, error) {
	r.pages++
	return r.Store.JobPage(ctx, q)
}

// A turn asks for its memory several times: what goes back to a plan is read from the
// beginning of the project once.
func TestGoingBackIsReadOnceATurn(t *testing.T) {
	s, names := numberedStory(t), map[string]string{"oldpic": "图片1", "actor": "图片2"}
	r, j := &pagesRead{Store: s}, s.turn("用方案一，老人换成穿蓝衣服的")
	first := core.Data(projectMemory(t.Context(), r, j, names))
	once := r.pages
	again := core.Data(projectMemory(t.Context(), r, j, names))
	if once < 2 || r.pages != once+1 || string(first) != string(again) {
		t.Error(once, r.pages, string(first) == string(again))
	}
	other := s.turn("用方案二，店员换成女生")
	if m := projectMemory(t.Context(), r, other, names); !strings.Contains(m.Active().Prompt, "夜里的便利店") {
		t.Error(m.Active().Prompt)
	}
}

// A question on an old plan is answered from it, and moves nothing: the next message goes
// on with the plan at hand. A price plan of the user's has no card to be asked for.
func TestAQuestionOnAPlanMovesNothing(t *testing.T) {
	names := map[string]string{"oldpic": "图片1", "actor": "图片2"}
	for _, q := range []string{"方案1的视频在哪", "方案1多少秒", "方案1的台词是什么"} {
		s := numberedStory(t)
		j := s.turn(q)
		if told := messagesOf(t, s, j); !strings.Contains(told[len(told)-1], "用户在问它，先照实回答") || !strings.Contains(told[len(told)-1], "清晨的海边") {
			t.Errorf("%s: %q", q, told[len(told)-1])
		}
		s.save(j, "方案 1 是海边收网那条。")
		if m := projectMemory(t.Context(), s, s.turn("再亮一点"), names); !strings.Contains(m.Active().Prompt, "店员回头") {
			t.Errorf("%s: %s", q, m.Active().Prompt)
		}
	}
	s := numberedStory(t)
	for q, asked := range map[string]bool{"用方案9": true, "方案9背景换成海边": true, "办卡有方案9，一年只要九百九十九，做个口播视频": false} {
		told := messagesOf(t, s, s.turn(q))
		if got := strings.Contains(told[len(told)-1], "没有这张卡片"); got != asked {
			t.Errorf("%s: %q", q, told[len(told)-1])
		}
	}
}

// What was asked for good since a plan holds when it is taken up again, and so do the lines
// the message speaks of.
func TestWhatHoldsForGoodGoesBackToo(t *testing.T) {
	s := story(t)
	s.save(s.turn("做一条海边老人的视频", "oldpic"), titledPlan("海边收网", dawnPlan))
	s.save(s.turn("以后所有的视频都不要字幕，记住了"), titledPlan("海边收网", dawnPlan))
	s.save(s.turn("换成便利店的故事", "actor"), titledPlan("深夜便利店", cityPlan))
	dusk := titledPlan("海边黄昏", strings.Replace(dawnPlan, "清晨", "黄昏", 1))
	j := s.turn("用方案1，背景换成黄昏")
	if got := markedPlan(t.Context(), s, j, dusk); !strings.Contains(got, "【画面文字限制】") {
		t.Error("captions again:", got)
	}
	s.save(j, dusk)
	if got := markedPlan(t.Context(), s, s.turn("再亮一点"), dusk); !strings.Contains(got, "【画面文字限制】") {
		t.Error("and later:", got)
	}
	m := projectMemory(t.Context(), s, s.turn("用方案3，台词用我刚才给的那段"), map[string]string{"oldpic": "图片1", "actor": "图片2"})
	if len(m.Given.Lines) != 0 { // none was given
		t.Error(m.Given)
	}
	s.save(s.turn("台词：\n老人：“潮水退了，该回家了。”\n老人：“明天还来。”\n老人：“海鸥也累了。”"), titledPlan("海边黄昏", dawnPlan))
	if m = projectMemory(t.Context(), s, s.turn("用方案1，台词用我刚才给的那段"), map[string]string{"oldpic": "图片1", "actor": "图片2"}); len(m.Given.Lines) != 3 {
		t.Errorf("%+v", m.Given)
	}
}

// 方案二 of a text that lists its own is not card #2, whoever listed them.
func TestOptionsToldInWordsAreNoCards(t *testing.T) {
	const beach = "镜头1：她在沙滩上奔跑。\n镜头2：她回头微笑。"
	options := "方案一：格调咖啡馆\n她坐在窗边看书\n方案二：海边日落\n她在沙滩上奔跑"
	for _, talk := range [][2]string{{"帮我看看哪个好\n" + options, "方案二更有画面感。"}, {"给我两个想法", "有两个方向：\n" + options + "\n你想用哪个？"}} {
		s := numberedStory(t)
		s.save(s.turn(talk[0]), talk[1])
		j := s.turn("用方案二")
		if note := numberedNote(t.Context(), s, j); note != "" {
			t.Error(note)
		}
		if got := markedPlan(t.Context(), s, j, titledPlan("海边日落", beach)); !strings.Contains(got, "沙滩") {
			t.Error(got)
		}
		if m := projectMemory(t.Context(), s, j, map[string]string{"oldpic": "图片1", "actor": "图片2"}); !strings.Contains(m.Active().Prompt, "店员回头") {
			t.Error("moved:", m.Active().Prompt)
		}
	}
}

// A video from a card for a picture is a new plan, and one card for a video gives a picture.
func TestThePlanOfAPictureMakesAVideo(t *testing.T) {
	s := story(t)
	still := strings.Replace(titledPlan("桃花树下", "穿汉服的女孩站在桃花树下。"), `"kind":"video"`, `"kind":"image"`, 1)
	film := titledPlan("桃花树下", "镜头1：女孩站在桃花树下，花瓣飘落。\n镜头2：她转身微笑。")
	s.save(s.turn("出一张古风女孩的图"), still)
	s.save(s.turn("做一条海边老人的视频", "oldpic"), titledPlan("海边收网", dawnPlan))
	j := s.turn("用方案1生成视频")
	if got := markedPlan(t.Context(), s, j, film); !strings.Contains(got, `"kind":"video"`) || !strings.Contains(got, "花瓣飘落") {
		t.Error(got)
	}
	if note := numberedNote(t.Context(), s, j); !strings.Contains(note, "写成一份视频方案") || strings.Contains(note, "一字不改") {
		t.Error(note)
	}
	if got := markedPlan(t.Context(), s, s.turn("用方案1生成图片"), film); !strings.Contains(got, "穿汉服的女孩站在桃花树下") {
		t.Error("the picture as it is:", got)
	}
	if got := markedPlan(t.Context(), s, s.turn("按方案2出一张图片"), still); !strings.Contains(got, "桃花树下") {
		t.Error("a picture from a film:", got)
	}
}

// A change that was made is not called undone: the plan asked for again is the one before it.
func TestAPlanAskedForAgainAfterAChange(t *testing.T) {
	s := numberedStory(t)
	dusk := titledPlan("海边黄昏", strings.Replace(dawnPlan, "清晨", "黄昏", 1))
	s.save(s.turn("用方案1，背景换成黄昏"), dusk)
	j := s.turn("还是用方案1吧")
	if note := numberedNote(t.Context(), s, j); strings.Contains(note, "没做到") || !strings.Contains(note, "一字不改") {
		t.Error(note)
	}
	if got := markedPlan(t.Context(), s, j, dusk); !strings.Contains(got, "清晨的海边") {
		t.Error(got)
	}
}
