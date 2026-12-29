package core

import (
	"regexp"
	"slices"
	"strings"
)

var (
	negativeSwap = regexp.MustCompile(`(?:不(?:用|想|要|需要|必)?|别|无需|没有|未|禁止)\s*(?:(?:把|将)[^，。；,;]{0,12}?)?(?:更换|替换|换|取代)`)
	visualChange = regexp.MustCompile(`(?:替换|更换|换掉|换成|换为|换上|换一下|调换|换脸|换人|换装|换衣服|换背景|改成|改为|取代)`)
	visualObject = regexp.MustCompile(`人脸|脸部|面部|换脸|换人|换装|人物|主角|男主|女主|女生|男生|模特|主体|商品|产品|物品|道具|衣服|服装|穿搭|背景|场景|包装|商标|标志|[Ll][Oo][Gg][Oo]|画面里|画面中`)
	audioTerm    = regexp.MustCompile(filmSound)
	// The film keeps the sound that it has: "保留原来的配音", "用原声",
	// "声音和动作都不要变", "音乐还是原来的".
	keepSound = regexp.MustCompile(`(?:保留|留着|保持|沿用|延续|` + restNever + `)[^` + clauseEnd + `换改加配@]{0,6}?` + filmSound +
		`|[用按照](?:回|着)?(?:原声|(?:原|视频[里中的原])[^` + clauseEnd + `换改加配@]{0,4}?` + filmSound + `)` +
		`|` + filmSound + `(?:` + filmSound + `|[^` + clauseEnd + `换改加配比在]){0,8}?(?:` + restNever + `|保留|留着|照旧|原样|一致|恢复|还原|不用管|别管|` +
		`(?:[按照随用是要跟和与同像]|参考|[换改变][成回为])(?:原|视频[里中的原])|原来的?(?:$|[就那` + clauseEnd + `]))`)
	refusedReference = regexp.MustCompile(`(?:不要用?|不用|别用|不使用|不想用)参考(?:模式|复刻)`)
	editNamed        = regexp.MustCompile(`(?:用|换成?|改成?|切到?|选择?|走|按)(?:视频)?编辑模式`)
	editRefused      = regexp.MustCompile(`(?:不|别|无需)[^，,。；;]{0,3}编辑模式`)
	refusedSound     = regexp.MustCompile(lookNever + `(?:保留|沿用|延续|留|用|要|按|照)?(?:原|视频[里中的原])`)
)

const filmSound = `(?:背景)?(?:音乐|配乐|音频|配音|旁白|原声|声音)`

// ownSound: the film gets a sound of its own ("背景音乐换成@音频1", "不用原声").
func ownSound(q string) bool {
	return slices.ContainsFunc(clauses(unquoted(wellQuoted(q))), func(part string) bool {
		return audioTerm.MatchString(part) && (refusedSound.MatchString(part) || audioTerm.MatchString(keepSound.ReplaceAllString(part, "")))
	})
}

func analysisContext(q string) bool {
	return containsAny(q, "分析", "拆解", "看看", "看下", "看一下", "理解", "识别", "反推", "解析")
}

// Only a visual instruction can override the automatic “只分析” prefix.
// Never promote a question, an example or a request for copy into a plan.
func (m AgentMemory) swapRequest(q string) bool {
	analyzed := analysisContext(q) || analysisContext(m.Brief) || m.Analysis != ""
	for _, part := range strings.FieldsFunc(instructions(q), func(r rune) bool { return strings.ContainsRune("，,。；;！!？?\n", r) }) {
		if negativeSwap.MatchString(part) {
			continue
		}
		if AgentFaceIntent(part, true) || replacesWithMaterial(part) || m.asksRecast(part, q) { // 复刻模式 edits the video as a swap does
			return true
		}
		part = keepSound.ReplaceAllString(part, "")
		if containsAny(part, "字幕", "文案", "台词", "提示词", "转场", "镜头顺序") || audioTerm.MatchString(part) {
			continue
		}
		if !visualChange.MatchString(part) {
			continue
		}
		if analyzed && containsAny(part, "替换", "换掉", "更换", "取代") {
			return true
		}
		if !analyzed && !containsAny(q, "视频", "原片") && !containsAny(part, "换脸", "换人", "替换", "商品", "产品", "换背景") {
			continue
		}
		if visualObject.MatchString(part) || ownMaterial.MatchString(part) {
			return true
		}
	}
	return false
}

func swapQuestion(q string) bool {
	q = strings.ReplaceAll(q, "换过来", "换")
	return conditionalQuestion.MatchString(q) || adviceEnd.MatchString(q) ||
		containsAny(q, "如何", "怎么换", "怎么替换", "怎么把", "能否", "是否", "能不能", "可不可以", "可以换", "可以替换",
			"适合换", "适合替换", "如果", "假如", "为什么", "换过", "已经换", "有没有换", "是不是换", "吗？", "吗?") || strings.HasSuffix(strings.TrimSpace(q), "吗")
}

func onlyAdvice(q string) bool {
	return AgentTextOnly(q) || containsAny(q, "只分析", "仅分析", "只做分析", "先别改", "暂时不改", "只给建议", "只说思路", "先说思路", "只想了解", "只看问题", "只讨论", "只拆解", "不要改动原片", "不要修改原片", "先不改", "不需要生成", "不用出方案", "只要文字", "只需要分析")
}

func (m AgentMemory) excludesVideoEdit(q string) bool {
	q = refusedReference.ReplaceAllString(q, "") // 不要参考模式 asks for the other way, not against editing
	if m.asksRecast(q, q) {
		q = recastInstead.ReplaceAllString(q, "") // 参考模式不像，用复刻模式重新做: made again, that way
	}
	if editNamed.MatchString(q) && !editRefused.MatchString(q) {
		q = recastInstead.ReplaceAllString(q, "") // 用编辑模式重新做: made again, that way
	}
	if len(m.recasts) > 0 {
		q = recastRefused.ReplaceAllString(q, "") // 不用复刻模式 turns that model down, not the edit
	}
	if m.Wish.opens {
		q = withoutFilmSound(q)
	}
	if m.onceMore(q) {
		q = filmedAnew.ReplaceAllString(q, "") // "不满意，重新生成": the same swap
	}
	return m.storyboardOnly(q) || declinesRemake(q) || reportedFaceMiss(q) || declinedEdit.MatchString(q) ||
		containsAny(q, "参考复刻", "参考模式", "重新拍", "重拍", "重新生成", "重新做", "重做", "不要编辑", "不用编辑", "不编辑", "不要用编辑", "不想用编辑", "别用编辑", "不使用编辑", "一张海报", "生成图片", "做一张", "生成一张", "只要图片", "视频封面", "做海报", "生成海报") ||
		ownSound(q)
}

// Questions about a possible replacement stay text-only.
func (m AgentMemory) EditAdvice(text string, editors, videos []string, count int) bool {
	if len(editors) == 0 || len(videos) == 0 || !swapQuestion(text) || wantsCard(requestLead(text)) {
		return false
	}
	if containsAny(text, "只分析", "仅分析", "只检查", "只诊断", "提示词", "只要文字", "只给建议") ||
		m.excludesVideoEdit(text) || !m.swapRequest(text) || containsAny(m.Brief, "参考复刻", "参考模式") {
		return false
	}
	names := videoMentions(text)
	if len(names) == 0 {
		return count == 1 && slices.Contains(videos, "视频1")
	}
	return len(names) == 1 && slices.Contains(videos, names[0])
}
