package core

import (
	"strings"
	"sync"
	"testing"
)

// told is a wish for the sound in a word.
func (w soundWish) told() string {
	switch {
	case w.voice != "" && w.gone:
		return "voice+gone"
	case w.voice != "":
		return "voice"
	case w.gone:
		return "gone"
	case w.keeps, w.gives:
		return "keeps"
	case w.still:
		return "still"
	case w.open:
		return "open"
	case w.mute:
		return "mute"
	}
	return "nothing"
}

// What each plain way of speaking of the sound is read as: the voice is to
// change, the original's sound is not wanted, it stays (or comes back), the
// sound is left as it is, all sound goes, it is only spoken of (asked beside
// the plan), or nothing is said of it at all.
func TestWhatARequestSaysOfTheSound(t *testing.T) {
	for want, said := range map[string]string{
		"voice": "改成男声|换男声|改男声|变男声|换成女声|女声换男声|把女声换成男声吧|女声的台词改成男声|台词改成男声|口播换成女声|声音换成男的|声音变男的|配音改为女的|把女生的声音换成男生的|视频里女的声音换成男的|把里面女的声音换成男的|" +
			"原声改成男声|声音从女声改为男声|换成新的声音|换成男的声音|换成别的声音|声音换成新的|声音换成别的|换个声音|换声音|改声音|换一下声音|换种声音|换音色|换个配音|声音换一下|声音换个|声音也换|声音也换掉|连声音一起换|" +
			"人和声音都换|原声换一个|重新配音|声音重新配|重新配个音|重新录音|改用男声|改用男声配音|换掉原声|还是换掉原声吧|换人配音|找个男的配音|人物和声音替换成图片1的|声音换成图片1的|人物背景和声音替换图一|把声音换了|" +
			"能不能换个声音|可以换成男声吗|声音能换成男声吗|改成男声并保留背景音乐|换成男声但是背景音保留|请把声音换成男声谢谢|我想把声音换成男声|还是换成女声吧|女主的声音换成男声|她的声音改成男声|原片的声音换成男声版|" +
			// what it is to be like, or whom it is to go with
			"声音换成甜一点的|声音换个年轻点的|声音换温柔的|换个好听的声音|声音改成低沉一点的|声音换成更成熟稳重的|声音换成跟图片1一样的|声音要换成跟他性别一样的|声音换成符合人物年龄的|因为是男的所以声音也要换成男的|" +
			// what is said beside it of the words, or of how unlike the original it is to be, takes nothing back
			"改成男声，台词和原声一致|女声改成男声，说话内容和原声一样|改成男声，声音大小和原来一样|改成男声，配音风格和原来一致|改成男声，声音要和原来的不一样|换个声音，和原声区别开|重新配音，不要和原声一样|不要字幕 换成男声",
		"voice+gone": "去掉原声重新配音|重新配音去掉原声|去掉原声，换成新的声音|不要原声，用男声配音|把@视频1的声音去掉，换成男声|声音不要用原视频的，换成男声|去掉字幕和原声，换成男声|不要原声，男声配音|不要原声 换成男声",
		"gone": "不要原声|原声去掉|把原声去掉吧|去原声|不用原声|别用原声|不想要原声|原声不要了|不用原声了|不保留原声|不要保留原声|原声不保留|屏蔽原声|关闭原声|原声静音|原声不需要|原声删掉|" +
			"把@视频1的原声去掉|去掉@视频1的原声|把@视频1的声音去掉|@视频1的声音静音|视频1静音|原片静音|视频1的声音不要|原视频的声音不要|把原视频的声音关掉|不要原来的声音|声音不要用原视频的|可以不要原声吗|能不能去掉原声|不想要原声，配上轻快的音乐|" +
			"不要声音，配轻快的音乐|去掉字幕和原声|去掉背景音乐和原声|不要字幕和原声|去掉原声和字幕|不要原声和字幕|原声和字幕都不要|把原视频的声音和字幕都去掉|不能用原声|别要原声|原声别要|声音不能是原来的|对，不能用原声|不要换衣服 去掉原声",
		"keeps": "保留原声|用原声|就用原声|要原声|原声不要动|原声不用管|别去掉原声|不要去掉原声|原声不要去掉|恢复原声|恢复声音|把声音加回来|声音加回来|原声加回来|声音还是用原片的|还是用原来的声音|用原来的声音|用她自己的声音|" +
			"声音跟原片一样|不用管原声|别动原声|不换声音了|声音不改了|还是不换声音了|保留原声，换成男声|声音还是用原片的，女声大一点|用原声，加女声旁白|能不能保留原声|加上原声|原声也要|要有原声|用回女声|换回女声|声音和台词都跟原片一样|" +
			// a change of the voice is given up; not to touch the sound is that where nothing else is asked
			"不换声音|不要换声音|别换声音|不想换声音|声音不换|声音不用换|声音不要换|背景换成海边，不要换声音|把声音换了，我不要换声音|我说错了，不换声音|不要改声音|别改声音|声音不改|算了，声音别动|说错了，声音不要改",
		"still": "声音不变|就用这个声音|用现在的声音|声音不变，旁白用男声|背景换成海边，声音不变|背景换成海边，不要改声音|背景换成海边，声音别动|声音不要再改了|不要再换声音了",
		"mute":  "去掉视频里的声音|不要视频里的声音|静音|把视频静音|全程静音|整个视频静音|把声音去掉|声音去掉|不要声音|视频不要有声音|全程无声|消音|背景换成海边、静音|做成无声的|静音版|无声版本",
		"open": "要男声|用男声|男声|女声|我要男声|要男的声音|用男生声音|男声来说|声音要男的|男主播声音|旁白用男声|旁白换成男声|解说换成女声|加男声旁白|声音大一点|女声大一点|音乐换成轻快的|配上解说旁白|台词改短一点|" +
			"声音再甜一点|声音改温柔一点|说话慢一点|语气温柔一点|说慢点|用图片1这个人的音色|不要女声|配音：温柔女声|去掉音频|去掉背景音乐|变成男声了|声音变成男声了|你把女声换成男声了|就换成男声了|原声去掉了|原声不要太大|不要原声的背景音乐|原声用新的|原声用男声|原片的声音要男声|视频里的声音用图片1的|换个bgm|去掉bgm|原片是女声|全程人物自己口播|" +
			"女主说：“你好”|台词改成“早上好”“今天上新”|旁白：“大家好”|" +
			// a voice that is only named (the original may have it), one that may be the narration's, and what a space leaves unsure
			"用男声配音|男声配音|男声来配|女声配音|换原声|加一句旁白“欢迎光临”，用男声配音|加个旁白，男声来配|加旁白，重新配音|旁白：“大家好”，找个男的配音|不要换背景 换声音|换人后声音要自然|把原声去掉了，我没让你去|把声音换了，不对，重新出方案|把声音换了，重新出方案，之前那个不对",
		"nothing": "戴墨镜|换成男的|改为女的|把她换成男的|换成男生|注重配色|口型同步|翻译成英文|女主介绍产品|语速|台词不变|复刻口播内容|要里面的台词内容|让你用视频里面的台词|不要字幕|不要原声？|不要原声吗？|保留原声？|" +
			"声音怎么变成男的了|男声太小了|降噪|口播发音标准准确|口播读错字、口齿不清|不要原声的字幕|声音换了吗|怎么换声音|为什么不能换声音|要不要换成男声|把背景改成走在公园里边散步边说台词|台词为啥改了|女主说：“不要原声了吧，重新录一遍”也不对|改成30秒|重新出方案|" +
			// what the video is, a picture's grain, a place; what went wrong; the words and the lips, as the original has them
			"这是一条口播视频|这是带货口播|画面清晰一点，去掉噪点|音乐节现场的感觉|台词要和原声一模一样，一个字都不能改|口型要和原声对上|不用了|算了|不用了，直接生成",
	} {
		for _, q := range strings.Split(said, "|") {
			if got := wishOfSound(q, false).told(); got != want && !(want == "nothing" && got == "open" && strings.Contains(q, "“")) { // a quoted line is the user's own
				t.Errorf("%s: read as %s, not %s", q, got, want)
			}
		}
	}
}

// A request that speaks of the sound without saying whether the original's
// is to stay gets its plan as before, with the original's sound, and is asked
// beside it. Whoever says nothing of the sound, has it kept or changed in
// plain words, only names what the original says, or speaks of something
// else in words that sound like it, is not asked.
func TestTheAgentAsksWhetherTheOriginalsSoundStays(t *testing.T) {
	const lines = "山高路远，慢慢走。"
	for q, asks := range map[string]bool{
		"全程人物自己口播": true, "男主播声音": true, "女主说：“你好”": true, "台词改成“早上好”“今天上新”": true, "旁白：“大家好”": true, "台词改短一点": true,
		"音乐换成轻快的": true, "复刻内容 人物背景 男主播声音": true, "配上解说旁白": true, "声音甜一点": true, "说话慢一点": true, "声音换成甜一点的": false, "说重点": false, "用图片1这个人的音色": true, "不要女声": true, "配音：温柔女声": true,
		"要男声": true, "用男声": true, "男声": true, "声音要男的": true, "旁白换成男声": true, "原声不要太大": true, "变成男声了": true,
		"戴墨镜": false, "台词不变": false, "复刻口播内容": false, "要里面的台词内容": false, "让你用视频里面的台词": false, "台词为啥改了": false, "声音不变": false, "用她自己的声音": false,
		"把背景改成走在公园里边散步边说台词": false, "保留原声，女主说：“你好”": false, "不要字幕": false, "语速": false, "口型同步": false, "翻译成英文": false, "女主介绍产品": false, "注重配色": false,
		"改成男声": false, "静音": false, "去掉音频": false, "把@视频1的声音去掉": false, "不要原声": false, "换成男的": false, "把她换成男生": false, "不要原声？": false,
	} {
		for _, noted := range []string{"", q} { // the model notes the wish, or not
			row, kept, asked, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+q, noted, lines)
			if asked != "" || strings.Count(reply, AskSound) != map[bool]int{true: 1}[asks] || asks && (gone(row) || strings.Index(reply, AskSound) > strings.Index(reply, "```plan")) {
				t.Errorf("%s, noted %q: asks %v\n%q %q\n%s", q, noted, asks, row, kept, reply)
			}
		}
	}
	// What the model makes of it settles nothing: only the user's words do.
	if _, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，男主播声音", "保留原片声音（男主播声音）", lines); strings.Count(reply, AskSound) != 1 {
		t.Errorf("the model noted that the sound stays:\n%s", reply)
	}
	// What else a clause asks beside the voice is not lost with it.
	if _, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，全程运镜特写 改成男声", "", lines); !strings.Contains(reply, "全程运镜特写") || !strings.Contains(reply, "【声音】去掉原声") {
		t.Errorf("a clause with two wishes:\n%s", reply)
	}
}

// answered is the memory after a turn that was answered so.
func answered(m AgentMemory, question, reply string) AgentMemory {
	m.Observe(Job{ID: NewID(), Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", SessionID: "s", Prompt: question}, Result: reply}, nil)
	return m
}

// The question is answered in the sentence it gives, in a word, by the voice
// that is wanted, or in the user's own way; the answer for the original's
// sound is kept in the plan and not asked again, until another voice is
// wanted after all.
func TestTheQuestionForTheSoundIsAnswered(t *testing.T) {
	const ask, lines = "女主换成@图片1，女主说：“你好”", "你好"
	asked := func(t *testing.T) AgentMemory {
		m := AgentMemory{}
		_, _, _, reply := soundTurn(t, &m, ask, "", "")
		if strings.Count(reply, AskSound) != 1 {
			t.Fatal(reply)
		}
		return answered(m, ask, reply)
	}
	for _, q := range []string{"去掉原声，换成新的声音", "不要", "不沿用", "不用", "不要原声，用男声配", "去掉原声重新配音", "换成男声", "要男声", "男声", "那就男声吧", "用男的声音"} {
		m := asked(t)
		row, _, need, reply := soundTurn(t, &m, q, "", lines)
		if need != "" || !gone(row) || !strings.Contains(row, "“你好”") || strings.Contains(reply, AskSound) || !strings.Contains(reply, RevoiceNote) {
			t.Errorf("%s: %q %s\n%s", q, row, need, reply)
		}
	}
	for _, q := range []string{"保留原声", "要", "沿用", "是的", "用原来的声音"} {
		m := asked(t)
		row, _, need, reply := soundTurn(t, &m, q, "", lines)
		if need != "" || gone(row) || strings.Contains(reply, AskSound) || !strings.Contains(row, "保留原声") {
			t.Errorf("%s: %q %s\n%s", q, row, need, reply)
		}
		if row, _, _, reply = soundTurn(t, &m, "台词再短一点", "", lines); gone(row) || strings.Contains(reply, AskSound) {
			t.Errorf("%s, then the lines again: %q\n%s", q, row, reply)
		}
		if row, _, need, _ = soundTurn(t, &m, "还是换成男声吧", "", lines); need != "" || !gone(row) || strings.Contains(row, "保留原声") || !strings.Contains(row, "男声") {
			t.Errorf("%s, then 还是换成男声吧: %q %s", q, row, need)
		}
	}
	// A word, or the name of a voice, is an answer only to that question.
	for _, q := range []string{"不要", "男声"} {
		m := AgentMemory{}
		soundTurn(t, &m, "女主换成@图片1，戴墨镜", "", lines)
		if row, _, _, _ := soundTurn(t, &m, q, "", lines); gone(row) {
			t.Errorf("%s, with nothing asked: %q", q, row)
		}
	}
	// With no line anywhere, the answer for another voice is asked for them,
	// and waits for them like any other wish for one.
	for _, q := range []string{"去掉原声，换成新的声音", "不要", "要男声"} {
		m := AgentMemory{}
		_, _, _, reply := soundTurn(t, &m, "女主换成@图片1，男主播声音", "", "")
		m = answered(m, "女主换成@图片1，男主播声音", reply)
		_, _, need, _ := soundTurn(t, &m, q, "", "")
		if m = answered(m, q, need); need != NeedLines || m.Sound == "" || !m.AwaitsLines("山高路远，慢慢走。") {
			t.Fatalf("%s: %q, waits %q", q, need, m.Sound)
		}
		if row, _, need := soundOf(t, &m, "山高路远，慢慢走。", "", "山高路远，慢慢走。"); need != "" || !gone(row) || !strings.Contains(row, "“山高路远，慢慢走。”") {
			t.Errorf("%s, then its lines: %q %s", q, row, need)
		}
	}
}

// What a message says of the sound is read once and kept for a while, by all
// turns together: many at once, over more messages than are kept, each get
// what theirs says.
func TestTheSoundIsReadForManyTurnsAtOnce(t *testing.T) {
	said := []string{"女主换成图片1，声音换成男声", "女主换成图片1，去掉原声", "女主换成图片1，声音不变", "女主换成图片1"}
	messages, want := []string{}, []soundWish{}
	for i := range 40 { // each kept twice: its wish and its parts
		message := said[i%len(said)] + strings.Repeat("，背景亮一点", i/len(said))
		messages, want = append(messages, message), append(want, readWish(message, false))
	}
	if want[0].voice == "" || !want[1].gone || !want[2].keeps && !want[2].still || want[3] != (soundWish{}) {
		t.Fatalf("read as %+v", want[:4])
	}
	var turns sync.WaitGroup
	for turn := range 4 {
		turns.Go(func() {
			for i := range messages {
				at := (i*7 + turn) % len(messages)
				if got := wishOfSound(messages[at], false); got != want[at] {
					t.Errorf("%s: %+v, want %+v", messages[at], got, want[at])
				}
				if parts := partsOfSound(messages[at]); len(parts) < 1 {
					t.Errorf("%s: no parts", messages[at])
				}
			}
		})
	}
	turns.Wait()
}
