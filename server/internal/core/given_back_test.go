package core

import (
	"slices"
	"strings"
	"testing"
)

var sausage = []string{"红肠是我自己灌的，灌了三十年。", "闻着就香，能尝一块吗？", "随便尝，不好吃不要钱。", "真香，给我装两斤带走。"}

// sausageTalk is a project whose user gave these lines, after further messages and answers.
func sausageTalk(turns ...[2]string) (m AgentMemory) {
	talkTurn(&m, "1", "台词：\n老板："+strings.Join(sausage, "\n老板："), talkSays("老板", sausage...))
	for i, turn := range turns {
		talkTurn(&m, "t"+string(rune('a'+i)), turn[0], turn[1])
	}
	return m
}

func linesTold(prompt string) int { return strings.Count(prompt, "说：“") }

// What was cut out stays out when the lines are only to stay as they are, and is back for
// one who misses it.
func TestALineCutOutStaysOut(t *testing.T) {
	for _, cut := range []string{"最后一句台词去掉", "最后一个镜头去掉"} {
		m := sausageTalk([2]string{cut, talkSays("老板", sausage[:3]...)})
		for q, back := range map[string]bool{
			"台词不要改，背景换成夜晚": false, "其他台词不要动": false, "所有台词都用女声说": false, "全部台词用普通话": false, "口播完整清晰，不要字幕": false, "台词要说完再结束": false,
			"台词漏了": true, "后面的台词呢": true, "台词必须完整": true, "后面还有一句台词呢": true,
		} {
			if got := talkCard(m, q, talkSays("老板", sausage[:3]...)); strings.Contains(got, sausage[3]) != back {
				t.Errorf("%s, then %s: %v", cut, q, !back)
			}
		}
	}
}

// A user who finds a shot without speech wants its line, not silence.
func TestAComplaintOfASilentShotCutsNoLine(t *testing.T) {
	for _, q := range []string{"第二个镜头没有台词，漏了", "第2镜怎么没有台词", "第二段没有台词，补上", "第二个镜头无声，听不到台词", "最后一个镜头没有台词"} {
		if got := talkCard(sausageTalk(), q, talkSays("老板", sausage...)); linesTold(got) != 4 {
			t.Errorf("%s: %d lines", q, linesTold(got))
		}
	}
	quiet := strings.Replace(talkSays("老板", sausage...), "，老板开口说：“"+sausage[1]+"”", "，老板切红肠", 1)
	for _, q := range []string{"第2镜不要说话", "第二个镜头静音，只拍切肉", "第2镜改成没有台词"} {
		if got := talkCard(sausageTalk(), q, quiet); strings.Contains(got, sausage[1]) {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// Lines that the user had made shorter hold from then on, however that was asked for, also
// the shortest of them.
func TestShorterLinesHoldHoweverTheyWereAskedFor(t *testing.T) {
	short := []string{"自家灌了三十年。", "好香！", "尝吧，不好吃不要钱。", "来两斤。"}
	for _, q := range []string{"台词太长了，缩短一点", "台词太多了，少说几句", "台词太多了", "口播太长了，压缩到15秒", "台词不行，再想想", "台词太短了，加点内容"} {
		if got := talkCard(sausageTalk([2]string{q, talkSays("老板", short...)}), "背景换成夜晚", talkSays("老板", short...)); linesTold(got) != 4 {
			t.Errorf("%s: %d lines", q, linesTold(got))
		}
	}
}

// A line quoted to be deleted is gone, also where the model left it in.
func TestALineQuotedToGoIsGone(t *testing.T) {
	three := []string{sausage[0], sausage[2], sausage[3]}
	for _, q := range []string{"把“闻着就香，能尝一块吗？”删掉", "“闻着就香，能尝一块吗？”这句不要了", "不要“闻着就香，能尝一块吗”"} {
		for _, answer := range []string{talkSays("老板", three...), talkSays("老板", sausage...)} {
			if got := talkCard(sausageTalk(), q, answer); strings.Contains(got, "尝一块") || linesTold(got) < 3 {
				t.Errorf("%s: %s", q, got)
			}
		}
		if got := talkCard(sausageTalk([2]string{q, talkSays("老板", three...)}), "背景换成夜晚", talkSays("老板", three...)); strings.Contains(got, "尝一块") {
			t.Errorf("%s, and later: %s", q, got)
		}
	}
	// nor is it said by the next part of a drama
	m := AgentMemory{}
	m.keepLines("分三段拍这个剧本\n"+strings.Join(partScript, "\n"), "")
	m.Film = readFilm(partPlan(1, "").Film)
	one, two := partPlan(1, "", 1, 2), partPlan(2, "", 4, 5, 6)
	m.keepLines("把“你同事说你六点就走了。”删掉", one.Prompt, partPlan(1, "", 1, 2, 3).Prompt)
	m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: 1, Prompt: one.Prompt}
	if got := fitLines(two.Prompt, "接着拍", m.given(two, "接着拍")); strings.Contains(got, "六点就走了") {
		t.Error(got)
	}
}

// A user who goes back on a change has the lines of before, in any words for it. A model
// that goes back by itself is put right.
func TestSecondThoughtsBringTheLinesBack(t *testing.T) {
	other := []string{sausage[0], "真香，给我来三斤。", sausage[2], sausage[3]}
	more := append(slices.Clone(other), "下回我还来。")
	once := [2]string{"第二句改成：真香，给我来三斤。", talkSays("老板", other...)}
	twice := [2]string{"最后加一句：下回我还来。", talkSays("老板", more...)}
	for _, q := range []string{"还是第一版好", "改回来", "还原", "用上一版", "还是用原来的台词", "撤销", "不要改了，还是原来的", "用最早那版", "还是第一个方案好"} {
		for n, m := range []AgentMemory{sausageTalk(once), sausageTalk(once, twice)} {
			if got := talkCard(m, q, talkSays("老板", sausage...)); strings.Contains(got, "来三斤") || strings.Contains(got, "下回") || linesTold(got) != 4 {
				t.Errorf("%s after %d changes: %s", q, n+1, got)
			}
		}
		if got := talkCard(sausageTalk(once, twice), q, talkSays("老板", other...)); !strings.Contains(got, "来三斤") || strings.Contains(got, "下回") {
			t.Errorf("%s, only the last change: %s", q, got)
		}
		if got := talkCard(sausageTalk(once, twice, [2]string{q, talkSays("老板", sausage...)}), "背景换成夜晚", talkSays("老板", sausage...)); strings.Contains(got, "来三斤") || linesTold(got) != 4 {
			t.Errorf("%s, and later: %s", q, got)
		}
	}
	if got := talkCard(sausageTalk(once), "背景换成夜晚", talkSays("老板", sausage...)); !strings.Contains(got, "来三斤") {
		t.Error("the model went back by itself:", got)
	}
	for _, q := range []string{"还是用原来的台词", "台词改回我给的", "按原台词"} { // it was the model that changed them
		if got := talkCard(sausageTalk(), q, talkSays("老板", other...)); strings.Contains(got, "来三斤") {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// Another version of a film has the same script, though the model wrote one of its own.
func TestAnotherVersionKeepsTheScript(t *testing.T) {
	own := talkPlan(15, "夜市里热气升腾，摊主掀开锅盖，跟拍。\n摊主开口说：“来来来，新鲜出炉的好味道！”\n食客排着长队，全景。食客说：“哇，这也太诱人了吧！”")
	for _, again := range []string{"再出一个方案", "再来一个版本", "这条不行，再来一条", "换个风格再来一条"} {
		for _, q := range []string{"怎么把我的台词改了，用我给的台词", "按原台词"} {
			if got := talkCard(sausageTalk([2]string{again, own}), q, own); !strings.Contains(got, sausage[0]) || !strings.Contains(got, sausage[3]) {
				t.Errorf("%s, then %s: %s", again, q, got)
			}
		}
	}
}
