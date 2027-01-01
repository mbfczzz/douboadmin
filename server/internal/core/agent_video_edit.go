package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func storyboardOnly(question string) bool { return AgentMemory{}.storyboardOnly(question) }

// A quoted draft may itself contain commands to remake a video. The
// instruction preceding it controls whether this turn asks for a plan.
var (
	textRequest   = regexp.MustCompile(`^(?:请|帮我|请帮我)?\s*(?:只检查|只诊断|只分析|只反推|只要文案|只(?:要|给我?|输出|写|推荐)[^，。；,]{0,18}提示词|只优化.{0,6}提示词)`)
	promptRequest = regexp.MustCompile(`^(?:请|帮我|请帮我|给我|请给我)?\s*(?:写|推荐|生成|改写|优化|润色|检查|诊断|反推|设计)[^，。；,]{0,48}?提示词(?:$|[，。！、,\s])`)
	planRequest   = regexp.MustCompile(`(?:出|给|写|改|生成|做|调整|更新|重写).{0,10}方案|(?:^|直接|按这个|照这个|(?:按|根据|照着).{0,10}(?:提示词|版本|这版|上一版)|然后|并|再|帮我|给我)(?:直接|请)?(?:生成|制作|出片|出图|做一条|做一张|做个视频)`)
)

// Commands inside a pasted draft are material to review, not a request
// to generate. Only use the lead-in when deciding what to return.
func requestLead(question string) string {
	q := strings.TrimSpace(instructions(AsGiven(question)))
	if i := strings.IndexAny(q, "：\n"); i >= 0 {
		q = q[:i]
	}
	// Don't split aspect ratios like 9:16.
	if i := strings.IndexByte(q, ':'); i > 0 && (q[i-1] < '0' || q[i-1] > '9') {
		q = q[:i]
	}
	return strings.TrimSpace(q)
}

func AgentTextOnly(question string) bool {
	lead := requestLead(question)
	if stopsCreation(lead) || justReview.MatchString(lead) || containsAny(lead, "不要出方案", "不出方案", "不用出方案", "不要生成方案") || waitsToMake(question) {
		return true
	}
	if nextAction.MatchString(lead) && wantsCard(lead) || intoVideo.MatchString(lead) && !asksPrompt(lead) {
		return false
	}
	if textRequest.MatchString(lead) || ((asksWords(lead) || asksPrompt(lead) || splitWriting(lead) && strings.Contains(lead, "写")) && !wantsCard(lead)) {
		return true
	}
	// “生成一段视频提示词” asks for copy. “优化提示词，再出方案” also
	// asks for a plan, so leave it on the normal plan path.
	if match := promptRequest.FindStringIndex(lead); match != nil {
		return !strings.Contains(lead[:match[1]], "方案") && !planRequest.MatchString(lead[match[1]:])
	}
	return false
}

var declinedEdit = regexp.MustCompile(`(?:不(?:需要|用|要|想|做)?|别|无需)\s*(?:直接)?(?:编辑\s*(?:原片|原视频|[@＠]\s*视频)|二创|在原(?:视频|片)上)`)

func explicitVideoEdit(question string) bool {
	question = declinedEdit.ReplaceAllString(question, "")
	return containsAny(question, "编辑原片", "编辑原视频", "编辑@视频", "编辑 @视频", "二创", "在原片上", "在原视频上")
}

// Both paths validate the source, but only an edit needs editVideo.
func AgentReferenceRemake(question string) bool {
	if explicitVideoEdit(question) || declinesRemake(question) || containsAny(question, "不要参考模式", "不用参考模式", "不要用参考模式", "不使用参考模式", "别用参考模式") {
		return false
	}
	return containsAny(question, "复刻", "同款", "翻拍", "照这个视频", "照这个拍", "用参考模式", "选择参考模式", "按参考模式", "换成参考模式", "改成参考模式", "切到参考模式")
}

func declinesRemake(question string) bool {
	return containsAny(question, "不用复刻", "不做同款", "不要做同款", "不要复刻", "不沿用原片")
}

// An ordinary revision of a reference remake must not turn it into an edit.
// Keep this decision identical in the provider instructions and plan validation.
func (m AgentMemory) VideoQuestion(pinned []string, text string) string {
	q := AgentSkillQuestion(pinned, text)
	w := m.Active()
	if q != text || w.Kind != "video" || w.Edit != "" || m.WithoutVideo || len(m.ofKind("视频")) != 1 {
		return q
	}
	if !AgentReferenceRemake(m.Brief) || !m.revises(text) || slices.Contains(pinned, "remix") ||
		containsAny(text, "延长", "续写", "再延", "生成图片", "做一张", "海报", "主图", "写真") {
		return q
	}
	if AgentTextOnly(q) || m.storyboardOnly(q) || explicitVideoEdit(q) || AgentReferenceRemake(q) || declinesRemake(q) || reportedFaceMiss(q) {
		return q
	}
	return remakeLead + q
}

// The lead a short follow-up gets, so that it keeps its project's mode.
const (
	remakeLead = "复刻原片："
	editLead   = "编辑原片："
)

// AgentRemakeEdit recognizes requests to reuse an actual project video.
func AgentRemakeEdit(question string, hasVideo bool) bool {
	if !hasVideo || storyboardOnly(question) || AgentTextOnly(question) {
		return false
	}
	remake := AgentEditing(question) || !declinesRemake(question) &&
		(AgentReferenceRemake(question) || explicitVideoEdit(question) ||
			containsAny(question, "保留原片动作", "保留原视频动作", "按原片动作", "按原片运镜"))
	// After "脸没换" a replacement alone is not asked to use the original
	// again: the rules write it as a storyboard unless a remake is said.
	return remake || !reportedFaceMiss(question) && (AgentFaceIntent(question, true) || replacesWithMaterial(question))
}

// Resolve short edit follow-ups without forcing unrelated creations to
// reuse a video just because the project still has an edit skill pinned.
func AgentSkillQuestion(pinned []string, question string) string {
	if adviceOnly(question) && !AgentTextOnly(question) {
		return "只分析：" + question
	}
	if len(pinned) == 1 && (pinned[0] == "optimize" || pinned[0] == "review") &&
		!AgentTextOnly(question) && !wantsCard(requestLead(question)) {
		if pinned[0] == "review" {
			return "只诊断提示词：" + question
		}
		return "只优化提示词：" + question
	}
	edits := slices.Contains(pinned, "remake") || slices.Contains(pinned, "remix")
	if !edits || AgentTextOnly(question) || storyboardOnly(question) || reportedFaceMiss(question) || explicitVideoEdit(question) || AgentReferenceRemake(question) {
		return question
	}
	if declinesRemake(question) || containsAny(question, "反推", "拆解", "为什么火", "分析", "只检查", "诊断", "优化提示词", "写发布文案", "只要文案", "做一张", "生成图片", "写真", "海报", "主图") {
		return question
	}
	if AgentRemakeEdit(question, true) || containsAny(question, "原片", "原视频", "这段视频", "这个视频", "这条视频", "@视频", "改成", "改为", "换成", "换掉", "改一下", "延长", "续写", "再延", "运镜再", "只改") {
		if slices.Contains(pinned, "remake") && !containsAny(question, "延长", "续写", "再延") {
			return remakeLead + question
		}
		return editLead + question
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

func videoSourcePrompt(source, prompt, binding string, reference bool) string {
	prefix := "编辑@" + source
	guide := "。保留原片中未指定修改的动作、机位、构图和节奏，按下文指定范围修改；修改处与原画面光影、透视自然融合，除下文指定外不新增运镜。"
	prompt = sourceFirst(strings.TrimSpace(prompt), source)
	if reference {
		prefix = "参考@" + source
		guide = "，保持原片的动作顺序、机位、构图、运镜和节奏。"
		if strings.HasPrefix(strings.ReplaceAll(prompt, " ", ""), "编辑@"+source) {
			prompt = "参考" + strings.TrimPrefix(prompt, "编辑")
		}
	}
	if strings.HasPrefix(strings.ReplaceAll(prompt, " ", ""), prefix) {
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
	return prefix + guide + "\n" + prompt
}

// editVideoSource keeps the source the user named. An unambiguous attachment
// or prompt can identify the source when there is no number in the request.
func editVideoSource(plan facePlan, question string, have map[string]bool, attached []string) (string, string) {
	clarify := "要改的是哪一段视频？" + sayNumber
	if AgentReferenceRemake(question) {
		clarify = "要参考的是哪一段视频？" + sayNumber
	}
	if !anyVideo(have) {
		return "", noOriginal
	}
	prompt := videoMentions(plan.Prompt)
	wanted := requestedVideos(question)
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

// sourceFirst puts the 参考/编辑@视频N sentence back in front when a model
// wrote 【约束】 (or another 【…】 line) above it: plans, memory and clients
// read the way a video is used from the start of the prompt.
func sourceFirst(prompt, source string) string {
	lines := strings.Split(strings.ReplaceAll(prompt, "\r\n", "\n"), "\n")
	for i, line := range lines {
		head := strings.TrimSpace(line)
		if sourceLine(head, source) {
			keep := 0 // the no-subtitle line stays first
			for keep < i && strings.HasPrefix(strings.TrimSpace(lines[keep]), "【画面文字限制】") {
				keep++
			}
			if i == keep {
				return prompt
			}
			moved := append(append(append([]string{}, lines[:keep]...), head), lines[keep:i]...)
			return strings.Join(append(moved, lines[i+1:]...), "\n")
		}
		if head != "" && !strings.HasPrefix(head, "【") {
			return prompt // the sentence is not right below the section lines
		}
	}
	return prompt
}

// sourceLine: the line starts with 编辑/参考 and the video, as clients read
// it (＠ or no @ too, not 视频10 for 视频1).
func sourceLine(line, source string) bool {
	bare := strings.NewReplacer(" ", "", "＠", "@").Replace(line)
	for _, head := range []string{"编辑@", "参考@", "编辑", "参考"} {
		if rest, ok := strings.CutPrefix(bare, head+source); ok {
			return rest == "" || rest[0] < '0' || rest[0] > '9'
		}
	}
	return false
}
