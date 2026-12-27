package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// soundOf is one Agent turn that swaps 女主 of @视频1 for @图片1: the 【声音】
// row of both prompts and what 【约束】 keeps of the original's sound, or what
// the user is asked instead of a plan. lines are the plan's own, "|" between.
func soundOf(t *testing.T, m *AgentMemory, question, notes, lines string) (row, kept, asked string) {
	t.Helper()
	row, kept, asked, _ = soundTurn(t, m, question, notes, lines)
	return row, kept, asked
}

// soundTurn is soundOf with the whole reply.
func soundTurn(t *testing.T, m *AgentMemory, question, notes, lines string) (row, kept, asked, reply string) {
	t.Helper()
	shots := []map[string]string{}
	for _, line := range strings.Split(lines, "|") {
		shots = append(shots, map[string]string{"time": "0-3秒", "line": strings.TrimSpace(line)})
	}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "参考@视频1复刻。女主换成@图片1。", "editNotes": notes, "shots": shots,
		"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
	reply = m.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", question+editMark, map[string]bool{"视频1": true, "图片1": true})
	var got struct{ Prompt, EditPrompt string }
	if block := planFence.FindStringSubmatch(reply); len(block) < 3 || json.Unmarshal([]byte(block[2]), &got) != nil {
		return "", "", reply, reply
	}
	m.Draft = MemoryWork{JobID: "draft", Kind: "video", Prompt: got.Prompt}
	read := func(prompt string) (row, kept string) {
		for _, line := range strings.Split(prompt, "\n") {
			if said, ok := strings.CutPrefix(line, "【声音】"); ok {
				row = strings.TrimSuffix(said, "。")
			}
			for _, stays := range []string{RemakeOriginalAudio, originalSpeech, originalWords} {
				if strings.HasPrefix(line, "【约束】") && (strings.Contains(line, "。"+stays) || strings.HasPrefix(line, "【约束】"+stays)) {
					kept = stays
					break
				}
			}
		}
		return row, kept
	}
	row, kept = read(got.Prompt)
	if editRow, editKept := read(got.EditPrompt); editRow != row || editKept != kept {
		t.Errorf("%s: 参考 %q %q, 编辑 %q %q", question, row, kept, editRow, editKept)
	}
	// Only the Agent's swap that is made by reference is sent the original
	// without its sound; the row is still read once it is submitted. What the
	// user is told of it stands beside a plan that does it, and none asks
	// whether the sound stays where it goes.
	sent := JobInput{Kind: "video", Mode: "omni_ref", SessionID: "s", Prompt: got.Prompt}
	PrepareVideoPrompt(&sent)
	byHand, remade, edited := sent, sent, JobInput{Kind: "video", Mode: VideoEdit, SessionID: "s", Prompt: got.EditPrompt}
	byHand.SessionID, remade.Feature = "", "remake"
	if DropsSourceSound(sent) != gone(row) || DropsSourceSound(edited) || DropsSourceSound(byHand) || DropsSourceSound(remade) || PlanRevoices(reply) != gone(row) || gone(row) && kept != "" ||
		strings.Contains(reply, RevoiceNote) && !gone(row) || strings.Contains(reply, AskSound) && gone(row) {
		t.Errorf("%s: the original's sound, row %q kept %q\n%s", question, row, kept, reply)
	}
	return row, kept, "", reply
}

// gone: the plan has the original sent without its sound.
func gone(row string) bool {
	return row == noSource || row == mute || strings.HasPrefix(row, noSource+"；") || strings.HasPrefix(row, noSource+"。") || strings.HasPrefix(row, mute+"；")
}

// Asked in plain words to change the voice, or for none of the original's
// sound, the row begins with that sound gone, no word says it stays, and the
// user reads what becomes of it. Each row: 要求 / 方案备注 / 方案里的台词 / 【声音】.
func TestTheOriginalsSoundGoesForPlainWords(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
女声的台词改成男声，台词不变 /  / 山高路远，慢慢走。|人这一辈子，别着急。 / 去掉原声；女声的台词改成男声。台词：“山高路远，慢慢走。”；“人这一辈子，别着急。”
女声的台词改成男声，台词不变 / 女声台词改为男声 / 山高路远，慢慢走。 / 去掉原声；女声台词改为男声。台词：“山高路远，慢慢走。”
换个声音，语速不变 / 换个声音；语速沿原片 / 女主：山高路远 / 去掉原声；换个声音；语速沿原片；女主说：“山高路远”
换个声音 /  / 这个视频10秒就够了|原来的旁白一句都没有 / 去掉原声；换个声音。台词：“这个视频10秒就够了”；“原来的旁白一句都没有”
配音换成童声 /  / 沿用原片台词|山高路远 / 去掉原声；配音换成童声。台词：“山高路远”
原片的声音换成男声版 /  / 山高路远 / 去掉原声；原片的声音换成男声版。台词：“山高路远”
声音换成男的声音 /  / 山高路远 / 去掉原声；声音换成男的声音。台词：“山高路远”
把女声换成男声吧 /  / 山高路远 / 去掉原声；把女声换成男声吧。台词：“山高路远”
改用男声配音 /  / 山高路远 / 去掉原声；改用男声配音。台词：“山高路远”
换男声 /  / 山高路远 / 去掉原声；换男声。台词：“山高路远”
换声音 /  / 山高路远 / 去掉原声；换声音。台词：“山高路远”
女声换男声 /  / 山高路远 / 去掉原声；女声换男声。台词：“山高路远”
声音也换掉 /  / 山高路远 / 去掉原声；声音也换掉。台词：“山高路远”
视频里女的声音换成男的 /  / 山高路远 / 去掉原声；视频里女的声音换成男的。台词：“山高路远”
原声改成男声 /  / 山高路远 / 去掉原声；原声改成男声。台词：“山高路远”
声音从女声改为男声 /  / 山高路远 / 去掉原声；声音从女声改为男声。台词：“山高路远”
把声音换了 /  / 山高路远 / 去掉原声；把声音换了。台词：“山高路远”
能不能换个声音 /  / 山高路远 / 去掉原声；换个声音。台词：“山高路远”
改成男声并保留背景音乐 /  / 山高路远 / 去掉原声；保留背景音乐；改成男声。台词：“山高路远”
重新配音 /  / 山高路远 / 去掉原声；配音：“山高路远”；重新配音
改成男声，台词改成“早上好”“今天上新” /  /  / 去掉原声；改成男声。台词：“早上好”；“今天上新”
改成男声，台词改成“关注@小店领福利”“今天上新” /  /  / 去掉原声；改成男声。台词：“关注@小店领福利”；“今天上新”
改成男声，女主说：“不变” /  /  / 去掉原声；改成男声；女主说：“不变”
改成男声，音色低沉一点 /  / 山高路远 / 去掉原声；改成男声；音色低沉一点。台词：“山高路远”
改成男声，女主说：“保留原声，沿用原片的配音” /  /  / 去掉原声；改成男声；女主说：“保留原声，沿用原片的配音”
人物和声音替换成图片1的 /  / 山高路远 / 去掉原声；换成新的声音。台词：“山高路远”
去掉原声，换成新的声音 /  / 山高路远 / 去掉原声；换成新的声音。台词：“山高路远”
去掉原声重新配音 /  / 山高路远 / 去掉原声；配音：“山高路远”；重新配音
声音不要用原视频的，换成男声 /  / 山高路远 / 去掉原声；换成男声。台词：“山高路远”
不要原声 /  /  / 去掉原声
原声去掉 /  / 原片的话 / 去掉原声
把原声去掉吧 /  /  / 去掉原声
原声不要了 /  /  / 去掉原声
去原声 /  /  / 去掉原声
不保留原声 /  /  / 去掉原声
屏蔽原声 /  /  / 去掉原声
原声静音 /  /  / 去掉原声
把@视频1的原声去掉 /  /  / 去掉原声
不要视频里的声音 /  /  / 静音
不要视频里的声音，配上轻快的音乐 /  /  / 去掉原声；配上轻快的音乐
可以不要原声吗 /  /  / 去掉原声
视频1静音 /  /  / 去掉原声
把视频静音 /  /  / 静音
全程静音 /  / 原片的话 / 静音
不想要原声，配上轻快的音乐 /  /  / 去掉原声；配上轻快的音乐
把@视频1的声音去掉，配上轻快的音乐 /  /  / 去掉原声；配上轻快的音乐
静音 /  / 原片的话 / 静音
背景换成海边、静音 /  /  / 静音
`), "\n") {
		part := strings.Split(row+" ", " / ")
		got, _, asked, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+part[0], part[1], part[2])
		if want := strings.TrimSpace(part[3]); asked != "" || got != want || strings.Contains(reply, RevoiceNote) == (want == mute) {
			t.Errorf("%s (%s)\n got %q %s\nwant %q", part[0], part[2], got, asked, want)
		}
	}
}

// Whoever does not say so keeps the original's sound, whatever words of
// sound, voice or change the request has, and whatever the model notes of a
// voice or of the original's sound: nothing is taken away, and no lines are
// asked for. These were all read wrongly once, or could be.
func TestNobodyElseLosesTheOriginalsSound(t *testing.T) {
	const lines = "山高路远，慢慢走。"
	for _, q := range strings.Split("戴墨镜|注重配色|稳重配色|注重配饰细节|着重配合动作|用她自己的声音|就用这个声音|用现在的声音|用本来的声音|换脸后声音要自然|换人后声音要对上口型|换了人声音还是她的|"+
		"改一下声音大小|女声大一点|原片是女声|声音改成大一点|男声太小了|声音怎么变成男的了|原声不要动|原声不用管|原声不要太大|不要原声的背景音乐|不要原声吗？|不要原声？|别去掉原声|原声不要去掉|不要去掉原声|"+
		"恢复原声，女声大一点|声音不变，旁白用男声|用原声，加女声旁白|不要改声音，女声清晰一点|声音还是用原片的，女声大一点|保留原声，换成男声|保留原声，女声大一点，男声小一点|"+
		"口型同步|翻译成英文|女主介绍产品|台词改成“早上好”“今天上新”|女主说：“你好”|女主说：“不要原声了吧，重新录一遍”|音乐换成轻快的|语速慢一点|声音大一点|台词不变|声音甜一点|声音改温柔一点|说话慢一点|声音换成大一点的|声音换成我的|换成海浪的声音|"+
		"配音：温柔女声|加一句旁白：“好物推荐”|第一句台词改成“晚上好”|背景声音换成海浪声|全程人物自己口播，不要用话外音|"+
		"换成男的|改为女的|把她换成男的|换成男生|变成男声了|声音变成男声了|就换成男声了|原声去掉了|声音换了吗|怎么换声音|为什么不能换声音|要不要换成男声|"+ // a person, what happened, a question
		"要男声|用男声|男声|我要男声|要男的声音|用男生声音|男声来说|声音要男的|男主播声音|"+ // a voice wished for: the original may have it
		"旁白用男声|旁白换成男声|解说换成女声|加男声旁白|去掉背景音乐|不要女声|变声", "|") { // a narration may be one they add
		for _, noted := range []string{"", q, "女声口播，语气亲切", "女声台词改为男声", "换成男声；去掉原声重新配音", "去掉原声；换成男声"} { // …or as the model would have it
			row, _, asked, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+q, noted, lines)
			if asked != "" || gone(row) || strings.Contains(reply, RevoiceNote) {
				t.Errorf("%s, noted %q: %q %s", q, noted, row, asked)
			}
		}
	}
	// A line is said as it was written, whatever it speaks of.
	if _, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，女主说：“不要原声了吧，重新录一遍”", "", ""); !strings.Contains(reply, "女主说：“不要原声了吧，重新录一遍”") {
		t.Error(reply)
	}
	// A draft from before, with a voice in its row: a follow-up changes nothing of it.
	m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: "video", Prompt: "参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片，不参考其中被替换人物的长相、发型和服装。\n" +
		"【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【约束】脸型、眉眼、鼻唇、肤色、发型、身形、整套穿着和配饰全部换成人物图里的样子。被替换角色不能出现原脸，也不能穿原片服装。台词沿用原片。画面稳定，人物结构自然无变形。不要新增水印和平台标识。\n" +
		"【素材分工】人物图是唯一身份来源，图中的背景、姿势、边框、截图界面和拼图布局不带入，同一人的多视角图只生成一个角色。\n【动作】替换后的人物接替原角色的动作、走位和表情节奏，场景、道具、光线、机位和遮挡关系照原片。\n" +
		"【声音】女声台词改为男声；语速与停顿节奏沿原片。\n【重申】女主全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。"}}
	if row, kept, asked := soundOf(t, &m, "改成30秒", "", ""); asked != "" || row != "女声台词改为男声；语速与停顿节奏沿原片" || kept != originalWords {
		t.Errorf("a draft from before: %q %q %s", row, kept, asked)
	}
}

// Another voice has nothing to say without the lines: the user is asked for
// them, not sold a film that keeps the old voice. Lines that only point at the
// original, or say that there are none, are none; nor does one line added or
// changed tell the others.
func TestAnotherVoiceNeedsItsLines(t *testing.T) {
	for _, q := range []string{"女声的台词改成男声，台词不变", "改成男声", "换男声", "换个声音", "换声音", "配音换成童声", "女主的声音换成男声", "原片的声音换成男声版", "改用男声配音", "重新配音", "声音也换掉",
		"原声改成男声", "能不能换个声音", "去掉原声，换成新的声音", "去掉原声重新配音", "重新配音去掉原声", "把@视频1的声音去掉，换成男声", "人物和声音替换成图片1的", "人物背景和声音替换图一", "声音不要用原视频的，重新配音"} {
		for _, lines := range []string{"", "沿用原片台词", "原片台词不变|同上", "@视频1原口播第一句|@视频1原口播第二句", "@视频1的台词", "原片口播第1段", "（无台词）", "无对白|听不清", "沿用原视频口播内容"} {
			if row, _, asked := soundOf(t, &AgentMemory{}, "女主换成@图片1，"+q, "", lines); asked != NeedLines {
				t.Errorf("%s (%s): %q %q", q, lines, row, asked)
			}
		}
	}
	for _, q := range []string{"改成男声，第一句台词改成“晚上好”", "改成男声，最后加一句“明天见”", "改成男声，台词：沿用原片台词"} {
		if row, _, asked := soundOf(t, &AgentMemory{}, "女主换成@图片1，"+q, "", ""); asked != NeedLines {
			t.Errorf("%s: %q %q", q, row, asked)
		}
	}
	for _, ask := range []string{NeedLines, NeedLinesAgain} {
		if next := WayOn(ask, "改成男声", nil, nil, true); !strings.HasSuffix(next, "\n\n接下来：声音还是用原片的") {
			t.Fatal(next)
		}
	}
}

// 一键复刻 writes its own row and sends its own silent clip, a prompt typed by
// hand goes as it is, and so does one that the model wrote and that replaces
// nobody: none is touched, whatever its row says.
func TestOnlyTheAgentsSwapIsSentWithoutSound(t *testing.T) {
	e := EditInstructions{Source: "视频1", Dialogue: "“你好”", Notes: []string{"女声改成男声", "去掉原声"}}
	e.AddPerson("女主", "图片1")
	for _, reference := range []bool{true, false} {
		got, err := e.PersonPrompt(reference, 0)
		if err != nil || !strings.Contains(got, "\n【声音】女声改成男声；去掉原声。台词：“你好”\n") {
			t.Fatal(got, err)
		}
	}
	const remake, swap = "参考@视频1复刻。", "参考@视频1复刻。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	for prompt, want := range map[string]bool{
		swap + "\n【声音】去掉原声。台词：“你好”": true, swap + "\n【声音】静音。": true, swap + "\n【声音】去掉原声；配轻音乐。": true, swap + "\n【声音】去掉原声": true,
		swap + "\n【声音】女声改成男声。": false, swap + "，去掉原声。": false, swap + "\n【约束】声音和台词沿用原片。": false, swap + "\n【声音】女声改成男声；去掉原声。": false,
		swap + "\n【声音】静音开场，三秒后起音乐。": false, swap + "\n【声音】去掉原声重新配音。": false, remake + "\n【声音】静音。": false, remake + "\n【声音】去掉原声。台词：“你好”": false,
	} {
		in := JobInput{Kind: "video", SessionID: "s", Prompt: prompt}
		if got := DropsSourceSound(in); got != want {
			t.Errorf("%q: %v", prompt, got)
		}
		if got := PlanRevoices("好的。\n```plan\n" + string(Data(in)) + "\n```"); got != want {
			t.Errorf("the plan of a reply, %q: %v", prompt, got)
		}
		for _, other := range []JobInput{{Kind: "image", SessionID: "s", Prompt: prompt}, {Kind: "chat", SessionID: "s", Prompt: prompt}, {Kind: "video", SessionID: "s", Mode: VideoEdit, Prompt: prompt},
			{Kind: "video", Prompt: prompt}, {Kind: "video", SessionID: "s", Feature: "remake", Prompt: prompt}, {Kind: "video", Feature: VideoEdit, Prompt: prompt}} {
			if DropsSourceSound(other) {
				t.Errorf("%s %s %s: %q", other.Kind, other.Mode, other.Feature, prompt)
			}
		}
	}
}
