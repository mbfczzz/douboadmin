package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var talkFiles = map[string]string{"a": "图片1", "b": "图片2", "c": "图片3"}

// talkSays is an answer with a plan in which they say these lines, five seconds each.
func talkSays(by string, lines ...string) string {
	p := "长相参考@图片1。\n"
	for i, line := range lines {
		p += fmt.Sprintf("镜头%d：%s站在店里，中景，%s开口说：“%s”\n", i+1, by, by, line)
	}
	return "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 5 * len(lines), "prompt": p})) + "\n```"
}

// talkPrompt is what a card asks the video model for.
func talkPrompt(plan string) string { return planWork(Job{ID: "x", Result: plan}).Prompt }

// talkTurn is a message whose answer the user was shown.
func talkTurn(m *AgentMemory, id, q, answer string) {
	m.Observe(Job{ID: id, Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: []string{"a"}}, Result: answer}, talkFiles)
}

// talkMade is that card tapped and made.
func talkMade(m *AgentMemory, id, card string) {
	m.Observe(Job{ID: id, Status: "succeeded", Input: JobInput{Kind: "video", Mode: "omni_ref", Model: "m", Duration: 10, Prompt: talkPrompt(card), Assets: []string{"a"}}, Result: "https://x/y.mp4"}, talkFiles)
}

// talkCard is the prompt the user is shown for this message and answer.
func talkCard(m AgentMemory, q, answer string) string {
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: q}
	return talkPrompt(m.ForTurn(in, talkFiles).Hearing(q).PrepareVideoPlan(answer, q, map[string]bool{"图片1": true}))
}

// The lines of a film that was made are none of the next one's, whoever wrote those.
func TestTheNextFilmHasItsOwnLines(t *testing.T) {
	first, tea := talkSays("老板", "一杯热茶，窗外飘雪。", "人忙了一年，也该坐下来歇一歇。"), talkSays("老板", "大家看，今天的茶园可真热闹！", "跑步的朋友们早早就到了，精神头十足。")
	for next, q := range map[string]string{"大家看，今天的茶园可真热闹！跑步的朋友们早早就到了，精神头十足。": "可以，就这样", "再做一条，换成茶园跑步的": "台词没说完就结束了"} {
		var m AgentMemory
		talkTurn(&m, "1", "口播文案：一杯热茶，窗外飘雪。人忙了一年，也该坐下来歇一歇。", first)
		talkMade(&m, "2", first)
		talkTurn(&m, "3", next, tea)
		if got := talkCard(m, q, tea); strings.Contains(got, "窗外飘雪") {
			t.Errorf("%s / %s: the new film says the last one's lines: %s", next, q, got)
		}
	}
}

// Lines that a user had made shorter are the film's from then on.
func TestLinesWordedAnewStay(t *testing.T) {
	full := []string{"冬天出门，我包里一定要放一个保温杯。", "早上灌进去的开水，下班回家还是烫嘴的。", "杯盖一按就开，单手也能喝到水。", "想要同款的姐妹，直接点左下角小黄车。"}
	short := []string{"冬天出门必带保温杯。", "早上的水，下班还烫嘴。", "杯盖一按就开，单手能喝。", "想要的点小黄车。"}
	var m AgentMemory
	talkTurn(&m, "1", "台词：\n女孩："+strings.Join(full, "\n女孩："), talkSays("女孩", full...))
	talkTurn(&m, "2", "台词精简一下", talkSays("女孩", short...))
	got := talkCard(m, "背景换成傍晚", talkSays("女孩", short...))
	for _, line := range short {
		if !strings.Contains(got, line) {
			t.Error("lost:", line)
		}
	}
	for _, who := range []string{"主播", "张姐", "王总", "小王", "教练", "女孩"} { // and with one line more, whoever says them
		var m AgentMemory
		talkTurn(&m, "1", "台词：\n"+who+"："+strings.Join(full, "\n"+who+"："), talkSays(who, full...))
		more := append(slices.Clone(full), "现在下单，明天就到家。")
		talkTurn(&m, "2", "最后加一句：现在下单，明天就到家。", talkSays(who, more...))
		got := talkCard(m, "背景换成傍晚", talkSays(who, more...))
		for _, line := range more {
			if strings.Count(got, line) != 1 {
				t.Errorf("%s: %q is said %d times", who, line, strings.Count(got, line))
			}
		}
	}
}

// talkPlan is an answer with this plan.
func talkPlan(seconds int, prompt string) string {
	return "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": seconds, "prompt": prompt})) + "\n```"
}

// A picture that a plan named in one row with others is not lost with the next version.
func TestAPictureOfARowOfSeveralComesBack(t *testing.T) {
	const shots = "\n镜头1：老板捧起礼盒，中景。\n镜头2：礼盒打开，露出羊肉卷，特写。"
	for _, lead := range []string{"参考@图片1的老板长相、@图片2的礼盒外观、@图片3的店内环境。", "老板（@图片1）在店里（@图片3）展示礼盒（@图片2）。", "使用@图片1、@图片2、@图片3作为参考。"} {
		var m AgentMemory
		m.Observe(Job{ID: "1", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "做个礼盒的视频", Assets: []string{"a", "b", "c"}}, Result: talkPlan(10, lead+shots)}, talkFiles)
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: "语速慢一点"}
		if got := m.ForTurn(in, talkFiles).RestorePlan(talkPlan(10, "参考@图片1的老板长相、@图片3的店内环境。"+shots), in, in.Prompt); !strings.Contains(got, "@图片2") {
			t.Errorf("%s: the product's picture is gone: %s", lead, talkPrompt(got))
		}
	}
}

// "留15秒" is the whole film, and so is what all of its shots are on.
func TestWhatIsToBeLeftIsTheLength(t *testing.T) {
	const shots = "镜头1：女孩拿起包包，中景。\n镜头2：女孩背着包包出门，全景。"
	start := func() (m AgentMemory) {
		m.Observe(Job{ID: "1", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "做个包包的视频，30秒"}, Result: talkPlan(30, shots)}, talkFiles)
		return m
	}
	for q, want := range map[string]int{"太长了，留15秒就行": 15, "只保留15秒": 15, "视频保留15秒左右": 15, "取中间15秒": 15, "生成包包的视频": 30} {
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: q}
		if got := planWork(Job{ID: "x", Result: start().ForTurn(in, talkFiles).RestorePlan(talkPlan(15, shots), in, q)}).Duration; got != want {
			t.Errorf("%s: the card has %d seconds, not %d", q, got, want)
		}
	}
}

// What happens next in a drama is for the part to come, however bad it is; what is wrong
// with the video is for the one that was made.
func TestWhatHappensInADramaIsNoFault(t *testing.T) {
	m := AgentMemory{FilmState: FilmState{Film: &Film{Title: "契约新娘", Parts: []FilmPart{{Title: "撞见"}, {Title: "签约"}, {Title: "真相"}}}, Takes: []FilmTake{{Part: 1, Video: "v"}}}}
	for _, q := range []string{"男主知道自己错了，追出去道歉", "女主太紧张了，手一直抖", "合同上的名字不对，女主愣住了", "女主没说完，电话响了", "雨下得太大了，两个人躲进车里", "老板气得不行，把合同撕了",
		"按这个拍：" + strings.Repeat("男主推门进来，看见女主在哭，知道自己错了；", 8) + "\n画面不要太暗，人物不要变形"} {
		if n := m.NextPart(q); n != 2 {
			t.Errorf("%s: taken for part %d", q, n)
		}
	}
	for _, q := range []string{"太假了，不自然", "结尾那张卡哪来的", "女主表情太僵硬了", "男主太老了", "女主的台词没说完", "声音不对，口型也对不上", "他说话没说完就断了", "脸变形了"} {
		if n := m.NextPart(q); n != 1 {
			t.Errorf("%s: taken for part %d", q, n)
		}
	}
}

// Minutes that somebody speaks of in a table are not the film's.
func TestTheCellsOfATableAskForNoDrama(t *testing.T) {
	for _, line := range []string{"老板：水开下锅，煮三分钟就能吃。", "经理：出门就是地铁，走路三分钟。", "闺蜜：那部剧我看到第二集了。"} {
		if q := "按这个分镜做视频\n时间\t画面\t台词\n0-5s\t近景\t老板：先看汤。\n5-10s\t中景\t" + line; WantsFilm(AsGiven(q), 30) {
			t.Errorf("%s: asks for a drama in parts", line)
		}
	}
}

// No other letters on the picture is no word against captions.
func TestCaptionsStayBesideOtherLetters(t *testing.T) {
	for _, q := range []string{"字幕要大一点，不要花字", "只要普通字幕，不要花字", "除了字幕不要有其他文字", "结尾不要有文字", "字幕删除第一句"} {
		if subtitlePreference(AsGiven(q)) < 0 {
			t.Errorf("%s: bans every caption", q)
		}
	}
}

// A line that is changed back is not said beside the one from before.
func TestALineTakenBackIsGone(t *testing.T) {
	first := []string{"这套房子南北通透，总价八十八万。", "楼下就是地铁口，出门就到。", "想看房的朋友，现在就给我打电话。"}
	other := []string{first[0], "下楼就是菜市场，买菜方便。", first[2]}
	for _, q := range []string{"第二句改回：楼下就是地铁口，出门就到。", "第二句改回去", "台词用回上一版的"} {
		var m AgentMemory
		talkTurn(&m, "1", "台词：\n经理："+strings.Join(first, "\n经理："), talkSays("经理", first...))
		talkTurn(&m, "2", "第二句改成：下楼就是菜市场，买菜方便。", talkSays("经理", other...))
		if got := talkCard(m, q, talkSays("经理", first...)); strings.Contains(got, "菜市场") {
			t.Errorf("%s: it is said as well: %s", q, got)
		}
		talkTurn(&m, "3", q, talkSays("经理", first...))
		for _, next := range []string{"背景换成傍晚", "台词漏了"} {
			if got := talkCard(m, next, talkSays("经理", first...)); strings.Contains(got, "菜市场") || !strings.Contains(got, first[1]) {
				t.Errorf("%s, then %s: %s", q, next, got)
			}
		}
	}
}

// "加一句：别人…" asks for that line, and does not forbid to change one.
func TestALineAddedThatBeginsWithANo(t *testing.T) {
	first := []string{"这套房子南北通透，总价八十八万。", "楼下就是地铁口，出门就到。"}
	var m AgentMemory
	talkTurn(&m, "1", "台词：\n经理："+strings.Join(first, "\n经理："), talkSays("经理", first...))
	if got := talkCard(m, "最后加一句：别人怎么说我不管，我只信我自己。", talkSays("经理", append(first, "别人怎么说我不管，我只信我自己。")...)); !strings.Contains(got, "我只信我自己") {
		t.Error("the line asked for is gone:", got)
	}
}

// Who wants less of it is not asked for more.
func TestLessSpeechIsNoSilentShot(t *testing.T) {
	plan := "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 15, "prompt": "镜头1：女士站在店里，开口说：“这件大衣是双面羊绒的。”\n镜头2：女士转身，开口说：“下摆很有垂感。”\n镜头3：女士对着镜子整理衣领，微笑。", "shots": []map[string]any{{"start": 0, "end": 5, "prompt": "女士站在店里，开口说：“这件大衣是双面羊绒的。”"}, {"start": 5, "end": 10, "prompt": "女士转身，开口说：“下摆很有垂感。”"}, {"start": 10, "end": 15, "prompt": "女士对着镜子整理衣领，微笑。"}}})) + "\n```"
	m := AgentMemory{Rules: []string{"每个镜头都要有口播"}}
	for _, q := range []string{"口播太多了，留两句就行", "不要每个镜头都说话，太吵了", "最后一句去掉", "可以", "再做一条跳舞的，只要音乐"} {
		if got := m.SaySilent("好的，改好了。\n"+plan, q); strings.Contains(got, "还没有台词") {
			t.Errorf("%s: the reply asks for more speech", q)
		}
	}
}
