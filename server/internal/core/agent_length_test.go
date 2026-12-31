package core

import (
	"strings"
	"testing"
)

// A length counts where it is one of the film: the last film was 20 seconds.
func TestTheLengthAMessageAsksFor(t *testing.T) {
	const same = 20
	for _, tc := range []struct {
		message string
		want    int // 0 for left open
	}{
		{"能不能调成15秒左右的？", 15}, {"不是要做成30秒吗？你15秒够啊。", 30}, {"做个半分钟的", 30}, {"来个一分半的", 90}, {"生成45秒的视频，竖屏", 45},
		{"这次要生成15秒视频\n16:9横版", 15}, {"做个面馆的片子\n【生成视频时长与画幅】30 秒，9:16", 30}, {"换个故事\n制作一条12秒、16:9写实电影感短片", 12},
		{"出一个15到20秒之间的都可以", 0}, {"时长你定", 0}, {"短一点", 0}, {"21秒后面的都去掉", 0}, {"十秒够不够", 0}, {"18秒够吗", 0}, {"太长了，15秒够了", 15}, {"30秒太长了", 0},
		{"太长了，留15秒就行", 15}, {"取中间15秒以内", 15}, {"最精彩的15秒留下", 15}, {"最后留2秒空镜", same}, {"慢动作5秒", same}, {"镜头1：她推开门，愣住了。\n镜头2：两个人相视一笑。\n按这个出30秒视频", 30},
		{"怎么还是24秒？", same}, {"用吹风机吹个10秒左右", same}, {"停一秒再说", same}, {"开头短一点", same}, {"把0-4秒的口播改成：早上好", same}, {"女主说：“给我十秒钟”", same}, {"最后5秒加个特写", same}, {"换成夜景", same},
		{"时间分配有问题。最后从进出租屋开始，最少要留出6秒的镜头来展现。", same}, {"给开门留出8秒", same}, {"开头用5秒的画面展示门头", same}, {"结尾要有6秒的时间来介绍产品", same},
		{"时间\t画面\n0–5s\t她推门进来\n5–10s\t坐下\n10–17s\t喝茶\n17–30s\t离开", 0}, {"0-3秒：她推门\n3-8秒：坐下\n背景换成夜晚", same}, {"15秒\n0-3秒：她推门\n3-25秒：坐下", 15}, {"电话是0531-8888，3-6秒加个特写", same},
	} {
		m := AgentMemory{Settings: MemorySpec{Duration: same}}
		m.updateRules(tc.message)
		if m.Settings.Duration != tc.want {
			t.Errorf("%q: %d seconds, want %d", tc.message, m.Settings.Duration, tc.want)
		}
	}
}

// The next plan keeps to a length that the user named, or while it tells the
// same; else it is as long as its own story.
func TestTheNextPlanIsAsLongAsItsStory(t *testing.T) {
	card := func(seconds int, lines ...string) string {
		prompt, shots := "同一间面馆。", []map[string]any{}
		for i, line := range lines {
			prompt += "\n镜头" + trimNumber(float64(i+1)) + "：她说：“" + line + "”"
			shots = append(shots, map[string]any{"time": trimNumber(float64(i*5)) + "-" + trimNumber(float64(i*5+5)) + "秒", "scene": "面馆", "line": line})
		}
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": seconds, "prompt": prompt, "shots": shots})) + "\n```"
	}
	three := []string{"这家店开了三十年。", "汤是凌晨四点熬的。", "趁热吃，小心烫。"}
	for _, tc := range []struct {
		first, then, reply string
		want               int
	}{
		{"做个面馆的视频", "加一段客人道谢的", card(20, append(three, "明天还来。")...), 20},
		{"做个面馆的视频", "把碗换成白色的", card(20, three...), 15},                      // it tells the same
		{"做个15秒的面馆视频", "加一段客人道谢的", card(20, append(three, "明天还来。")...), 15}, // as they said
		{"做个15秒的面馆视频", "加一段客人道谢的，时长你定", card(20, append(three, "明天还来。")...), 20},
		{"做个面馆的视频", "语速太快了，慢一点", card(20, three...), 20},
	} {
		var m AgentMemory
		m.Observe(Job{ID: "first", Input: JobInput{Kind: "chat", SessionID: "s", Prompt: tc.first}, Result: card(15, three...), Status: "succeeded"}, nil)
		in := JobInput{Kind: "chat", SessionID: "s", Prompt: tc.then}
		if got := planWork(Job{ID: "next", Result: m.ForTurn(in, nil).RestorePlan(tc.reply, in, tc.then)}); got.Duration != tc.want {
			t.Errorf("%s, then %s: %d seconds, want %d", tc.first, tc.then, got.Duration, tc.want)
		}
	}
	// One without a title or a length has those of the last.
	var m AgentMemory
	first := strings.Replace(card(15, three...), `"kind"`, `"title":"三十年的汤","kind"`, 1)
	m.Observe(Job{ID: "first", Input: JobInput{Kind: "chat", SessionID: "s", Prompt: "做个面馆的视频"}, Result: first, Status: "succeeded"}, nil)
	in := JobInput{Kind: "chat", SessionID: "s", Prompt: "把碗换成白色的"}
	bare := strings.Replace(card(15, three...), `"duration":15,`, "", 1)
	if got := planWork(Job{ID: "next", Result: m.ForTurn(in, nil).RestorePlan(bare, in, in.Prompt)}); got.Title != "三十年的汤" || got.Duration != 15 {
		t.Errorf("%q, %d seconds", got.Title, got.Duration)
	}
}

// "变成" is what a user wants of the film, or what they found it to be.
func TestAFilmIsToBecomeAsLongAsAsked(t *testing.T) {
	for want, messages := range map[int]string{
		30: "台词不变整体变成30秒视频|台词不变，整体变成30秒|变成30秒|把视频变成30秒|把它变成30秒的|帮我变成30秒|整体变成30秒左右|时长变成30秒，台词不变|整个视频变成30秒|能不能变成30秒|我想让它变成30秒|将整条视频变成三十秒|其他不变，变成半分钟|请把这个方案变成30秒的视频",
		20: "怎么变成30秒|怎么视频变成30秒了|为什么时长变成30秒|变成30秒了|时长变成30秒了|整体变成30秒了吧|视频变成了30秒|结果变成30秒|又变成30秒|生成出来变成30秒|视频自己变成30秒|是不是变成30秒|别把视频变成30秒|明明选的20秒，时长变成30秒了|我要的是20秒，整体变成30秒|第3镜变成30秒太长|0-5秒的画面变成夜景|人物变成30岁|开头变成5秒的特写|第二段变成15秒|把第3镜变成5秒|把这个镜头的时长变成5秒|最后一段时长变成8秒|让开头变成5秒|把0-4秒变成8秒",
	} {
		for _, message := range strings.Split(messages, "|") {
			m := AgentMemory{Settings: MemorySpec{Duration: 20}}
			if m.updateRules(message); m.Settings.Duration != want {
				t.Errorf("%q: %d seconds, want %d", message, m.Settings.Duration, want)
			}
		}
	}
}

// How long a shot may be is not how long the film is.
func TestTheLengthOfAShotIsNotTheFilms(t *testing.T) {
	for q, want := range map[string]int{
		"第一个30秒，无慢动作，无超4秒固定镜头": 30, "30秒，不要超过4秒的固定镜头": 30, "时长30秒，不出现5秒以上的静止画面": 30, "30秒，全程不要1秒以上的延迟空镜": 30, "30秒，特写2秒": 30, "15秒视频，慢动作3秒": 15, "30秒，2秒一个镜头": 30,
		"无超4秒固定镜头": 0, "不超过15秒": 15, "控制在15秒以内": 15, "改成15秒，最后停留2秒": 15, "拍一个15秒的镜头": 15, "不要最后3秒的画面": 0,
	} {
		var s MemorySpec
		if s.adjust(q); s.Duration != want {
			t.Errorf("%s: %d", q, s.Duration)
		}
	}
}
