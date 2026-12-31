package core

import (
	"strings"
	"testing"
)

// A swap is as its original is, unless the user wants another shape.
func TestASwapKeepsTheShapeOfItsOriginal(t *testing.T) {
	reply := func(ratio string) string {
		return "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": "参考@视频1。", "ratio": ratio, "editVideo": "@视频1", "faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]any{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	}
	of := func(frame float64) func(string) Original {
		return func(name string) Original { return Original{Name: name, Frame: frame, Seconds: 10} }
	}
	for _, c := range []struct {
		q, planned string
		frame      float64
		want       string
	}{
		{"把女主换成图片1", "16:9", 0.5625, "9:16"}, {"把女主换成图片1", "9:16", 1.7778, "16:9"}, {"把女主换成图片1", "9:16", 0.5625, "9:16"}, {"把女主换成图片1", "", 0.75, "3:4"}, {"把女主换成图片1", "9:16", 0.55, "9:16"},
		{"把女主换成图片1，改成横屏", "16:9", 0.5625, "16:9"}, {"把女主换成图片1，比例1:1", "1:1", 0.5625, "1:1"}, {"把女主换成图片1", "16:9", 0, "16:9"},
	} {
		if got := (AgentMemory{}).InItsFrame(c.q, reply(c.planned), of(c.frame)); !strings.Contains(got, `"ratio":"`+c.want+`"`) {
			t.Errorf("%s, planned %q, original %v: %s", c.q, c.planned, c.frame, got)
		}
	}
	// Asked for before, it holds; a plan that replaces nobody is as it is.
	m := AgentMemory{}
	m.Wish.hear("改成横屏", false)
	if got := m.InItsFrame("再自然一点", reply("16:9"), of(0.5625)); !strings.Contains(got, `"ratio":"16:9"`) {
		t.Error(got)
	}
	plain := "```plan\n{\"prompt\":\"镜头1：海边。\",\"ratio\":\"16:9\"}\n```"
	if got := m.InItsFrame("做一条", plain, of(0.5625)); got != plain {
		t.Error(got)
	}
}

// One that is to run longer than its original is told what fills the rest, where
// the user wants it so. The model alone does not make it longer.
func TestASwapRunsAsLongAsItsOriginal(t *testing.T) {
	const prompt = "参考@视频1复刻。\n【动作】替换后的人物接替原角色的动作。\n【重申】全片一致。"
	reply := func(seconds int, prompt string, shots ...any) string {
		return "```plan\n" + string(Data(map[string]any{"prompt": prompt, "duration": seconds, "shots": shots, "editVideo": "@视频1", "faceReplacement": map[string]any{"faces": []any{map[string]any{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	}
	of := func(string) Original { return Original{Name: "视频1", Seconds: 10.2, Frame: 0.5625} }
	m, slow := AgentMemory{}, "参考@视频1复刻。\n【动作】替换后的人物接替原角色的动作。"+slower+"\n【重申】全片一致。"
	told := m.InItsTime("把女主换成图片1，改成15秒", reply(15, prompt), of)
	if w := planWork(Job{ID: "a", Result: told}); w.Prompt != slow || w.Duration != 15 || m.InItsTime("改成15秒", told, of) != told {
		t.Error(w.Duration, w.Prompt)
	}
	if got := m.InItsTime("把女主换成图片1", reply(10, prompt), of); got != reply(10, prompt) {
		t.Error(got)
	}
	if w := planWork(Job{ID: "a", Result: m.InItsTime("改成10秒", reply(10, slow), of)}); w.Prompt != prompt {
		t.Error("shorter again:", w.Prompt)
	}
	// Nobody asked for 15 seconds.
	rows := []any{map[string]any{"time": "0-7秒", "scene": "她抬头"}, map[string]any{"time": "7-15秒", "scene": "她转身"}}
	if w := planWork(Job{ID: "a", Result: m.InItsTime("把女主换成图片1", reply(15, prompt, rows...), of)}); w.Duration != 11 || w.Prompt != prompt || len(w.Rows) != 2 || w.Rows[1].To != 11 {
		t.Error(w.Duration, w.Prompt, w.Rows)
	}
	// The model cut off the last half second.
	near := func(string) Original { return Original{Name: "视频1", Seconds: 12.6, Frame: 0.5625} }
	for said, want := range map[int]int{12: 13, 13: 13, 10: 10} {
		if w := planWork(Job{ID: "a", Result: m.InItsTime("把女主换成图片1", reply(said, prompt), near)}); w.Duration != want {
			t.Errorf("%d s of 12.6: %d, want %d", said, w.Duration, want)
		}
	}
	m.Wish.hear("改成15秒", false) // earlier in the talk
	if w := planWork(Job{ID: "a", Result: m.InItsTime("表情再自然一点", reply(15, prompt), of)}); w.Duration != 15 || w.Prompt != slow {
		t.Error(w.Duration, w.Prompt)
	}
}

// A script of the user's own takes its time, in quotes or not. Hair and a skirt are not the
// film, and a watermark is not where it will be seen.
func TestASwapHasTimeForTheUsersOwnScript(t *testing.T) {
	const script = "大家好我是这家店的老板今天介绍一下招牌菜，用的都是当天现买的新鲜食材，慢火炖足两个小时，汤浓肉烂入口即化，地址就在老街路口欢迎来尝一尝"
	card := func(q, notes string) MemoryWork {
		reply := "```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": "参考@视频1复刻。女主换成@图片1。", "duration": 30, "ratio": "9:16", "editVideo": "@视频1", "editNotes": notes,
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@图片1"}}}})) + "\n```"
		of := func(string) Original { return Original{Name: "视频1", Seconds: 12.4, Frame: 1.78} }
		return planWork(Job{ID: "a", Result: AgentMemory{}.InItsFrame(q, AgentMemory{}.InItsTime(q, PrepareAgentVideoPlan(reply, q, map[string]bool{"图片1": true, "视频1": true}), of), of)})
	}
	for _, lead := range []string{"口播：", "台词：", "旁白：", "说：", "台词改成：", "她说："} {
		for _, mark := range []string{"，", "。", " "} {
			if w := card("把视频里的女主换成图片1，"+lead+strings.ReplaceAll(script, "，", mark), "台词：“"+script+"”"); w.Duration != 30 {
				t.Errorf("%s with %q: %d s", lead, mark, w.Duration)
			}
		}
	}
	for q, want := range map[string]int{"": 13, "头发长一点": 13, "裙子太短了": 13, "视频长一点": 30, "时长太短了": 30} {
		if w := card("把视频里的女主换成图片1，"+q, ""); w.Duration != want {
			t.Errorf("%s: %d s", q, w.Duration)
		}
	}
	for q, want := range map[string]string{"": "16:9", "去掉抖音水印": "16:9", "要发抖音": "9:16", "全屏": "9:16", "竖着放": "9:16", "适合手机": "9:16"} {
		if w := card("把视频里的女主换成图片1，"+q, ""); w.Ratio != want {
			t.Errorf("%s: %s", q, w.Ratio)
		}
	}
}
