package core

import (
	"strings"
	"testing"
)

var oneSwap = map[string]bool{"视频1": true, "图片1": true}

// swapTold is the prompt of a swap after these messages, whose model noted nothing.
func swapTold(t *testing.T, messages ...string) string {
	t.Helper()
	m, prompt := AgentMemory{Files: map[string]string{"视频1": "v", "图片1": "p"}}, ""
	for _, q := range messages {
		got := m.PrepareVideoPlan("好的。\n```plan\n"+`{"kind":"video","duration":12,"prompt":"参考@视频1复刻，女主换成@图片1。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`+"\n```", q+editMark, oneSwap)
		m.Draft = planWork(Job{ID: "d", Result: got})
		if prompt = m.Draft.Prompt; prompt == "" {
			t.Fatalf("%s: %s", q, got)
		}
	}
	return prompt
}

const photosOutfit = "整套穿着和配饰"

func TestWhoseClothes(t *testing.T) {
	const swap = "把视频里的女主换成图片1，"
	for wish, want := range map[string]string{
		"衣服用我自己的衣服": photosOutfit, "衣服就用我穿的这身衣服": photosOutfit, "穿得像本人": photosOutfit, "服装要像我本人": photosOutfit, "不用重新设计服装": photosOutfit,
		"穿运动鞋": "其余穿着", "穿休闲裤": "其余穿着", "穿春季外套": "其余穿着", "穿双居家拖鞋": "其余穿着",
		"打扮跟原来一样": "保留原片服装", "造型不变": "保留原片服装", "穿得跟原视频一样": "保留原片服装", "衣服用视频里的服装": "保留原片服装", "衣服按视频里的角色来": "保留原片服装",
		"穿得正式一点": "穿得正式一点", "穿得像个老板": "穿得像个老板", "穿便装就行": "穿便装就行",
	} {
		got := swapTold(t, swap+wish)
		if !strings.Contains(got, want) || want != photosOutfit && strings.Contains(got, photosOutfit) {
			t.Errorf("%s: no %s in %s", wish, want, got)
		}
	}
	// What only keeps or praises a look takes nothing away.
	for _, q := range []string{"造型要保持", "打扮就这样", "造型是对的", "穿得漂亮"} {
		if got := swapTold(t, swap+"衣服换成红色连衣裙", q); !strings.Contains(got, "红色连衣裙") {
			t.Errorf("%s: %s", q, got)
		}
	}
	if got := swapTold(t, swap+"衣服不变", "打扮不要变"); !strings.Contains(got, "保留原片服装") {
		t.Error(got)
	}
}

func TestAChangeOfMindEndsTheEarlierWish(t *testing.T) {
	for _, c := range [][2]string{{"色调偏冷", "不要冷色调"}, {"色调偏冷", "色调暖一点"}, {"要真实一点", "不要那么真实"}, {"要搞笑一点", "要严肃一点"}, {"穿得正式一点", "不要那么正式"}, {"光线柔和", "光线硬一点"}, {"要高级一点", "要接地气一点"}} {
		if got := swapTold(t, "把视频里的女主换成图片1，"+c[0], c[1]); strings.Contains(strings.ReplaceAll(got, c[1], ""), c[0]) || !strings.Contains(got, c[1]) {
			t.Errorf("%s, then %s: %s", c[0], c[1], got)
		}
	}
	for _, c := range [][2]string{{"要真实一点", "再搞笑一点"}, {"光线柔和一点", "光线亮一点"}, {"色调偏冷", "色彩鲜艳一点"}, {"背景色调偏蓝", "衣服色彩亮一点"}, {"光线柔和", "灯光不要太暗"}} {
		if got := swapTold(t, "把视频里的女主换成图片1，"+c[0], c[1]); !strings.Contains(got, c[0]) || !strings.Contains(got, strings.TrimPrefix(c[1], "再")) {
			t.Errorf("%s, then %s: two wishes that go together: %s", c[0], c[1], got)
		}
	}
	// 造型不变 is of the plan at hand, unless the original is named.
	for _, c := range [][2]string{{"衣服换成红色连衣裙", "造型不变，背景换成海边"}, {"头发扎成马尾", "人物造型不要变，背景换成海边"}} {
		if got := swapTold(t, "把视频里的女主换成图片1，"+c[0], c[1]); !strings.Contains(got, c[0]) || strings.Contains(got, "保留原片") || !strings.Contains(got, "背景换成海边") {
			t.Errorf("%s, then %s: %s", c[0], c[1], got)
		}
	}
}

// What is wrong with the last video is no order, nor is a word of an ad.
func TestAComplaintIsNoOrder(t *testing.T) {
	const swap = "把视频里的女主换成图片1"
	for _, q := range []string{"视频还是不流畅", "动作不连贯", "皮肤不细腻", "画质不清楚", "衔接不流畅", "光线不均匀", "画面太暗了", "美颜过度", "光线暗"} {
		if got := swapTold(t, swap, q); strings.Contains(got, q) {
			t.Errorf("%s: %s", q, got)
		}
	}
	for _, q := range []string{"画面要流畅", "不要卡顿", "皮肤不要磨皮", "光线柔和"} {
		if got := swapTold(t, swap+"，"+q); !strings.Contains(got, q) {
			t.Errorf("%s is lost: %s", q, got)
		}
	}
	const ad = "姐妹们，换季皮肤干，毛孔粗大，磨皮都救不了，试试这个，质感高级"
	for _, q := range []string{swap + "，口播：" + ad, swap + "，口播“" + ad + "”", swap + "，口播文案换成：" + ad, ad + "\n" + swap + "，口播上面这段", swap + "，旁白是" + ad, swap + "\n口播：\n" + ad} {
		for _, row := range strings.Split(swapTold(t, q), "\n") {
			if strings.HasPrefix(row, "【修改】") && containsAny(row, "毛孔粗大", "质感高级") {
				t.Errorf("%s: %s", q, row)
			}
		}
	}
}

// "图片1是女生" tells who the photo shows, not whom to look for in the video.
func TestThePhotosNameIsNotTheTargets(t *testing.T) {
	plan := func(role string) string {
		return "```plan\n" + `{"kind":"video","duration":12,"prompt":"参考@视频1复刻。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"` + role + `","image":"@图片1"}]}}` + "\n```"
	}
	for q, role := range map[string]string{"图片1是老板娘，把视频里穿红衣服的女人换成她": "穿红衣服的女人", "图片1是女生，替换视频里的人": "灰西装男士", "图片1是老板，替换视频里的人物": "灰西装男士"} {
		got := planWork(Job{ID: "d", Result: PrepareAgentVideoPlan(plan(role), q+editMark, oneSwap)}).Prompt
		if !strings.Contains(got, "@视频1中的"+role+"主体替换为@图片1") {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// A line asked for in other words than "台词" is not taken for a mark in the picture.
func TestALineAskedForWithoutTheWord(t *testing.T) {
	for wish, line := range map[string]string{"给观众拜个年": "祝大家新年快乐", "结尾引导关注": "喜欢就点个关注", "介绍一下我们店": "我们家做烤鸭三十年", "在门口吆喝两句": "现烤的鸭子，出炉咯"} {
		reply := "```plan\n" + `{"kind":"video","duration":12,"prompt":"参考@视频1复刻，女主换成@图片1。","editVideo":"@视频1","editNotes":"台词：“` + line + `”","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
		if got := PrepareAgentVideoPlan(reply, "把视频里的女主换成图片1，"+wish+editMark, oneSwap); !strings.Contains(got, line) {
			t.Errorf("%s: %s", wish, got)
		}
	}
}

// Longer in words, or by a script that needs the time, a swap is not cut to its original.
func TestALongerSwapIsLeftLong(t *testing.T) {
	reply := func(seconds int, prompt, ratio string) string {
		return "```plan\n" + string(Data(map[string]any{"prompt": prompt, "duration": seconds, "ratio": ratio, "editVideo": "@视频1", "faceReplacement": map[string]any{"faces": []any{map[string]any{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	}
	of := func(string) Original { return Original{Name: "视频1", Seconds: 12.4, Frame: 1.7778} }
	const plain = "参考@视频1复刻。\n【动作】替换后的人物接替原角色的动作。"
	script := plain + "\n【声音】女主说：“" + strings.Repeat("我们家做红肠三十年，肉都是当天现切的，", 9) + "”。"
	seconds := func(m AgentMemory, q string, planned int, prompt string) int {
		return planWork(Job{ID: "a", Result: m.InItsTime(q, reply(planned, prompt, "16:9"), of)}).Duration
	}
	for q, want := range map[string]int{"加长一点": 20, "时长翻倍": 20, "时间太短了": 20, "女主换成图片1": 13} {
		if got := seconds(AgentMemory{}, q, 20, plain); got != want {
			t.Errorf("%s: %d s, want %d", q, got, want)
		}
	}
	if got := seconds(AgentMemory{}, "女主换成图片1，口播用我的稿子", 45, script); got != 45 {
		t.Errorf("a long script in %d s", got)
	}
	seen := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Edit: "视频1", Duration: 20, Prompt: plain + slower}}
	if got := seconds(seen, "背景换成海边", 20, plain); got != 20 {
		t.Errorf("a longer one that was asked for is cut to %d s", got)
	}
	if seen.Draft.Prompt = plain; seconds(seen, "剪短点", 20, plain) != 13 {
		t.Error("one that a model alone made longer stays so")
	}
	for q, want := range map[string]string{"女主换成图片1，发抖音用": "9:16", "女主换成图片1，手机全屏": "9:16", "女主换成图片1": "16:9"} {
		if got := (AgentMemory{}).InItsFrame(q, reply(12, plain, "9:16"), of); !strings.Contains(got, `"ratio":"`+want+`"`) {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// A picture asked for by its number, though sent before, is told of when it is left out.
func TestAPictureNamedAndLeftOut(t *testing.T) {
	m := AgentMemory{Files: map[string]string{"图片1": "a", "图片2": "b"}}
	reply := "好的。\n\n```plan\n" + `{"kind":"video","duration":12,"prompt":"产品外观以@图片1为准。\n镜头1：女主拿起产品。","shots":[]}` + "\n```"
	if got := m.SayUnused(reply, "产品用@图片1和@图片2"); !strings.Contains(got, "你说要用的图片2没有写进方案") {
		t.Error(got)
	}
	for _, q := range []string{"产品用@图片1", "不要@图片2了", "图片2里那个人是谁？", "节奏快一点"} {
		if got := m.SayUnused(reply, q); got != reply {
			t.Errorf("%s: %s", q, got)
		}
	}
}
