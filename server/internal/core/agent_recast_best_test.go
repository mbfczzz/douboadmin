package core

import (
	"fmt"
	"strings"
	"testing"
)

var swapCards = []RecastModel{{Name: "原片复刻", Ways: []string{RecastSwap, RecastMotion}, From: 4, To: 30, Fits: true, Videos: []string{"视频1"}},
	{Name: "原片复刻 创意改写", Ways: []string{RecastCreative}, From: 4, To: 30, Fits: true, Videos: []string{"视频1", "视频2"}}}

// aSwap is the checked reply of a turn that replaces somebody in 视频1, whose
// plan came with these further directions of the model's.
func aSwap(m AgentMemory, q, notes string, cast ...faceReference) string {
	if len(cast) == 0 {
		cast = []faceReference{{"女主", "@图片1"}}
	}
	plan := map[string]any{"kind": "video", "prompt": "参考@视频1，女主转身微笑。", "editVideo": "@视频1", "editNotes": notes, "faceReplacement": faceReplacement{"motion", cast}}
	have := map[string]bool{"视频1": true, "视频2": true, "图片1": true, "图片2": true, "图片3": true}
	return m.PrepareVideoPlan("```plan\n"+string(Data(plan))+"\n```", q+editMark, have)
}

// A plan that only puts somebody else into the original is best made in
// 复刻模式 whatever words ask for it, and whatever the model says of the rest.
func TestAPlainSwapIsAlwaysBestInRecast(t *testing.T) {
	m, of := AgentMemory{}.OnRecasts(swapCards), Original{"视频1", 12, 9.0 / 16}
	two := []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}
	for _, c := range []struct {
		q, notes string
		cast     []faceReference
	}{
		{"把视频1的女主换成@图片1", "", nil},
		{"人物换成我发的照片，真人出镜，画面内容背景都按视频内，不要穿帮", "保留原片居家场景、固定机位、口播台词、底部白色字幕和钢琴背景音乐", nil},
		{"女主换成@图片1，男主换成@图片2", "保留固定机位；保留动作节奏；保留音效", two},
		{"复刻视频脚本，把女主换成@图片1，其他的不变，队形不变", "其他学员、队形、动作和背景音乐不变", nil},
		{"只换脸，衣服不换", "", nil}, // the original's clothes stay: still nobody but her
		{"把女主换成@图片1，衣服和发型保留原片的", "保留原片服装和发型", nil},
		{"女主换成@图片1，衣服也换成@图片1的", "", nil},
		{"女主换成@图片1", "口型同步，表情自然，人物清晰不变形，真人实拍质感", nil},
		{"女主换成@图片1，男主也换掉", "", two}, // he has one
		{"女主换成@图片1，衣服也换掉", "", nil},
		{"女主换成@图片1，头发也要换", "", nil},
		{"换成480p", "", nil},
		{"编辑原片，把女主换成@图片1", "", nil},
		{"把女主换成@图片1，做成竖屏", "", nil}, // as it is
		{"把女主换成@图片1，时长12秒", "", nil},
		{"用编辑模式没换成功，再来一版", "", nil},
		{"女主换成我自己生成的图片", "", nil},
		{"女主换成@图片1，不要剪掉内容，跟原片一样长", "", nil},
		{"女主换成@图片1，不要加字幕", "", nil}, // of those that are there it says nothing
		{"女主换成@图片1，别额外加字幕", "", nil},
	} {
		if reply := aSwap(m, c.q, c.notes, c.cast...); !m.RecastBest(c.q, reply, of) {
			t.Errorf("%q, %q: %s", c.q, c.notes, reply)
		}
	}
}

// With anything else to change, or where 复刻模式 cannot do it, it is not.
func TestWhatElseASwapAsksFor(t *testing.T) {
	m, of := AgentMemory{}.OnRecasts(swapCards), Original{"视频1", 20, 9.0 / 16}
	two := []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}
	for _, c := range []struct {
		q, notes string
		cast     []faceReference
	}{
		{"女主换成@图片1，背景换成海边", "背景换成海边", nil},
		{"女主换成@图片1，穿@图片3的衣服", "女主穿@图片3的衣服", nil},
		{"女主换成@图片1，穿红色连衣裙", "女主换上红色连衣裙", nil},
		{"女主换成@图片1，头发改成短发", "女主头发改成短发", nil},
		{"女主换成@图片1，手里的杯子换成@图片3", "手里的杯子换成@图片3", nil},
		{"女主换成@图片1，去掉字幕", "", nil},
		{"女主换成@图片1，不要加字幕，原来的字幕也去掉", "", nil},
		{"女主换成@图片1，台词改成：大家好，欢迎光临", "", nil},
		{"女主换成@图片1，台词“大家好，欢迎光临”", "", nil},
		{"女主换成@图片1，去掉原声", "", nil}, // only 参考模式 can
		{"女主换成@图片1，静音", "", nil},
		{"女主换成@图片1，配乐换成轻快的", "配乐换成轻快的", nil},
		{"女主换成@图片1，笑得更开心一点", "女主笑得更开心", nil},
		{"女主换成@图片1，其他人物自己生成", "", nil}, // 复刻模式 keeps the others as they are
		{"女主换成@图片1，男主你们随意选", "", nil},
		{"女主换成@图片1，服务员也换掉", "", nil}, // no photo for whom the plan leaves as they are
		{"女主换成@图片1，男主也换掉", "", nil},
		{"女主换成@图片1，老板也要换", "", nil},
		{"女主换成@图片1，剪到10秒", "", nil},
		{"女主换成@图片1，剪短一点", "", nil},
		{"女主换成@图片1，去掉片尾", "", nil},
		{"女主换成@图片1，只要前半段", "", nil},
		{"女主换成@图片1，做成横屏", "", nil},
		{"用编辑模式把女主换成@图片1", "", nil},
		{"不用复刻模式，女主换成@图片1", "", nil},
		{"复刻模式太慢了，还是用编辑模式", "", nil},
		{"女主换成@图片1，男主换成@图片2，两人站位互换", "两人站位互换", two},
	} {
		if reply := aSwap(m, c.q, c.notes, c.cast...); !strings.Contains(reply, `"editMode":true`) && !strings.Contains(reply, "```plan") {
			t.Errorf("%q makes no plan: %s", c.q, reply)
		} else if m.RecastBest(c.q, reply, of) {
			t.Errorf("%q, %q: %s", c.q, c.notes, reply)
		}
	}
	q := "把女主换成@图片1"
	plain := aSwap(m, q, "")
	if !m.RecastBest(q, plain, of) {
		t.Fatal(plain)
	}
	begun := m
	begun.updateRules("女主换成@图片1，男主你们自己生成")
	long := strings.Replace(plain, "【重申】", "【重申】"+strings.Repeat("每次出镜都一致。", 300), 2)
	other := m
	other.Wish.Other = true
	for name, best := range map[string]bool{
		"no such model":            AgentMemory{}.RecastBest(q, plain, of),
		"not of this video":        m.RecastBest(q, plain, Original{"视频2", 20, 1}),
		"none takes this video":    AgentMemory{}.OnRecasts([]RecastModel{{Ways: []string{RecastSwap}, Fits: true, Videos: []string{"视频2"}}}).RecastBest(q, plain, of),
		"none replaces anybody":    AgentMemory{}.OnRecasts(swapCards[1:]).RecastBest(q, plain, of),
		"others anew, said before": begun.RecastBest(q, plain, of),
		"another way, said before": other.RecastBest(q, plain, of),
		"longer than it takes":     m.RecastBest(q, long, of),
		"no editing":               m.RecastBest(q, strings.Replace(plain, `"editMode":true`, `"editMode":false`, 1), of),
		"asked for already":        m.RecastBest(q, strings.Replace(plain, `"editMode":true`, `"editMode":true,"recast":"object_swap"`, 1), of),
		"no plan":                  m.RecastBest(q, "好的。", of),
	} {
		if best {
			t.Error(name)
		}
	}
	if other.Wish.Other = true; !other.RecastTakes("用复刻模式重试", "视频1") {
		t.Error("named again, it is taken")
	}
}

// A question whether somebody can be replaced is answered with 复刻模式 in
// mind; one of a thing, the place or the clothes as before.
func TestWhomAQuestionIsOf(t *testing.T) {
	for q, want := range map[string]bool{
		"分析一下@视频2，能不能把女主换成@图片2？": true, "视频里的人适合换成我吗？": true, "女主能换成图片1里的人吗": true, "这个视频可以换脸吗": true, "能不能只换脸": true, "人物能替换吗": true,
		"里面的人可以换成我的照片吗": true, "把视频里的老板换成我行不行": true, "这个能换人吗": true, "能把跳舞的小姐姐换掉吗": true,
		"能不能把杯子换成@图片1？": false, "背景可以换成海边吗": false, "衣服能换吗": false, "能不能把产品换成我的产品": false, "字幕可以去掉吗": false, "可以换成别的音乐吗": false,
		"女主的衣服能换成红色吗": false, "男主的声音能换吗": false,
	} {
		if SwapsSomebody(q) != want {
			t.Errorf("%q is of a person: %v", q, !want)
		}
	}
}

// Recommended is not asked for: the next plan is judged anew, while one that
// was asked for goes on that way. A way that was named holds until 复刻模式 is.
func TestARecommendedWayIsNotAskedFor(t *testing.T) {
	names := map[string]string{"v": "视频1", "p": "图片1"}
	n := 0
	turn := func(m *AgentMemory, q string, advised bool) {
		n++
		reply := aSwap(m.OnRecasts(swapCards), q, "")
		if advised {
			reply = WithPrefer(reply, RecastWay)
			if !strings.Contains(reply, `"prefer":"recast"`) || !strings.Contains(reply, `"recast":"object_swap"`) {
				t.Fatal(reply)
			}
		}
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: q}
		if m.Active().JobID == "" { // what comes later is of the same work
			in.Assets = []string{"v", "p"}
		}
		m.Observe(Job{ID: fmt.Sprint("c", n), Result: reply, Input: in}, names)
	}
	made := func(m *AgentMemory) { // as the card sends it
		n++
		m.Observe(Job{ID: fmt.Sprint("v", n), Input: JobInput{Kind: "video", Mode: VideoEdit, RecastMode: RecastSwap, Prompt: m.Active().Prompt, Assets: []string{"v", "p"}}}, names)
	}
	var advised, asked AgentMemory
	turn(&advised, "把@视频1的女主换成@图片1", true)
	turn(&asked, "用复刻模式把@视频1的女主换成@图片1", false)
	for range 2 { // of the plan, then of the work made from it
		for q, way := range map[string]string{"换成480p": RecastSwap, "背景换成海边": RecastSwap, "用复刻模式重新出方案": RecastSwap} {
			if got := asked.OnRecasts(swapCards).Recast(q); got != way {
				t.Errorf("asked for, then %q: %q", q, got)
			}
		}
		now := advised.OnRecasts(swapCards)
		if now.Active().Recast != RecastSwap || now.Recast("换成480p") != "" || now.Recast("背景换成海边") != "" || now.Recast("用复刻模式重新出方案") != RecastSwap || !now.OnlySwapped(Original{"视频1", 12, 0}) {
			t.Errorf("recommended: %+v", now.Active())
		}
		made(&advised)
		made(&asked)
	}
	var m AgentMemory
	turn(&m, "用编辑模式把@视频1的女主换成@图片1", false)
	if turn(&m, "重新出方案", false); !m.Wish.Other || m.OnRecasts(swapCards).RecastTakes("换成480p", "视频1") {
		t.Error("编辑模式 is forgotten")
	}
	if turn(&m, "用复刻模式重新出方案", false); m.Wish.Other {
		t.Error("复刻模式 is not heard")
	}
}
