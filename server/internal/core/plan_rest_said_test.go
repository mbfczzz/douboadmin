package core

import (
	"strings"
	"testing"
)

func cardOf(prompt string, shots ...map[string]string) string {
	return "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "x", "duration": 12, "prompt": prompt, "shots": shots})) + "\n```"
}

// The cell for what is said has words, and no paragraph of directions: who else
// speaks in that shot stands with what is seen.
func TestACardTellsAllThatIsSaid(t *testing.T) {
	const prompt = "镜头1：妻子拖着地，拖把碰到沙发边，她头也不抬地说：“脚抬一下。”丈夫盯着手机，慢吞吞把腿搭到茶几上，嘴里应了一声：“哦。”妻子把拖把往地上一杵，直起腰看着他：“你就不能帮把手？”\n镜头2：丈夫放下手机接过拖把，开口说：“我来，你歇着。”"
	shots := func(line string) []map[string]string {
		return []map[string]string{{"time": "0-7秒", "scene": "妻子拖地，丈夫看手机", "line": line}, {"time": "7-12秒", "scene": "丈夫接过拖把", "line": "我来，你歇着。"}}
	}
	for _, line := range []string{"脚抬一下。", "", "妻子：脚抬一下。丈夫：哦。妻子：你就不能帮把手？", "脚抬一下。哦。你就不能帮把手？"} {
		_, _, corrected := AgentMemory{}.spoken(planIn(t, cardOf(prompt, shots(line)...)), "做一条短剧")
		rows := shots(line)
		for i, now := range corrected {
			rows[i]["line"] = now
		}
		got := planIn(t, SayRest(cardOf(prompt, rows...)))
		first := got.Shots[0]
		if first.Line != "脚抬一下。" || !strings.Contains(prompt, first.Line) {
			t.Errorf("%q: the cell has %q", line, first.Line)
		}
		if !strings.HasPrefix(first.Scene, "妻子拖地，丈夫看手机。还说：") || !strings.Contains(first.Scene, "丈夫「哦。」") || !strings.Contains(first.Scene, "「你就不能帮把手？」") {
			t.Errorf("%q: %q", line, first.Scene)
		}
		if got.Shots[1].Scene != "丈夫接过拖把" {
			t.Error(got.Shots[1])
		}
		again := cardOf(prompt, map[string]string{"time": "0-7秒", "scene": first.Scene, "line": first.Line}, shots("")[1])
		if SayRest(again) != again {
			t.Error("told twice:", planIn(t, SayRest(again)).Shots[0].Scene)
		}
		w := planWork(Job{ID: "a", Result: again})
		if strings.Contains(w.Rows[0].Scene, "还说") || !strings.Contains(w.Rows[0].Line, "你就不能帮把手？") {
			t.Errorf("the memory has it as seen: %+v", w.Rows[0])
		}
	}
	// Two shots in one row have the lines of both.
	folded := cardOf("镜头1：老板把锅盖一掀，说：“尝尝！”\n镜头2：客人夹起一块，说：“真香，再来一份。”\n镜头3：两人碰杯，老板说：“管够！”",
		map[string]string{"time": "0-6秒", "scene": "老板把锅盖一掀；客人夹起一块", "line": "尝尝！"}, map[string]string{"time": "6-9秒", "scene": "两人碰杯", "line": "管够！"})
	if got := planIn(t, SayRest(folded)).Shots; got[0].Scene != "老板把锅盖一掀；客人夹起一块。还说：客人「真香，再来一份。」" || got[1].Scene != "两人碰杯" {
		t.Errorf("%+v", got)
	}
	// What is no longer said goes, and a card with nothing more to say stays as it is.
	stale := cardOf("镜头1：她推门进来，说：“我回来了。”\n镜头2：他抬头看她。", map[string]string{"time": "0-5秒", "scene": "她推门进来。还说：他「你去哪了？」", "line": "我回来了。"}, map[string]string{"time": "5-9秒", "scene": "他抬头"})
	if got := planIn(t, SayRest(stale)).Shots[0].Scene; got != "她推门进来" {
		t.Error(got)
	}
	for _, reply := range []string{"没有方案", cardOf("镜头1：她推门进来，说：“我回来了。”\n镜头2：他抬头。", map[string]string{"time": "0-5秒", "scene": "她进来", "line": "我回来了。"}, map[string]string{"time": "5-9秒", "scene": "他抬头", "line": ""})} {
		if SayRest(reply) != reply {
			t.Errorf("changed: %s", SayRest(reply))
		}
	}
}

func planIn(t *testing.T, reply string) facePlan {
	t.Helper()
	p, _, at := lastFilmPlan(reply)
	if at == nil {
		t.Fatal(reply)
	}
	return p
}

// "其余为画外音" is of the other shots, and somebody who complains speaks.
func TestWhoSaysTheRestOfAFilm(t *testing.T) {
	shots := []planShot{{Time: "0-5秒", Scene: "店长推开店门走进来", Line: "欢迎来我店里。", OnCamera: Data("店长")}, {Time: "5-10秒", Scene: "店长压粉萃取", Line: "豆子每天现磨，香气先到"}, {Time: "10-15秒", Scene: "咖啡放到客人面前", Line: "坐下来，喝一口再走"}}
	for _, sound := range []string{"声音：分镜1店长开口为现场同期声，其余为一条女声画外音旁白，语速轻快。", "声音：第一镜由店长现场开口，后面两镜用女声旁白。"} {
		plan := facePlan{Shots: shots, Prompt: "探店视频，@图片1为店长。\n镜头1：店长推开店门走进来，开口说：“欢迎来我店里。”\n镜头2：店长在操作台前压粉萃取，咖啡液流下。\n镜头3：店长把咖啡放到客人面前，退半步。\n" + sound}
		if got := sayRows(plan, plan.Prompt, "", nil); strings.Contains(got, "店长开口说：“豆子") || !strings.Contains(got, "旁白：“豆子每天现磨，香气先到”") || !strings.Contains(got, "旁白：“坐下来，喝一口再走”") {
			t.Errorf("%s\n%s", sound, got)
		}
	}
	for _, how := range []string{"抱怨笋尖太麻烦不想做", "说处理起来太麻烦"} {
		plan := facePlan{Shots: []planShot{{Time: "0-4秒", Scene: "丈夫皱眉摆手", Line: "还要泡还要切，太麻烦了。"}, {Time: "4-9秒", Scene: "女主举起一包笋尖", Line: "这个不用泡，下锅就行。"}},
			Prompt: "镜头1：女主站在灶台前，丈夫靠在门边皱眉摆手，" + how + "。\n镜头2：女主举起一包笋尖，对着他晃了晃。"}
		if got := sayRows(plan, plan.Prompt, "", nil); !strings.Contains(got, "丈夫开口说：“还要泡还要切，太麻烦了。”") {
			t.Errorf("%s: %s", how, got)
		}
	}
}

// The app sends a row along with a prompt that has other times, or is shorter than its
// rows: nothing said goes into such a one, or it would be said twice.
func TestNoLineInARowThatIsSentAlong(t *testing.T) {
	card := func(prompt, scene string) string {
		return SayRest("```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "prompt": prompt, "shots": []map[string]string{{"time": "0-5秒", "scene": scene, "line": "你好。"}, {"time": "5-10秒", "scene": "她转身离开", "line": "再见。"}}})) + "\n```")
	}
	const told = "镜头1：女主说：“你好。”男主说：“请进，外面冷。”\n镜头2：她转身离开，说：“再见。”\n【约束】画面稳定，人物结构自然无变形，光线柔和，背景是一间安静的小店，窗外下着雪。"
	if got := card(told, "女主进门"); !strings.Contains(got, "还说：男主「请进，外面冷。」") {
		t.Error(got)
	}
	if got := card(strings.Replace(told, "【约束】", "中景停留6-8秒。【约束】", 1), "女主进门"); strings.Contains(got, "还说：") {
		t.Error("a prompt with times of its own:", got)
	}
	if got := card(told, strings.Repeat("女主推开门走进来，", 13)); strings.Contains(got, "还说：") {
		t.Error("a prompt shorter than its rows:", got)
	}
}
