package core

import (
	"strings"
	"testing"
)

// leavesOut is which kinds of a project's files a message has left out:
// V the videos, I the pictures, A the sounds.
func leavesOut(message string) (kinds string) {
	var m AgentMemory
	m.materialRules(message)
	for i, out := range []bool{m.WithoutVideo, m.WithoutImage, m.WithoutAudio} {
		if out {
			kinds += "VIA"[i : i+1]
		}
	}
	return kinds
}

// "去掉视频上的水印" is on something in the video: read as "不要视频", it had the
// original left out, and no plan came at all.
func TestAPartOfAFileIsNotTheFile(t *testing.T) {
	for _, group := range []struct{ want, said string }{
		// its sound, what is laid over it, who and what is in it, a stretch of it, how it is to be
		{"", "去掉视频音频|去掉原视频音频|去掉@视频1的音频|不要视频配音|去掉视频音乐|去掉视频杂音|去掉视频BGM|不要原片背景音乐|不要视频原来的声音|去掉视频环境音|只保留视频音乐|只要视频音频"},
		{"", "去掉视频上的水印|去掉视频上的字|去掉视频logo|去掉视频LOGO|去掉视频贴纸|去掉视频标题|去掉视频右上角的标志|去掉视频下方文字|去掉视频台标|去掉视频黑边|去掉视频二维码|去掉视频账号|去掉视频号水印|去掉视频时间水印|去掉视频那个水印|去掉视频所有字幕|去掉视频原有的字幕|去掉视频多余的文字|去掉原片水印和字幕"},
		{"", "去掉视频路人|去掉视频模特|去掉视频女主的耳环|去掉视频其他人|去掉视频人脸|去掉视频帽子|去掉视频道具|不要视频原来的人|不要视频原来的衣服|只用原视频的动作|去掉视频运镜"},
		{"", "去掉视频最后3秒|去掉视频最后几秒|去掉视频开头|去掉视频片尾|去掉视频前3秒|去掉视频后半段|去掉视频第一个镜头|去掉视频中间那段|去掉视频1-3秒|去掉视频00:05后面的|去掉视频10秒后的内容|去掉@视频1最后3秒|删除@视频1前5秒"},
		{"", "不要视频太长|不要视频太暗|不要视频出现字幕|不要视频有水印|不要视频变形|不要视频抖动|不要视频画质太差|不要视频过于夸张"},
		{"", "去掉图片上的水印|去掉图片右下角的水印|去掉图片左边的人|去掉照片上的文字|去掉@图片1上的水印|去掉@图片1logo|不要图片背景|去掉音频里的杂音|去掉音频开头3秒|去掉@音频1人声"},
		{"", "保留视频音乐|参考视频动作|不要删掉视频|不要去掉视频水印|保留视频，去掉水印"},
		// the file itself, whatever is said after it
		{"V", "不要视频|不要视频了|不用原视频|去掉视频|去掉视频吧|不带视频|不用视频做参考|不用视频生成|不用原视频了，直接生成|不用@视频1|不要@视频1了|去掉@视频1重新生成|只用文字分镜"},
		{"V", "去掉视频后重新生成|去掉视频后再出一版|去掉视频开始生成|去掉视频重新来|去掉视频换图片1|去掉视频改用图片1|不用视频也行|不要视频文件|不要视频素材|不要视频片段|不要视频内容|不要视频部分，只要图片|不用原视频自由发挥|不用原视频你来设计|不用原视频全部重做|去掉视频谢谢|不用视频这次"},
		{"I", "不要图片|不用参考图|去掉图片|别用照片|不要参考图直接生成|去掉图片后重新生成"}, {"IA", "只用视频|只用原视频"}, {"VA", "去掉视频和音频|只用图片|不用视频，只用图片|不要视频只用图片"},
		// one sound after another is a list of them
		{"A", "不要音频|去掉音频|不要背景音乐|不要配乐|去掉BGM|去掉bgm|不要音乐音效|不要音乐人声|不要配乐旁白|不要背景音乐和旁白|不要音频配音|不用音频生成"}, {"VI", "不要视频和图片|不要视频、图片"},
	} {
		for _, q := range strings.Split(group.said, "|") {
			if got := leavesOut(q); got != group.want {
				t.Errorf("%s: leaves out %q, not %q", q, got, group.want)
			}
		}
	}
}

// What a message has of the original in it goes on to the plan, by whatever
// name: "@视频1的水印" is said of 视频, or the rules would leave it out.
func TestAWishOnTheVideoByItsNumber(t *testing.T) {
	for said, row := range map[string]string{
		"去掉@视频1的水印": "去掉视频的水印", "去掉视频1的水印": "去掉视频的水印", "去掉@视频1水印": "去掉视频水印", "@视频1里的logo去掉": "视频里的logo去掉", "把@视频1的标题去掉": "把视频的标题去掉", "去掉@视频1里的路人": "去掉视频里的路人",
		"把@视频1的背景换成海边": "把视频的背景换成海边", "把 @视频1 的背景换成海边": "把视频的背景换成海边", "@视频1 背景换成海边": "背景换成海边", "@视频1 去掉水印": "去掉水印", "@视频1加一只猫": "加一只猫", "在@视频1里加一只猫": "在视频里加一只猫",
		"@视频1的画面亮一点": "视频的画面亮一点", "@视频1 戴墨镜": "戴墨镜", "@视频1里的杯子换成咖啡杯": "视频里的杯子换成咖啡杯", "@视频1的背景音乐换成轻快的": "视频的背景音乐换成轻快的",
		// what the template says already, and what is another file's
		"参考@视频1的节奏": "", "动作参考@视频1": "", "背景用@视频1的": "", "保留@视频1的背景": "", "和@视频1一样": "", "以@视频1为准": "", "去掉@视频2的水印": "", "@视频1的女主换成@图片1": "",
	} {
		for _, noted := range []string{"", said} {
			var m AgentMemory
			_, _, _, reply := soundTurn(t, &m, "女主换成@图片1，"+said, noted, "")
			if got := askedRows(reply); strings.TrimSuffix(got, "。") != row {
				t.Errorf("%s, noted %q: %q", said, noted, got)
			}
			// It goes on with the draft.
			if row == "" || noted != "" {
				continue
			}
			if _, _, _, reply = soundTurn(t, &m, "改成30秒", "", ""); strings.TrimSuffix(askedRows(reply), "。") != row {
				t.Errorf("%s, a turn later: %q", said, askedRows(reply))
			}
		}
	}
	e := EditInstructions{Source: "@视频1"}
	for _, same := range []string{"女主说：“@视频1很好看”", "视频9:16", "去掉@视频2的水印", "把@视频1里的杯子换成@图片2", "视频1和视频2的背景都换成海边"} {
		if got := e.saidOfVideo(same); got != same {
			t.Errorf("%s became %s", same, got)
		}
	}
}

// askedRows is the further directions of a plan: its 【修改】 and 【声音】 rows.
func askedRows(reply string) string {
	var rows []string
	for _, line := range strings.Split(strings.ReplaceAll(planPrompt(reply), `\n`, "\n"), "\n") {
		if said := untagged(line); said != line {
			rows = append(rows, said)
		}
	}
	return strings.Join(rows, "")
}

// planPrompt is the first prompt of a plan, as its JSON has it.
func planPrompt(reply string) string {
	_, rest, _ := strings.Cut(planFence.FindString(reply), `"prompt":"`)
	prompt, _, _ := strings.Cut(rest, `","`)
	return strings.TrimSuffix(prompt, `"`)
}
