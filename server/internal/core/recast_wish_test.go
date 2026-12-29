package core

import "testing"

// Which words name another way of making it, which 复刻模式 itself, and which
// only tell how one went or ask about it. The last word on it counts.
func TestNamingAWay(t *testing.T) {
	for want, said := range map[string][]string{
		"other": {"编辑模式", "编辑模式吧", "用编辑模式重试", "编辑模式把女主换成图片1", "把女主换成图片1，编辑模式就行", "把女主换成图片1，用「编辑模式」", "用那个编辑模式", "切到编辑模式", "在编辑模式下把女主换成图片1", "仅编辑原片",
			"还是用刚才的编辑模式", "还是按之前说的用编辑模式", "用编辑模式可以吗", "用编辑模式行不行", "没问题就用编辑模式", "我说的是编辑模式", "用编辑吧", "换参考", "参考模式", "用参考模式重试", "用参考复刻", "用普通模式",
			"用编辑模式把不好看的女主换成图片1", "上次用参考模式没换成功，这次还是用编辑模式", "参考模式不行换编辑模式", "脸不像换编辑模式试试", "效果不好换编辑模式", "用编辑模式吧参考模式的不自然",
			"复刻模式太慢了，换参考模式", "复刻模式太慢了换编辑模式", "复刻模式太慢了", "复刻太慢了", "复刻模式太贵了", "复刻模式的脸不像", "复刻模式没换成功", "复刻模式就算了", "复刻模式不要", "复刻模式就不用了", "怎么又是复刻模式",
			"不用复刻模式", "不用复刻模式还是用编辑模式", "别用复刻", "不走复刻", "不要用复刻那个", "不要复刻", "不想用复刻", "只做局部修改", "除了复刻模式都行", "我要的是编辑模式不是复刻模式", "不要参考模式，用编辑模式", "不用编辑模式，用参考模式"},
		RecastWay: {"用复刻模式", "用复刻模式把女主换成图片1", "用复刻模式重试", "编辑模式太慢了，用复刻模式", "编辑模式太慢了用复刻模式", "别用编辑模式用复刻模式", "动作迁移，让图片1的人照着跳", "还是上一版吧，用复刻", "还是复刻吧", "复刻就复刻吧", "试试创意改写"},
		"": {"把女主换成图片1", "编辑@视频1，把女主换成图片1", "用编辑模式没换成功", "刚才用编辑模式失败了", "上次用编辑模式换的，脸还是没变", "用编辑模式换的脸不像", "编辑模式的脸不像", "我不想用编辑模式", "不要再用参考模式了",
			"为什么要用编辑模式", "编辑模式和参考模式有什么区别", "用编辑模式还是复刻模式好", "编辑模式和复刻模式哪个好", "编辑模式多少积分", "复刻模式是什么", "复刻模式要等多久", "复刻模式怎么用", "能用复刻模式吗",
			"只编辑背景", "局部修改一下背景", "复刻这个视频", "就复刻这个视频", "创意改写这段文案", "一键复刻太慢了", "参考复刻太慢了", "不用复刻台词", "完整复刻动作和表情"},
	} {
		for _, q := range said {
			if got := wayAsked(wayQuotes.Replace(instructions(q))); got != want {
				t.Errorf("%q asks for %q, not %q", q, got, want)
			}
		}
	}
}

// After another way was named, 原片复刻 is heard with the number that the server
// puts into it, and so is 创意改写, a way of its own.
func TestRecastIsNamedAgain(t *testing.T) {
	for q, other := range map[string]bool{"用原片视频1复刻": false, "用创意改写做这个视频": false, "把这个视频用创意改写重新做": false, "创意改写是什么": true, "换成480p": true} {
		w := RecastWish{Other: true}
		if w.hearWay(q, false); w.Other != other {
			t.Errorf("%q: %v", q, w.Other)
		}
	}
	m := AgentMemory{Wish: RecastWish{Other: true}}.OnRecasts(swapCards).OnCard(true)
	if way := m.Recast("用创意改写做这个视频"); way != RecastCreative {
		t.Errorf("creative: %q", way)
	}
}

// Without a name: another than the one on the card, or no time for it at all.
func TestAnotherWayWithoutItsName(t *testing.T) {
	for q, want := range map[string][2]bool{ // before any plan, and with a plan of 复刻模式 on the screen
		"换个模式": {false, true}, "不要这个模式": {false, true}, "太慢了，换一个": {false, true}, "换个别的方式": {false, true}, "用另一个模式": {false, true}, "有没有快点的方式": {false, true},
		"换个模式试试": {false, true}, "能不能换个模式": {false, true}, "换种方式再来一版": {false, true}, "用别的方式做": {false, true}, "试试别的模式": {false, true}, "换回之前的模式": {false, true},
		// Of the wait, of others that there may be, or of something else in it.
		"要这么久吗？": {false, false}, "真的要等几十分钟吗": {false, false}, "为什么要等这么久": {false, false}, "复刻模式会不会很慢": {false, false}, "还有别的模式吗": {false, false}, "有没有别的方式": {false, false}, "别的模式效果怎么样": {false, false},
		"不用换模式": {false, false}, "别换模式，重新出方案": {false, false}, "不用换别的模式": {false, false}, "让她换个方式出场": {false, false}, "台词换个方式说": {false, false}, "换个方式打招呼": {false, false}, "换回之前的衣服": {false, false}, "其他方式打光": {false, false},
		"重新拍，不要编辑原片": {true, true}, "把女主换成图片1，等不了那么久": {true, true}, "把女主换成图片1，不想等那么久": {true, true}, "要等这么久吗，换个快的": {true, true}, "换一个快的": {true, true},
		"把女主换成图片1": {false, false}, "语速太慢了": {false, false}, "换一张照片": {false, false}, "生成慢一点没关系": {false, false}, "节奏要快一点的": {false, false}, "换个快一点的节奏": {false, false}, "要快的模式": {true, true}, "复刻模式是什么": {false, false},
	} {
		for i, at := range []bool{false, true} {
			var w RecastWish
			if w.hear(q, at); w.Other != want[i] {
				t.Errorf("%q, at hand %v: %v", q, at, w.Other)
			}
		}
	}
}

// What a film of 复刻模式 cannot have holds in every later turn, until it is
// taken back. The original has 12 seconds and stands upright.
func TestWhatRecastCannotDo(t *testing.T) {
	of := Original{"视频1", 12, 9.0 / 16}
	for _, c := range []struct {
		said    []string
		seconds int // of the plan
		ratio   string
		want    bool
	}{
		{[]string{"把女主换成图片1"}, 5, "16:9", false}, // the model's own doing, the user spoke of neither
		{[]string{"做成横屏"}, 12, "9:16", true}, {[]string{"做成横屏", "换成480p", "重新出方案"}, 12, "9:16", true}, {[]string{"做成横屏", "还是竖屏吧", "换成480p"}, 12, "16:9", false},
		{[]string{"做成横屏", "画幅还是跟原片一样"}, 12, "16:9", false}, {[]string{"不要横屏"}, 12, "9:16", false}, {[]string{"竖屏"}, 12, "9:16", false}, {[]string{"9:16"}, 12, "9:16", false},
		{[]string{"1:1"}, 12, "9:16", true}, {[]string{"3:4"}, 12, "9:16", true}, {[]string{"做成16比9"}, 12, "16:9", true}, {[]string{"要宽屏"}, 12, "16:9", true}, {[]string{"方形的"}, 12, "1:1", true}, {[]string{"9比16"}, 12, "9:16", false},
		{[]string{"时长8秒"}, 8, "9:16", true}, {[]string{"时长8秒", "换成480p"}, 8, "9:16", true}, {[]string{"时长8秒", "时长还是跟原片一样"}, 8, "9:16", false}, {[]string{"时长12秒"}, 12, "9:16", false},
		{[]string{"15秒以内"}, 12, "9:16", false}, {[]string{"不超过10秒"}, 10, "9:16", true}, {[]string{"时长减半"}, 6, "9:16", true}, {[]string{"剪短一点", "换成480p"}, 12, "9:16", true},
		{[]string{"片尾不要"}, 12, "9:16", true}, {[]string{"最后3秒不要"}, 9, "9:16", true}, {[]string{"保留前5秒"}, 5, "9:16", true}, {[]string{"只要前半段"}, 6, "9:16", true}, {[]string{"剪掉开头"}, 10, "9:16", true},
		{[]string{"不要剪掉内容，跟原片一样长"}, 12, "9:16", false}, {[]string{"剪短一点", "还是不要剪了"}, 12, "9:16", false}, {[]string{"时长保持原视频长度"}, 12, "9:16", false}, {[]string{"长发女生换成图片1"}, 5, "9:16", false},
		{[]string{"把视频里的长发女生换成图片1"}, 12, "9:16", false}, {[]string{"视频1里短发那个女的换成图片1"}, 12, "9:16", false}, {[]string{"把片子里穿长裙的换成我"}, 12, "9:16", false},
		{[]string{"最后出场的男生换成图片1"}, 12, "9:16", false}, {[]string{"开头和结尾的女主都换成图片1"}, 12, "9:16", false}, {[]string{"前面那个女的换成图片1"}, 12, "9:16", false}, {[]string{"脸不能是原来的脸"}, 12, "9:16", false},
		{[]string{"背景里的横幅不变"}, 12, "9:16", false}, {[]string{"视频再长些"}, 12, "9:16", true}, {[]string{"时长改短"}, 12, "9:16", true}, {[]string{"其他人不要用原片的"}, 12, "9:16", true},
		{[]string{"40分钟太长了"}, 12, "9:16", false}, {[]string{"30秒能出来吗"}, 12, "9:16", false}, {[]string{"做成1分钟的"}, 12, "9:16", true}, {[]string{"能做30秒的吗，做成30秒"}, 12, "9:16", true},
		{[]string{"生成时间长一点没关系"}, 12, "9:16", false}, {[]string{"等久点没事"}, 12, "9:16", false},
		{[]string{"其他人物自己生成"}, 12, "9:16", true}, {[]string{"其他人物自己生成", "换成480p"}, 12, "9:16", true}, {[]string{"其他人物自己生成", "其他人物还是不变"}, 12, "9:16", false}, {[]string{"男主随意选角色", "剧情不变，只替换视频女主角"}, 12, "9:16", false},
		{[]string{"男主你们随意选"}, 12, "9:16", true}, {[]string{"别的人随便"}, 12, "9:16", true}, {[]string{"对面的人由模型生成"}, 12, "9:16", true},
		{[]string{"其他人脸也要换掉避免侵权"}, 12, "9:16", true}, {[]string{"路人也换脸"}, 12, "9:16", true}, {[]string{"其他人都换掉", "换成480p"}, 12, "9:16", true}, {[]string{"其他人都换掉", "其他人还是不换了"}, 12, "9:16", false},
		{[]string{"其他人不换"}, 12, "9:16", false}, {[]string{"其他人也换成图片1"}, 12, "9:16", false}, {[]string{"旁边的人换成图片1"}, 12, "9:16", false}, {[]string{"女主换一张脸"}, 12, "9:16", false},
		{[]string{"女主换成我自己生成的图片"}, 12, "9:16", false}, {[]string{"女主自己口播"}, 12, "9:16", false},
	} {
		var w RecastWish
		for _, q := range c.said {
			w.hear(q, false)
		}
		if got := w.beyond(of, c.seconds, c.ratio); got != c.want {
			t.Errorf("%q, a plan of %d s and %s: %v (%+v)", c.said, c.seconds, c.ratio, got, w)
		}
	}
	var w RecastWish
	if w.hear("剪短一点", false); !w.beyond(Original{Name: "视频1"}, 0, "") {
		t.Error("nothing is known of the original, and it is still to be shorter")
	}
	if w.hear("时长8秒，横屏", false); w.beyond(Original{Name: "视频1"}, 8, "16:9") {
		t.Error("held against a length and a frame that are not known")
	}
}

// What a job says of the way: made as its card recommended, it is not asked for,
// and made in another by hand it is. The next work of the project begins with no
// more than that 复刻模式 is not wanted.
func TestTheWayOfAWorkAndOfTheNext(t *testing.T) {
	for _, c := range []struct {
		made, planned string
		offered       bool
	}{{RecastSwap, RecastSwap, true}, {RecastCreative, RecastSwap, false}, {RecastSwap, "", false}, {"", RecastSwap, true}, {"", "", true}} {
		w := RecastWish{Offered: true, Broke: true}
		if w.made(c.made, c.planned); w.Offered != c.offered || w.Broke {
			t.Errorf("made %q from a plan of %q: %+v", c.made, c.planned, w)
		}
	}
	names := map[string]string{"v": "视频1", "p": "图片1", "v2": "视频2", "p2": "图片2"}
	kept := AgentMemory{Wish: RecastWish{Other: true, Trims: true}} // made with a file that the project has not
	if kept.Observe(Job{ID: "x", Input: JobInput{Kind: "video", Prompt: "编辑@视频1", Assets: []string{"elsewhere"}}}, names); !kept.Wish.Other || kept.Wish.Trims {
		t.Errorf("a file from elsewhere: %+v", kept.Wish)
	}
	for next, other := range map[string]bool{"把@视频2的男主换成@图片2": true, "重新开始，把@视频2的男主换成@图片2": false} {
		var m AgentMemory
		m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "用编辑模式把@视频1的女主换成@图片1，剪短一点", Assets: []string{"v", "p"}}, Result: aSwap(m, "用编辑模式把@视频1的女主换成@图片1，剪短一点", "")}, names)
		if !m.Wish.Other || !m.Wish.Trims {
			t.Fatalf("%+v", m.Wish)
		}
		if now := m.ForTurn(JobInput{Kind: "chat", Purpose: "agent", Prompt: next, Assets: []string{"v2", "p2"}}, names); now.Wish.Other != other || now.Wish.Trims {
			t.Errorf("%q: %+v", next, now.Wish)
		}
	}
}
