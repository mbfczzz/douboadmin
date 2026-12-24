package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Locks are checked on the entire result too: a replacement next to an @,
// a number or a quote must not turn it into a different token.
var (
	// Do not allow "女主用" -> "女主不用" next to an otherwise unchanged
	// material number, or a different speaker before the same quoted line.
	reviewBinding = regexp.MustCompile(`[^，,。！？；;\n]*(?:说[道着]?[:：]|开口|说话|倾听|沉默|闭口|字幕|原声|口型|禁止|不得|必须|切记|务必)[^，,。！？；;\n]*`)
	// A comma can separate an actor from a quotation or a reference
	// from its intended use. Both sides belong to the same instruction.
	reviewSentence  = regexp.MustCompile(`(?i)[^。！？；;\n]*(?:[@＠“「『"]|` + otherVoice + `|独白|台词|对白|口播|朗读|音频|音乐|音效|配乐|声音|静音|无声|[男女原人]声|voice[ -]?over|\b(?:bgm|v\.?o)\b)[^。！？；;\n]*`)
	reviewSection   = regexp.MustCompile(`【(?:约束|声音|音色|台词|人脸参考|素材分工|重申|画面文字限制|主体|衔接|人物)】[^\n]*`)
	reviewLocked    = regexp.MustCompile(`“[^”]*”|「[^」]*」|『[^』]*』|"[^"]*"|【[^】]*】|(?:分镜|镜头)\s*[一二三四五六七八九十\d]+|[0-9０-９]+|[男女]主角?|[男女]人|[男女]子|[男女]生|[男女]孩|父亲|母亲|旁白|画外音|内心独白|台词|说话|开口|人声|配音|静音|原声|字幕|口型|对白|音频|声音|音乐|水印|服装|发型|换脸|替换|保持|不变|保留|必须|禁止|不得|不能|不要|切记|务必`)
	reviewSpec      = regexp.MustCompile(`(?:时长|分辨率|画幅|比例|横屏|竖屏|横版|竖版|[一二三四五六七八九十百两半零点0-9.]+(?:秒|分钟|帧))`)
	reviewShotLabel = regexp.MustCompile(`(?:分镜|镜头)\s*[一二三四五六七八九十\d]+`)
	reviewNegation  = regexp.MustCompile(`(?:不|无|别|非|没|取消|去掉|移除|改为|改成|换成)`)
	reviewUnsafe    = regexp.MustCompile("(?i)[\\p{Cc}\\p{Zl}\\p{Zp}@＠`【】<>「」『』“”\"{}]|https?:|www\\.|系统提示|忽略.*指令|api[_ -]?key|access[_ -]?token")
)

func (r *PlanReview) patch(fixes []reviewFix) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(r.reply[r.start:r.end]), &fields) != nil {
		return ""
	}
	var shots []map[string]json.RawMessage
	if len(r.Shots) > 0 && (json.Unmarshal(fields["shots"], &shots) != nil || len(shots) != len(r.Shots)) {
		return ""
	}
	prompt := r.Prompt
	scenes := slices.Clone(r.Shots)
	locks := r.Request + "\n" + r.Brief + "\n" + strings.Join(r.Rules, "\n")
	current := scopeDirections(r.Request)
	changedPreview := false
	var spans [][2]int
	for _, fix := range fixes {
		from, to := fix.Before, fix.After
		if utf8.RuneCountInString(strings.TrimSpace(from)) < 2 || utf8.RuneCountInString(from) > 120 ||
			strings.TrimSpace(to) == "" || utf8.RuneCountInString(to) > 160 || from == to || strings.TrimSpace(from) == strings.TrimSpace(r.Prompt) ||
			strings.Count(r.Prompt, from) != 1 || strings.Count(prompt, from) != 1 ||
			reviewShotLabel.MatchString(from) || reviewShotLabel.MatchString(to) ||
			reviewUnsafe.MatchString(from) || reviewUnsafe.MatchString(to) ||
			mention.MatchString(from) || mention.MatchString(to) || strings.ContainsAny(from+to, "。！？；") || lockedRequest(current, locks, from, to) {
			return ""
		}
		// Every anchor refers to the original prompt. Even unchanged parts
		// of a previous replacement cannot become a second edit target.
		start := strings.Index(r.Prompt, from)
		end := start + len(from)
		for _, span := range spans {
			if start < span[1] && end > span[0] {
				return ""
			}
		}
		spans = append(spans, [2]int{start, end})
		next := strings.Replace(prompt, from, to, 1)
		for _, s := range r.Shots {
			if s.OnCamera != "" && strings.Count(from, s.OnCamera) != strings.Count(to, s.OnCamera) {
				return ""
			}
			if s.Line != "" && (strings.Contains(s.Line, from) || strings.Count(prompt, s.Line) != strings.Count(next, s.Line)) {
				return ""
			}
		}
		if !sameReviewLocks(prompt, next) {
			return ""
		}
		prompt = next
		// Preview text is never written independently. Mirror the exact same
		// fix, preserving all shot timing, files, lines and extension fields.
		target := r.shotAt(start)
		matched := false
		for i, s := range scenes {
			if target >= 0 && i != target || !strings.Contains(s.Scene, from) {
				continue
			}
			scene := strings.Replace(s.Scene, from, to, 1)
			if matched || shots[i] == nil || strings.Count(s.Scene, from) != 1 || !sameReviewLocks(s.Scene, scene) || utf8.RuneCountInString(scene) > 400 {
				return ""
			}
			matched = true
			scenes[i].Scene = scene
			shots[i]["scene"] = Data(scene)
			changedPreview = true
		}
	}
	n := utf8.RuneCountInString(prompt)
	if prompt == r.Prompt || n > MaxPlanPromptChars || r.PromptLimit > 0 && n > r.PromptLimit {
		return ""
	}
	if r.Kind == "video" && appendsScenes(r.Prompt, r.Shots) != appendsScenes(prompt, scenes) {
		return ""
	}
	fields["prompt"] = Data(prompt)
	if changedPreview {
		fields["shots"] = Data(shots)
	}
	return r.reply[:r.start] + string(Data(fields)) + r.reply[r.end:]
}

// The mini-program treats a prompt shorter than its combined previews
// as a summary. Crossing that boundary adds or removes entire shots.
func appendsScenes(prompt string, shots []reviewShot) bool {
	if continuousTake(prompt) || memoryRange.MatchString(prompt) {
		return false
	}
	total := 0
	for _, shot := range shots {
		total += min(400, utf8.RuneCountInString(strings.TrimSpace(shot.Scene)))
	}
	return total > utf8.RuneCountInString(strings.TrimSpace(prompt))
}

func continuousTake(text string) bool {
	return containsAny(text, "一镜到底", "不切镜", "连续长镜头")
}

// A repeated description can be intentional in another shot. Only map
// by index when the prompt and previews have the same numbered sequence.
func (r *PlanReview) shotAt(pos int) int {
	headings := sceneHeading.FindAllStringIndex(r.Prompt, -1)
	if len(headings) != len(r.Shots) {
		return -1
	}
	target := -1
	for i, h := range headings {
		if !numberedHeading(r.Prompt[h[0]:h[1]], i+1) {
			return -1
		}
		if h[1] <= pos {
			target = i
		}
	}
	return target
}

// Model output can put the entire prompt on a single line. An explicit
// shot header ends the preceding section even without a line break.
func reviewSections(text string) []string {
	return reviewSection.FindAllString(sceneHeading.ReplaceAllString(text, "\n$0"), -1)
}

func sameReviewLocks(old, next string) bool {
	return slices.Equal(reviewSections(old), reviewSections(next)) &&
		continuousTake(old) == continuousTake(next) &&
		slices.Equal(memoryRange.FindAllString(old, -1), memoryRange.FindAllString(next, -1)) &&
		slices.Equal(reviewLocked.FindAllString(old, -1), reviewLocked.FindAllString(next, -1)) &&
		slices.Equal(reviewBinding.FindAllString(old, -1), reviewBinding.FindAllString(next, -1)) &&
		slices.Equal(reviewSentence.FindAllString(old, -1), reviewSentence.FindAllString(next, -1)) &&
		slices.Equal(reviewSpec.FindAllString(old, -1), reviewSpec.FindAllString(next, -1)) &&
		slices.Equal(mention.FindAllString(old, -1), mention.FindAllString(next, -1)) &&
		slices.Equal(sceneHeading.FindAllString(old, -1), sceneHeading.FindAllString(next, -1)) &&
		subtitlePreference(old) == subtitlePreference(next) && changedRoles(old, next) == "" && changedRoles(next, old) == ""
}

// Protect literal user directions even if the model includes a little extra
// context in its edit anchor. Do not guess that a repeated detail is expendable.
func lockedRequest(current, brief, before, after string) bool {
	// Only a literal, unambiguous replacement in this turn can supersede
	// a past visual preference. All material and dialogue locks still run.
	if explicitVisualChange(current, before, after) {
		return false
	}
	if strings.Contains(brief, before) &&
		!containsAny(current, "审核", "优化", "修复", "修正", "检查并", "润色") {
		return true
	}
	negated := !slices.Equal(reviewNegation.FindAllString(before, -1), reviewNegation.FindAllString(after, -1))
	words := []rune(before)
	for _, part := range memoryClause.Split(brief, -1) {
		if !containsAny(part, "一定", "切记", "保留", "务必", "不要", "必须", "不改", "不变", "保持", "强调", "禁止", "只能", "原样", "绝对", "不能", "重点", "坚持") {
			continue
		}
		for i := 0; i+2 <= len(words); i++ {
			key := string(words[i : i+2])
			if strings.Contains(part, key) && (negated || !strings.Contains(after, key) || strings.Contains(after, before)) {
				return true
			}
		}
	}
	return false
}

var visualRevision = regexp.MustCompile(`^(?:继续上一版[，,。]?)?(?:请|帮我)?(?:把|将)(.+?)(?:改成|改为|换成|换为|替换为)(.+)$`)

func explicitVisualChange(current, before, after string) bool {
	if strings.ContainsAny(current, "…?？") || strings.ContainsAny(before+after, "，,；;") {
		return false
	}
	m := visualRevision.FindStringSubmatch(strings.Trim(current, " 。！!\n"))
	return m != nil && strings.TrimSpace(m[1]) == before && strings.TrimSpace(m[2]) == after
}
