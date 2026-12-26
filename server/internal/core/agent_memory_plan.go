package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

var roleChange = regexp.MustCompile(roleName + `(?:图|素材)?(?:换成|改用|改成|替换|换为)`)

// Reuse only the current work's unambiguous source, never an arbitrary
// video from the project. Apply the normal edit/face validators afterwards.
func (m AgentMemory) RestorePlan(reply string, in JobInput, question string) string {
	follows := m.follows(in.Prompt)
	if !follows && m.Active().JobID == "" || AgentTextOnly(question) || m.empty() {
		return reply
	}
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(blocks) == 0 {
		return reply
	}
	b := blocks[len(blocks)-1]
	body := reply[b[4]:b[5]]
	var p facePlan
	if json.Unmarshal([]byte(body), &p) != nil || strings.TrimSpace(p.Prompt) == "" {
		return reply
	}
	w := m.Active()
	kind := "video"
	if p.Kind == "image" || p.Kind == "图片" {
		kind = "image"
	}
	if w.Kind != "" && w.Kind != kind || m.anotherWork(in.Prompt, planWork(Job{ID: "plan", Result: reply})) {
		return reply
	}
	m.updateRules(in.Prompt)
	// Keeping the same set of files is insufficient if their roles were swapped.
	if follows && len(in.Assets) == 0 && len(appendMaterialNames(nil, canonicalFiles(in.Prompt), false)) == 0 &&
		!exchanges.MatchString(in.Prompt) && !roleChange.MatchString(in.Prompt) {
		if issue := changedRoles(w.Prompt, p.Prompt); issue != "" {
			return issue
		}
		if kind == "video" && m.changedPortraits(in.Prompt, &p) {
			return "这版把人物和照片的对应弄错了，需要照上一版的重新出。"
		}
	}
	if follows && len(in.Assets) == 0 && m.otherSound(p, in.Prompt) {
		return "这版用错了素材，需要照上一版的重新出。"
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(body), &fields) != nil {
		return reply
	}
	changed := false
	set := func(key string, value any) {
		data := Data(value)
		if string(fields[key]) != string(data) {
			fields[key] = data
			changed = true
		}
	}
	if follows && len(in.Assets) == 0 && len(p.Shots) > 0 {
		set("shots", m.knownShots(p, fields["shots"], in.Prompt))
	}
	if kind == "video" && follows {
		if issue := m.bindVideo(&p, in, question); issue != "" {
			return issue
		}
		if len(p.FaceReplacement) > 0 {
			set("faceReplacement", p.FaceReplacement)
		}
		if p.EditVideo != "" {
			set("editVideo", p.EditVideo)
		}
	}
	if kind == "video" && m.Subtitle != 0 {
		pref := "不要字幕"
		if m.Subtitle > 0 {
			pref = "保留字幕"
		}
		p.Prompt = videoPrompt(p.Prompt, pref)
	}
	if len(in.Assets) == 0 && !containsAny(in.Prompt, "纯文字", "只用文字", "只用分镜", "不带素材", "不引用素材", "不要素材") {
		if issue := m.keepPictures(&p, in.Prompt, follows); issue != "" {
			return issue
		}
		if kind == "video" && follows {
			if issue := m.keepSounds(&p, in.Prompt); issue != "" {
				return issue
			}
		}
	}
	if len([]rune(p.Prompt)) > MaxPlanPromptChars {
		return planTooLong
	}
	if p.Prompt != "" {
		set("prompt", p.Prompt)
	}
	if len(fields["title"]) == 0 && w.Title != "" {
		set("title", w.Title)
	}
	spec := m.Settings
	if spec.Ratio != "" && ParameterValuesAllowed(kind, "", spec.Ratio, "", 1) {
		set("ratio", spec.Ratio)
	}
	if spec.Resolution != "" && ParameterValuesAllowed(kind, spec.Resolution, "", "", 1) {
		set("resolution", spec.Resolution)
	}
	if kind == "video" && spec.Duration > 0 && spec.Duration <= MaxVideoSeconds && (len(p.Duration) == 0 || m.keepsLength(p, in.Prompt)) {
		if t := timelineOf(p); t.end() != spec.Duration && t.fit(spec.Duration) {
			set("prompt", t.within(p.Prompt))
			if len(p.Shots) > 0 {
				set("shots", t.shots(fields["shots"]))
			}
		}
		set("duration", spec.Duration)
	}
	if !changed {
		return reply
	}
	return reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
}
