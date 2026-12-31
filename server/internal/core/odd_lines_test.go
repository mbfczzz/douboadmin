package core

import (
	"strings"
	"testing"
)

// What a script says of its people beside a line is not said with it, marks and all.
func TestDirectionsGotIntoAQuoteAreNotSaid(t *testing.T) {
	units := sentencesOf([]GivenLine{{"男", "我没钱你就跟别人啊。"}, {"女", "你还真信了，多少人都是这样被你骗的"}, {"女", "你怕我花你的钱，所以一遍又一遍地哭穷。"}})
	for was, want := range map[string]string{
		"镜头9：她一字一顿说：“女冷笑一声，一杯酒泼向男的然后说：你还真信了，多少人都是这样被你骗的”说完胸口起伏。": "镜头9：她一字一顿说：“你还真信了，多少人都是这样被你骗的”说完胸口起伏。",
		"镜头3：她说：“女冷漠讽刺的说:「你怕我花你的钱，所以一遍又一遍地哭穷。」”他低头。":             "镜头3：她说：“你怕我花你的钱，所以一遍又一遍地哭穷。”他低头。",
		"镜头2：她说：“女平静的口气说:“你怕我花你的钱，所以一遍又一遍地哭穷。””她停一下。":            "镜头2：她说：“你怕我花你的钱，所以一遍又一遍地哭穷。”她停一下。",
		"镜头5：她开口说：“放下杯子，说，你还真信了，多少人都是这样被你骗的”":                    "镜头5：她开口说：“你还真信了，多少人都是这样被你骗的”",
		"镜头3：她说：“真好笑。女：你还真信了，多少人都是这样被你骗的”":                       "镜头3：她说：“真好笑。你还真信了，多少人都是这样被你骗的”",
		"镜头3：她说：“你还真信了，多少人都是这样被你骗的”":                             "镜头3：她说：“你还真信了，多少人都是这样被你骗的”",
	} {
		if got := withoutTags(was, units); got != want {
			t.Errorf("%s\n got %s\nwant %s", was, got, want)
		}
	}
}

// A cell for lines and sounds that has sounds alone is no line.
func TestASoundIsNoLine(t *testing.T) {
	for _, sound := range strings.Split("轻微充电提示音、环境底噪|水声渐弱，轻转场音|布料摩擦声、轻轻落地脚步声|门铃提示音|环境音", "|") {
		if !onlyNoise(sound) {
			t.Errorf("%s is said", sound)
		}
	}
	for _, line := range strings.Split("听，那是谁的歌声|掌声！|耳边只剩下风声|每个人都该发出自己的声音|风声雨声读书声，声声入耳|我听见了提示音|老板：来份提示音|这家店的背景音乐真好听", "|") {
		if onlyNoise(line) {
			t.Errorf("%s is a sound", line)
		}
	}
}

// A row's line is looked for where its shot is, not put together from all over the
// film.
func TestARowKeepsToItsShot(t *testing.T) {
	const prompt = "9-12秒：快递员举着单子喊：“小林，谁是小林？”人群张望。\n24-28秒：老板清清嗓子，开口说：“小林，以后这种快递别发到公司，影响不好。”同事憋笑。"
	for line, want := range map[string]string{
		"小林：谁把这个寄到公司了！／胖老板：小林，以后这种快递别发到公司，影响不好": "小林，以后这种快递别发到公司，影响不好。",
		"快递员：小林，谁是小林？":  "小林，谁是小林？",
		"老板：都散了吧，回去干活。": "",
	} {
		if got, _ := toldAs(prompt, line); got != want {
			t.Errorf("%s: %q", line, got)
		}
	}
	for line, want := range map[string]string{
		"对。高人独来独往，都是在独处以后的。": "高人独来独往，都是在独处以后的。",
	} {
		if got, _ := toldAs("镜头2：她答：“独处。”\n镜头3：他皱眉问：“独处？”她在画外回：“对。”镜头缓缓转向她的脸部特写，发丝在眉骨边轻轻晃动，红黑两色的飘带在肩头绷得笔直，她正面利落地开口说：“高人独来独往，都是在独处以后的。”", line); got != want {
			t.Errorf("%s: %q", line, got)
		}
	}
	for _, c := range []struct {
		line, quote string
		alone       bool
	}{{"这两份也顺手了吧。行，都给我。", "“行，都给我。”", true}, {"都是在独处以后的", "独处。", false}, {"你以前干啥 做旅游的", "做旅游的", true}, {"对。高人独来独往", "对。", true}, {"有谁没谁，多谁少谁", "“有谁没谁”", true}, {"独处的人，才懂独处。", "独处", false}, {"独处的人，才懂。独处。", "独处", true}} {
		if aSentenceAlone(c.line, c.quote) != c.alone {
			t.Errorf("%s in %s: alone %v", c.quote, c.line, !c.alone)
		}
	}
	// A list of what is said has a row for each.
	if got, _ := toldAs("人物对白：\n5. 同事（笑着放下文件）：“这两份也顺手了吧。”\n6. 女主（声音发紧）：“行，都给我。”", "这两份也顺手了吧。行，都给我。"); !strings.Contains(got, "都给我") {
		t.Errorf("%q", got)
	}
	// Words that somebody says in passing stand there as well.
	if got, _ := toldAs("镜头3：他唱到“也见过我低头流过的泪”时眼眶通红。", "也见过我低头流过的泪。"); got != "也见过我低头流过的泪" {
		t.Errorf("%q", got)
	}
}

// A line that only the table has stays there where others are put right.
func TestALineOfTheTableStays(t *testing.T) {
	plan := facePlan{Shots: []planShot{{Line: "快递员：小林，谁是小林？"}, {Line: "谁寄的！"}}}
	const before, now = "0-3秒：快递员喊他的名字。\n3-6秒：小林大喊：“谁寄的！”", "0-3秒：快递员喊他的名字。\n3-6秒：小林大喊：“谁寄到我公司的！”"
	if got := unsaidRows(plan, now, before, false); len(got) != 1 || got[1] != "" { // the timeline has no shots to look in
		t.Errorf("%v", got)
	}
	if got := unsaidRows(plan, now, before, true); len(got) != 2 {
		t.Errorf("all of them the user's: %v", got)
	}
}

// A word quoted within a line does not end it.
func TestAWordQuotedInALine(t *testing.T) {
	prompt := "镜头1：他皱着眉说：“我想搬走，但我不背“逃兵”的名声。该怎么办？”她放下杯子。\n镜头2：她说：“你怕什么？”他说：“怕你。”"
	visual, _, _ := AgentMemory{}.spoken(facePlan{Prompt: prompt, Shots: []planShot{{Line: "我想搬走，但我不背“逃兵”的名声。该怎么办？"}, {Line: "你怕什么？"}}}, "做一条短片")
	if want := strings.Replace(prompt, "“逃兵”", "「逃兵」", 1); visual != want {
		t.Errorf("%s", visual)
	}
}
