package core

import (
	"strconv"
	"strings"
	"testing"
)

var partScript = strings.Split("男：你昨天去哪了？|女：我在公司加班到十二点。|男：你同事说你六点就走了。|女：你查我？你凭什么查我？|男：因为我看见你上了别人的车。|女：那是我爸派来接我的司机。|男：你爸？你不是说他早就不在了吗？|女：我骗你的，我爸是这家公司的董事长。|男：所以这三年你一直在考验我？", "|")

// partPlan is a plan for one part of a film of three, saying these lines of the
// script by their numbers.
func partPlan(part int, story string, lines ...int) facePlan {
	prompt := "【约束】只有一男一女。\n"
	for i, n := range lines {
		who, words, _ := strings.Cut(partScript[n-1], "：")
		prompt += "镜头" + strconv.Itoa(i+1) + "：" + who + "主开口说：“" + words + "”\n"
	}
	film := &Film{Title: "真相", Parts: []FilmPart{{Title: "一"}, {Title: "二"}, {Title: "三"}}}
	film.Parts[part-1].Story = story
	return facePlan{Prompt: prompt, Part: Data(part), Film: Data(film), Duration: Data(15)}
}

func scriptSaid(g Given) (out []string) {
	for _, u := range sentencesOf(g.Lines) {
		out = append(out, u.Words)
	}
	return out
}

// Each part of a drama says its own of the lines given for all of it: none of
// the others', and none is lost where one part ends and the next begins.
func TestEachPartSaysItsOwnLines(t *testing.T) {
	message := "分三段拍这个剧本\n" + strings.Join(partScript, "\n")
	for _, c := range []struct {
		part   int
		story  string
		told   []int
		before []int // told by the part made before
		want   [2]int
	}{
		{1, "", []int{1, 2, 3}, nil, [2]int{1, 3}},
		{1, "", []int{2, 3}, nil, [2]int{1, 3}},                  // the script's first line is left out
		{2, "", []int{4, 5, 6}, []int{1, 2, 3}, [2]int{4, 6}},    //
		{2, "", []int{5, 6}, []int{1, 2, 3}, [2]int{4, 6}},       // lost between two parts
		{2, "", []int{4, 6}, []int{1, 2, 3}, [2]int{4, 6}},       // or within one
		{2, "", []int{3, 4, 5, 6}, []int{1, 2, 3}, [2]int{4, 6}}, // said once already
		{2, "女：你查我？你凭什么查我？男：因为我看见你上了别人的车。", []int{6}, []int{1, 2, 3}, [2]int{4, 6}}, // told by its story
		{3, "", []int{7, 8}, []int{4, 5, 6}, [2]int{7, 9}}, // the last line of all
		{3, "", []int{7, 8, 9}, nil, [2]int{7, 9}},         //
		{2, "", nil, []int{1, 2, 3}, [2]int{0, 0}},         // a part without words
	} {
		m := AgentMemory{}
		q := message
		if c.before != nil {
			m.keepLines(message, partPlan(c.part-1, "", c.before...).Prompt)
			m.Film = readFilm(partPlan(1, "").Film)
			m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: c.part - 1, Prompt: partPlan(c.part-1, "", c.before...).Prompt}
			q = "接着拍"
		}
		got := scriptSaid(m.given(partPlan(c.part, c.story, c.told...), q))
		var want []string
		if c.want[0] > 0 {
			var g Given
			for _, line := range partScript[c.want[0]-1 : c.want[1]] {
				who, words, _ := strings.Cut(line, "：")
				g.Lines = append(g.Lines, GivenLine{By: who, Words: words})
			}
			want = scriptSaid(g)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("part %d telling %v: %q, not %q", c.part, c.told, got, want)
		}
	}
	// Lines for a single part of a film that is there are all of that part.
	m := AgentMemory{}
	m.Film = readFilm(partPlan(1, "").Film)
	if got := scriptSaid(m.given(partPlan(2, "", 5), "第2段的台词：\n"+strings.Join(partScript[3:6], "\n"))); len(got) != 3 {
		t.Errorf("a part's own lines: %q", got)
	}
	// An ordinary plan says them all.
	if got := scriptSaid(m.given(facePlan{Prompt: partPlan(1, "", 1, 2).Prompt}, message)); len(got) < 9 {
		t.Errorf("one video: %q", got)
	}
}

// A complaint that a line is missing puts no lines of another script into the
// plan: the model may have gone back to the right one. One of its own making is no
// script: then those the user gave come back.
func TestLinesOfAnotherScriptStayOut(t *testing.T) {
	m := AgentMemory{}
	say := func(id, q string) {
		m.Observe(Job{ID: id, Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: q}, Result: "好的。", Status: "succeeded"}, nil)
	}
	say("a", "台词：\n男：女人嫌我穷，算什么本事。\n男：这房子我早就卖了，钱都给你妈治病了。\n女：你怎么不早点告诉我，我还骂了你三个月。")
	say("b", "重新做一条，台词：\n"+strings.Join(partScript[:4], "\n"))
	other := facePlan{Prompt: "镜头1：男主开口说：“这房子我早就卖了，钱都给你妈治病了。”\n镜头2：女主开口说：“你怎么不早点告诉我，我还骂了你三个月。”"}
	if got := m.given(other, "男人第一段台词漏掉了"); len(got.Lines) != 3 || !strings.Contains(got.Lines[0].Words, "嫌我穷") {
		t.Errorf("put in %q", scriptSaid(got))
	}
	invented := facePlan{Prompt: "镜头1：她望着窗外说：“黑色，是我最安静的表达。”"}
	if got := m.given(invented, "台词怎么给我变了"); len(got.Lines) != 4 {
		t.Errorf("not put back: %q", scriptSaid(got))
	}
	say("c", "背景换成夜晚")
	if len(m.Earlier.Lines) != 3 || len(m.Given.Lines) != 4 {
		t.Errorf("%d lines, before them %d", len(m.Given.Lines), len(m.Earlier.Lines))
	}
	if got := m.given(partPlanOnly(2, 3), "男人第一段台词漏掉了"); len(got.Lines) != 4 {
		t.Errorf("left out: %q", scriptSaid(got))
	}
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: partPlanOnly(1, 2, 3, 4).Prompt}
	if got := m.given(invented, "台词不对，漏了"); len(got.Lines) != 4 { // the last plan had them
		t.Errorf("lost: %q", scriptSaid(got))
	}
}

// A part that only names a word of a line says the line, and one that a user finds
// cut short says them all where there is time.
func TestAPartCutShortGetsTheRest(t *testing.T) {
	m := AgentMemory{}
	m.keepLines("台词：\n"+strings.Join(partScript[:4], "\n"), "")
	m.Film = readFilm(partPlan(1, "").Film)
	plan := partPlan(1, "", 1, 2)
	plan.Duration = Data(30)
	if got := m.given(plan, "换成夜晚"); len(got.Lines) >= 4 {
		t.Errorf("told all: %q", scriptSaid(got))
	}
	for _, q := range []string{"后面还有两句台词呀", "台词不完整"} {
		if got := m.given(plan, q); len(got.Lines) != 4 {
			t.Errorf("%s: %q", q, scriptSaid(got))
		}
	}
	_, last, _ := strings.Cut(partScript[3], "：")
	plan.Prompt += "\n镜头3：说到“" + string([]rune(last)[:3]) + "”时他拍了桌子。"
	if got := scriptSaid(m.given(plan, "换成夜晚")); len(got) == 0 || got[len(got)-1] != last {
		t.Errorf("a word of it is named: %q", got)
	}
}

func partPlanOnly(lines ...int) facePlan { return facePlan{Prompt: partPlan(1, "", lines...).Prompt} }

// The model is told where in the script the part it is to write begins.
func TestThePartsLinesAreTold(t *testing.T) {
	m := AgentMemory{}
	m.keepLines("分三段拍这个剧本\n"+strings.Join(partScript, "\n"), "")
	m.Film = readFilm(partPlan(1, "").Film)
	m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: 1, Prompt: partPlan(1, "", 1, 2, 3).Prompt}
	for q, want := range map[string]string{"接着拍": "这一段从“你查我？", "竖屏": "这一段从“你查我？", "把台词都删掉": "", "台词你自己编": ""} {
		if got := m.PartLinesNote(2, q, nil); want == "" && got != "" || !strings.Contains(got, want) || want != "" && !strings.Contains(got, "还没说的原话：女：“你查我？") {
			t.Errorf("%s: %q", q, got)
		}
	}
	if got := m.PartLinesNote(1, "重拍第1段，太假了", nil); !strings.Contains(got, "男：“你昨天去哪了？”") || strings.Contains(got, "别人的车") {
		t.Errorf("made again: %q", got)
	}
	if got := (AgentMemory{}).PartLinesNote(2, "接着拍", nil); got != "" {
		t.Errorf("no lines given: %q", got)
	}
}

// What a message says of the lines: that they are to be others, or that they are
// not what was given.
func TestWhatIsSaidOfTheLines(t *testing.T) {
	for _, q := range strings.Split("台词错|台词又错|台词乱了|台词乱加|台词不是我给的|不是我写的台词|台词没按我的来|台词和我给的不一样|台词有误|台词少了一句|台词没说全|台词改成原来的|台词改成我给的|不要自己编台词|台词按我写的来|按原台词|文案照我发的", "|") {
		if changes, misses := onItsLines(q); changes || !misses {
			t.Errorf("%s: changes %v, misses %v", q, changes, misses)
		}
	}
	for _, q := range strings.Split("台词你自己编|台词自由发挥|台词重新编|换一套台词|台词改短一点|台词改成我为什么没去呢|第一句删掉|台词精简到20秒|加一句台词|最后两个镜头不要|把最后一段删掉|8-13秒删除|最后那段不要了", "|") {
		if changes, misses := onItsLines(q); !changes || misses {
			t.Errorf("%s: changes %v, misses %v", q, changes, misses)
		}
	}
	// The end of the film is spoken of, and nothing taken out.
	for _, q := range strings.Split("最后不要留白|结尾不要黑屏|结尾不要转场|最后不要出现卡|第3段不要手机|结尾去掉字幕|对白不自然|背景改成原来的", "|") {
		if changes, misses := onItsLines(q); changes || misses {
			t.Errorf("%s: changes %v, misses %v", q, changes, misses)
		}
	}
}

// One who looks at another while speaking is the one who speaks, and the line a
// plan forgot of a storyboard's many is said in its shot.
func TestAStoryboardsLinesAreAllSaidByTheirOwn(t *testing.T) {
	message := "按这个分镜做30秒\n• 0—4秒：王总靠着椅背，仰头喝酒，说：“这酒不错！”\n• 4—9秒：王总转头嘲讽主角：“你一个送外卖的也配坐这儿？”\n• 9—14秒：主角轻蔑一笑，看着王总说：“是吗？那你打个电话问问。”\n• 14—19秒：王总拿起手机：“喂，朱经理？”\n• 19—23秒：电话那头：“他是我们董事长！”\n• 23—27秒：王总脸色大变，看向主角说：“对不起，是我有眼不识泰山。”\n• 27—30秒：主角站起来，走之前拍了拍王总的肩膀说：“好好吃饭。”"
	given := ReadLines(message)
	by := map[string]string{"是吗？那你打个电话问问。": "主角", "对不起，是我有眼不识泰山。": "王总", "好好吃饭。": "主角"}
	for _, line := range given.Lines {
		if want := by[line.Words]; want != "" && line.By != want {
			t.Errorf("%s is said by %s", line.Words, line.By)
		}
	}
	got := fitLines("镜头1、王总仰头喝酒，王总开口说：“这酒不错！”\n镜头2、王总转头，王总开口说：“你一个送外卖的也配坐这儿？”\n镜头3、主角轻蔑一笑，主角开口说：“是吗？那你打个电话问问。”\n镜头4、王总把手机贴到耳边，刚听到接通声。\n镜头5、电话那头传来声音：“他是我们董事长！”\n镜头6、王总脸色大变，王总开口说：“对不起，是我有眼不识泰山。”\n镜头7、主角站起来，拍了拍他的肩膀，主角开口说：“好好吃饭。”", message, given)
	_, shot, _ := strings.Cut(got, "镜头4、")
	if shot, _, _ = strings.Cut(shot, "镜头5、"); !strings.Contains(shot, "王总开口说：“喂，朱经理？”") || strings.Count(got, "“") != 7 {
		t.Error(got)
	}
}

// A part that is made once more says what it said, whichever was made last, and nothing
// of the part before it.
func TestAPartMadeAnewSaysItsOwnLines(t *testing.T) {
	script := "分三段拍这个剧本\n" + strings.Join(partScript, "\n")
	for _, made := range []int{2, 3} {
		m := AgentMemory{}
		m.keepLines(script, partPlan(1, "", 1, 2, 3).Prompt)
		m.Film = readFilm(partPlan(1, "").Film)
		m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: made, Prompt: partPlan(made, "", 3*made-2, 3*made-1, 3*made).Prompt}
		for _, told := range [][]int{{4, 5, 6}, {5, 6}} {
			two := partPlan(2, "", told...)
			got := fitLines(two.Prompt, "第二段重新生成一下", m.given(two, "第二段重新生成一下"))
			if strings.Contains(got, "你昨天去哪了") || strings.Contains(got, "六点就走了") || made == 2 && !strings.Contains(got, "你凭什么查我") || !strings.Contains(got, "接我的司机") {
				t.Errorf("part %d was made last, %v: %s", made, told, got)
			}
		}
	}
}
