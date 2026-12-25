package core

import (
	"regexp"
	"strconv"
	"strings"
)

// Rules tell the Agent how 后期 is planned: one plan for all of it, with only
// what can be done now.
func (t PostTools) Rules() string {
	fields := []string{
		`clips 按播放顺序写，整条用只写 video；只用一段写 from、to（这条视频自己的秒数）；要去掉中间一段，就把同一条写两次`,
		`joint："fade" 段与段之间淡出淡入，换时间或地点时用，同一场戏不写（直接切）`,
		`speed：0.5–2 倍速`,
		`ratio："9:16"、"16:9"、"1:1"、"3:4"、"4:3"；默认铺满、裁掉多出的边（横竖互转会裁掉大半，正文里说一声）；用户要画面完整才加 "fit":"whole"（缩小、两边虚化）`,
	}
	add := func(yes bool, field string) {
		if yes {
			fields = append(fields, field)
		}
	}
	add(t.Erase, `erase：true 去掉画面上烧录的字幕`)
	add(t.Hear, `subtitles：{"auto":true} 听视频里的话自动配字幕，时间自动对准；{"lines":[{"at":0,"to":2.5,"text":"…"}]} 是自己写的字幕，秒数按成片算；可加 "position":"top|middle|bottom"、"size":"small|large"、"style":"黑底|黄色大字"`)
	add(!t.Hear, `subtitles：{"lines":[{"at":0,"to":2.5,"text":"…"}]} 自己写的字幕，秒数按成片算；可加 "position":"top|middle|bottom"、"size":"small|large"、"style":"黑底|黄色大字"`)
	add(t.Dub, `effects：看着画面配上去的声音，写清有哪些动作声和环境声，如「雨声、踩水的脚步声、关车门声」；会自动对准动作`)
	add(t.Dub, `music：{"note":"情绪、乐器、节奏","volume":30} 新配一首贯穿全片的音乐；用户自己的音频写 {"file":"音频1"}`)
	add(!t.Dub, `music：{"file":"音频1","volume":30} 用户自己上传的音乐`)
	if voice := "低沉稳重的男声"; t.Reads() {
		if len(t.Voices) > 0 {
			voice = strings.Join(t.Voices[:min(len(t.Voices), 12)], "|")
		}
		most := ""
		if t.ReadMost > 0 {
			most = "，全文不超过 " + strconv.Itoa(t.ReadMost) + " 字"
		}
		fields = append(fields, `narration：{"text":"旁白原文","voice":"`+voice+`"} 从头读，每秒不超过 4 个字`+most+`；用户没给原文就按看到的画面写，口语，不复述已有的对白`)
	}
	add(t.Translate, `translate："英语" 把说的话翻成另一种语言，保留原来的音色和口型时间`)
	voice := `voice："mute" 去掉原来的全部声音（去音频、静音），只留画面`
	if t.Separate {
		voice += `，"vocal" 只留人声，"backing" 去掉人声留环境声`
	}
	noise := ""
	if t.Separate && !t.Clean { // with a free way to take the hiss down, that is told where it is asked for (MoveRules)
		noise = `降噪、去杂音：voice 写 "vocal"。`
	}
	loud := `loud：原声的音量，1.8 调大、0.5 调小`
	if t.Reads() {
		loud += `；分开调写 {"own":1.5,"effects":0.6,"narration":1.2}`
	}
	fields = append(fields, voice, loud, `titleText：片名，开头两秒显示在画面上`,
		`look："调亮"、"调暗"、"更鲜艳"、"更柔和"、"偏暖"、"偏冷"、"黑白"、"电影感"，要几样写成 ["调亮","偏暖"]，同一个写两次更明显`,
		`logo：{"file":"图片1","position":"右上"} 一直显示在角上（左上、右上、左下、右下）；没有图片就请用户发一张，只要文字写 {"text":"店名"}，12 字内`)
	return "\n【后期】项目里已有的视频可以直接加工，不用重新生成或上传。用户要拼接、剪短、变速、改横竖屏，或处理字幕、声音、色调、logo、片名时，给一份后期方案，一次做完所有要求，用户只确认一次：\n" +
		"```plan\n{\"kind\":\"post\",\"title\":\"不超过 10 字\",\"clips\":[{\"video\":\"成片2\",\"from\":0,\"to\":12.5}]}\n```\n" +
		"需要的再加，没提到的不写：\n- " + strings.Join(fields, "\n- ") + "\n" +
		"怎么定：\n" +
		"1. 没说是哪条，就用最新的那条；说「第2段」就用那一段最新的一版；拼整部时按段号各用一条，标了「to 写」的照写。\n" +
		"2. 说得笼统时替用户拿主意，不反问。「声音单调、没声音」：保留原声，effects 按画面写，情绪需要时加一首音乐；原声很吵才用 mute。「太长、太拖」：按看完整条的记录剪掉停顿、重复和有问题的画面，保留完整的对白和动作。\n" +
		"3. 不在动作或对白中间剪断；看不到内容又必须知道时，请用户说出时间，不编造画面。\n" +
		"4. 改做过后期的那条（音乐小一点、字幕大一点、不要片名了）：写 \"base\":\"成片3\" 和要改的项，别的不写：剪辑、字幕和做好的声音自动照旧，不重做、不再扣积分；不要的项写 false；换一首音乐、重配音效时，描述要和原来不同；look 写改后的全部。\n" +
		"5. 正文只用一两句说清做哪几项、为什么；不写参数，不承诺一定没有瑕疵。\n" +
		"6. 换人、换场景、改剧情、补新镜头不是后期，按普通方案做；那条视频已经是素材（@视频N）时，在它上面改。上面没列的能力不要答应，可以说现在还做不了。\n" +
		"7. 重新配音（换个声音说新台词）：voice 写 \"mute\"，narration 写台词和音色。" + noise + "每句换一个音色的多角色配音、用自己的录音、自己框选去字幕（自动去不干净，或只想去某一块）、逐句对时间调字幕，要用户自己动手：告诉他点那条视频卡片的「更多」或「配声音 → 自己调整」里的哪一项，不出方案。用户只是问怎么做、在哪里时，先说一句话就能做，再说自己动手的入口。"
}

// postMoved are the words that ask for one of the moves of post_moves.go, or
// for what is often asked with them and cannot be made.
var postMoved = regexp.MustCompile(postPolish + `|倒[着]?放|镜像|翻转|翻过来|颠倒|反了|旋转|转正|[左右针]转|转个?方向|拍[歪倒横反]|转场|叠化|溶解|滑动|擦除|淡入|淡出|渐[显隐入出]|停顿|空白|气口|冷场|卡壳|紧凑|拖沓|` +
	`文字|字样|花字|大字|卖点|价格|引导语|降噪|底噪|杂音|噪音|电流声|数字人|对口型|克隆|画中画|变声`)

var postPolished = regexp.MustCompile(postPolish)

// MoveRules tells the Agent of those moves, on a turn whose message asks for
// one: they are no part of every plan (the rules stay within what a turn is
// held for).
func (t PostTools) MoveRules(q string) string {
	if !postMoved.MatchString(q) {
		return ""
	}
	polish, fields := "", []string{
		`joint 还可写 "dissolve" 叠化、"slide" 滑动、"wipe" 擦除`,
		`reverse：true 倒放；flip：true 左右镜像；turn：90|180|270 顺时针旋转`,
		`fades："in" 片头淡入、"out" 片尾淡出、"both" 两头`,
		`texts：[{"text":"限时5折","at":3,"to":6,"position":"top|middle|bottom","size":"small|large"}] 画面上显示一会儿的字，最多 8 处、每处 30 字内，秒数按成片算`,
	}
	if t.Tight {
		fields = append(fields, `tight：true 剪掉说话间的停顿和空白（口播、对话用；全程有音乐的没有可剪的），不能和自己写的字幕、texts 一起用`)
	}
	if t.Clean {
		fields = append(fields, `clean：true 降噪、去底噪，不扣积分；杂音很重、只想留人声才用 voice`)
	}
	if postPolished.MatchString(q) {
		polish = "\n用户要精修成片：看完整条，只挑真正有用的 2–5 项合成一份方案（剪掉停顿或拖沓、字幕、配乐或音效、调色、片名、片尾淡出），一次确认。画面里已有字幕就不再加，已有音乐就不再配乐，原声好听就保留；不换画面比例，不翻译。用户说了不要的不做。正文一两句说清每项为什么。"
	}
	return "\n后期方案还能写：\n- " + strings.Join(fields, "\n- ") + "\n数字人、对口型、克隆声音、画中画、变声现在做不了，直接说明。" + polish
}

// PostGuide is how the user is told of 后期 when they ask what can be done.
func (t PostTools) Guide() string {
	can := []string{"拼接", "剪短", "变速", "倒放", "镜像", "加转场", "改横竖屏", "调色", "加画面文字"}
	if t.Tight {
		can = append(can, "剪掉停顿")
	}
	for _, x := range []struct {
		yes  bool
		name string
	}{{t.Erase, "去字幕"}, {true, "加字幕"}, {t.Dub, "配音效"}, {true, "配乐"}, {t.Reads(), "旁白"}, {t.Translate, "翻译"}, {t.Separate, "只留人声"}, {t.Clean, "降噪"}, {true, "去掉声音"}, {true, "调音量"}, {true, "加 logo"}, {true, "加片名"}} {
		if x.yes {
			can = append(can, x.name)
		}
	}
	return "\n- 后期：已有视频说一句就能" + strings.Join(can, "、") + "、截帧，一次做完；也可以点成片卡片下面的「加字幕」「配声音」「更多」。" +
		"要自己动手的在「更多」或「技能 → 视频后期」：框选去字幕、逐句改字幕、多角色配音、用自己的音乐。多段素材自动剪成一条在创作页「AI混剪」。"
}
