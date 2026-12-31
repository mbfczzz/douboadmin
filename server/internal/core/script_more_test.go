package core

import (
	"strings"
	"testing"
)

// One line more: the ones there stay as they are, though the model wrote them
// anew, and what somebody is only to "say something" with is no line itself.
func TestMoreLinesBesideTheOldOnes(t *testing.T) {
	const old = "男主说：“保佑我下山之后捡到一部手机”，女主说：“你快起来吧，后面还有人排队呢”"
	const again = "男主@佛祖，保佑我下山以后捡到一部手机|女主@你快点起来吧，后面还有人排着队呢"
	const was = "男主说：“保佑我下山之后捡到一部手机”；女主说：“你快起来吧，后面还有人排队呢”"
	var rows []string
	for _, q := range []string{"台词多加几句", "再加两句台词", "给女主加一句台词", "最后让女主说一句话", "结尾让女主说句话", "让女主说一句俏皮话", "让女主说两句话"} {
		rows = append(rows, q+" / "+again+"|女主@佛祖都坐不住了 / "+was+"；女主说：“佛祖都坐不住了”")
	}
	nextLines(t, old, strings.Join(rows, "\n"))
	nextLines(t, old, "台词多加几句 / 男主@保佑我下山之后捡到一部手机，再中个大奖|女主@你快起来吧，后面还有人排队呢 / 男主说：“保佑我下山之后捡到一部手机，再中个大奖”；女主说：“你快起来吧，后面还有人排队呢”")
}

func TestSayingSomethingIsNoLine(t *testing.T) {
	for q, just := range map[string]bool{
		"最后让女生说一句话": true, "结尾让她说句话": true, "让男主说两句祝福的话": true, "女生最后开口说话": true,
		"男主不要说话": false, "只有男主说话": false, "女主说“你好”": false, "让女主说这句话": false, "女主说：好久不见": false, "别让她说话": false,
	} {
		if got := justTalks.MatchString(q); got != just {
			t.Errorf("%s: %v", q, got)
		}
	}
}

// How a voice is to sound is not said, in quotes or not.
func TestAVoiceNoteIsNotSaid(t *testing.T) {
	for note, want := range map[string]string{
		"男士声音：“自然的中年男声”；女生声音：“清亮的年轻女声”":         "男士声音：自然的中年男声；女生声音：清亮的年轻女声",
		"去掉原声；模型照台词重新配音：“男士用自然的中年男声，语速偏快地絮叨许愿”": "去掉原声；男士用自然的中年男声，语速偏快地絮叨许愿",
		"旁白：“用浑厚的男声”":          "旁白：用浑厚的男声",
		"语气：“絮叨、急切”":           "语气：絮叨、急切",
		"旁白：“这款音色温暖的音箱，今天半价。”": "旁白：“这款音色温暖的音箱，今天半价。”",
		"旁白：“我用我的声音，陪你过冬”":     "旁白：“我用我的声音，陪你过冬”",
		"女主说：“你的声音真好听”":        "女主说：“你的声音真好听”",
	} {
		if got := voicePlain(note); got != want {
			t.Errorf("%s\n got %s\nwant %s", note, got, want)
		}
	}
	if got := AsGiven("男主用中年男声，语速偏快；女主：明亮轻快的女声"); !strings.Contains(got, "语速偏快") {
		t.Error(got)
	}
}

// Whoever a plan has speak says the line by that name, a statue too.
func TestWhomNoListHasSpeaks(t *testing.T) {
	e := EditInstructions{people: []faceReference{{"男主", "@图片1"}}}
	for _, c := range []struct{ on, line, scene, want string }{
		{"佛像", "来来来，我起来你坐这", "佛像站起来", "佛像说：“来来来，我起来你坐这”"},
		{"孙悟空", "俺来也", "他跳下云头", "孙悟空说：“俺来也”"},
		{"", "佛像：来来来，我起来你坐这", "佛像站起来", "佛像说：“来来来，我起来你坐这”"},
		{"", "佛像说：“来来来”", "佛像站起来", "佛像说：“来来来”"},
		{"", "小猫：再来一口", "它舔舔嘴", "小猫说：“再来一口”"},
		{"", "记住：别再熬夜", "她指着镜头", "“记住：别再熬夜”"},
		{"无", "风还在吹", "空镜", "“风还在吹”"},
	} {
		got := e.linesOf(facePlan{Shots: []planShot{{Line: c.line, Scene: c.scene, OnCamera: Data(c.on)}}})
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %s: %q, want %s", c.on, c.line, got, c.want)
		}
	}
}
