package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// What is for the one who writes the plan is no wish for the film.
func TestWhatIsForTheAgentStaysOutOfThePrompt(t *testing.T) {
	for _, said := range strings.Split("详细一下台词|对话内容看一下|更改口播|男女服装详细一点|语速|改一下台词|我要修改一下台词|把台词写详细点|镜头描述具体一点|换个口播|台词重新写|检查一下台词|动作写得细致一点|剧情更完整一点|把动作描述得更具体", "|") {
		if !forAgent(said) {
			t.Errorf("%s is for the agent", said)
		}
	}
	for _, said := range strings.Split("语速快一点|台词改短一点|口播要更自然|台词改成“你好”|声音大一点|画面丰富一点|表情再细致一点|不要改台词|台词不改|说普通话|看镜头|看一下手机|口播清晰流畅|声音换成女声|服装换成红色|口型同步|人物动作更细致一点|跳舞动作要完整|画面再细致一点|镜头要完整|服装要完整", "|") {
		if forAgent(said) {
			t.Errorf("%s is for the film", said)
		}
	}
	// Neither in this request nor from an earlier draft that has it.
	swap := faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}}
	plan := facePlan{EditVideo: "@视频1", Prompt: "参考@视频1复刻，女主换成@图片1。"}
	for _, q := range []string{"详细一下台词，口型同步", "男女服装详细一点，口型同步"} {
		e := agentIdentityInstructions(plan, swap, AsGiven(q), false)
		if notes := strings.Join(e.Notes, "，"); strings.Contains(notes, "详细") {
			t.Errorf("%s: %s", q, notes)
		}
	}
	_, asks := linesIn("【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【声音】口型同步；对话内容看一下；详细一下台词。")
	if strings.Join(asks, "，") != "口型同步" {
		t.Errorf("kept %q", asks)
	}
}

// How a line is said is not said itself: a model put it where the words go.
func TestAMannerIsNotSaidAloud(t *testing.T) {
	names := map[string]string{"v1": "视频1", "p1": "图片1"}
	q := "去掉原声，换成新的声音"
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: AsGiven("把视频里的蓝衣男士换成@图片1。" + q), Assets: []string{"v1", "p1"}}
	reply := "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "title": "x", "ratio": "9:16", "prompt": "参考@视频1，蓝衣男士换成@图片1。", "editVideo": "@视频1",
		"editNotes":       "去掉原声，由模型照台词重新配音：男士用自然的中年男声，语速偏快地絮叨许愿；佛像用浑厚低沉的男声",
		"shots":           []any{map[string]any{"line": "来来来，我起来你坐这", "onCamera": "佛像"}},
		"faceReplacement": json.RawMessage(`{"videoMode":"motion","faces":[{"role":"蓝衣男士","image":"@图片1"}]}`)})) + "\n```"
	p := FirstMemory(in, names).Planned(reply, in).Hearing(in.Prompt)
	got := p.PrepareVideoPlan(reply, in.Prompt, map[string]bool{"视频1": true, "图片1": true})
	if strings.Contains(got, "“男士用") || strings.Contains(got, "絮叨许愿”") || !strings.Contains(got, "男士用自然的中年男声") || !strings.Contains(got, "“来来来，我起来你坐这”") {
		t.Error(got)
	}
	// An earlier draft that has it so is put right.
	if lines, asks := linesIn("【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【声音】模型照台词重新配音：“男士用自然的中年男声，语速偏快地絮叨许愿”。台词：“你好”。"); len(lines) != 1 || len(asks) != 1 || dialogueQuote.MatchString(asks[0]) {
		t.Errorf("lines %q, asks %q", lines, asks)
	}
	for _, line := range strings.Split("旁白：声音是有温度的|旁白：用声音记录生活|旁白：用自己的声音说自己的故事|台词：语速决定成败|旁白：情绪上头的时候别说话|口播：姐妹们看过来", "|") {
		if !givesWords(line) {
			t.Errorf("%s is said", line)
		}
	}
}
