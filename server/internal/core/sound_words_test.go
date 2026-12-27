package core

import (
	"slices"
	"strings"
	"testing"
)

// How people type it: with how firmly they mean it, whose sound it is in
// every manner, the verbs they use, and what a voice is like. No wording
// that is none may take the original's sound away.
func TestEverydayWordsForTheSound(t *testing.T) {
	const never = "" // whatever it is read as, the original's sound stays
	for _, group := range []struct{ want, said string }{
		{"gone", "一定要去掉原声|原声一定要去掉|必须去掉原声|务必去掉原声|记得去掉原声|原声需要去掉|要把原声去掉|一定不要原声|绝对不要原声|千万别用原声|坚决不要原声|原声全部去掉|原声彻底去掉|" +
			"原声就不要了|原声都不要|先把原声去掉|原声给我去掉|我不想要原声|我需要去掉原声|麻烦去掉原声|原声去掉哈|原声去掉，谢谢|最重要的是去掉原声|重点是去掉原声|还有原声去掉|还有就是去掉原声|切记去掉原声|" +
			"原声绝对不要|原声不能留|原声不能有|不能有原声|不要出现原声|不许有原声|原声可以去掉|请务必把原声去掉|但是要去掉原声|不想听到原声|只去掉原声|人物换成图片1、原声去掉"},
		{"gone", "移除原声|把原声删了|把原声关了|把原声弄掉|不带原声|别带原声|不含原声|原声不需要保留|原声不用保留|不需要保留原声|没必要保留原声|原声没必要保留|不必保留原声|原声无需保留|无需保留原声|" +
			"无原声|剔除原声|原声剪掉|原声抹去|原声消音|把原声消了|原声拿掉|去掉原生|不要原生|去掉源声"},
		{"gone", "去掉原视频声音|去掉原视频的声音|去掉原片声音|去掉原来视频里的声音|去掉原先的声音|去掉以前的声音|去掉原有的声音|原有声音去掉|去掉视频原声|去掉视频原音|去掉视频自带的声音|去掉自带的声音|去掉本身的声音|" +
			"去掉参考视频的声音|参考视频的声音不要|去掉我上传的视频的声音|去掉原视频女声|去掉视频里的女声|去掉原视频的配音|原视频的配音不要|去掉原视频的人声|原视频的旁白不要|去掉视频1里的声音|去掉原视频的声音和背景音乐"},
		{"mute", "去掉视频声音|去掉视频的声音|不要视频的声音|视频声音不要|把视频声音去掉|去掉这个视频的声音|去掉我视频的声音|去掉里面的声音|视频里的声音不要|视频的声音一定要去掉|去掉视频的声音和字幕|一定不要声音|声音一定要去掉"},
		{"voice", "换掉原视频的声音|换掉原片声音|换掉视频里的声音|换掉原来的声音|把原来的声音换掉|原来的声音换成男声|换掉女主的声音|把她的声音换掉|替换原声|替换掉原视频的声音|把原声替换成男声|" +
			"声音要换掉|声音要换|声音要改|声音要换成男声|声音一定要换成男声|必须换成男声|记得换成男声|声音也要换成男声|需要换声音|我要换声音|想换个声音|想要换成男声|声音全部换成男声|声音给我换成男声|配音要换成男声|" +
			"改成男声配音|改成男的说|声音改男|声音换男|换成男音|换成男生的声音|换成男人的声音|换成男性的声音|换成大叔音|换成大叔的声音|换成小孩的声音|换成老人的声音|换成磁性男声|换成低沉的男声|换成沉稳的男声|改成温柔女声|" +
			"声音换成温柔一点的女声|换成普通话男声|换成御姐音|声音换成大叔|声音换成机器人的|换成AI配音|人物的声音换成男声|换个低沉的男声|换一个有磁性的男声|把声音一定要换了|只换声音|换一下原视频的声音|" +
			"换成图片1的声音|声音换成图片中人物的|声音跟着人物换|声音也跟着变|人换了声音也要换|人换了声音也要变|人物换了，声音也要跟着换"},
		{"voice", "给他换个声音|给她换个声音|声音换一换|声音改一改|换个人的声音|换个别人的声音|换另一个人的声音|声音换成跟图片一样的|声音换成和图片1一样的"},
		{"voice+gone", "原来的声音去掉换成男声|原声去掉后换成男声|视频的声音去掉改成男声|女声去掉换成男声|去掉原声换成男声"},
		{"mute", "要无声的|要静音的|做静音处理|消音处理|不带声音|关声音"},
		{never, "不关声音|声音跟图片一样|声音和图片1匹配|不要去掉原声换成男声|原声去掉杂音|说话的人换成男的|换个人|换个人物|给他戴墨镜|不带声音设备"},
		{never, "一定要原声|必须保留原声|原声一定要保留|记得保留原声|原声必须有|原声不能去掉|原声不能少|不能没有原声|原声一定不能去掉|千万别去掉原声|原声别动|不要移除原声|不要弄掉原声|别删原声|声音不要变|声音一定不能变|" +
			"声音要一样|声音要和原来一样|声音要原来的|千万别忘了保留原声|不要换声音|不需要换声音|声音不需要换|不用换成男声|别换成男声|声音不要换成男声|不要把声音换成男声|不想换声音|不想去掉原声|不想把原声去掉|" +
			"不要去掉视频的声音|视频的声音不要去掉|声音不要去掉|保留视频的声音|不要动视频的声音|只要原声|只用原声|原声还是要的"},
		{never, "原声要不要|原声要不要去掉|要不要去掉原声|是不是要去掉原声|声音要不要换|如果要去掉原声|如果换成男声呢|为什么要去掉原声|谁让你去掉原声|不是要去掉原声|没说要换成男声|我没说要去掉原声|你把原声去掉了|" +
			"怎么把原声去掉了|原声怎么没了|原声没有了|原声去掉了吗|原声要去掉吗|除了原声其他都去掉|除去原声|视频里还有原声|视频没有声音|视频怎么没声音|声音不自然|声音变了|换成原来的女声|换回原来的声音|用原来的男声|" +
			"换成原视频的声音|换成她自己的声音|换成女主的声音|改一下男声|男声大一点|声音不需要跟原片一样|不要求和原声一样"},
		{never, "把女主换成男生|换成年轻男人|换成小孩|换成大叔|换成机器人|女主换成男主持人|换成图片1里的男人|改成男主播|换成穿西装的男士|换成老人|女的换成男的|女主换成男的|换成男士西装|改成女士的衣服|" +
			"音乐换成男声唱的|背景音乐换成低沉的|旁白换成低沉的男声|旁白用大叔音|加男声旁白|换首歌|音乐换掉|不要音乐|去掉背景音乐|去掉音效|去掉视频音乐|去掉视频里的音乐|视频的背景音乐不要|去掉原视频的背景音乐"},
	} {
		for _, q := range strings.Split(group.said, "|") {
			got := wishOfSound(q, false).told()
			if got != group.want && group.want != never || group.want == never && slices.Contains([]string{"gone", "mute", "voice", "voice+gone"}, got) {
				t.Errorf("%s: read as %s, not %q", q, got, group.want)
			}
		}
	}
}

// 音频 and 音轨 are the video's sound where they are said to be, or have a
// voice; by themselves only in a project that has no sound file, where they
// can be nothing else. What is said of a sound file stays as it was typed:
// one that is left out says nothing of the video's sound, one put in its place
// sends that off.
func TestTheVideosSoundByAnotherName(t *testing.T) {
	for said, want := range map[string][2]string{ // without a sound file in the project, with one
		"去掉原视频的音频": {"gone", "gone"}, "去掉原音频": {"gone", "gone"}, "原视频的音轨不要": {"gone", "gone"}, "去掉视频的音频": {"mute", "mute"}, "把视频1的音频去掉": {"gone", "gone"},
		"换掉原视频的音频": {"voice", "voice"}, "音频换成男声": {"voice", "voice"}, "把原视频的音频换成男声": {"voice", "voice"}, "保留原视频的音频": {"keeps", "keeps"}, "去掉原视频的音频，重新配音": {"voice+gone", "voice+gone"},
		"去掉音频": {"mute", "open"}, "不要音频": {"mute", "open"}, "音频不要": {"mute", "open"}, "音频换掉": {"voice", "open"}, "音频不变": {"still", "nothing"}, "以后都不要音频": {"open", "open"},
		"去掉@音频1": {"nothing", "nothing"}, "音频1不要": {"nothing", "nothing"}, "原声换成@音频1": {"gone", "gone"}, "配乐用音频1": {"open", "open"}, "女主说：“去掉音频”": {"open", "open"}, "音频要清晰": {"open", "open"}, "戴墨镜": {"nothing", "nothing"},
	} {
		for i, noSounds := range []bool{true, false} {
			if got := (AgentMemory{noSounds: noSounds}).wishOf(said, false).told(); got != want[i] {
				t.Errorf("%s, no sound file %v: read as %s, not %s", said, noSounds, got, want[i])
			}
		}
	}
	const line = "山高路远，慢慢走。"
	for _, withSound := range []bool{false, true} {
		body := map[string]any{"kind": "video", "prompt": "参考@视频1复刻。女主换成@图片1。", "shots": []map[string]string{{"time": "0-3秒", "line": line}},
			"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}}
		have := map[string]bool{"视频1": true, "图片1": true}
		if withSound {
			have["音频1"] = true
		}
		reply := (AgentMemory{}).PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", "女主换成@图片1，去掉音频"+editMark, have)
		if !strings.Contains(reply, "```plan") || strings.Contains(reply, `【声音】静音`) == withSound || strings.Contains(reply, AskSound) != withSound {
			t.Errorf("a sound file in the project %v:\n%s", withSound, reply)
		}
	}
	// What goes with the sound still goes.
	if _, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，去掉视频的声音和字幕", "", line); !strings.Contains(reply, "【声音】静音") || !strings.Contains(reply, "字幕") {
		t.Error(reply)
	}
}
