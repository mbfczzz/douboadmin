package core

import (
	"slices"
	"strings"
	"testing"
)

// What a plan has of the sound goes on with it as its other directions do,
// and is taken back in a word: by "恢复原声" and its like, by giving the change
// up, by silence, or by asking for the swap anew.
func TestTheSoundOfADraftGoesOn(t *testing.T) {
	const first, note, lines = "女主换成@图片1，女声的台词改成男声，台词不变", "女声台词改为男声", "山高路远，慢慢走。|人这一辈子，别着急。"
	const said = "。台词：“山高路远，慢慢走。”；“人这一辈子，别着急。”"
	const voiced = "去掉原声；女声台词改为男声" + said
	for _, tc := range []struct{ then, row, kept string }{
		{"改成30秒", voiced, ""}, {"戴墨镜", voiced, ""}, {"背景换成海边，声音不变", voiced, ""}, {"重新出方案", voiced, ""}, {"算了", voiced, ""}, // as the draft has it
		{"声音没变啊，还是女声", voiced, ""}, {"怎么还是女声", voiced, ""}, {"为什么没有换成男声", voiced, ""}, // of the result: the voice asked for stands
		{"取消静音", voiced, ""}, {"不要静音了", voiced, ""}, {"要有声音", voiced, ""}, // it is not silent
		{"台词改成“你好”", "去掉原声；女声台词改为男声。台词：“你好”", ""},
		{"还是换成女声吧", "去掉原声；还是换成女声吧" + said, ""},
		{"不要男声了，换成童声", "去掉原声；不要男声了；换成童声" + said, ""},
		{"换个声音", "去掉原声；女声台词改为男声；换个声音" + said, ""},
		{"加上轻快的音乐", "去掉原声；加上轻快的音乐；女声台词改为男声" + said, ""},
		{"恢复原声", "", RemakeOriginalAudio}, {"声音还是用原片的", "", RemakeOriginalAudio}, {"还是用原来的声音", "", RemakeOriginalAudio}, {"用原声", "", RemakeOriginalAudio}, {"要原声", "", RemakeOriginalAudio},
		{"原声加回来", "", RemakeOriginalAudio}, {"把声音加回来", "", RemakeOriginalAudio}, {"恢复声音", "", RemakeOriginalAudio},
		{"不要男声了", "", RemakeOriginalAudio}, {"算了，不改男声了", "", RemakeOriginalAudio}, {"声音不改了", "", RemakeOriginalAudio}, {"不换声音了", "", RemakeOriginalAudio}, {"不要", "", RemakeOriginalAudio},
		{"把@视频1里的女主换成@图片1", "", RemakeOriginalAudio}, {"换成@图片1", "", RemakeOriginalAudio}, // the swap, asked for anew
		{"静音", mute, ""}, {"不要声音", mute, ""}, {"把声音去掉", mute, ""}, // nothing is said any more
	} {
		for _, again := range []string{note, ""} { // the model repeats its note, or not
			m := AgentMemory{}
			if row, _, asked := soundOf(t, &m, first, note, lines); row != voiced || asked != "" {
				t.Fatal(row, asked)
			}
			planLines := lines
			if strings.Contains(tc.then, "“") {
				planLines = "你好"
			}
			row, kept, asked := soundOf(t, &m, tc.then, again, planLines)
			if back := tc.row == ""; asked != "" || !back && (noteSorted(row) != noteSorted(tc.row) || kept != "") || back && (gone(row) || row != "" && row != again || row == "" && kept != tc.kept) {
				t.Errorf("%s, noted %q: %q, kept %q %s", tc.then, again, row, kept, asked) // back: at most the model's own note is left, as it always was
			}
		}
	}
	// The user's own wish for none of the original's sound goes on too, with
	// lines or without; then another voice may be asked for, or it comes back.
	for first, row := range map[string]string{"把@视频1的声音去掉": noSource, "去掉原声，台词改成“你好”": "去掉原声。台词：“你好”", "不要原声": noSource, "静音": mute} {
		for then, want := range map[string]string{"戴墨镜": row, "改成30秒": row, "恢复原声": "", "把@视频1里的女主换成@图片1": "", "不换声音了": map[bool]string{true: mute}[row == mute]} {
			m := AgentMemory{}
			soundOf(t, &m, "女主换成@图片1，"+first, "", "")
			if got, _, _ := soundOf(t, &m, then, "", ""); got != want {
				t.Errorf("%s, then %s: %q", first, then, got)
			}
		}
	}
	m := AgentMemory{}
	soundOf(t, &m, "女主换成@图片1，静音", "", "")
	if row, _, asked := soundOf(t, &m, "改成男声", "", "山高路远"); asked != "" || row != "去掉原声；改成男声。台词：“山高路远”" {
		t.Errorf("静音, then 改成男声: %q %s", row, asked)
	}
	// A silent plan is given a sound of its own: that one is heard, and the
	// original's is not. Asked for the sound itself, the original's is back, and
	// the user is asked whether that is what they meant.
	for then, row := range map[string]string{"要有声音": "", "取消静音": "", "声音大一点": "声音大一点", "加上轻快的音乐": "去掉原声；加上轻快的音乐", "配乐用轻快的": "去掉原声；配乐用轻快的", "台词改成“你好”": "去掉原声。台词：“你好”", "女主说：“你好”": "去掉原声；女主说：“你好”", "不要音乐": mute} {
		m := AgentMemory{}
		soundOf(t, &m, "女主换成@图片1，静音", "", "")
		if got, _, asked, reply := soundTurn(t, &m, then, "", "你好"); asked != "" || got != row || strings.Contains(reply, AskSound) == gone(row) {
			t.Errorf("静音, then %s: %q %s", then, got, asked)
		}
	}
}

// Asked for the lines, the user pastes them and nothing else, or asks once
// more: the voice that was wished for is still the one that says them,
// whether the model notes it again or not. Where none can be read from what
// came, they are asked for in a form that can. Anything else has the wish
// forgotten: a way to say no, another swap.
func TestTheVoiceWaitsForItsLines(t *testing.T) {
	const ask, pasted = "把视频里的女主换成@图片1\n女声的台词改成男声，台词不变", "山高路远，慢慢走。\n 人这一辈子，别着急。"
	waiting := func(t *testing.T, again string) AgentMemory {
		m := AgentMemory{}
		if _, _, asked := soundOf(t, &m, ask, again, ""); asked != NeedLines {
			t.Fatal(asked)
		}
		if m = answered(m, ask, WayOn(NeedLines, ask, nil, nil, true)); m.Sound != "女声的台词改成男声" {
			t.Fatalf("the wish was not kept: %q", m.Sound)
		}
		return m
	}
	for _, again := range []string{"女声台词改为男声", ""} {
		for q, plan := range map[string]string{pasted: "山高路远，慢慢走。|人这一辈子，别着急。", "重新出方案": "山高路远，慢慢走。", "用视频里的台词": "山高路远，慢慢走。", "台词：“山高路远，慢慢走。”": "",
			"算了，不用了。\n山高路远，慢慢走。\n人这一辈子，别着急。\n家里有人等，就是福气。": "算了，不用了。|山高路远，慢慢走。", "男声不要太低沉\n山高路远，慢慢走。": "山高路远，慢慢走。", "别再用那个声音说话了": "别再用那个声音说话了"} {
			m := waiting(t, again)
			line := strings.Split(strings.TrimPrefix(plan+"|山高路远，慢慢走。", "|"), "|")[0]
			if row, _, asked, reply := soundTurn(t, &m, q, again, plan); asked != "" || !gone(row) || !strings.Contains(row, "男声") || !strings.Contains(row, "“"+line+"”") || !strings.Contains(reply, RevoiceNote) {
				t.Errorf("%q, noted %q: %q %s", q, again, row, asked)
			}
		}
		// What came held no lines that could be read: they are asked for in a
		// form that can, and the wish still waits.
		for _, q := range []string{pasted, "重新出方案"} {
			m := waiting(t, again)
			_, _, asked := soundOf(t, &m, q, "", "")
			if m = answered(m, q, asked); asked != NeedLinesAgain || m.Sound != "女声的台词改成男声" {
				t.Errorf("%q with no lines: %q, waits %q", q, asked, m.Sound)
			}
		}
		for _, no := range []string{"声音还是用原片的", "用原来的声音", "原声就行", "不用换了", "别换了", "不用改", "算了", "声音不改了", "不要男声了", "静音"} {
			m := waiting(t, again)
			if m.AwaitsLines(no) {
				t.Errorf("%s: still waiting", no)
			}
			// The original's sound stays (or all sound goes); of the voice only the user's own "no" may be left.
			if row, kept, asked := soundOf(t, &m, no, again, "山高路远，慢慢走。"); asked != "" || gone(row) != (no == mute) || row != "" && row != no || row == "" && kept == "" {
				t.Errorf("%s, noted %q: %q %q %s", no, again, row, kept, asked)
			}
		}
		// Something else: answered as it is, and the wish does not go on to it.
		m := waiting(t, again)
		for _, other := range []string{"抖音几点发好？", "这个要多少积分", "只要建议，不要生成", "把@视频1里的女主换成@图片1"} {
			if m.AwaitsLines(other) {
				t.Errorf("%s: taken for the lines", other)
			}
		}
		if row, _, asked := soundOf(t, &m, "把@视频1里的女主换成@图片1", "", "山高路远，慢慢走。"); asked != "" || gone(row) {
			t.Errorf("another swap: %q %s", row, asked)
		}
		// A question in between is answered, and the wish still waits; a plan
		// drafted, or a work made, ends the wait.
		if m = answered(waiting(t, again), "抖音几点发好？", "晚上八点。"); m.Sound == "" || !m.AwaitsLines(pasted) {
			t.Errorf("a question in between: %q", m.Sound)
		}
		if m = answered(m, "把@视频1里的女主换成@图片1", "好的。\n```plan\n{\"kind\":\"video\",\"prompt\":\"参考@视频1复刻。\"}\n```"); m.Sound != "" {
			t.Errorf("another plan was drafted: still %q", m.Sound)
		}
	}
	if (AgentMemory{}).AwaitsLines("山高路远，慢慢走。") {
		t.Error("nothing was asked for")
	}
}

// On a server that cannot copy a video without its sound every plan is as it
// always was. A video that no model takes by reference keeps its sound too,
// and the user who asked for it to go reads why.
func TestWhereTheSoundCannotGo(t *testing.T) {
	for _, q := range []string{"改成男声", "不要原声", "静音，换成男声", "女主说：“你好”", "去掉原声，换成新的声音", "把@视频1的声音去掉"} {
		m := AgentMemory{}.OnServer(true)
		_, _, asked, reply := soundTurn(t, &m, "女主换成@图片1，"+q, "", "山高路远")
		if asked != "" || containsAny(reply, AskSound, RevoiceNote, RevoiceNoReference) || m.WantsVoice(q) {
			t.Errorf("no FFmpeg, %s: %s", q, reply)
		}
	}
	for q, told := range map[string]bool{"改成男声": true, "不要原声": true, "去掉原声，换成新的声音": true, "把@视频1的声音去掉，换成男声": true, "戴墨镜": false, "保留原声": false, "静音": false} {
		for _, lines := range []string{"", "山高路远"} {
			m := AgentMemory{}.OnReference(func(video string) bool { return video != "视频1" })
			row, _, asked, reply := soundTurn(t, &m, "女主换成@图片1，"+q, "", lines)
			if asked != "" || strings.Contains(reply, RevoiceNoReference) != told || containsAny(reply, RevoiceNote, NeedLines) || told && (gone(row) || strings.Contains(reply, AskSound)) {
				t.Errorf("no reference, %s: %q\n%s", q, row, reply)
			}
		}
	}
	// One that a model does take goes without its sound.
	m := AgentMemory{}.OnReference(func(video string) bool { return video == "视频1" })
	if row, _, asked := soundOf(t, &m, "女主换成@图片1，改成男声", "", "山高路远"); asked != "" || !gone(row) {
		t.Errorf("by reference: %q %s", row, asked)
	}
}

// The wish may come before the plan can be made: the Agent asks for the
// photo first, and what the user said of the sound then still stands when it
// comes, unless they say otherwise or go on to another video.
func TestTheWishBeforeThePhoto(t *testing.T) {
	const lines = "山高路远，慢慢走。"
	asked := func(first string) AgentMemory {
		return answered(AgentMemory{}, first, "好的，请发一张正脸照片。")
	}
	for first, row := range map[string]string{"把视频里的女主换成我，改成男声": "去掉原声；改成男声。台词：“山高路远，慢慢走。”", "把视频里的女主换成我，不要原声": noSource, "把@视频1的声音去掉，女主换成我": noSource} {
		for _, then := range []string{"用这张", "这是我的照片", "换成@图片1", "把@视频1里的女主换成@图片1", "重新出方案"} { // as it went in production: no plan at first, then "重新出方案"
			m := asked(first)
			if m.WantsVoice(then) != strings.Contains(row, "男声") {
				t.Errorf("%s, then %s: the lines are not asked of the model", first, then)
			}
			if got, _, need, reply := soundTurn(t, &m, then, "", lines); need != "" || got != row || !strings.Contains(reply, RevoiceNote) {
				t.Errorf("%s, then %s: %q %s", first, then, got, need)
			}
		}
		for _, then := range []string{"用这张，声音不换了", "用这张，保留原声", "把@视频2里的女主换成@图片1"} { // said otherwise, or of another video
			m := asked(strings.Replace(first, "视频里", "@视频1里", 1))
			body := map[string]any{"kind": "video", "editVideo": "@" + map[bool]string{true: "视频2", false: "视频1"}[strings.Contains(then, "视频2")], "prompt": "参考视频复刻。女主换成@图片1。", "shots": []map[string]string{{"time": "0-3秒", "line": lines}},
				"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
			reply := m.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", then+editMark, map[string]bool{"视频1": true, "视频2": true, "图片1": true})
			if m.WantsVoice(then) || PlanRevoices(reply) || asksLines(reply) || !strings.Contains(reply, "```plan") {
				t.Errorf("%s, then %s:\n%s", first, then, reply)
			}
		}
	}
	// With no lines the user is asked for them, and the voice waits as ever.
	m := asked("把视频里的女主换成我，改成男声")
	_, _, need := soundOf(t, &m, "用这张", "", "")
	if m = answered(m, "用这张", need); need != NeedLines || m.Sound != "改成男声" {
		t.Fatalf("%q, waits %q", need, m.Sound)
	}
	if row, _, need := soundOf(t, &m, lines, "", lines); need != "" || row != "去掉原声；改成男声。台词：“山高路远，慢慢走。”" {
		t.Errorf("then the lines: %q %s", row, need)
	}
	// A question in between leaves it waiting; a plan, or a no, ends that.
	m = answered(asked("把视频里的女主换成我，改成男声"), "这个要多少积分？", "大约 30 积分。")
	if row, _, need := soundOf(t, &m, "用这张", "", lines); need != "" || !gone(row) {
		t.Errorf("after a question in between: %q %s", row, need)
	}
	for _, end := range []string{"算了", "声音不换了", "保留原声"} {
		if m = answered(asked("把视频里的女主换成我，改成男声"), end, "好的。"); m.WantsVoice("用这张") {
			t.Errorf("%s: still wanted by %q", end, m.SwapBefore)
		}
	}
	if m = answered(asked("把视频里的女主换成我，改成男声"), "做一张海报", "好的。\n```plan\n{\"kind\":\"image\",\"prompt\":\"一张海报\"}\n```"); m.SwapBefore != "" {
		t.Errorf("another plan was drafted: still %q", m.SwapBefore)
	}
	// Said of nothing that is swapped, it waits for no plan.
	if m = answered(AgentMemory{}, "重新配音", "可以，在成片下面点「配声音」。"); m.SwapBefore != "" || m.WantsVoice("把视频里的女主换成@图片1") {
		t.Errorf("no swap: %q", m.SwapBefore)
	}
}

// noteSorted is a 【声音】 row with its notes in order, for one told in another.
func noteSorted(row string) string {
	notes, lines, _ := strings.Cut(row, "。")
	parts := strings.Split(notes, "；")
	slices.Sort(parts)
	return strings.Join(parts, "；") + "。" + lines
}

// "去掉原声" is the user's to say: now, in the draft that is revised, or as a
// rule for the project. A note of the model's own that has it is left out,
// and one of another voice changes nothing: the plan is as it always was.
func TestTheModelsNoteOfTheSoundDecidesNothing(t *testing.T) {
	for _, noted := range []string{"去掉原声", "去掉原声；换成男声", "换成男声；去掉原声", "去掉原声；配上轻快的音乐"} {
		row, _, asked := soundOf(t, &AgentMemory{}, "女主换成@图片1，戴墨镜", noted, "山高路远")
		if asked != "" || gone(row) || strings.Contains(row, noSource) {
			t.Errorf("noted %q: %q %s", noted, row, asked)
		}
		m := AgentMemory{Rules: []string{"以后都不要原声"}}
		if row, _, asked = soundOf(t, &m, "女主换成@图片1，戴墨镜", noted, "山高路远"); asked != "" || !gone(row) {
			t.Errorf("a rule of the user's, noted %q: %q %s", noted, row, asked)
		}
	}
}
