package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func storyboardOnly(question string) bool {
	return containsAny(question, "只看分镜", "只按分镜", "只用分镜", "只用文字分镜", "只按文字分镜", "不要引用原", "不引用原", "不带原片", "不带原视频", "不使用原视频", "不上传原片", "原视频只用于理解", "视频仅供分析")
}

// A quoted draft may itself contain commands to remake a video. The
// instruction preceding it controls whether this turn asks for a plan.
var textRequest = regexp.MustCompile(`^(?:请|帮我|请帮我)?\s*(?:只检查|只诊断|只分析|只反推|只要文案|只要提示词|只优化.{0,6}提示词|(?:检查|诊断|优化)(?:一下)?(?:这段|以下|下面的)?提示词[：:])`)

func AgentTextOnly(question string) bool {
	return textRequest.MatchString(strings.TrimSpace(question))
}

// AgentRemakeEdit recognizes requests to reuse an actual project video:
// a remake, or replacing someone or something in it with the user's own
// material. With a video in the project both are edits of it (the text
// says what changes, the video keeps the rest) unless only a storyboard
// was asked for.
func AgentRemakeEdit(question string, hasVideo bool) bool {
	if !hasVideo || storyboardOnly(question) || AgentTextOnly(question) {
		return false
	}
	remake := !containsAny(question, "不用复刻", "不做同款", "不要复刻") &&
		containsAny(question, "复刻", "同款", "翻拍", "照这个视频", "照这个拍", "编辑原片", "编辑原视频", "编辑@视频", "编辑 @视频", "在原片上", "在原视频上", "保留原片动作", "保留原视频动作", "按原片动作", "按原片运镜")
	// After "脸没换" a replacement alone is not asked to use the original
	// again: the rules write it as a storyboard unless a remake is said.
	return remake || !reportedFaceMiss(question) && (AgentFaceIntent(question, true) || replacesWithMaterial(question))
}

// Resolve short edit follow-ups without forcing unrelated creations to
// reuse a video just because the project still has an edit skill pinned.
func AgentSkillQuestion(pinned []string, question string) string {
	edits := slices.Contains(pinned, "remake") || slices.Contains(pinned, "remix")
	if !edits || AgentTextOnly(question) || storyboardOnly(question) || reportedFaceMiss(question) || AgentRemakeEdit(question, true) {
		return question
	}
	if containsAny(question, "不用复刻", "不做同款", "不要复刻", "不沿用原片", "反推", "拆解", "为什么火", "分析", "只检查", "诊断", "优化提示词", "写发布文案", "只要文案", "做一张", "生成图片", "写真", "海报", "主图") {
		return question
	}
	if containsAny(question, "原片", "原视频", "这段视频", "这个视频", "这条视频", "@视频", "改成", "改为", "换成", "换掉", "改一下", "延长", "续写", "再延", "运镜再", "只改") {
		return "编辑原片：" + question
	}
	return question
}

// replacesWithMaterial: something in the video is to become the user's own
// material ("把杯子换成图片2", "背景音乐换成@音频1", "把里面的人换成我上传的
// 照片"): what is replaced comes before the verb, the material after it. A
// length, ratio or style ("改成 30 秒", "换成竖屏") names no material, and a
// picture being changed ("把图片1里的背景换成海边", "这张图换成竖版") is not
// the video.
var (
	replaceVerb = regexp.MustCompile(`换成|换为|替换成|替换为`)
	ownMaterial = regexp.MustCompile(`[@＠]?(?:图片|图|音频)\s*[0-9０-９一二三四五六七八九十]|照片|这张图|这张|那张|我上传的|我发的|商品图|产品图`)
	aPicture    = regexp.MustCompile(`(?:图片|图)\s*[0-9０-９一二三四五六七八九十]|这张|那张|照片|图里|图中|图上`)
)

func replacesWithMaterial(question string) bool {
	for _, clause := range strings.FieldsFunc(question, func(r rune) bool { return strings.ContainsRune("，,。；;！!？?\n", r) }) {
		if containsAny(clause, "不要替换", "不用替换", "不替换", "别替换", "不要换", "不用换", "别换") {
			continue
		}
		at := replaceVerb.FindStringIndex(clause)
		if at == nil {
			continue
		}
		before := strings.TrimLeft(clause[:at[0]], "把将请帮我 ")
		if before != "" && !aPicture.MatchString(before) && ownMaterial.MatchString(clause[at[1]:]) {
			return true
		}
	}
	return false
}

func videoEditPrompt(source, prompt, binding string) string {
	edit := "编辑@" + source
	prompt = strings.TrimSpace(prompt)
	if strings.HasPrefix(strings.ReplaceAll(prompt, " ", ""), edit) {
		if binding == "" {
			return prompt
		}
		if end := strings.IndexAny(prompt, "。\n"); end >= 0 {
			_, size := utf8.DecodeRuneInString(prompt[end:])
			cut := end + size
			return strings.TrimSpace(prompt[:cut]) + "\n" + binding + "\n" + strings.TrimSpace(prompt[cut:])
		}
		return prompt + "\n" + binding
	}
	if binding != "" {
		prompt = binding + "\n" + prompt
	}
	return edit + "。保留原片中未指定修改的动作、机位、构图和节奏，按下文指定范围修改。\n" + prompt
}

// editVideoSource keeps the source the user named. An unambiguous attachment
// or prompt can identify the source when there is no number in the request.
func editVideoSource(plan facePlan, question string, have map[string]bool, attached []string) (string, string) {
	const clarify = "请指定要编辑的是项目里的哪一段视频，我会按原片动作和镜头重写方案。"
	prompt := videoMentions(plan.Prompt)
	wanted := videoMentions(question)
	declared := strings.TrimPrefix(strings.TrimSpace(plan.EditVideo), "@")
	if len(wanted) > 1 || len(prompt) > 1 {
		return "", clarify
	}
	source := declared
	switch {
	case len(wanted) == 1:
		source = wanted[0]
	case len(attached) == 1:
		source = attached[0]
	case source == "" && len(prompt) == 1:
		source = prompt[0]
	case source == "":
		for name := range have {
			if strings.HasPrefix(name, "视频") {
				if source != "" {
					return "", clarify
				}
				source = name
			}
		}
	}
	if !strings.HasPrefix(source, "视频") || !have[source] ||
		(declared != "" && declared != source) || (len(prompt) == 1 && prompt[0] != source) {
		return "", clarify
	}
	for _, video := range videoMentions(shotText(plan)) {
		if video != source {
			return "", clarify
		}
	}
	return source, ""
}

// Both explicit @ references and the bare numbering older clients accept.
func videoMentions(text string) []string {
	var videos []string
	for _, m := range mention.FindAllStringSubmatch(text, -1) {
		if m[2] != "视频" || (m[1] == "" && strings.TrimSpace(m[4]) != "") {
			continue
		}
		if n := materialNumber(m[3], m[5]); n > 0 {
			name := "视频" + strconv.Itoa(n)
			if !slices.Contains(videos, name) {
				videos = append(videos, name)
			}
		}
	}
	return videos
}
