package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// A plan, after dialogue and asset binding, before WithTimes appends
// the three optional rows. Facts come from the scene, not from dialogue,
// negative prompts, or a generic style reference in the system message.
type photography struct {
	brief, scene string
	kind, frame  string
	fixed, one   bool
}

var (
	// A concrete choice (even one word, like “逆光” or “手持”) is not filler.
	vagueLook     = regexp.MustCompile(`^(?:画面|质感|整体|全程|全片|电影级?|大片|大师级?|高级|商业|专业|视觉|氛围|自然|柔和?|温暖|明亮|通透|真实|细腻|和谐|统一|舒适|光线|光影|灯光|光效|色彩|配色|色调|颜色|构图|镜头|运镜|丝滑|平滑|稳定|平稳|流畅|丰富|柔顺|顺畅|有|感|强|好看|适中|饱满|舒服|适合|动感|光|按需|默认|自动|无|略|[、，。,.！!；;：:\s])+$`)
	protectLook   = regexp.MustCompile(`(?:不要|不用|不加|无需|别|不需要|不写|省略|去掉|不要写|别加|不添加|不需要写)(?:再|额外|添加|写|单独|加|给|做|补|补充|任何|描述|的)*(?:光线|灯光|色彩|运镜|镜头|光影|色调|摄影|打光)`)
	onlyOther     = regexp.MustCompile(`(?:只|仅)(?:需要?|想|要|用)?(?:改|换|调|加|删|去|修|补|替换|修改|调整|更换|去掉|保留)|其[他余它].{0,5}(?:不[动改变]|照旧|原样)`)
	otherLanguage = regexp.MustCompile(`(?i)(?:英文|英语|日文|日语|韩文|韩语|西班牙语|法文|法语)(?:版|的|写|输出|给我|写一版|生成)*(?:提示词|prompt)|(?:提示词|prompt|全文|全部)(?:只|要|给我|请|使用|用|改成|是|写成)*(?:英文|英语|日文|日语|韩文|韩语|西班牙语|法文|法语)|(?:write |output )?(?:the )?prompt in english|english only`)
)

func plainLook(s string) bool {
	return s == "" || !containsAny(s, "无", "省略", "自然光", "柔光") && vagueLook.MatchString(s)
}

func visualFacts(text string) string {
	text = strings.ReplaceAll(text, noSubtitlePrefix, "")
	text = dialogueQuote.ReplaceAllString(text, "…")
	return productionCues(text)
}

// The contents of a prohibition aren't props or actions. Keep camera
// constraints in place so a ban on movement still governs the shot.
var absentFromFrame = regexp.MustCompile(`(?:不得|禁止|避免|严禁|请勿|不能|不许|不要|不可|不允许|不(?:出现|展示|拍摄|露出|显示|切开|掰开|翻开|加入|添加))[^，,。！？!；;【\n]*`)

func visibleStaging(text string) string {
	return absentFromFrame.ReplaceAllStringFunc(visualFacts(text), func(part string) string {
		if lockedCamera.MatchString(part) || forbidMotion.MatchString(part) || containsAny(part, "切镜", "一镜到底", "固定机位", "固定镜头") {
			return part
		}
		return ""
	})
}

var keptLook = regexp.MustCompile(`(?:保留|沿用|照搬|保持)(?:原有|原来|原本|之前|上版|上一版|原稿|原图|原片|参考图|图片?\s*[一二三四五六七八九0-9]+|原|的|中|里|@|＠|\s)*(?:光线|灯光|运镜|镜头|景别|机位|色彩|色调|布光|打光|构图)(?:$|和|与|、|不变|一致|原样)`)

func (d photography) allows(field string) bool {
	if only := requestedLook(d.brief); only != "" {
		return only == field
	}
	terms := map[string][]string{
		"camera": {"运镜", "机位", "景别", "镜头", "构图", "摄影", "横移", "跟拍", "推镜", "环绕"},
		"light":  {"光线", "灯光", "光影", "布光", "打光", "受光", "主光", "暖光", "冷光", "窗光"},
		"color":  {"色彩", "色调", "颜色", "配色", "调色"},
	}[field]
	for _, part := range clauses(d.brief) {
		if containsAny(part, terms...) && (protectLook.MatchString(part) && !containsAny(part, "晃动", "抖动", "乱晃", "乱动") ||
			keptLook.MatchString(part) || containsAny(part, "不变", "别动", "原样", "照旧", "不改", "不要动", "不调整")) {
			return false
		}
	}
	if onlyOther.MatchString(d.brief) {
		// "只改镜头2的台词" names a location, not a camera move.
		return containsAny(shotName.ReplaceAllString(d.brief, ""), terms...)
	}
	return true
}

// Concrete work normally wins over a fallback. Replace a conflicting
// optional row only when the user set a single, explicit global choice.
func (d photography) contradicts(field, value string) bool {
	if value == "" || strings.ContainsAny(value, "@＠") || dialogueQuote.MatchString(value) {
		return false
	}
	if d.frame != "" && requiresFace.MatchString(absentFromFrame.ReplaceAllString(value, "")) ||
		d.kind == "paper" && containsAny(value, "字面", "文字", "书名", "字行") {
		return true
	}
	switch field {
	case "light":
		return d.lightConflict(value)
	case "color":
		return d.monochrome() && !monoImage.MatchString(value) && colored.MatchString(value) ||
			!localLook(d.brief) && rejectsMono.MatchString(d.brief) && containsAny(value, "灰阶", "黑白")
	case "camera":
		if d.one && containsAny(value, "切到", "切入", "硬切", "快切", "跳切", "切至", "正反打") && !containsAny(value, "不切", "不做", "不要", "禁止", "避免") {
			return true
		}
		if angleConflict(d.brief, value) || forbiddenPath(d.brief, value) {
			return true
		}
		return globalMove(d.brief) != "" && !hasTravel(d.scene) && !sceneLocked(d.scene) && (sceneLocked(value) || globalMove(value) != "" && travelWord(value) != travelWord(d.brief))
	}
	return false
}

// Only reuse choices from this work. A changed storyboard cannot borrow
// a numbered camera path from a different sequence.
func previousLook(previous, field string, p facePlan) string {
	old, _, at := lastFilmPlan(previous)
	if at == nil || old.Kind == "image" || old.EditVideo != "" || len(old.FaceReplacement) != 0 ||
		len(videoMentions(old.Prompt)) > 0 || len(old.Film) > 0 {
		return ""
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(previous[at[4]:at[5]]), &fields) != nil {
		return ""
	}
	value := rowOf(fields[field])
	if strings.ContainsAny(value, "@＠") || sceneTiming.MatchString(value) || field == "camera" && shotName.MatchString(value) &&
		max(len(p.Shots), len(shotStarts(p.Prompt))) != max(len(old.Shots), len(shotStarts(old.Prompt))) {
		return ""
	}
	return value
}

// DesignPlan never changes the delivery type or creates a plan. Raw plan
// fields still pass the normal timing, reference and model-length checks.
func (m AgentMemory) DesignPlan(reply string, in JobInput, pinned []string, last func() string) string {
	if in.filmStep() != nil || !strings.Contains(reply, "```") || otherLanguage.MatchString(instructions(in.Prompt)) {
		return reply
	}
	p, meta, b := lastFilmPlan(reply)
	if b == nil || readPart(meta.Part) != 0 || len(p.Film) > 0 || len(videoMentions(p.Prompt)) > 0 ||
		planSeconds(p) <= 0 || containsAny(in.Prompt, "不要改我的提示词", "原封不动使用", "原样使用", "照抄原文", "不要润色", "提示词一个字都不要改", "提示词原样保留", "别改提示词", "提示词不要动") {
		return reply
	}
	body := []byte(reply[b[4]:b[5]])
	var card timedPlan
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &card) != nil || !card.plain() || card.Folded || json.Unmarshal(body, &fields) != nil {
		return reply
	}
	q := visualFacts(AsGiven(in.Prompt))
	scene := visibleStaging(p.Prompt)
	same := m.Active().JobID != "" && m.revises(q) && !changesSubject(q)
	var prev string
	if same && directionFollowup(q) {
		prev = visualFacts(m.Brief)
	}
	d := photography{brief: q, scene: scene, fixed: fixedView(q), one: sameTake(q, prev) || singleTake(scene)}
	d.frame = restrictedFrame(q)
	if same && onlyOther.MatchString(q) && containsAny(q, "镜头别动", "运镜别动", "镜头不要动") {
		d.fixed = false
	}
	if !mentionsMovement(q) && fixedView(prev) {
		d.fixed = true
	}
	if !d.fixed && !hasTravel(q) {
		d.fixed = sceneLocked(scene)
	}
	d.kind = d.study(pinned)
	changed := clearEmptyStart(&p, fields)
	if d.allows("camera") || d.fixed {
		next, preview := d.steadyPrompt(p, fields)
		changed = changed || preview
		if next != p.Prompt {
			p.Prompt, fields["prompt"], changed = next, Data(next), true
			d.scene = visibleStaging(next)
		}
	}
	if !d.one && !onlyOther.MatchString(q) && requestedLook(q) == "" {
		if rows := missingPreview(p, q); rows != nil {
			fields["shots"], changed = rows, true
		}
	}
	old := ""
	if same && last != nil && (onlyOther.MatchString(q) || keptLook.MatchString(q) || containsAny(q, "不变", "别动", "不改", "照旧")) {
		old = last()
	}
	for _, r := range timedRows {
		if theRow(p.Prompt, r.tag) != "" {
			continue
		}
		value := rowOf(fields[r.field])
		next := value
		if r.field == "camera" && d.fixed && !strings.ContainsAny(value, "@＠") && !dialogueQuote.MatchString(value) &&
			(hasTravel(value) || orbitShot.MatchString(absentFromFrame.ReplaceAllString(value, "")) || stationaryShot(value, true) != value || plainLook(value) && fixedView(q)) {
			next = d.holdView()
		} else if !d.allows(r.field) {
			if kept := previousLook(old, r.field, p); kept != "" {
				next = kept
			}
		} else if plainLook(value) || d.contradicts(r.field, value) {
			next = d.design(r.field, p)
		}
		if next == value || next == "" {
			continue
		}
		fields[r.field], changed = Data(next), true
	}
	if !alignSign(fields, in.Prompt, p.Prompt) && !changed {
		return reply
	}
	return reply[:b[4]] + planText(fields) + reply[b[5]:]
}
