package core

import (
	"strings"
	"testing"
)

// The captions, the sound and the rest get a clause each, in the words that
// their rules know; what is no such list stays as it was typed.
func TestEachThingTakenOffHasItsOwnClause(t *testing.T) {
	for said, want := range map[string]string{
		"去掉字幕和水印": "去掉字幕，去掉水印", "去掉水印和字幕": "去掉水印，去掉字幕", "去掉字幕水印": "去掉字幕，去掉水印", "水印、字幕都去掉": "去掉水印，去掉字幕", "不要字幕和水印": "不要字幕，不要水印", "请帮我去掉字幕和水印谢谢": "去掉字幕，去掉水印",
		"声音和字幕都不要": "不要声音，不要字幕", "去掉声音字幕": "去掉声音，去掉字幕", "去掉原声、字幕和水印": "去掉原声，去掉字幕，去掉水印", "去掉音频和字幕": "去掉音频，去掉字幕", "去掉声音和音乐": "去掉声音，去掉音乐", "不要人声和字幕": "不要人声，不要字幕",
		// whose it is, where it is, and more of a kind together
		"去掉原视频的字幕、水印和声音": "去掉字幕，去掉原视频的水印，去掉原视频的声音", "去掉视频的声音和字幕": "去掉视频的声音，去掉字幕", "去掉视频1的字幕和声音": "去掉字幕，去掉视频1的声音", "去掉右下角的水印和字幕": "去掉右下角的水印，去掉字幕",
		"去掉右上角的logo和下面的字幕": "去掉右上角的logo，去掉下面的字幕", "去掉右下角的水印和声音": "去掉右下角的水印，去掉声音", "不出现文字、数字、字幕、花字和贴纸": "不要文字、数字、花字、贴纸，不要字幕", "不生成背景音乐、旁白和字幕": "不要背景音乐、旁白，不要字幕",
		"去除白模视频中的水印、字幕及制作标记": "去掉白模视频中的水印、制作标记，去掉字幕",
		// typed with commas or spaces, or beside something else
		"去掉字幕，水印，声音": "去掉字幕，去掉水印，去掉声音", "字幕，水印都去掉": "去掉字幕，去掉水印", "去掉 字幕 和 水印": "去掉字幕，去掉水印", "女主换成图片1 去掉字幕和水印": "女主换成图片1，去掉字幕，去掉水印", "去掉字幕，水印，保留声音": "去掉字幕，去掉水印，保留声音",
		"女主换成图片1，去掉字幕，水印": "女主换成图片1，去掉字幕，去掉水印", "去掉字幕，声音。换成男声": "去掉字幕，去掉声音。换成男声",
		// what is not to be done, and what was done
		"不要去掉字幕和声音": "不要去掉字幕，不要去掉声音", "把声音和字幕都去掉了": "把声音去掉了，把字幕去掉了",
		// captions by themselves, however that is said
		"去掉@视频1的字幕": "去掉字幕", "去掉视频1里的字幕": "去掉字幕", "把字幕删了": "把字幕去掉了", "字幕删掉": "去掉字幕", "去掉原有的字幕": "去掉字幕", "字幕一定要去掉": "去掉字幕", "字幕也不要": "不要字幕", "不保留原视频的字幕": "不要字幕", "我不想要字幕": "不要字幕",
		"字幕不用保留": "不要字幕", "全片不出现屏幕字幕": "不要字幕", "不额外添加逐句字幕": "不要字幕", "去调字幕": "去掉字幕",
	} {
		if got := apiece(said); got != want || apiece(got) != got {
			t.Errorf("%s\n got %s\n and %s\nwant %s", said, got, apiece(got), want)
		}
	}
	for _, said := range strings.Split("去掉字幕|不要字幕|把@视频1的字幕去掉|去掉水印和logo|不要音乐和旁白|去掉背景音乐|去掉下面的字幕|去掉声音|去掉原视频的声音|保留字幕和原声|要字幕和声音|字幕和声音不要动|声音和字幕都去掉了|字幕和水印去掉了吗|要不要字幕和水印|字幕和水印要不要去掉|为什么没去掉字幕和水印|没有字幕|"+
		"去掉字幕和画面不符的地方|不要字幕和声音不同步|不要有声音和画面延迟|去掉声音和画面的延迟|不要改变动作和字幕|取消静音和字幕|去掉字幕边框|去掉字幕，声音换成男声|去掉字幕，声音，换成男声|去掉字幕，音乐，换成轻快的|去掉字幕，声音大一点|不要字幕\n声音：低沉的男声|"+
		"旁白：“去掉字幕和水印”|女主说：“不要声音和字幕”|女主说去掉字幕和水印|背景换成海边，光线亮一点|*   女1配音（画外音），  声音  低沉", "|") {
		if got := apiece(said); got != said {
			t.Errorf("%s became %s", said, got)
		}
	}
}

// Captions that stay, come back or are put on are told in the words that their
// rules know: a plan that took them off has them again.
func TestCaptionsStayInAnyWords(t *testing.T) {
	for want, group := range map[string]string{
		"保留字幕不变": "字幕留着|字幕保留|字幕还是留着吧|把字幕留着|字幕别去了|字幕不去了|不用去字幕了|不去字幕|字幕不用去了|把字幕加回来|恢复字幕|恢复原来的字幕|下面的字幕留着|原视频的字幕要留着|字幕能留着吗|字幕可以留着|字幕能不能保留|我没让你去字幕|没说要去掉字幕啊|只留字幕",
		"加上字幕":   "把字幕加上|字幕加上|带上字幕|带字幕|配上字幕|要有字幕|字幕还是要的|字幕要的|字幕打开", "加上中文字幕": "带上中文字幕|把中文字幕加上",
		"水印留着，保留字幕不变": "字幕和水印都留着|水印和字幕留着", "保留水印，保留字幕不变": "保留水印和字幕|不用去字幕和水印了", "保留声音，保留字幕不变": "声音和字幕都留着|保留声音和字幕|字幕和声音都不用去了", "不要去掉声音，不要去掉字幕": "不要去掉声音和字幕",
	} {
		for _, said := range strings.Split(group, "|") {
			if got := apiece(said); got != want || apiece(got) != got || subtitlePreference(got) <= 0 {
				t.Errorf("%s: %s, not %s", said, got, want)
			}
		}
	}
	// What the rules read as it stands, what is told of the result, and what leaves it open.
	for _, said := range strings.Split("保留字幕|加字幕|加上字幕|要字幕|不要去掉字幕|保留字幕和原声|字幕留着了|字幕还留着|字幕还在|字幕去不掉|字幕也要|有字幕|字幕不变|字幕别动|字幕不去掉吗|女主留着字幕|旁白：“字幕留着”|加上“你好”字幕|字幕大一点", "|") {
		if got := apiece(said); got != said {
			t.Errorf("%s became %s", said, got)
		}
	}
	// Taken off now, they are not among what stays, by whatever name an old draft has it.
	for _, kept := range []string{"字幕留着", "保留字幕不变"} {
		plan := facePlan{EditVideo: "@视频1", EditNotes: kept + "。戴墨镜", Prompt: "参考@视频1复刻。"}
		for noSubs, want := range map[bool]string{true: "戴墨镜", false: kept + "，戴墨镜"} {
			if e := agentIdentityInstructions(plan, faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}}, "戴墨镜", noSubs); strings.Join(e.Notes, "，") != want {
				t.Errorf("%s, captions off %v: %q", kept, noSubs, e.Notes)
			}
		}
	}
}

// removed is what the plan of a swap takes off: the captions, a watermark, and
// the sound in the words of its row. noted is what the model made of it.
func removed(t *testing.T, wish, noted string) (captions, watermark bool, sound string) {
	t.Helper()
	row, kept, asked, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+wish, noted, "山高路远，慢慢走。")
	if asked != "" || kept != "" && gone(row) {
		t.Errorf("%s, noted %q: %q kept %q %s", wish, noted, row, kept, asked)
	}
	prompt := planFence.FindString(reply)
	for _, line := range strings.Split(strings.ReplaceAll(prompt, `\n`, "\n"), "\n") {
		watermark = watermark || strings.HasPrefix(line, "【修改】") && strings.Contains(line, "水印")
	}
	return strings.Contains(prompt, removeCaptionLine), watermark, row
}

// Nothing of such a wish is lost, whether the model notes it or not, in one
// clause as in several.
func TestAllThatIsTakenOffIsInThePlan(t *testing.T) {
	for _, tc := range []struct {
		said, sound         string
		captions, watermark bool
	}{
		{"去掉字幕和水印|去掉水印和字幕|字幕水印都去掉|不要字幕，去掉水印|去掉字幕，水印|去掉原视频的字幕和水印", "", true, true},
		{"去掉字幕和声音|去掉视频的声音和字幕|声音和字幕都去掉|声音字幕都不要|去掉字幕和音频|不要声音，不要字幕|字幕，声音都不要", mute, true, false},
		{"去掉原声和字幕|去掉字幕和原声|字幕和原声都不要|去掉原视频的字幕和声音|去掉@视频1的字幕和声音", noSource, true, false},
		{"去掉原声、字幕和水印|去掉原视频的字幕、水印和声音", noSource, true, true}, {"去掉声音和水印|去掉水印，声音", mute, false, true},
		{"声音和音乐都不要|静音，不要音乐|不要旁白，不要声音|静音，去掉背景音乐", mute, false, false}, // silence has none of the rest
		{"去掉@视频1的字幕|把字幕删了|字幕也不要|去掉原有的字幕|我不想要字幕|不保留原视频的字幕", "", true, false},
		{"保留字幕和原声|戴墨镜|字幕和声音不要动", "", false, false},
	} {
		for _, wish := range strings.Split(tc.said, "|") {
			for _, noted := range []string{"", wish, "去掉水印"} {
				if noted == "去掉水印" && !tc.watermark {
					continue
				}
				captions, watermark, sound := removed(t, wish, noted)
				if captions != tc.captions || watermark != tc.watermark || sound != tc.sound && !(tc.sound == "" && !gone(sound)) {
					t.Errorf("%s, noted %q: captions %v, watermark %v, sound %q", wish, noted, captions, watermark, sound)
				}
			}
		}
	}
	// At a place it is not all captions, and a title is none: told as it was typed.
	for _, wish := range []string{"去掉下面的字幕", "去掉底部字幕", "去掉标题", "去掉视频上面的标题"} {
		for _, noted := range []string{"", wish} {
			if _, _, _, reply := soundTurn(t, &AgentMemory{}, "女主换成@图片1，"+wish, noted, ""); strings.Contains(reply, removeCaptionLine) || !strings.Contains(reply, `【修改】`+wish+`。`) {
				t.Errorf("%s, noted %q:\n%s", wish, noted, reply)
			}
		}
	}
	// 一键复刻 reads a request the same way.
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	if err := e.Request("去掉字幕和水印"); err != nil || !e.NoCaptions || strings.Join(e.Notes, "，") != "去掉水印" {
		t.Errorf("一键复刻: captions off %v, notes %q %v", e.NoCaptions, e.Notes, err)
	}
}
