package core

import "strings"

// The fixed sentences around the people kept as they are, so the next
// turn reads exactly those back from our own 【约束】 (draftKept).
const (
	RemakeOriginalAudio = "声音和台词沿用原片。"
	SteadyFrame         = refSteady
	refSteady           = "画面稳定，人物结构自然无变形。"
	wholeRest           = "除指定修改外，保留场景、道具、光线、时长及" + ShotOrder + "。"
	wholeMotion         = "人物外观按图重建，不融合原脸。仅继承动作、表情、视线和走位。光影遮挡自然，无变形闪烁。"
	editRest            = "除主体替换及【修改】所列内容外，原片其余画面、动作、光线和时长不变。"
	legacyEditRest      = "除【修改】所列内容外，原片其余画面、动作、光线和时长不变。"
	editBlend           = "视线表情随原片，光影遮挡自然，无闪烁，不新增未要求的运镜。"
	legacyEditBlend     = "面部随原片视线和表情自然变化，光影和遮挡衔接自然，避免闪烁，不新增未要求的运镜。"
)

// Only a complete replacement can discard all of the original styling.
func (e EditInstructions) wholePersonEdit() bool {
	return e.HasPeople() && !e.KeepHair && !e.KeepOutfit && !e.KeepBody && e.Wardrobe == "" && e.castStyle == "" && !e.Product
}

func (e EditInstructions) editLead(source string) string {
	if e.wholePersonEdit() {
		return "编辑" + source + "，优先完整替换指定人物。"
	}
	return "编辑" + source + "，保留原片的" + ShotOrder + "。"
}

// Avoid repeating clothing descriptions as appearance cues after binding.
func (e EditInstructions) outfitLabel() bool {
	return len(e.people) == 1 && containsAny(e.people[0].Role, "衣", "裙", "外套", "衫", "裤", "西装", "穿", "服装", "制服", "礼服", "夹克", "背心", "旗袍", "羽绒", "针织")
}

// The Seedance templates for a person swap: B for a reference remake, C for
// an edit. The source sentence stays first (clients switch 参考/编辑 by it,
// and it is the template's 【参考】 or 【原片】), then the priority and constraints. Ratio
// and duration are the job's parameters, never written. The caption-removal
// line stays last, where clients toggle it.
func (e EditInstructions) sectioned(reference bool, source, priority, rule, timeline string) string {
	kept, sound, changes := e.sortedNotes()
	changes = append(append([]string{}, e.Changes...), changes...)
	keep := ""
	if len(kept) > 0 {
		keep = strings.Join(kept, "，") + "。"
	}
	// Keep existing row boundaries so clients and later Agent turns can
	// recover the user directions without replaying generated constraints.
	roles := e.sourceRoles()
	var rows []string
	if reference {
		rows = []string{
			"参考" + source + "的" + ShotOrder + "复刻成片，不参考其中" + e.notCopied() + "。",
			priority,
			"【约束】" + rule + refSteady + keep + RemakeCleanFrame,
			roles,
			"【动作】除指定修改外，替换后的人物接替原角色的动作、走位和表情节奏，保持原场景、机位和遮挡关系。",
		}
		if len(changes) > 0 {
			rows = append(rows, "【修改】"+strings.Join(changes, "；")+"。")
		}
	} else {
		change := rule
		if len(changes) > 0 {
			change += strings.Join(changes, "；") + "。"
		}
		rest, motion, where := editRest, editBlend, e.where()
		if e.wholePersonEdit() {
			rest, motion = wholeRest, wholeMotion
			if e.outfitLabel() {
				where = "全片中每次出镜的指定人物，原服装仅用于定位"
			}
		}
		rows = []string{
			e.editLead(source),
			priority,
			"【约束】" + rest + keep + motion + RemakeCleanFrame,
			"【位置】" + where + "。",
			"【修改】" + change,
			roles,
		}
	}
	if len(sound) > 0 || e.Dialogue != "" {
		rows = append(rows, "【声音】"+e.voice(sound, ""))
	}
	rows = append(rows, "【重申】"+timeline)
	if e.NoCaptions {
		rows = append(rows, removeCaptionLine)
	}
	return strings.Join(rows, "\n")
}

// Bind each photo once in the cast. Directions about using it apply to
// the corresponding role only, including when a picture is a contact sheet.
func (e EditInstructions) sourceRoles() string {
	identity := "人物图是对应角色的唯一身份来源。优先匹配脸型、眉眼、鼻唇和肤色。"
	var features []string
	if !e.KeepHair {
		features = append(features, "发型")
	}
	if !e.KeepBody {
		features = append(features, "身形")
	}
	if !e.KeepOutfit && e.Wardrobe == "" {
		features = append(features, "服装款式、颜色及配饰")
	}
	if e.castStyle == "" && len(features) > 0 {
		identity += strings.Join(features, "、") + "以对应图中可见细节为准。"
	}
	if len(e.people) > 1 {
		identity += "按角色追踪，换位不交换身份。"
	}
	return "【素材分工】" + identity + "原片角色称呼只用于定位。同一人的多视角图只生成一个角色，不带入拼图布局、姿势或图片背景。"
}

// notCopied is what the reference video does not lend.
func (e EditInstructions) notCopied() string {
	if e.castStyle != "" || e.KeepOutfit && e.Wardrobe == "" {
		return "被替换人物的长相"
	}
	return "被替换人物的长相和服装"
}

// where is the template's 【位置】: who is edited, in every appearance.
func (e EditInstructions) where() string {
	roles := make([]string, 0, len(e.people))
	for _, p := range e.people {
		if p.Role != "" {
			roles = append(roles, p.Role)
		}
	}
	who := "人物"
	if len(roles) > 0 {
		who = strings.Join(roles, "、")
	}
	return "全片中每次出镜的" + who
}

// SortedNotes files each further direction under its template row: the
// people kept (【约束】), the sound (【声音】) and the changes (【修改】).
func (e EditInstructions) SortedNotes() (kept, sound, changes []string) { return e.sortedNotes() }

func (e EditInstructions) sortedNotes() (kept, sound, changes []string) {
	for _, n := range e.Notes {
		switch {
		case keptNote(n):
			kept = append(kept, n)
		case soundNote(n):
			sound = append(sound, n)
		default:
			changes = append(changes, n)
		}
	}
	return
}

// keptNote is a plain "X保持原样": no material, no change, one clause
// (a change with a keep, "杯子换成@图片2，其余保持原样", stays a change).
func keptNote(s string) bool {
	s = strings.TrimSpace(s)
	return endsWithAny(s, "保持原样", "不变", "不替换", "不换脸") &&
		!strings.ContainsAny(s, "@＠，,") && !containsAny(s, "换成", "换为", "替换为", "改为", "改成", "使用")
}

// draftKept is the people kept in a 【约束】 row of ours, read from between
// its fixed sentences; a model's own 【约束】 gives none.
func draftKept(body string) []string {
	for _, around := range [][2]string{{refSteady, RemakeCleanFrame}, {wholeRest, wholeMotion}, {editRest, editBlend}, {legacyEditRest, legacyEditBlend}, {legacyEditRest, "修改处与原画面光影、透视自然融合，画面连贯无闪烁、无变形，不新增未要求的运镜。"}} {
		if _, rest, ok := strings.Cut(body, around[0]); ok {
			if mid, _, ok := strings.Cut(rest, around[1]); ok {
				return strings.FieldsFunc(mid, func(r rune) bool { return strings.ContainsRune("，。", r) })
			}
		}
	}
	return nil
}

func soundNote(s string) bool {
	return containsAny(s, "原声", "静音", "声音", "音频", "音乐", "配乐", "音效", "配音", "旁白", "人声", "台词", "对白", "口播")
}

// voice is the 【声音】 row: the sound asked for, then the lines; the
// default only when neither is given.
func (e EditInstructions) voice(sound []string, fallback string) string {
	voice := strings.Join(sound, "；")
	if voice == "" && e.Dialogue == "" {
		voice = fallback
	}
	if voice != "" {
		voice += "。"
	}
	if e.Dialogue != "" {
		voice += "台词：" + e.Dialogue
	}
	return voice
}
