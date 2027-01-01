package provider

import (
	"strings"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/llm"
)

// What the model writes beside its calls, or in place of one.

func TestWordsBesideTheCallAreKept(t *testing.T) {
	d := &desk{facts: director.Facts{}}
	got := d.take([]llm.ToolCall{{Name: "make_plan", Arguments: strings.TrimPrefix(strings.Replace(madeRight, `,"reply":"先看手，再看天。"`, "", 1), "make_plan ")}}, "3 分钟一条做不了，这版按 60 秒做。", map[string]bool{}, true)
	if got.card != "" || len(got.open) == 0 { // the project has no 图片1
		t.Fatal(got)
	}
	d = &desk{facts: director.Facts{Files: map[string]director.File{"图片1": {Kind: "image"}}}}
	got = d.take([]llm.ToolCall{{Name: "make_plan", Arguments: strings.TrimPrefix(strings.Replace(madeRight, `,"reply":"先看手，再看天。"`, "", 1), "make_plan ")}}, "3 分钟一条做不了，这版按 60 秒做。", map[string]bool{}, true)
	if !strings.HasPrefix(got.card, "3 分钟一条做不了，这版按 60 秒做。\n\n```plan\n") {
		t.Fatal(got)
	}
}

func TestAPlanOnlyTalkedOfIsAskedFor(t *testing.T) {
	for _, talk := range []string{"<invoke_tool> <parameter name=\"name\">edit_plan</parameter> </invoke_tool>", "好的，方案已经出好了，你看看。", "已按你的要求更新了方案。", "```plan\n{\"prompt\":\"女孩放风筝。\"}\n```"} {
		d := directedOf(t, talk, madeRight)
		if got := d.say("女孩用图1，15秒放风筝", "oldpic"); core.PlanKind(got) != "video" || !strings.Contains(got, `"draft"`) || len(d.model.asked) != 2 {
			t.Error(talk, got)
		}
	}
	for _, talk := range []string{"这个方案适合早上拍，光线更柔。", "要出方案的话，先告诉我多长。", "你可以先看看方案一和方案二哪个更顺。", "方案写好之后，点卡片下面的「确认生成」就能出片。",
		"等方案出来你再挑模型就行。", "到现在已经出了三个方案：海边版、屋顶版和雨天版。", "如果方案更新后还是不满意，直接说哪里不对。"} {
		if d := directedOf(t, talk); d.say("你觉得呢") != talk {
			t.Error(talk)
		}
	}
}

// A change that is only told of is no change: the card on the screen is the one
// of before. What could be done, or was done before, is a right answer.
func TestAChangeOnlyTalkedOfIsAskedFor(t *testing.T) {
	edit := `edit_plan {"shots":[{"no":1,"picture":"女孩抬头看风筝，风筝越飞越高。"}],"reply":"第一镜抬头看风筝。"}`
	for _, talk := range []string{"我先把第一镜改成女孩抬头看风筝，台词不变。\n\n接下来：按这版生成｜再加一镜", "风筝换成蓝色了，其他没动。\n接下来：再改一处", "改好了。", "听得见。我用图1做主角，拍一条15秒的竖版短视频，口播按你的意思写的。"} {
		d := directedOf(t, madeRight, talk, edit)
		d.say("女孩用图1，15秒放风筝", "oldpic")
		if got := d.say("第一镜让她抬头"); !strings.Contains(got, `"draft"`) || len(d.model.asked) != 3 {
			t.Error(talk, got)
		}
	}
	for _, talk := range []string{"15 秒大约能说 60 个字，这版的台词说得完。\n\n接下来：按这版生成｜台词再短一点", "可以把第一镜改成抬头，要改吗？", "你要是想更稳，我建议把镜头改成固定机位。\n接下来：改成固定机位｜先不改",
		"上一版已经加上了风筝线，在第二镜。\n接下来：线再明显一点", "不客气，祝你拍得顺利。", "抖音标题：\n```\n把风筝换成翅膀了\n```\n接下来：再来一个"} {
		d := directedOf(t, madeRight, talk)
		if d.say("女孩用图1，15秒放风筝", "oldpic"); d.say("问你一句") != talk {
			t.Error(talk)
		}
	}
}

func TestTheOtherHalfOfTheAnswerIsKept(t *testing.T) {
	for words, kept := range map[string]bool{"标题：\n```\n放风筝的下午\n```\n接下来：再来一个｜换成话题": true, "15 秒大约能说 60 个字，够你说三句。": true, "好，先看手，再看天。": false, "好的。": false} {
		d := &desk{facts: director.Facts{Files: map[string]director.File{"图片1": {Kind: "image"}}}}
		got := d.take([]llm.ToolCall{{Name: "make_plan", Arguments: strings.TrimPrefix(madeRight, "make_plan ")}}, words, map[string]bool{}, true)
		want, _, _ := strings.Cut(words, "\n接下来")
		if strings.HasPrefix(got.card, want+"\n\n先看手，再看天。\n\n```plan") != kept || !kept && !strings.HasPrefix(got.card, "先看手，再看天。\n\n```plan") {
			t.Errorf("%q: %s", words, got.card)
		}
	}
}

func TestACallWrittenAsTextIsACall(t *testing.T) {
	arguments := strings.TrimPrefix(madeRight, "make_plan ")
	for name, text := range map[string]string{"in a block": "```json\n" + arguments + "\n```", "with words": "```json\n" + strings.Replace(arguments, `,"reply":"先看手，再看天。"`, "", 1) + "\n```\n\n先看手，再看天。", "bare": arguments} {
		d := directedOf(t, text, `edit_plan {"reply":"不改。"}`)
		if got := d.say("女孩用图1，15秒放风筝", "oldpic"); core.PlanKind(got) != "video" || !strings.HasPrefix(got, "先看手，再看天。\n\n```plan\n") || len(d.model.asked) != 1 {
			t.Error(name, got)
		}
	}
	d := directedOf(t, madeRight, "```json\n{\"set\":{\"ratio\":\"16:9\"},\"reply\":\"横屏了。\"}\n```")
	d.say("女孩用图1，15秒放风筝", "oldpic")
	if got := d.say("改成横屏"); !strings.HasPrefix(got, "横屏了。") || !strings.Contains(got, `"ratio":"16:9"`) {
		t.Fatal(got)
	}
	words := "标题三选一：\n```\n{风筝}\n```"
	if d = directedOf(t, words); d.say("写个标题") != words {
		t.Fatal("a text to copy was taken for a call")
	}
}

func TestPlansAsTextGoTheOldWay(t *testing.T) {
	written := "好的。\n" + memoryPlan("女孩在海边放风筝。")
	d := directedOf(t, written, written, written)
	if got := d.say("做一条放风筝的视频"); core.PlanKind(got) != "video" || strings.Contains(got, `"draft"`) || d.model.asked[2]["tools"] != nil {
		t.Fatal(got)
	}
}

// What the model says of a line, or of a price, is not what it says of itself;
// and what it says of its reading is not for the user.
func TestWordsOfTheFilmAreNotTakenForItsOwn(t *testing.T) {
	for reply, want := range map[string]string{
		"最后一句改成：你听我说，我刚才说的不对，咱们不搬了。别的没动。": "",
		"她说“好吧，我刚才说错了”，语气放软。":             "",
		"价格更正为 39 元了。刚才漏掉的第二句补回来了。":       "",
		"先更正一下，上一条说得不对。第一句去掉了。":           "第一句去掉了。",
		"一共 15 秒，我刚才说“做了30秒”不对。先看手。":      "一共 15 秒。先看手。",
	} {
		h := handed{}
		if want == "" {
			want = reply
		}
		if h.says(reply, "", true, true); h.reply != want {
			t.Errorf("%s: %s", reply, h.reply)
		}
	}
	for said, want := range map[string]string{
		"我通读了一遍，15 秒、图1出镜，可以直接交给用户了。": "", "对照用户的话看了一遍，都做到了。": "", "这份方案没有问题，15 秒。": "", "四点都核对过了，都对。": "",
		"我通读了一遍，没有漏的。背景换成了海边，一共 10 秒，台词没动。": "背景换成了海边，一共 10 秒，台词没动。",
		"价格已经核对过，女主播换成图片1，一共10秒。":           "女主播换成图片1，一共10秒。", "用户的要求都核对过了，标题：```\n新年快乐\n```": "标题：```\n新年快乐\n```",
		"这版 15 秒，确认没问题的话，点卡片上的「确认生成」。": "same", "标题写好了：\n```\n新用户首单立减10元\n```": "same", "海报上写「新用户首单五折」，字大一些。": "same",
		"这份方案商用没有问题，照片要有本人授权。": "same", "发布前检查一下招牌上的字。": "same", "标题按用户视角写的，放在下面。": "same", "根据用户评价写了标题。": "same",
		"原视频我看了一遍，节奏照它的来。": "same", "发布前把价格再核对过一遍更稳妥。": "same",
	} {
		if want == "same" {
			want = said
		}
		if got := strings.TrimSpace(withoutAside(said)); got != want {
			t.Error(said, "=>", got)
		}
	}
	for said, seconds := range map[string]string{"全片仍是 25 秒": "25", "总长仍保持 30 秒左右": "30", "总长不变，15 秒": "15", "整条视频还是 15 秒": "15", "总时长不变（15秒）": "15", "片子开头还是那个 3 秒的空镜": "", "全片还是每镜 5 秒": "", "全片从 15 秒变成 30 秒": ""} {
		if at := stillLasts.FindStringSubmatch(said); (at != nil) != (seconds != "") || at != nil && at[1] != seconds {
			t.Error(said, at)
		}
	}
}

// A plan that was written out in a block without an end is no answer to read.
func TestAPlanWrittenOutIsNotSaved(t *testing.T) {
	text := "好的。\n```json\n" + strings.TrimPrefix(kite, "make_plan ")
	if call, rest := callInText(text); call.Name != director.MakePlan || rest != "好的。" {
		t.Error(call.Name, rest)
	}
	if half := text[:len(text)-40]; !ofPlan.MatchString(half) {
		t.Error("half of one is taken for words")
	}
	for reply, want := range map[string]string{
		"人物对应：长发女主播换成图片1，男主播换成图片2。背景换成了海边。商用没问题，照片要有本人授权。":                          "背景换成了海边。商用没问题，照片要有本人授权。",
		"人物对应：长发女主播→图片1；生成大概十几到四十分钟。":                                               "人物对应：长发女主播→图片1；生成大概十几到四十分钟。",
		"提醒：台词一共约 126 个字，正常语速要 37 秒左右，30 秒按正常语速念不完，只能赶着念。想从容说完，可以改成 37 秒左右。\n台词没动。": "台词没动。",
	} {
		if got := ownWords(reply); got != want {
			t.Error(reply, "=>", got)
		}
	}
	if got := strings.TrimSpace(serverNote.ReplaceAllString("换好了。\n\n人物对应：男士换成图片1，女士换成图片2。\n\n点「确认生成」。", "")); got != "换好了。\n\n点「确认生成」。" {
		t.Error(got)
	}
}
