package core

import (
	"strconv"
	"strings"
	"testing"
)

// What stands beside a card, and on it, is true of what the user sees there.

func threeShots() facePlan {
	return facePlan{Shots: []planShot{{Time: "0-5秒"}, {Time: "5-10秒"}, {Time: "10-15秒"}}}
}

// A narration listed below the shots is not all of the last shot.
func TestANarrationBelowTheShotsIsNoShotsOwn(t *testing.T) {
	const words = "“起床洗完脸，别急着用毛巾反复擦，晚上想洗得更干净就温水打湿再擦一遍，换季脸干的时候湿敷两颊歇一会儿。”"
	for _, head := range []string{"旁白全程为女声，不对口型：", "对白与旁白：", "语音依次为：", "【旁白】", "旁白：", "女声旁白：", "温柔女声旁白：", "女主旁白："} {
		if note := shotTimingNote(threeShots(), "镜头1：洗脸。\n镜头2：擦脸。\n镜头3：湿敷。\n"+head+words); note != "" {
			t.Errorf("%s %s", head, note)
		}
	}
	// but it is where each shot has such a row
	if note := shotTimingNote(threeShots(), "镜头1：洗脸。\n旁白：“先洗脸。”\n镜头2：擦脸。\n旁白：“再擦干。”\n镜头3：湿敷。\n旁白："+words); !strings.Contains(note, "第 3 个镜头只有 5 秒") {
		t.Error(note)
	}
}

// Each of several rows that lie in one shot shows its own line, and a further line of
// the shot stands on the card once.
func TestAFurtherLineStandsOnTheCardOnce(t *testing.T) {
	got := SayRest("好的。\n```plan\n" + `{"kind":"video","prompt":"镜头1：小机器人走到台前开口说：“不会拍摄”。小机器人交叉双手开口说：“不会剪辑”。小机器人举起白纸开口说：“不会文案”。小机器人敲敲键盘开口说：“不会脚本”。\n镜头2：小机器人站在门口挥手开口说：“我们不见不散”。","shots":[{"time":"0-2秒","scene":"小机器人走到台前","line":"不会拍摄"},{"time":"2-4秒","scene":"小机器人举起白纸","line":"不会文案"},{"time":"4-6秒","scene":"小机器人敲敲键盘","line":"不会脚本"},{"time":"6-9秒","scene":"小机器人站在门口挥手","line":"我们不见不散"}]}` + "\n```")
	if n := strings.Count(got, "「不会剪辑」"); n != 1 {
		t.Errorf("%d times: %s", n, got)
	}
}

func TestAShopSignStaysReadable(t *testing.T) {
	for _, shot := range []string{"老板没有说话，抬头看着自家招牌。", "老板娘无奈地看着门口的招牌。", "店里没有客人，门口招牌灯箱闪了一下。", "没有人接电话。", "她不会地看了一眼电话。"} {
		if got := SentPrompt(noSubtitlePrefix+"\n镜头1："+shot, nil); strings.Contains(got, "招牌电话不可读") {
			t.Errorf("%s: %s", shot, got)
		}
	}
	for _, wish := range []string{"不出现招牌和电话。", "画面里没有店名招牌、电话。", "不要拍到招牌。", "画面无招牌无电话。", "【以下一律不要出现】字幕，任何文字，数字。"} {
		if got := SentPrompt(noSubtitlePrefix+"\n"+wish, nil); !strings.Contains(got, "招牌电话不可读") {
			t.Errorf("%s: %s", wish, got)
		}
	}
}

// A shot without a word is told of once, by its number on the card, and not at all
// where the user leaves it so.
func TestASilentShotIsToldOfOnce(t *testing.T) {
	seen := strings.Split("老板切开卤肉|大姐掀起门帘|锅里冒出热气|小孩踮脚张望|案板上摆满葱花|伙计端来瓷碗|客人夹起一筷|灯笼晃了两下|收银台放着零钱|外卖员等在门口|大爷捧碗喝汤|窗外下起小雨|老板擦干净手|招牌亮起灯", "|")
	plan := func(lines ...string) string {
		prompt, shots := "", []map[string]string{}
		for i, line := range lines {
			prompt += "镜头" + strconv.Itoa(i+1) + "：" + seen[i]
			if line != "" {
				prompt += "，说：“" + line + "”"
			}
			prompt += "。\n"
			shots = append(shots, map[string]string{"time": strconv.Itoa(i) + "-" + strconv.Itoa(i+1) + "秒", "scene": seen[i], "line": line})
		}
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": prompt, "duration": 10, "shots": shots})) + "\n```"
	}
	m := AgentMemory{Rules: []string{"每个镜头都要口播"}}
	silent := plan("刚卤好的。", "", "常来啊。")
	if got := m.SaySilent(silent, "画面再亮一点"); !strings.Contains(got, "第2镜还没有台词") {
		t.Error(got)
	}
	for _, q := range []string{"第2镜保持安静", "第二镜留白挺好", "第2镜不用配音", "第2镜不用台词"} {
		if got := m.SaySilent(silent, q); strings.Contains(got, "还没有台词") {
			t.Error(q)
		}
	}
	m.Draft = planWork(Job{ID: "d", Result: silent})
	if got := m.SaySilent(silent, "换个欢快的音乐"); strings.Contains(got, "还没有台词") {
		t.Error("told again")
	}
	if got := m.SaySilent(silent, "怎么还有镜头没说话，每个镜头都要口播"); !strings.Contains(got, "第2镜还没有台词") {
		t.Error("asked for again")
	}
	if got := m.SaySilent(plan("刚卤好的。", "", ""), "换个欢快的音乐"); !strings.Contains(got, "第2、3镜还没有台词") {
		t.Error(got)
	}
	long := plan("一刀。", "二刀。", "三刀。", "四刀。", "五刀。", "六刀。", "七刀。", "八刀。", "九刀。", "十刀。", "十一刀。", "十二刀。", "", "") // two rows are folded
	got := (AgentMemory{Rules: m.Rules}).SaySilent(long, "画面再亮一点")
	if !strings.Contains(got, "第12镜还没有台词") {
		t.Error(got[:strings.Index(got, "```")], FoldShots(long))
	}
}

// A line that the user has just found wrong is no surprise when it changes.
func TestALineSpokenOfIsNoSurprise(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Rows: []PlanRow{{Line: "这盒虫草一盒能吃一个多月呢"}, {Line: "全场满一百减二十"}, {Line: "欢迎来店里坐坐"}}}}
	now := "好的。\n```plan\n" + `{"kind":"video","prompt":"镜头1：老板说：“一根一根封好，一天一根。”\n镜头2：老板说：“全场满一百减二十”\n镜头3：老板说：“欢迎来店里坐坐”","shots":[{"time":"0-3秒","line":"一根一根封好，一天一根。"},{"time":"3-6秒","line":"全场满一百减二十"},{"time":"6-9秒","line":"欢迎来店里坐坐"}]}` + "\n```"
	if got := m.SayChanged(now, "一盒吃不了一个月"); got != now {
		t.Error(got)
	}
	if got := m.SayChanged(now, "衣服换成红色"); !strings.Contains(got, "第1镜原来是「这盒虫草一盒能吃一个多月呢」") || !strings.Contains(got, linesBack) {
		t.Error(got)
	}
}

// 1080p that the card does not have is not told of in the words above it.
func TestTheResolutionIsToldAsItIs(t *testing.T) {
	reply := "按 9:16、15 秒、1080p 生成。想更清楚可以改成 1080p。\n```plan\n" + `{"kind":"video","prompt":"镜头1：海边。","resolution":"1080p"}` + "\n```"
	if got := (AgentMemory{}).UsualResolution("做一条海边的视频", reply); !strings.HasPrefix(got, "按 9:16、15 秒、720p 生成。想更清楚可以改成 1080p。") {
		t.Error(got)
	}
}

// How captions are to look, or which of them are to go, is no wish for none.
func TestHowCaptionsLookIsNoWordAgainstThem(t *testing.T) {
	for _, q := range []string{"字幕不要有标点", "字幕删掉最后一句", "字幕不要有黑底", "字幕不要有英文", "字幕不要有描边", "字幕不要有延迟", "开头字幕删掉，后面的留着", "字幕不出现错别字", "字幕不要出现在脸上", "不要字幕乱码", "字幕去掉换成英文的"} {
		if n := subtitlePreference(q); n != 0 {
			t.Errorf("%s: %d", q, n)
		}
	}
	for _, q := range []string{"字幕删掉", "字幕不要有", "字幕全部删除", "把字幕擦掉", "字幕去掉就可以了", "字幕都去掉行不行", "把视频字幕去掉然后换脸", "字幕去掉水印去掉", "字幕去掉保留口播", "字幕不要显示出来", "字幕不要出现在画面里", "新视频不存在任何字幕"} {
		if n := subtitlePreference(q); n != -1 {
			t.Errorf("%s: %d", q, n)
		}
	}
	in := JobInput{Kind: "video", Prompt: "老板娘在店门口说：“今天八折”。底部配白色字幕，字幕不要有标点。"}
	if PrepareVideoPrompt(&in); strings.HasPrefix(in.Prompt, "【画面文字限制】") {
		t.Error(in.Prompt)
	}
}

// Nor is a length that a swap no longer has.
func TestTheLengthOfASwapIsToldAsItIs(t *testing.T) {
	reply := "女主换成照片里的人，30 秒一气呵成。想更长可以改成30秒以上。\n```plan\n" + `{"kind":"video","prompt":"参考@视频1，将女主替换为@图片1。","duration":30,"editVideo":"视频1","faceReplacement":{"faces":[{"role":"女主","image":"图片1"}]}}` + "\n```"
	got := AgentMemory{}.InItsTime("把女主换成图片1", reply, func(string) Original { return Original{Seconds: 11} })
	if !strings.HasPrefix(got, "女主换成照片里的人，11 秒一气呵成。想更长可以改成30秒以上。") || !strings.Contains(got, `"duration":11`) {
		t.Error(got)
	}
}
