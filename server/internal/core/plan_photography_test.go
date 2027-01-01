package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func composed(t *testing.T, request, prompt string, extra map[string]any) (string, map[string]any) {
	t.Helper()
	fields := map[string]any{"kind": "video", "duration": 15, "prompt": prompt}
	for k, v := range extra {
		fields[k] = v
	}
	in := JobInput{Kind: "chat", Prompt: request}
	direct := func(v string) string { return AgentMemory{}.DesignPlan(v, in, nil, nil) }
	draft := direct(timedReply(fields))
	got := WithTimes(draft, nil)
	if WithTimes(direct(WithoutTimes(got)), nil) != got {
		t.Fatal("an earlier response changes every time it is read", got)
	}
	plain, _ := promptOf(t, got)
	if !slices.Equal(AgentReferencedNames(prompt, ""), AgentReferencedNames(plain, "")) {
		t.Fatal("changed reference bindings", plain)
	}
	return promptOf(t, got)
}

func TestBookSceneKeepsSpeechAndMechanicalContinuity(t *testing.T) {
	const q = "做一个15秒的绘本推荐，图片1是店员，图片2是绘本，不要加字幕"
	const line = "你发现哪一页的雨停了吗？"
	const prompt = "【约束】@图片1为店员形象，@图片2为绘本。\n镜头1、人物抬起头，开口问：“" + line + "”\n镜头2、镜头从桌面缓慢推近，店员扶正书的封面。\n镜头3、固定近景，店员翻开绘本，食指沿目录往下滑，镜头跟到食指停住的位置。\n镜头4、店员合上书。"
	got, fields := composed(t, q, prompt, nil)
	for _, word := range []string{"【光线】", "【色彩】", "【运镜】", "纸边", "书名", "镜头3固定", "焦点跟到食指", "@图片2", "镜头1（00—", "15秒）"} {
		if !strings.Contains(got, word) {
			t.Errorf("missing %q in %s", word, got)
		}
	}
	if strings.Count(got, line) != 1 || containsAny(got, "镜头跟到", "【衔接】", "@图片3", "@音频", "@视频", "书的背面") {
		t.Fatal(got)
	}
	var plan facePlan
	if json.Unmarshal(Data(fields), &plan) != nil || len(plan.Shots) != 4 || plan.Shots[0].Line != line || plan.Shots[0].Scene == "" {
		t.Fatal(fields["shots"])
	}
	if widths := shotWidths(plan, 15); widths == nil || widths[0] <= widths[3] {
		t.Fatal("spoken line did not get more room", widths)
	}
}

func TestVisualFallbackIsDifferentForDifferentSubjects(t *testing.T) {
	for _, tc := range []struct {
		q, p, want, not string
	}{
		{"橙子带货视频", "拇指掰开橙子，果肉里的汁液透亮。", "果肉", "书名"},
		{"让店员在夜市举杯祝大家新年快乐", "门边挂着灯笼，女店员面向镜头说：“新年好！”手指扶住杯沿。", "眼窝", "液体"},
		{"做一部两人短剧", "两人面对面坐下，先是男生低头，后来两人对视。", "视线", "喷头"},
		{"耳机广告", "耳机在转台上缓慢旋转，金属边缘逐渐转到正面。", "暗反射", "顺势缓推"},
		{"给一个客房拍探店视频", "镜头从客房入口拍进去，门框露出一角。", "纵深", "食物"},
		{"用漫画分格拍追逐", "漫画分格里人物跑过街道，保留原画线条。", "原画", "肤色"},
		{"雾雨中的夜晚", "雨滴敲打水洼，脚步踏过积水。", "水面反光", "商标"},
		{"拍一次透明瓶喷雾", "一只手按下喷头，雾滴从玻璃瓶口喷出。", "反射", "书名"},
	} {
		got, _ := composed(t, tc.q, tc.p, map[string]any{"light": "柔和自然", "color": "电影感", "camera": "运镜流畅"})
		if !strings.Contains(got, tc.want) || containsAny(got, tc.not, "【运镜】运镜流畅", "【色彩】电影感", "【光线】柔和自然", "【衔接】") ||
			!strings.Contains(got, "【光线】") || !strings.Contains(got, "【运镜】") {
			t.Error(tc.q, got)
		}
	}
}

func TestPhotographyDoesNotRewriteUnavailableOrUserOwnedShots(t *testing.T) {
	const p = "镜头1：女生走到窗前，推开窗户。\n镜头2：她抬眼看向远处。"
	for _, extra := range []map[string]any{
		{"kind": "image"}, {"editVideo": "@视频1"}, {"editMode": true}, {"editPrompt": "编辑@视频1。"},
		{"faceReplacement": map[string]any{"videoMode": "motion"}}, {"part": 2}, {"film": map[string]any{"title": "系列"}},
		{"prompt": "沿用@视频1的动作。" + p}, {"folded": true}, {"duration": 0},
	} {
		fields := map[string]any{"kind": "video", "prompt": p, "duration": 10}
		for k, v := range extra {
			fields[k] = v
		}
		raw := timedReply(fields)
		if got := (AgentMemory{}).DesignPlan(raw, JobInput{Prompt: "拍一条短片"}, nil, nil); got != raw {
			t.Error(extra, got)
		}
	}
	for _, q := range []string{"原样使用这段提示词", "只改台词，其他不变", "只改时长，其他不改"} {
		raw := timedReply(map[string]any{"kind": "video", "prompt": p, "duration": 10})
		if got := (AgentMemory{}).DesignPlan(raw, JobInput{Prompt: q}, nil, nil); got != raw {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"一镜到底", "我不要分镜", "0-4秒走近\n4-10秒凝视"} {
		_, fields := composed(t, q, p, nil)
		if _, ok := fields["shots"]; ok {
			t.Error(q, fields)
		}
	}
}

func TestVisualPassPreservesGoodRowsAndLengthLimits(t *testing.T) {
	const p = "镜头1：女店员走过书架。\n镜头2：她打开一本书。"
	fields := map[string]any{"kind": "video", "prompt": p, "duration": 10, "shots": shotsAt("0-4秒", "4-10秒"),
		"light": "窄窗的冷光停在前额，鼻影落在右边。", "camera": "镜头1平视固定；镜头2从书脊缓慢推向页边。", "color": "米白纸面衬深蓝袖口。"}
	raw := timedReply(fields)
	got := (AgentMemory{}).DesignPlan(raw, JobInput{Prompt: "帮我拍一条有关书店的视频"}, nil, nil)
	if got != raw {
		t.Fatal(got)
	}
	if text, _ := promptOf(t, WithTimes(got, func(int) int { return len([]rune(p)) })); text != p {
		t.Fatal(text)
	}
	for n := 2; n <= shownShots; n++ {
		weights := make([]int, n)
		for k := range weights {
			weights[k] = k + 3
		}
		for s := n; s <= MaxVideoSeconds; s++ {
			widths := beatLengths(weights, s)
			total := 0
			for _, w := range widths {
				total += w
			}
			if slices.Min(widths) < 1 || total != s {
				t.Fatalf("%v vs %d", widths, s)
			}
		}
	}
}

func TestOnlyEmptyZeroTimeLeadCanBeRemoved(t *testing.T) {
	const p = "镜头1、女孩走到窗前。\n镜头2、她推开窗户。"
	rows := []map[string]any{
		{"time": "0-0秒", "line": "", "scene": "", "asset": ""},
		{"time": "0-4秒", "scene": "女孩走向窗户。", "custom": "keep"},
		{"time": "4-15秒", "scene": "她推开窗户。"},
	}
	const q = "拍一条15秒的生活短片"
	got, fields := composed(t, q, p, map[string]any{"shots": rows})
	if !strings.Contains(got, "镜头1（00—04秒）") || !strings.Contains(got, "镜头2（04—15秒）") ||
		!strings.Contains(string(Data(fields["shots"])), "keep") || strings.Contains(string(Data(fields["shots"])), "0-0秒") {
		t.Error(got, fields["shots"])
	}
	// WithTimes has its own long-standing repair for a *real* shot with
	// no duration. Check both the unaltered rows going into that repair
	// and equivalence to the original timing behaviour afterwards.
	unchanged := func(name string) {
		t.Helper()
		before := timedReply(map[string]any{"kind": "video", "duration": 15, "prompt": p, "shots": rows})
		after := (AgentMemory{}).DesignPlan(before, JobInput{Prompt: q}, nil, nil)
		preview := func(reply string) string {
			_, card := promptOf(t, reply)
			return string(Data(card["shots"]))
		}
		if preview(after) != preview(before) || preview(WithTimes(after, nil)) != preview(WithTimes(before, nil)) {
			t.Error(name, preview(before), preview(after))
		}
	}
	for k, v := range map[string]string{"line": "开场白", "scene": "片头", "time": "0-1秒", "onCamera": "女主", "asset": "图片1", "unknown": "keep"} {
		rows[0] = map[string]any{"time": "0-0秒"}
		rows[0][k] = v
		unchanged(k)
	}
	rows[0] = map[string]any{"time": "0-0秒"}
	rows[1]["time"] = "1-4秒"
	unchanged("incomplete timeline")
}
