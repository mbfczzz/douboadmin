package core

import (
	"strings"
	"testing"
)

func TestCardDurationMatchesTheUserAndAvailableModels(t *testing.T) {
	const line = "这个钟每天五十秒走一圈，你坐在这里慢慢看。"
	raw := filmReply(map[string]any{"kind": "video", "duration": 70,
		"prompt": "镜头1（0-21秒）：他看着@图片1问：“走多久？”\n镜头2（21-70秒）：她说：“" + line + "”",
		"shots": []map[string]string{{"scene": "他指向钟", "line": "走多久？", "time": "0-21秒"},
			{"scene": "她笑了", "line": line, "time": "21-70秒"}}})
	model := Model{Kind: "video", Available: true, Published: true, Modes: []string{"omni_ref"}, Durations: []int{30, 50, 60}, ReferenceTypes: []string{"image"}}
	other := model
	other.Modes, other.Durations = []string{"t2v"}, []int{90}
	models := []Model{model, other}
	for q, seconds := range map[string]int{"再检查一遍台词": 60, "男：走多久？\n女：" + line + "\n以上是台词，做一个多镜头的50秒完整视频": 50, "改成30秒": 30} {
		got := AgentMemory{}.CardDuration("这一版能生成70秒。\n"+raw, JobInput{Prompt: q}, models)
		p := dialoguePlan(t, got)
		if planSeconds(p) != seconds || memoryTimeline(p) != seconds || strings.Contains(got, "70秒") || !strings.Contains(p.Prompt, line) ||
			len(p.Shots) != 2 || !strings.Contains(p.Prompt, p.Shots[1].Time) {
			t.Error(q, got)
		}
	}
	for _, x := range []string{`"editVideo":"@视频1",`, `"part":1,`, `"faceReplacement":{},`} {
		plan := strings.Replace(raw, `"prompt":`, x+`"prompt":`, 1)
		if got := (AgentMemory{}).CardDuration(plan, JobInput{}, models); got != plan {
			t.Fatal(got)
		}
	}
	if got := (AgentMemory{}).CardDuration(raw, JobInput{}, nil); got != raw {
		t.Fatal(got)
	}
}

func TestCardSpeechDoesNotPromiseTheImpossible(t *testing.T) {
	const line = "我保证一定说完，先把窗户打开，再把那把蓝色的大伞带上。"
	raw := filmReply(map[string]any{"kind": "video", "duration": 4, "prompt": "镜头1：她说：“" + line + "”"})
	for _, claim := range []string{"时间刚刚好，能够一字不漏地念完。", "模型不会自行改句。", "按原节奏走就能正常语速说完。"} {
		got := SpeechAdvice(claim + "\n" + raw)
		if strings.Contains(got, claim) || !strings.Contains(got, "可能说不完") || !strings.Contains(got, line) {
			t.Fatal(got)
		}
	}
	for _, note := range []string{"不能保证一定说完。", "你是问能不能保证念完吗？", "台词保留“我保证一定说完”。"} {
		if got := SpeechAdvice(note + raw); got != note+raw {
			t.Error(got)
		}
	}
}

func TestSwapOutputLengthOnlyGuardsPlainReferenceReplacement(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	ref, _ := e.PersonPrompt(true, 2000)
	in := JobInput{Kind: "video", Mode: "omni_ref", Prompt: ref, Duration: 15}
	if err := CheckSwapDuration(in, 10.05, []int{5, 10, 15}); err == nil || !strings.Contains(err.Error(), "10 秒") {
		t.Fatal(err)
	}
	if err := CheckSwapDuration(in, 10.05, []int{15}); err == nil || !strings.Contains(err.Error(), "模型") {
		t.Fatal(err)
	}
	for _, change := range []func(*JobInput){
		func(i *JobInput) { i.Prompt += slower },
		func(i *JobInput) { i.Prompt += "\n【修改】结尾增加告别镜头。" },
		func(i *JobInput) { i.Prompt = "参考@视频1的镜头，拍个全新的故事。" },
		func(i *JobInput) { i.Duration = 11 },
		func(i *JobInput) { i.Duration = 5 },
		func(i *JobInput) { i.Mode = VideoEdit },
		func(i *JobInput) { i.RecastMode = RecastSwap },
	} {
		other := in
		change(&other)
		if err := CheckSwapDuration(other, 10.05, []int{5, 10, 15}); err != nil {
			t.Error(err)
		}
	}
}
