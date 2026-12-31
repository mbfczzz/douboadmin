package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const finalPitch = "大家好，来看看我们刚出炉的桂花莲子酥吧！"

func timedPitch(line string) string {
	shots := []map[string]any{
		{"time": "0-4秒", "line": "一口下去，满嘴香。", "scene": "打开锅盖", "asset": "@图片1"},
		{"time": "4-8秒", "line": "刚出炉的。", "scene": "抬起盘子", "onCamera": "老板"},
		{"time": "8-10秒", "line": line, "scene": "看向镜头", "onCamera": "老板"},
	}
	return filmReply(map[string]any{"kind": "video", "duration": 10, "shots": shots,
		"prompt": "镜头1（0-4秒）：@图片1的老板说：“一口下去，满嘴香。”\n镜头2（4-8秒）：老板说：“刚出炉的。”\n镜头3（8-10秒）：老板说：“" + line + "”"})
}

func TestMoveTimeBeforeShorteningAUsersLine(t *testing.T) {
	raw := timedPitch(finalPitch)
	m := AgentMemory{}
	got := m.PacePlan(raw, JobInput{Prompt: "全程照着我写的台词拍：" + finalPitch})
	p, _, _ := lastFilmPlan(got)
	if p.Shots[2].Time == "8-10秒" || p.Shots[2].Line != finalPitch || !strings.Contains(p.Prompt, finalPitch) || !strings.Contains(p.Prompt, p.Shots[2].Time) || !strings.Contains(got, `"onCamera":"老板"`) || memoryTimeline(p) != 10 || planSeconds(p) != 10 {
		t.Fatal(got)
	}
	for _, q := range []string{"镜头3固定在8-10秒", "每个分镜时间不变", "按时间轴不变", "0-4秒第一句，4-8秒第二句，8-10秒第三句", "一镜到底"} {
		if after := m.PacePlan(raw, JobInput{Prompt: q}); after != raw {
			t.Errorf("changed a locked cut: %s", q)
		}
	}
	for _, extra := range []string{`"editVideo":"@视频1",`, `"part":2,`, `"faceReplacement":{},`} {
		edited := strings.Replace(raw, `"kind":`, extra+`"kind":`, 1)
		if m.PacePlan(edited, JobInput{Prompt: "做个视频"}) != edited {
			t.Error(extra)
		}
	}
}

func TestPaceOnlyCutsPaddingWrittenHere(t *testing.T) {
	raw := timedPitch(finalPitch)
	m := AgentMemory{}
	in := JobInput{Prompt: "给我写一条十秒的点心带货口播"}
	got := m.PacePlan(raw, in)
	if strings.Contains(got, "大家好") || strings.Count(got, "来看看我们刚出炉的桂花莲子酥吧！") != 2 {
		t.Fatal(got)
	}
	for _, tail := range []string{"，要求逐字照念", "。口播内容是" + finalPitch, "，开场要用大家好", "，台词：“" + finalPitch + "”"} {
		if out := m.PacePlan(raw, JobInput{Prompt: in.Prompt + tail}); strings.Count(out, finalPitch) != 2 {
			t.Error(out)
		}
	}
	m.Given.Lines = []GivenLine{{Words: finalPitch}}
	if strings.Count(m.PacePlan(raw, in), finalPitch) != 2 {
		t.Fatal("moved a line the user gave earlier")
	}
}

func TestShareTimeKeepsOrderAndTotal(t *testing.T) {
	if changed := shareTime([]int{4, 5, 6, 7, 8}, []int{15, 48, 46, 35, 22}); changed[1] < 8 || changed[2] < 7 {
		t.Error(changed)
	}
	for _, said := range [][]int{{1, 10, 0}, {0, 0, 0}, {0, 0, 23}, {10, 25, 80}, {100, 2, 1}} {
		for a := 1; a <= 12; a++ {
			widths := []int{a, 6, 1}
			got := shareTime(widths, said)
			if slices.Min(got) < 1 || got[0]+got[1]+got[2] != a+7 || widths[0] != a {
				t.Fatal(widths, said, got)
			}
		}
	}
}

func TestPromptTimeAndCardAfterSpeechCheck(t *testing.T) {
	raw := timedPitch("今天的好味道，留给一路奔波赶回家的你。")
	m := AgentMemory{}
	got := m.PacePlan(raw, JobInput{Prompt: "帮我出一个视频"})
	_, _, b := lastFilmPlan(got)
	var p facePlan
	if b == nil || json.Unmarshal([]byte(got[b[4]:b[5]]), &p) != nil {
		t.Fatal(got)
	}
	for i, s := range p.Shots {
		if !strings.Contains(p.Prompt, s.Time) || !strings.Contains(p.Prompt, s.Line) {
			t.Fatal(i, got)
		}
	}
	if shotTimingNote(p, p.Prompt) != "" {
		t.Fatal(got)
	}
}
