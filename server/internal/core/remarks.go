package core

import (
	"regexp"
	"strings"
)

// What is too much or not enough is to be the other way ("灯光太暗了"), and the
// wish after that leaves out what it is on ("灯光太暗了，亮一点").

var (
	flaws = []string{"杂音", "噪音", "噪点", "白边", "黑边", "绿边", "重影", "残影", "闪烁", "卡顿", "抖动", "穿帮", "穿模", "色差", "瑕疵"}
	// faults are too much at any rate ("表情僵硬").
	faults = []string{"僵硬", "生硬", "死板", "呆板", "突兀", "别扭", "刺眼", "刺耳", "嘈杂", "杂乱"}
)

var (
	howItIs = `(?:大声|小声|轻声|干净|清[晰楚]|自然|柔和|温馨|浪漫|梦幻|高级|好[看听]|漂亮|可爱|精致|热闹|年轻|成熟|温柔|真实|逼真|鲜艳|明亮|清新|精神|平滑|流畅|稳定|整齐|丰富|简单|简洁|活泼|开心|口语化|有力|激动|[` + strings.Join(scales, "") + `矮响稳甜素])`
	tooSo   = `(?:太|有点儿?|过于|不够)(?:` + howItIs + `|[糊乱脏假僵艳吵])`
	// remark is one on the result or on the original.
	remark = regexp.MustCompile(`^(?:但是?|可是|不过|就是|只是|我?总?(?:[觉感]得|感觉)|(?:现在|目前|上次|刚才|这次|结果)的?|(?:原视频|原片|视频|画面)[里中]的?)*(?P<of>[^` + clauseEnd + `]*?)(?P<still>还是?|依然|仍然?)?(?:都|也|是|真的|确实|实在|看起来|看上去|看着|显得|好像|似乎|可能|明显|稍微?|略微?|有点儿?|有些)*` +
		`(?P<too>太过?|过于|过|有点儿?|有些|偏|不够?|不太)(?P<how>[^` + clauseEnd + `太]{1,4}?)(?:了?一?[点些]|了)?[吧啊呀哦]*$`)
	// bitMuch is one too ("裙子短了点").
	bitMuch = regexp.MustCompile(`^(?P<of>[^` + clauseEnd + `不别没]*?)(?:(?P<how>[` + strings.Join(scales, "") + `])了一?[点些]儿?|(?:[很挺真蛮]|非常|特别|十分|相当)?(?P<fault>` + strings.Join(faults, "|") + `)了?)[吧啊]*$`)
	// flaw is something it has and should not ("声音有杂音").
	flaw     = regexp.MustCompile(`^(?P<of>[^` + clauseEnd + `]*?)(?:[还总老]是|一直|[总都又还])*(?:有|出现)了?(?:[一点些]|很多|明显的?)*(?P<what>` + strings.Join(flaws, "|") + `)[了吧啊呀]*$`)
	runsInto = regexp.MustCompile(`(?P<ends>` + tooSo + `了)(?P<next>[^` + clauseEnd + `\s吧啊呀哦的一点些])|(?P<so>` + tooSo + `)(?P<why>[看听分认]不)`)
	// plainly is never a wish after 不, as "表情不激动" may be, and neither is
	// anything after 不够, but for a few that tell no more.
	enough   = regexp.MustCompile(`^` + howItIs + `$`)
	plainly  = regexp.MustCompile(`^(?:干净|清[晰楚]|自然|柔和|真实|逼真|平滑|流畅|稳定|整齐|精致|协调)$`)
	noMatter = regexp.MustCompile(`^(?:[好像用格钱]|好[看听]|漂亮|可爱|相似|一样|意思)`)
	notSo    = regexp.MustCompile(`^(?:[红橙黄绿青蓝紫粉金银棕灰白]|严肃|正式|花哨|暴露|性感|可爱)$`)
	poorly   = regexp.MustCompile(`^(?:[丑土怪俗差破旧]|难看|奇怪|诡异|别扭|突兀|普通|一般|老气|违和|出戏)$`)
	// bareWish does not tell what it is on.
	bareWish = regexp.MustCompile(`^(?:再|更|稍微?|要|[调弄搞改变放做剪说])*得?(?:` + howItIs + `|虚化|模糊)(?:一?[点些]儿?)(?:就?[行好]|就可以|了)*$|` + swapsIt.String())
	swapsIt  = regexp.MustCompile(`^(?:就|直接|还是)*(?:[换改变调染][成为]|[换去删拿关剪脱摘]掉|不[要用]了?$|别[戴穿]|换(?:一?[个件条套双种首副顶身款张支把辆只]|别的|其他|[^` + clauseEnd + `]{1,4}一?[点些]的)|要[^` + clauseEnd + `]{1,6}的$|(?:用|要)回?(?:原来|原片|原视频|之前)里?的吧?$)`)
	anyWish  = regexp.MustCompile(`^(?:再|更|稍微?|要|偏)*[^` + clauseEnd + `]{1,4}一?[点些]儿?(?:就?[行好]|就可以|了)*$`)
	politely = regexp.MustCompile(`^(?:请|麻烦|帮我|给我|可以|能不能|能|那|把它|把)+|[吗嘛呢啊呀吧]+$`)
	// remarkOn is what the result may have too much of, unlike its price or its
	// length. Those on someone may only be why they are replaced.
	onSomeone = regexp.MustCompile(lookWords + `|` + accessory + `|` + castActor + `|[脸妆嘴鼻眉腿手肩腰牙人她他]|五官|皮肤|眼睛|肚子|脖子|胡[子须]|头[^像图]`)
	remarkOn  = regexp.MustCompile(onSomeone.String() + `|` + things + `|[说讲笑走跑跳坐站演唱念哭动换变]得|说话|语[速气调]|速度|产品|颜色|[光字包]|[口嘴]型|眼神|滤镜|美颜|磨皮|特效|整体|氛围|定格|停[留顿]|出[场现]`)
	// moreOf is how someone or something is to be ("脸小一点").
	moreOf    = regexp.MustCompile(`^(?:请|把|将|让|给|帮我)*(?P<of>[^` + clauseEnd + `]{1,10}?)(?:再|更|稍微?|要|[调弄搞改变放])*得?` + howItIs + `一?[点些](?:就?[行好]|就可以|[吧了])*$`)
	changesTo = regexp.MustCompile(turnsTo + `$`)
	falling   = regexp.MustCompile(`[雨雪风]`)
	aLittle   = regexp.MustCompile(`^一?[点些]`)
	noRemark  = regexp.MustCompile(`^(?:[我你您它]|今天|这个?$|那个?$)|[不别没勿免吗呢图：:…]|` + prevents + `|如果|要是|万一|假如|一旦|只要|担心|怕|照片|相片|(?:^|视频|整[个体]|总)的?时[间长]|时长|[说讲喊念](?:[^得话]|$)|[要成为在到用穿戴打像]$|希望`)
	// notToo has words that only look like one ("背景换成太空").
	hidden     = strings.NewReplacer("太", "\uE020", "偏", "\uE021", "过", "\uE022")
	shownAgain = strings.NewReplacer("\uE020", "太", "\uE021", "偏", "\uE022", "过")
	notToo     = regexp.MustCompile(`太(?:空(?:[^了]|$)|[阳极太平子后监湖原古爷婆奶妹师])|偏[远僻方]|过[道年节山路客]`)

	otherWay = func() map[string]string {
		ways := strings.Fields("模糊 清晰 糊 清晰 乱 干净 杂 干净 杂乱 干净 脏 干净 假 自然 僵 自然 僵硬 自然 生硬 自然 死板 自然 夸张 自然 刺眼 柔和 鲜艳 淡 艳 淡 吵 小声 响 小声 大声 小声 小声 大声 晃 稳 抖 稳 矮 高 单调 丰富 空 丰富 简单 丰富 复杂 简单 平淡 生动 呆板 自然 呆 灵动 空洞 有神 嘈杂 安静 吵闹 安静 粗糙 精致 油腻 清爽 油 清爽 硬 柔和 刺耳 柔和 拖沓 紧凑 突然 自然 突兀 自然 别扭 自然")
		for _, pair := range scales {
			a, b := pair[:len(pair)/2], pair[len(pair)/2:]
			ways = append(ways, a, b, b, a)
		}
		to := map[string]string{}
		for i := 0; i < len(ways); i += 2 {
			to[ways[i]] = ways[i+1]
		}
		to["老"], to["黑"] = "年轻", "亮"
		delete(to, "白")
		return to
	}()
)

// asWishes is a request with such remarks as what they ask for.
func asWishes(text string) string {
	if !remarks(text) {
		return text
	}
	text = runsInto.ReplaceAllString(text, "${ends}${so}，${next}${why}")
	about, swapped := "", len(pictureRefs(text)) > 0
	return withoutLeftOvers(eachClause(text, func(part, next string) string {
		if about != "" {
			part, about = about+politely.ReplaceAllString(strings.TrimSpace(part), ""), ""
		}
		if it := named(flaw, strings.TrimSpace(part)); it != nil && !noRemark.MatchString(it["of"]) {
			return it["of"] + "不要有" + it["what"]
		}
		next = politely.ReplaceAllString(strings.TrimSpace(next), "")
		it := remarkIn(strings.TrimSpace(part), next)
		of := it["of"]
		if of == "" {
			return part
		}
		someone, wish := onSomeone.FindString(of), opposite(of, it["too"], it["how"])
		if (bareWish.MatchString(next) || anyWish.MatchString(next) && !remarkOn.MatchString(next)) && (len(pictureRefs(next)) == 0 || someone == "" || castActorName.MatchString(of)) {
			if about = of; wish == "" || swapsIt.MatchString(next) || sameScale(it["how"], next) || strings.Contains(next, strings.TrimSuffix(wish, "一点")) {
				return leftOver
			}
			return of + wish // "灯光太暗了，柔和一点"
		}
		name := remarkOn.FindString(of)
		if name == "" && !aPlace.MatchString(of) || wish == "" || name != "" && strings.Count(text, name) > 1 || swapped && someone != "" {
			return part
		} else if it["still"] != "" {
			wish = "再" + wish
		}
		return of + wish
	}))
}

var merry = regexp.MustCompile(`[轻欢明愉爽畅]快`)

// remarkIn is the parts of a remark, nil for none. "色调偏暖" is a wish, unless
// the next clause wants less of that.
func remarkIn(line, next string) map[string]string {
	if !remarks(line) {
		return nil
	}
	next = merry.ReplaceAllString(next, "") // "语速偏快；女生：轻快的女声"
	line = notToo.ReplaceAllStringFunc(line, func(word string) string { return hidden.Replace(word[:len("太")]) + word[len("太"):] })
	it := named(remark, line)
	if bit := named(bitMuch, line); it == nil && bit != nil {
		it, bit["too"], bit["how"] = bit, "太", bit["how"]+bit["fault"]
	}
	if it == nil || noRemark.MatchString(it["of"]) || !tooMuch(it["too"], it["how"], next) ||
		it["too"] == "偏" && !strings.Contains(line, "了") && !sameScale(it["how"], next) && !becameNew(next) {
		return nil
	}
	it["of"] = shownAgain.Replace(it["of"])
	return it
}

// tooMuch: these words say that something is not as it should be ("过来" and
// "不变" do not).
func tooMuch(too, how, next string) bool {
	switch too {
	case "不", "不太":
		return plainly.MatchString(how) || len([]rune(how)) > 1 && enough.MatchString(how) && swapsIt.MatchString(next) // "衣服不好看，换一套"
	case "过", "偏", "有点", "有点儿", "有些":
		return otherWay[how] != "" || poorly.MatchString(how) || notSo.MatchString(how) && !containsAny(how, "可爱", "性感", "正式")
	}
	return true
}

// opposite is what a remark asks for ("太暗" is to be "亮一点"), if anything.
func opposite(of, too, how string) string {
	to := otherWay[how]
	switch {
	case strings.HasPrefix(too, "不"):
		if to = how; noMatter.MatchString(how) {
			return ""
		}
	case notSo.MatchString(how):
		return "不要太" + how
	case to == "":
		return ""
	case how == "高" && (who(of) != "" || containsAny(of, "人", "她", "他", "个", "身")):
		to = "矮"
	case how == "黑" && containsAny(of, "脸", "肤", "手", "人", "她", "他"):
		to = "白"
	case how == "黑" && strings.Contains(of, "发"):
		to = "浅"
	case strings.HasSuffix(how, "乱") && strings.Contains(of, "发"):
		to = "整齐"
	case how == "重" && containsAny(of, "妆", "滤镜"):
		to = "淡"
	}
	return to + "一点"
}

// wishOf is what a remark asks for that names nothing ("太亮了").
func wishOf(line string) string {
	it := remarkIn(line, "")
	if it == nil || it["of"] != "" {
		return ""
	}
	return opposite("", it["too"], it["how"])
}

// remarked is a wish for what a line finds too much of that an earlier one put
// in ("雪太大了"), or the only one if it names nothing ("太红了"). The light and
// the like may be that of the whole picture.
func (t *turnReading) remarked(line string) bool {
	it, on := remarkIn(line, ""), []string{}
	of, how, wish := it["of"], it["how"], opposite(it["of"], it["too"], it["how"])
	if wish == "" || of == "" && containsAny(how, "快", "慢", "长", "短", "声", "响", "吵") {
		return false
	}
	for _, note := range t.old {
		if left, changed := t.left[note]; !keptLine(note) && !refuses(note) && (!changed || left != "") && about(note, of, how) {
			on = append(on, note)
		}
	}
	if whole := containsAny(how, "亮", "暗", "糊", "清"); of == "" && whole && (len(on) != 1 || len(sceneThings(on[0])) == 0) {
		of = "画面"
	} else if len(on) == 0 || of == "" && len(on) > 1 {
		return false
	} else if of == "" || isColour(of) {
		if of = whatIs(on[0]); of != "" && containsAny(how, "深", "浅", "艳", "淡") {
			of += "颜色"
		}
	} else if strings.HasSuffix(of, "得") && strings.HasPrefix(on[0], "镜头") && !strings.HasPrefix(of, "镜头") {
		of = "镜头" + of
	}
	if of != "" {
		t.wanted = append(t.wanted, of+wish)
	}
	return of != ""
}

// about: a wish may be what a remark is on, by its words or its colour.
func about(note, of, how string) bool {
	_, _, value := parted(note)
	switch {
	case of != "":
		return strings.Contains(note, strings.TrimSuffix(of, "得"))
	case notSo.MatchString(how):
		return strings.Contains(strings.ReplaceAll(note, "口红", ""), how)
	case containsAny(how, "深", "浅", "艳", "淡"):
		return painted.MatchString(value)
	}
	return !isColour(value)
}

// whatIs is the thing that a wish changes or adds.
func whatIs(note string) string {
	lead, _, value := parted(note)
	if at := changesTo.FindStringIndex(lead); at != nil && at[0] > 0 {
		value = lead[:at[0]] // "衣服换成红色"
	} else if at := strings.LastIndex(value, "的"); at >= 0 {
		value = value[at+len("的"):]
	} else if value == "" {
		value = falling.FindString(note)
	}
	value = aLittle.ReplaceAllString(value, "") // "加一点雪花"
	if len([]rune(value)) > 6 || dialogueQuote.MatchString(value) {
		return ""
	}
	return value
}

// moreWish asks for more or less of something in the picture.
func moreWish(line string) bool {
	of := named(moreOf, line)["of"]
	return of != "" && !noRemark.MatchString(of) && (remarkOn.MatchString(line) || containsAny(of, "氛围", "整体", "个子", "logo", "眼神", "走", "跑", "跳")) && !complains(line)
}

// remarks may have some: the patterns are long.
func remarks(text string) bool {
	return containsAny(text, "太", "过", "有点", "有些", "偏", "不", "了点", "了些", "了一") || containsAny(text, flaws...) || containsAny(text, faults...)
}
