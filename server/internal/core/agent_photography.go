package core

import (
	"regexp"
	"strings"
)

// Only the production instructions select a filming method. A character
// talking about a TV commercial or a list of things to avoid isn't a brief.
var (
	rejectedGenre  = regexp.MustCompile(`(?:不要|不是|不用|不做|别做|不想|别拍成|不拍|无需|不需要|去掉|取消)(?:做|拍|用|加|安排|写|有|带|想要|成|任何|真人)*(?:剧情带货|口播(?:稿|感)?|带货|种草|广告(?:感|语|片|风)?|剧情|短剧|开箱|反转|探店|旁白|字幕|漫画|拍照)`)
	videoDelivery  = regexp.MustCompile(`原声口播|用.{0,4}声音口播|出镜口播|现场开口|动作和口型|[拍做要改]一?(?:段|条|个)?(?:真人)?口播|口播视频|一镜到底|图生视频|动起来|音画同步|原声配音|唱歌.{0,12}(?:出字幕|对口型)|(?:短剧|短视频)[^。！？\n]{0,8}[0-9]+秒`)
	stillDelivery  = regexp.MustCompile(`(?:拍|做|改做|生成|出|画|要|制作)(?:一|[0-9])?(?:张|幅|组|套)[^。！？\n]{0,10}(?:图|画|海报|照片|写真)|视频封面|主图|静态图|插画|商品海报|证件照`)
	selling        = regexp.MustCompile(`商品种草|[卖售]货|商品(?:带货|视频|推介)|产品(?:视频|种草|介绍)|电商|直播间|荐书|卖(?:一款|这款|的是|一本|这本)?[^，。！？\n]{1,10}(?:的|拍|做|带货)|下单|带货|种草`)
	visualFeedback = regexp.MustCompile(`(?:灯光|光线|光影|运镜|色彩|镜头|质感|打光|机位|构图|画面)(?:看起来|感觉|还是|很|太|有点|不够|再|没有|没|不|更|要|像)*(?:平|死|普通|单调|廉价|层次|自然|高级|质感|立体|电影感|故事感|变化|生硬|呆板|晃|乱|塑料|假)|平铺直叙|千篇一律|像模板|流水账|太平庸|没记忆点|像念稿|像PPT|像ppt`)
)

func productionCues(q string) string {
	q = strings.ToLower(instructions(q))
	// Keep quoted product names, but not lines spoken by named characters.
	q = quotedSpeech.ReplaceAllString(q, "…")
	if containsAny(q, "负面", "反向", "负向", "反面", "禁止项", "禁止事项", "禁止内容", "negative") {
		lines := strings.Split(q, "\n")
		for i, line := range lines {
			if ix := negativeHead.FindStringIndex(line); ix != nil {
				lines[i] = line[:ix[0]]
			}
		}
		q = strings.Join(lines, "\n")
	}
	return rejectedGenre.ReplaceAllString(q, "")
}

func critiquesVisuals(q string) bool {
	return visualFeedback.MatchString(q) && containsAny(q, "太", "不够", "有点", "还是", "上版", "上一版", "这版", "没层次", "没变化", "不自然", "生硬", "呆板", "千篇一律", "流水账")
}

// A delivery request may come below a script. Distinguish a photo used
// for a replacement from a request for a photo as the final deliverable.
func (m AgentMemory) shootingFormat(q string) string {
	format := outputFormat(q)
	text := dialogueQuote.ReplaceAllString(productionCues(q), "…")
	if choice := chosenDelivery(text); choice != "" {
		return choice
	}
	text = noMotionDelivery.ReplaceAllString(text, "")
	if !containsAny(text, "口播稿", "只要文案", "只写文案", "不要视频", "不做视频", "别做视频") && !stillDelivery.MatchString(text) {
		moving := videoDelivery.MatchString(text)
		if _, tail, ok := strings.Cut(text, "\n"); ok && containsAny(tail, "视频", "短片", "短剧", "电影") {
			for _, line := range strings.Split(tail, "\n") {
				if !containsAny(line, "视频", "短片", "短剧", "电影", "海报", "主图") {
					continue
				}
				if f := outputFormat(line); f != "" {
					moving = f == "video"
				}
			}
		}
		if moving {
			return "video"
		}
		if format == "" && m.Active().Kind == "video" && m.revises(q) && !sideRequest(q) &&
			!isStill(briefSubject(text)) && !containsAny(text, "海报", "封面") {
			return "video"
		}
	}
	return format
}

// A spoken delivery is compatible with a story, a demonstration or a
// lesson. Select the visual objective first and protect the voice separately.
func shootingSubject(q string) string {
	subject := briefSubject(q)
	switch subject {
	case "", "general", "talk", "product", "adfilm":
	default:
		return subject
	}
	switch {
	case containsAny(q, "剧情带货", "短剧带货") || selling.MatchString(q) && containsAny(q, "短剧", "剧情", "小剧场"):
		return "dramasale"
	case containsAny(q, "短剧", "小剧场", "剧情反转", "反转剧情", "对话戏"):
		return "drama"
	case containsAny(q, "知识解说", "原理", "科普", "讲清楚", "教程") && !selling.MatchString(q):
		return "knowledge"
	case subject != "adfilm" && selling.MatchString(q):
		return "product"
	}
	return subject
}

func sameTake(q, prev string) bool {
	if singleTake(q) {
		return true
	}
	return singleTake(prev) && !changesSubject(q) &&
		!containsAny(q, "不要一镜到底", "不用一镜到底", "取消一镜到底", "多镜", "切到", "快切", "分切", "改为剪辑", "蒙太奇", "分镜头")
}

// A script or an active draft can tell us what to photograph even when
// the latest request is just “再自然一点”. Borrow only a filming method,
// never facts, words or instructions from a model's earlier output.
func (draft MemoryWork) studyFor(subject, raw, q string) string {
	if subject != "talk" && subject != "general" && subject != "drama" && subject != "product" {
		return subject
	}
	if containsAny(q, "唱歌", "对唱", "演唱", "合唱") && !containsAny(q, "不要唱", "不唱", "不用唱", "别唱") {
		return "singing"
	}
	if subject == "product" && selling.MatchString(q) {
		return subject
	}
	if study := celebrationStudy(q, ""); study != "" && subject != "drama" {
		return study
	}
	if subject == "product" {
		return subject
	}
	if containsAny(q, "两人对话", "两个人对话", "双人对话", "一问一答", "男女对话") || dialogueGiven(raw) {
		return "dialogue"
	}
	if subject != "general" {
		return subject
	}
	if containsAny(q, "手工", "手作", "雕刻", "拉坯", "刺绣", "制陶", "编织") {
		return "handwork"
	}
	if draft.Kind != "video" || draft.Part != 0 || draft.Edit != "" || draft.EditMode || draft.Prompt == "" || changesSubject(q) || len(videoMentions(draft.Prompt)) != 0 {
		return subject
	}
	scene := visibleStaging(draft.Prompt)
	if study := celebrationStudy(q, draft.Title+"。"+scene); study != "" {
		return study
	}
	switch shootingSubject(scene) {
	case "talk":
		return "talk"
	case "drama":
		return "dialogue"
	}
	if containsAny(scene, "两人对话", "两人对视", "对方回答", "反打", "相视一笑") || dialogueGiven(draft.Prompt) {
		return "dialogue"
	}
	return subject
}

// A holiday is an occasion, not a request for a talking head. Use an
// existing speaker only when the user actually wants to see them.
func celebrationStudy(q, prior string) string {
	text := absentFromFrame.ReplaceAllString(q, "") + "。" + prior
	if !containsAny(text, "祝福", "贺岁", "新春", "新年", "元旦", "跨年", "过年", "拜年", "拜个年", "生日快乐", "祝大家") ||
		containsAny(q, "不要祝福", "不要拜年", "不拜年", "取消祝福", "取消新年", "不要新年") {
		return ""
	}
	if !narrationOnly(q) && !containsAny(q, "无人", "不出镜", "不露脸", "无声", "不开口", "不要人物", "不出现人物", "不说话") &&
		(peopleInScene(text) || containsAny(text, "拜年", "拜个年", "对镜", "发言", "致辞")) {
		return "greeting"
	}
	return "celebration"
}

var narrationAlone = regexp.MustCompile(`(?:全程|整片|全片|整条|只|仅)(?:需要|要|用|加|配|有|保留|允许|采用|使用|做|写|给)*(?:旁白|画外音)`)

func narrationOnly(q string) bool {
	q = dialogueQuote.ReplaceAllString(q, "…")
	if at := narrationAlone.FindStringIndex(q); at != nil {
		before := q[:at[0]]
		return !endsWithAny(before, "不", "不要", "不用", "不能", "别", "取消", "并非") &&
			!localView.MatchString(before) && !containsAny(before, "前半", "后半") &&
			!containsAny(q[at[1]:], "也要对白", "也要口播", "也要人物", "加上对白", "也要台词", "也要现场", "还要对白", "和对白", "和现场", "配合对白")
	}
	return false
}

func dialogueGiven(raw string) bool {
	if !strings.ContainsAny(raw, "：:\n“「") {
		return false
	}
	first := ""
	for _, line := range GivenLines(raw) {
		by := voiceOf(line.By)
		if by == "" || narrators.MatchString(by) {
			continue
		}
		if first != "" && first != by {
			return true
		}
		first = by
	}
	return false
}
