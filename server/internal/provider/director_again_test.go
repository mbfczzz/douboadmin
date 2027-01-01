package provider

import (
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// kite is a film of three shots, 15 seconds, to be changed in the turns to come.
const kite = `make_plan {"asks":["15秒"],"kind":"video","title":"放风筝","duration":15,"cast":[{"name":"女孩","files":["图片1"]}],"scene":"江边的草坡，下午","shots":[` +
	`{"seconds":5,"picture":"女孩在江边拉住风筝线。","camera":"固定机位","lines":[{"who":"女孩","text":"风停了。"}]},{"seconds":5,"picture":"风筝从天上打着转落下。","camera":"跟着风筝下摇","lines":[]},` +
	`{"seconds":5,"picture":"女孩蹲下捡起风筝。","camera":"缓慢推近","lines":[{"who":"女孩","text":"明天再来。"}]}],"reply":"先看手，再看天。"}`

// kites is the project with that film in it, and what the model says next.
func kites(t *testing.T, answers ...string) *directedProject {
	d := directedOf(t, append([]string{kite}, answers...)...)
	d.say("女孩用图1，15秒放风筝。女孩：风停了。女孩：明天再来。", "oldpic")
	return d
}

// A model puts right what it was told of, in every way that models do: only
// that part or all of it again, with the number of the plan or without. What
// else it had handed over stays, and a wrong name or number does not stand in
// the way of the right one.
func TestWhatWasRightOfACallIsNotLost(t *testing.T) {
	const both = `"set":{"ratio":"16:9"},`
	for name, c := range map[string]struct{ first, then string }{
		"only the part":                 {`edit_plan {` + both + `"shots":[{"no":4,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"二"}`},
		"only the part, with its base":  {`edit_plan {` + both + `"shots":[{"no":4,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"base":1,"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"二"}`},
		"all of it, with its base":      {`edit_plan {"base":1,` + both + `"shots":[{"no":4,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"base":1,` + both + `"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"二"}`},
		"a field that is not there":     {`edit_plan {"ratio":"16:9","subtitles":"none","shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"set":{"captions":"none"},"reply":"二"}`},
		"a do that is not there":        {`edit_plan {` + both + `"shots":[{"no":3,"do":"swap","picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"二"}`},
		"a length nobody makes":         {`edit_plan {"set":{"ratio":"16:9","duration":90},"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, `edit_plan {"base":1,"set":{"duration":15},"reply":"二"}`},
		"JSON that cannot be read":      {`edit_plan {` + both + `"shots":[{"no":3,"picture":"女孩把风筝`, `edit_plan {` + both + `"shots":[{"no":3,"picture":"女孩把风筝抱在怀里。"}],"reply":"二"}`},
		"a call as text, and as a part": {`edit_plan {` + both + `"shots":[{"no":4,"picture":"女孩把风筝抱在怀里。"}],"reply":"一"}`, "```json\n{\"shots\":[{\"no\":3,\"picture\":\"女孩把风筝抱在怀里。\"}],\"reply\":\"二\"}\n```"},
	} {
		d := kites(t, c.first, c.then)
		got := d.say("最后一镜改成抱着风筝，横屏，别的不动")
		if !strings.HasPrefix(got, "二\n\n```plan") || !strings.Contains(got, `"ratio":"16:9"`) || !strings.Contains(got, "镜头3（10—15秒），女孩把风筝抱在怀里。") || !strings.Contains(got, "打着转落下") || strings.Contains(got, "蹲下") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// A new plan that was sent back has no number yet: whichever the model gives,
// it is that one that it puts right, and not the film of before.
func TestANewPlanIsPutRightUnderAnyNumber(t *testing.T) {
	long := strings.Replace(strings.Replace(kite, `"duration":15`, `"duration":90`, 1), "放风筝", "保温杯", 1)
	for _, base := range []string{"", `"base":1,`, `"base":2,`} {
		d := kites(t, long, `edit_plan {`+base+`"set":{"duration":30},"reply":"一条最长 30 秒。"}`)
		if got := d.say("换一条新的，90秒", "oldpic"); !strings.Contains(got, "《保温杯》") && !strings.Contains(got, `"title":"保温杯"`) || !strings.Contains(got, `"duration":30`) {
			t.Error(base, got)
		}
	}
	// The same for a plan that is not there at all: it is a new one.
	d := directedOf(t, strings.Replace(strings.Replace(kite, "make_plan {", `edit_plan {"set":{`, 1), `,"shots":`, `},"shots":`, 1))
	if got := d.say("女孩用图1，15秒放风筝", "oldpic"); core.PlanKind(got) != "video" || !strings.Contains(got, "明天再来。") || len(d.model.asked) != 1 {
		t.Error(got)
	}
}

// Shots that were put in behind the same one: the one put right takes the place
// of the one it was, and another comes in addition.
func TestShotsPutInAreToldApart(t *testing.T) {
	mother := `{"no":3,"do":"insert_after","seconds":4,"picture":"妈妈从坡上走过来，朝女孩招手。","lines":[{"who":"妈妈","text":"TEXT"}]}`
	away := `{"no":3,"do":"insert_after","seconds":4,"picture":"两个人手拉手走远。","lines":[{"who":"女孩","text":"妈妈我饿了。"}]}`
	d := kites(t, `edit_plan {"set":{"duration":30},"shots":[`+strings.Replace(mother, "TEXT", "回家吃晚饭了。", 1)+`,`+away+`],"reply":"一"}`, `edit_plan {"shots":[`+strings.Replace(mother, "TEXT", "回家吃饭了。", 1)+`],"reply":"二"}`)
	if got := core.PlanPrompt(d.say("结尾加两个镜头：妈妈走过来说：回家吃饭了。然后两人走远，女孩说：妈妈我饿了。")); strings.Count(got, "妈妈从坡上走过来") != 1 || !strings.Contains(got, "“回家吃饭了。”") || !strings.Contains(got, "妈妈我饿了。") || strings.Contains(got, "晚饭") {
		t.Fatal(got)
	}
	d = kites(t, `edit_plan {"set":{"duration":30},"shots":[`+strings.Replace(mother, "TEXT", "回家吃饭了。", 1)+`],"reply":"一"}`, `edit_plan {"shots":[`+away+`],"reply":"二"}`)
	if got := core.PlanPrompt(d.say("结尾加上：\n妈妈：回家吃饭了。\n女孩：妈妈我饿了。")); !strings.Contains(got, "“回家吃饭了。”") || !strings.Contains(got, "妈妈我饿了。") {
		t.Fatal(got)
	}
}

// What is told of a shot goes by the number that an edit has for it.
func TestShotsAreToldByTheirNumbersOfBefore(t *testing.T) {
	d := directedOf(t, strings.Replace(kite, "风筝从天上打着转落下。", "风筝打着转落在草坡上。", 1), `edit_plan {"set":{"scene":"傍晚的海边，浪很小"},"shots":[{"no":1,"do":"remove"}],"reply":"第一镜删了，换到海边。"}`, `edit_plan {"shots":[{"no":2,"picture":"风筝落到沙滩上。"},{"no":3,"picture":"女孩在沙滩上捡起风筝。"}],"reply":"二"}`)
	d.say("女孩用图1，15秒放风筝。女孩：风停了。女孩：明天再来。", "oldpic")
	got := d.say("第一镜删掉，换到海边")
	if !strings.Contains(lastAsked(d.model), "还有旧场景的东西：第 2 镜的「草坡」。") || !strings.Contains(got, "镜头1（00—05秒），风筝落到沙滩上。") || !strings.Contains(got, "镜头2（05—10秒），女孩在沙滩上捡起风筝。") || strings.Contains(got, "镜头3") {
		t.Fatal(lastAsked(d.model), got)
	}
}

// Changes to two plans are not mixed into one.
func TestTwoPlansAreNotChangedInOne(t *testing.T) {
	d := kites(t, strings.Replace(kite, "放风筝", "保温杯", 1), `edit_plan {"base":1,"set":{"ratio":"16:9"},"reply":"一"}|edit_plan {"base":2,"set":{"duration":30},"reply":"二"}`, `edit_plan {"base":1,"set":{"ratio":"16:9"},"reply":"方案 1 横屏了。方案 2 还没改，说一声我接着改。"}`)
	d.say("再来一条", "oldpic")
	if got := d.say("方案1改横屏，方案2改30秒"); !strings.Contains(string(core.Data(d.model.asked[len(d.model.asked)-1]["messages"])), "一次只能改一份方案") || !strings.Contains(got, `"duration":15`) || !strings.Contains(got, `"ratio":"16:9"`) {
		t.Fatal(got)
	}
}

// "台词已经换成你说的这几句", and nothing handed over: the model is told. One that
// has nothing to change, and says so, is not.
func TestAnEmptyEditIsNoChange(t *testing.T) {
	changed := `edit_plan {"shots":[{"no":3,"lines":[{"who":"女孩","text":"后天再来。"}]}],"reply":"最后一句换成了「后天再来。」"}`
	d := kites(t, `edit_plan {"set":{},"shots":[],"reply":"最后一句已经换成「后天再来。」，其他没动。"}`, changed)
	if got := d.say("最后一句换成：后天再来。"); !strings.Contains(lastAsked(d.model), "set 和 shots 都是空的") || !strings.Contains(core.PlanPrompt(got), "“后天再来。”") {
		t.Fatal(lastAsked(d.model), got)
	}
	d = kites(t, `edit_plan {"reply":"最后一句本来就是「明天再来。」，方案没有改动，点卡片上的「确认生成」就开始做。"}`)
	if got := d.say("最后一句是明天再来吧？那就这版"); len(d.model.asked) != 2 || !strings.Contains(got, "方案没有改动") {
		t.Fatal(len(d.model.asked), got)
	}
}

// What the user reads belongs to the card they get: what was ordered beside it
// stays, what was said of a plan that did not pass goes.
func TestTheUserReadsWhatHoldsInTheEnd(t *testing.T) {
	title := "标题：\\n```\\n风停了，明天再来\\n```"
	for name, c := range map[string]struct {
		first, then string
		has, hasNot string
	}{
		"confirmed":               {`edit_plan {"set":{"ratio":"16:9"},"shots":[{"no":1,"lines":[]}],"reply":"横屏了。` + title + `"}`, `edit_plan {"reply":"第一句照你说的去掉了。"}`, "风停了，明天再来", ""},
		"changed":                 {`edit_plan {"set":{"duration":90},"reply":"改成 90 秒了。` + title + `"}`, `edit_plan {"set":{"duration":30},"reply":"一条最长 30 秒，先按 30 秒做。"}`, "风停了，明天再来", "90 秒"},
		"with words on itself":    {`edit_plan {"set":{"ratio":"16:9"},"shots":[{"no":1,"lines":[]}],"reply":"横屏了。"}`, `edit_plan {"reply":"先更正一下，上一条说得不对。第一句照你说的去掉了。"}`, "横屏了。\n\n第一句照你说的去掉了。", "更正"},
		"changed without a word":  {`edit_plan {"set":{"duration":90},"reply":"改成 90 秒了。"}`, `edit_plan {"set":{"duration":30}}`, "改好了，你看看这一版。", "90 秒"},
		"told only, after a card": {`edit_plan {"shots":[{"no":1,"lines":[]}],"reply":"第一句去掉了。"}`, "好的，已经把第二句也去掉了。|||", "第一句去掉了。", "第二句也"},
	} {
		answers := strings.Split(c.then, "|||")
		if len(answers) > 1 {
			answers = []string{answers[0], "就按这样。"}
		}
		d := kites(t, append([]string{c.first}, answers...)...)
		got, _, _ := strings.Cut(d.say("照这样改，再要个标题"), "```plan")
		if !strings.Contains(got, c.has) || c.hasNot != "" && strings.Contains(got, c.hasNot) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// The model has the other works of the project before it, not only the newest;
// an older version is shown when it is to be changed shot by shot.
func TestOlderPlansCanBeRead(t *testing.T) {
	cup := strings.Replace(strings.Replace(kite, "放风筝", "保温杯", 1), "女孩在江边拉住风筝线。", "女孩把保温杯放在木桌上。", 1)
	d := kites(t, `edit_plan {"set":{"title":"收线"},"shots":[{"no":2,"picture":"风筝挂在树梢上。"}],"reply":"一"}`, cup, `edit_plan {"base":2,"shots":[{"no":3,"lines":[{"who":"女孩","text":"下次还来。"}]}],"reply":"三"}`,
		`edit_plan {"base":1,"shots":[{"no":2,"picture":"风筝越飞越高。"}],"reply":"四"}`, `edit_plan {"reply":"回到第一版，风筝越飞越高。"}`)
	d.say("第二镜挂在树上")
	d.say("再来一条保温杯的", "oldpic")
	got := d.say("风筝那条最后一句改成：下次还来。")
	if state := lastAsked(d.model); !strings.Contains(state, "之前的方案 #2 的全部内容") || !strings.Contains(state, "风筝挂在树梢上") || !strings.Contains(core.PlanPrompt(got), "下次还来。") || !strings.Contains(got, `"title":"收线"`) {
		t.Fatal(got)
	}
	got = d.say("还是最开始那版，风筝越飞越高")
	if asked := len(d.model.asked); asked != 6 || !strings.Contains(lastAsked(d.model), "方案 #1 的内容你还没看过") || !strings.Contains(lastAsked(d.model), "打着转落下") || !strings.Contains(core.PlanPrompt(got), "风筝越飞越高。") || !strings.Contains(core.PlanPrompt(got), "明天再来。") {
		t.Fatal(asked, got)
	}
}

// "全片仍是 15 秒", and the longer shot has made it 17: the model is told, and has
// either the length or its words put right.
func TestTheLengthToldIsThatOfThePlan(t *testing.T) {
	longer := `edit_plan {"shots":[{"no":2,"seconds":7}],"reply":"第二镜加长到 7 秒，全片仍是 15 秒。"}`
	d := kites(t, longer, `edit_plan {"set":{"duration":15}}`)
	if got := d.say("第二镜长一点"); !strings.Contains(lastAsked(d.model), "总长还是 15 秒，改完却是 17 秒") || !strings.Contains(got, `"duration":15`) {
		t.Fatal(lastAsked(d.model), got)
	}
	d = kites(t, `edit_plan {"shots":[{"no":2,"seconds":20}],"reply":"第二镜加长到 20 秒，全片从 15 秒变成 30 秒。"}`)
	if d.say("第二镜长一点"); len(d.model.asked) != 2 {
		t.Fatal(lastAsked(d.model))
	}
}

// Read over, a plan goes to the user as it is, or with what was found put right
// by the numbers of the plan as it stands now. What can be counted alone needs
// no reading.
func TestAPlanIsReadOver(t *testing.T) {
	over := func(d *directedProject, q string) string {
		j := d.ask(q, "oldpic")
		j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Film: true, Director: true, DirectorReads: true}
		answer, err := d.chat.Generate(t.Context(), j)
		if err != nil {
			t.Fatal(err)
		}
		d.save(j, answer)
		return answer
	}
	for _, fine := range []string{`edit_plan {"reply":"没有问题。"}`, "都对，没有问题。"} {
		d := directedOf(t, kite, fine)
		if got := over(d, "女孩用图1，15秒放风筝。女孩：风停了。女孩：明天再来。"); !strings.HasPrefix(got, "先看手，再看天。\n\n```plan") || !strings.Contains(lastAsked(d.model), "通读一遍") || !strings.Contains(lastAsked(d.model), "风筝从天上打着转落下") {
			t.Fatal(got)
		}
	}
	// With the plan before it as it came to be, it says better what is in it. What
	// the server adds stays, and so does a text to copy.
	title := "标题：\\n```\\n风停了，明天再来\\n```"
	retold := directedOf(t, strings.Replace(madeRight, `"先看手，再看天。"`, `"做了30秒。`+title+`"`, 1), `edit_plan {"reply":"一共 15 秒，先看手，再看天。"}`)
	if got := over(retold, "女孩用图1，15秒放风筝，再要个标题"); !strings.HasPrefix(got, "一共 15 秒，先看手，再看天。") || strings.Contains(got, "做了30秒") || !strings.Contains(got, "风停了，明天再来\n```") || !hasPlan(got) {
		t.Fatal(got)
	}
	// It may say so without the tool, and take back what it had said first; half a
	// call, or less than it had said, is not for the user.
	for words, want := range map[string]string{
		"一共 15 秒，三个镜头：先看手，再看天，最后她蹲下来捡起风筝，说明天再来，我刚才说“做了30秒”不对。": "一共 15 秒，三个镜头：先看手，再看天，最后她蹲下来捡起风筝，说明天再来。\n\n",
		"方案已更新，看卡片确认后再生成。": "做了30秒。",
		"<invoke_tool>\n<parameter name=\"name\">edit_plan</parameter>\n</invoke_tool>\n一共 15 秒，三个镜头：先看手，再看天，最后她蹲下来捡起风筝。": "做了30秒。",
	} {
		d := directedOf(t, strings.Replace(madeRight, `"先看手，再看天。"`, `"做了30秒。"`, 1), words)
		if got := over(d, "女孩用图1，15秒放风筝"); !strings.HasPrefix(got, want) || !hasPlan(got) {
			t.Fatal(words, got)
		}
	}
	d := kites(t, `edit_plan {"set":{"scene":"傍晚的海边"},"shots":[{"no":1,"do":"remove"},{"no":2,"picture":"风筝落到沙滩上。"}],"reply":"第一镜去掉了，换到海边。"}`, `edit_plan {"shots":[{"no":2,"picture":"女孩在沙滩上捡起风筝。"}],"reply":""}`, `edit_plan {"set":{"ratio":"16:9"},"reply":"横屏了。"}`)
	got := over(d, "第一镜删掉，换到海边")
	if prompt := core.PlanPrompt(got); !strings.Contains(prompt, "风筝落到沙滩上。") || !strings.Contains(prompt, "女孩在沙滩上捡起风筝。") || strings.Contains(prompt, "蹲下") || strings.Contains(prompt, "江边拉住") || !strings.HasPrefix(got, "第一镜去掉了，换到海边。") {
		t.Fatal(got)
	}
	if got = over(d, "改成横屏"); !strings.Contains(got, `"ratio":"16:9"`) || len(d.model.asked) != 4 {
		t.Fatal(got, len(d.model.asked))
	}
}

// Asked to look at a plan again, the model answers in words alone, and they say
// that it was changed. In a project without another plan the card was lost.
func TestACardIsNotLostToWords(t *testing.T) {
	d := directedOf(t, strings.Replace(kite, "女孩蹲下捡起风筝。", "草坡上的风筝。", 1), "好的，已经把第三镜改成女孩捡起风筝了。", "就按这样。")
	if got := d.say("女孩用图1，15秒放风筝。女孩：风停了。女孩：明天再来。", "oldpic"); !hasPlan(got) {
		t.Fatal(got)
	}
}
