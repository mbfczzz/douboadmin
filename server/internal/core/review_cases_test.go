package core

import (
	"slices"
	"strings"
	"testing"
)

func TestOrdinaryWishesDoNotLeaveTheDrama(t *testing.T) {
	m, names := dramaOf(t)
	turn := func(q string, files ...string) AgentMemory {
		return m.ForTurn(JobInput{Kind: "chat", Purpose: "agent", Prompt: AsGiven(q), Assets: files, AgentTurn: &AgentTurn{Film: true}}, names)
	}
	lines := "\n男：你怎么来了？\n女：我来找你说清楚。\n以上是台词，生成一个完整视频"
	for _, q := range []string{"不要混入其他音乐", "不要把其他人混进来", "人物不要跟前面的搞混了", "每一段都是独立的视频，方便我单独发", "台词不要串到其他人身上", "画面里不要掺其他字幕", "不要和之前的衣服搞混",
		"接着拍下一段，不要和其他视频混了", "接着拍，不要跟别的视频混在一起"} {
		if turn(q).Aside() {
			t.Errorf("%q leaves the drama", q)
		}
	}
	for _, q := range []string{"场景用这张图" + lines, "女主换这件衣服" + lines, "还是这两个人，场景换这张图" + lines, "情节连贯，人物一致，场景用图片里的" + lines} {
		if turn(q, "p2").Aside() {
			t.Errorf("%q leaves the drama", q)
		}
	}
	m = turn("这是独立的新视频，不要和其他视频混合")
	if !m.Aside() {
		t.Fatal("it stays in the drama")
	}
	for _, q := range []string{"回到短剧，不要和其他视频混了", "接着拍，不要扯其他的", "继续拍加班之夜，不要和别的视频搞混"} {
		if turn(q).Aside() {
			t.Errorf("%q does not go back to the drama", q)
		}
	}
	for _, q := range []string{"不要跟其他的弄混了", "不要扯其他", "别扯到上一个视频里"} {
		if !m.keptApart(q) {
			t.Errorf("%q", q)
		}
	}
}

func TestWhatIsMissedIsNotRefused(t *testing.T) {
	for _, q := range []string{"怎么没有手机", "她手里没有手机", "没有手机，加上", "为什么没有狗？", "图里没有包，加一个包", "有没有车", "别删掉那只猫", "不是不要狗", "颜色特别花", "主人伸手拦：哎哎哎，哪来的猫，出去！", "旁白：别用手机，看看窗外", "我没有照片，帮我生成一个美女跳舞视频"} {
		if got := thingsOff(q); len(got) > 0 {
			t.Errorf("%q: %q", q, got)
		}
	}
	for thing, texts := range map[string][2]string{
		"花":  {"同一间花店门口", "桌上放一束花"},
		"车":  {"停车场里", "门口停一辆车"},
		"酒":  {"酒店大堂", "他端着一杯酒"},
		"包":  {"人物包括两位", "她拿着包"},
		"信":  {"神情自信", "手里一封信"},
		"手机": {"手机店里", "全程拿着手机"},
		"卡":  {"卡其色外套", "只用一张银行卡"},
	} {
		if hasThing(texts[0], []string{thing}) || !hasThing(texts[1], []string{thing}) {
			t.Errorf("%s: %q", thing, texts)
		}
	}
	if got := withoutThings("【约束】手里拿一束花；不加字幕；人物长相不变。", []string{"花"}); !strings.HasPrefix(got, "【约束】不加字幕") {
		t.Error(got)
	}
	if got := withoutThings("【约束】手里拿一束花。", []string{"花"}); got != "" {
		t.Error(got)
	}
}

func TestPressingAndShotsAreNoLength(t *testing.T) {
	for q, want := range map[string]int{"开机键长按5秒，这个要拍出来": 30, "每个穴位用拇指按10秒": 30, "按5秒一个镜头来做": 30, "按3秒一张图": 30, "不按15秒了": 30, "按15秒来": 15, "每个视频按15秒生成": 15} {
		s := MemorySpec{Duration: 30}
		if s.adjust(q); s.Duration != want {
			t.Errorf("%q: %d, want %d", q, s.Duration, want)
		}
	}
	m := AgentMemory{Timed: true, Settings: MemorySpec{Duration: 30}, Brief: "用图片做一个女孩在海边跑步的视频，30秒", Draft: MemoryWork{JobID: "a", Kind: "video", Title: "海边奔跑", Duration: 30, Prompt: "镜头1：女孩在海边跑步。镜头2：女孩停下来看海。"}}
	if m.updateRules("把女孩在海边跑步的视频生成出来"); m.Settings.Duration != 30 {
		t.Error("the whole of it was asked for", m.Settings)
	}
}

func TestGoingBackToTheLastScript(t *testing.T) {
	names := map[string]string{"p1": "图片1", "p2": "图片2"}
	m := AgentMemory{}
	m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Prompt: oldScript, Assets: []string{"p1"}}, Result: "好。\n```plan\n" + `{"kind":"video","duration":15,"prompt":"@图片1 男开口说：“你怎么又加班？”女开口说：“因为项目明天就要交。”"}` + "\n```"}, names)
	for _, q := range []string{"同样的风格，" + newLines, "台词我重写了一版，" + newLines} {
		if m.newScript(JobInput{Kind: "chat", Prompt: AsGiven(q), Assets: []string{"p2"}}, names) {
			t.Errorf("%q", q)
		}
	}
	if !slices.Equal(thingsOff("没有手机，没有卡"), []string{"手机", "卡"}) {
		t.Error("two of them are refused")
	}
}
