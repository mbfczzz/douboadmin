package core

import (
	"strings"
	"testing"
)

// everyday checks a reading on two lists: what it is, and what it is not.
func everyday(t *testing.T, name string, reads func(string) bool, is, isNot string) {
	t.Helper()
	for want, notes := range map[bool]string{true: is, false: isNot} {
		for _, note := range strings.Split(notes, "|") {
			if reads(note) != want {
				t.Errorf("%s: %s %v", note, name, !want)
			}
		}
	}
}

func TestEverydayWords(t *testing.T) {
	everyday(t, "only leaves the picture as it is", restNote,
		"保留原来的背景|其余保持不变|镜头不要动|背景别动|动作和场景都保留|帮我保留原来的场景|不要改变镜头顺序|其他都不变|人物的动作和表情跟随原片|画面保持不变|运镜节奏跟原片一致",
		"画面跟随节奏切换|镜头按照节奏切换|背景换成海边|保留原片声音|女主动作不变|不要保留原来的背景|镜头保持稳定|光线调亮|背景虚化|保留杯子|除人物外")
	everyday(t, "on the face only", faceOnlyRequest,
		"只换脸|换张脸就行|除了脸其他都不变|除了脸，其他都不要换|除脸以外都别动|除了女主的脸，别的都不要改",
		"除了脸，衣服也要换|除了衣服其他都不变|除了女主，其他人都不变|不要只换脸|脸没换")
	everyday(t, "a wish", func(s string) bool { return plainChange(s) || lookWish(s) },
		"头发要更红|头发染成非常亮的红色|衣服要红色的|头发长一点|衣服不要太紧|头发弄好看一点|裙子短一点|身材瘦一点|戴墨镜|换成黑色T恤|头发要特别长|背景虚化|背景调亮|镜头慢一点|招牌去掉|去掉杂物|背景里的杂物去掉|让背景有些虚化|"+
			"衣服上的logo去掉|动作不要太快|衣服不要红色|别戴帽子|背景换成太空|背景换成加州海滩|把餐厅换成咖啡馆|声音大一点|女主走慢一点",
		"头发不红|头发不是红色的|头发不够长|衣服特别丑|头发有点短|头发短了点|裙子太短了|衣服好丑|背景特别假|脸不像图片|衣服很好|背景很好看|衣服还是原来的|背景还是原来的|衣服皱了一点|衣服不太合身|衣服没换|背景换成什么好|"+
			"麻烦快一点|视频短一点|时长改成8秒|比例改成竖屏|标题改成上新")
}

// Released clients append the request themselves: what it changes in the sound
// or the scene is no longer said to stay the original's.
func TestAppendedChangesAreNotContradicted(t *testing.T) {
	e := EditInstructions{Source: "视频1", Places: "（餐厅）"}
	e.AddPerson("大衣女生", "图片1")
	sent := func(note string) string {
		base, err := e.PersonPrompt(true, 2000)
		if err != nil {
			t.Fatal(err)
		}
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note}
		PrepareVideoPrompt(&in)
		got, tail, ok := strings.Cut(in.Prompt, remakeNoteMarker)
		if !ok || tail != note {
			t.Errorf("%s: sent as %q", note, tail)
		}
		return got
	}
	everyday(t, "new sound", func(note string) bool { return !strings.Contains(sent(note), RemakeOriginalAudio) },
		"静音|去掉原声|不要原声|音乐换成轻快的|换一首音乐|我要换音乐|加上旁白|配上音乐|旁白：大家好|台词：“你好”|台词改成“你好”|声音用@音频1|配音换成男声|把口播改成英文|女主说：“你好”|"+
			"不要旁白|去掉台词|不要背景音乐|只要背景音乐|女主不要说话|女主说话温柔一点|语速慢一点|女主说英文|台词由女主说",
		"声音不变|台词不变|保留原声|台词用原来的|声音用原片的|不用原片的衣服|背景换成海边|不要改台词|台词不用改|音乐别换|不要换音乐|别加旁白|衣服换成红色|声音清晰")
	everyday(t, "new scene", func(note string) bool {
		got := sent(note)
		if scene := strings.HasPrefix(got, "参考@视频1的场景、"); scene != strings.Contains(got, "（餐厅）") {
			t.Errorf("%s: half of the scene stays\n%s", note, got)
		}
		return !strings.Contains(got, "（餐厅）")
	}, "背景换成海边|场景改成咖啡馆|把餐厅换成咖啡馆|换到室外", "背景不变|保留原来的场景|头发染成红色|再加一只猫|音乐换成轻快的")
	everyday(t, "an exception to the original's props", func(note string) bool { return strings.Contains(sent(note), "【动作】除指定修改外，") },
		"背景换成海边|再加一只猫|头发染成红色", "背景不变|衣服不变|只换人")
}

// One direction stands for another, or both are needed.
func TestSameThing(t *testing.T) {
	e := EditInstructions{people: []faceReference{{"女主", "@图片1"}}}
	for want, pairs := range map[bool]string{
		true: "背景换成海边/背景为海边|头发染成红色/女主头发红色|穿红色连衣裙/身穿一条红色长裙|把招牌改成“欢迎”/招牌换成“再见”|镜头推近/镜头拉远|旁白：“大家好”/旁白：“欢迎”|发型不变/发型改成短发|发色不变/头发染成红色|戴墨镜/戴一副墨镜|卷发女生保持原样/女生换个姿势|大衣女生保持原样/大衣女生换上西装",
		false: "背景换成海边/背景虚化一点|背景换成海边/背景里加一只猫|头发染成红色/发型改成短发|上衣换成白衬衫/裤子换成黑色|戴墨镜/戴帽子|女主头发染成红色/店员头发染成红色|旁白：“大家好”/女主说：“欢迎”|" +
			"衣服换成红色/衣服上的logo去掉|发型不变/头发染成红色|发色不变/发型改成短发|衣服换成红色/衣服不要变形|背景换成海边/镜头推近|" +
			// a name by someone's look is not their look, nor someone else
			"让大衣女生坐下/穿大衣|眼镜男生保持原样/戴眼镜|墨镜男保持原样/不要墨镜|卷发女生保持原样/换成卷发|卷发女生保持原样/大衣女生换上西装|大衣女生换上西装/白裙女生换上婚纱",
	} {
		for _, pair := range strings.Split(pairs, "|") {
			a, b, _ := strings.Cut(pair, "/")
			if e.sameThing(a, b) != want || e.sameThing(b, a) != want {
				t.Errorf("%s: same %v %v", pair, e.sameThing(a, b), e.sameThing(b, a))
			}
		}
	}
	// A short line to be said is not said by a longer one.
	said := []string{"旁白：“大家好，欢迎”"}
	if inLines(said, "女主说：“欢迎”") || !inLines(said, "旁白：大家好，欢迎") || !inLines([]string{"台词：“大家好”；“欢迎”"}, "女主说：“欢迎”") {
		t.Error("short lines")
	}
}
