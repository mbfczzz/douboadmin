package core

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var roleChange = regexp.MustCompile(roleName + `(?:图|素材)?(?:换成|改用|改成|替换|换为)`)

// Reuse only the current work's unambiguous source, never an arbitrary
// video from the project. Apply the normal edit/face validators afterwards.
func (m AgentMemory) RestorePlan(reply string, in JobInput, question string) string {
	if !m.follows(in.Prompt) || AgentTextOnly(question) || m.empty() {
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
	if w.Kind != "" && w.Kind != kind {
		return reply
	}
	m.updateRules(in.Prompt)
	// Keeping the same set of files is insufficient if their roles were swapped.
	if len(in.Assets) == 0 && len(appendMaterialNames(nil, canonicalFiles(in.Prompt), false)) == 0 &&
		!exchanges.MatchString(in.Prompt) && !roleChange.MatchString(in.Prompt) {
		if issue := changedRoles(w.Prompt, p.Prompt); issue != "" {
			return issue
		}
		if kind == "video" && m.changedPortraits(in.Prompt, &p) {
			return "这版的人物或对应照片与上一版不一致，请让我沿用原有替换关系重新调整。"
		}
	}
	if m.stalePreview(p, in) {
		return "这版的素材编号和上一版对不上，请确认需要保留的素材。"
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
	if kind == "video" {
		if issue := m.bindVideo(&p, in, question); issue != "" {
			return issue
		}
		if len(p.FaceReplacement) > 0 {
			set("faceReplacement", p.FaceReplacement)
		}
		if p.EditVideo != "" {
			set("editVideo", p.EditVideo)
		}
		if m.Subtitle != 0 {
			pref := "不要字幕"
			if m.Subtitle > 0 {
				pref = "保留字幕"
			}
			p.Prompt = videoPrompt(p.Prompt, pref)
		}
	}
	if len(in.Assets) == 0 && !containsAny(in.Prompt, "纯文字", "只用文字", "只用分镜", "不带素材", "不引用素材", "不要素材") {
		// A missing single picture can be restored directly. Never reassign
		// roles in a multi-picture composition or invent a missing audio role.
		if pics := m.ofKind("图片"); len(pics) > 0 && len(p.FaceReplacement) == 0 && len(pictureRefs(in.Prompt)) == 0 && !m.WithoutImage {
			used := pictureRefs(p.Prompt)
			if len(used) == 0 && len(pics) == 1 {
				line := referenceClause(w.Prompt, pics[0])
				if line == "" {
					line = "主体外观参考@" + pics[0] + "。"
				}
				p.Prompt += "\n" + line
			} else if !sameReferences(pics, used) {
				return "这版图片和上一版的对应关系不一致。请确认要沿用哪些图片及用途。"
			}
		}
		if kind == "video" && !m.WithoutAudio && !containsAny(in.Prompt, "音频", "声音", "音色", "配乐", "静音", "无声") {
			for _, name := range m.ofKind("音频") {
				if !slices.Contains(AgentReferencedNames(p.Prompt, ""), name) {
					if line := referenceClause(w.Prompt, name); line != "" {
						p.Prompt += "\n" + line
					} else {
						return "上一版的" + name + "还没有明确用途，请确认是否继续用作配乐、口播或音色参考。"
					}
				}
			}
		}
	}
	if len([]rune(p.Prompt)) > MaxPlanPromptChars {
		return "沿用素材后方案过长，请让我精简正文再出方案。"
	}
	if p.Prompt != "" {
		set("prompt", p.Prompt)
	}
	spec := m.Settings
	if spec.Ratio != "" && ParameterValuesAllowed(kind, "", spec.Ratio, "", 1) {
		set("ratio", spec.Ratio)
	}
	if spec.Resolution != "" && ParameterValuesAllowed(kind, spec.Resolution, "", "", 1) {
		set("resolution", spec.Resolution)
	}
	if kind == "video" && spec.Duration > 0 && spec.Duration <= MaxVideoSeconds {
		if end := memoryTimeline(p); end > 0 && end != spec.Duration {
			return "分镜总时长与设定的" + strconv.Itoa(spec.Duration) + "秒不一致，请让我按目标时长重新安排分镜。"
		}
		set("duration", spec.Duration)
	}
	if !changed {
		return reply
	}
	return reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
}

func (m AgentMemory) ofKind(kind string) []string {
	var list []string
	for label := range m.Files {
		if strings.HasPrefix(label, kind) {
			list = append(list, label)
		}
	}
	slices.Sort(list)
	return list
}

func sameReferences(want, got []string) bool {
	for _, ref := range want {
		if !slices.Contains(got, ref) {
			return false
		}
	}
	for _, ref := range got {
		if !slices.Contains(want, ref) {
			return false
		}
	}
	return true
}

func referenceClause(prompt, name string) string {
	for _, clause := range strings.FieldsFunc(prompt, func(r rune) bool { return strings.ContainsRune("，,。；;\n", r) }) {
		clause = untagged(strings.TrimSpace(clause)) // a 【修改】 or 【声音】 row of ours
		refs := AgentReferencedNames(clause, "")
		if len(refs) == 1 && refs[0] == name && len([]rune(clause)) <= 90 && !strings.HasPrefix(strings.TrimSpace(clause), "【") {
			return clause + "。"
		}
	}
	return ""
}

func (m AgentMemory) bindVideo(p *facePlan, in JobInput, question string) string {
	const ambiguous = "这版还不能确定用哪条原视频，请说明要沿用的视频编号或重新附上原片。"
	got := videoMentions(p.Prompt + "\n" + p.EditVideo + "\n" + shotText(*p))
	if m.WithoutVideo || m.storyboardOnly(question) {
		if len(got) > 0 {
			return "你要求不带原视频，这版仍引用了视频，请让我按纯文字分镜重写。"
		}
		return ""
	}
	sources := m.ofKind("视频")
	if explicit := requestedVideos(in.Prompt); len(explicit) > 0 {
		sources = explicit
	}
	if len(sources) == 0 {
		return ""
	}
	if len(sources) > 1 {
		if !sameReferences(sources, videoMentions(p.Prompt)) {
			return ambiguous
		}
		return ""
	}
	source := sources[0]
	if len(got) > 1 || (len(got) == 1 && got[0] != source) {
		return ambiguous
	}
	if m.Active().Edit == source || AgentRemakeEdit(question, true) {
		p.EditVideo = "@" + source
	} else if len(videoMentions(p.Prompt)) == 0 && p.EditVideo == "" {
		line := referenceClause(m.Active().Prompt, source)
		if line == "" {
			line = "参考@" + source + "的动作、运镜与节奏。"
		}
		p.Prompt += "\n" + line
	}
	return ""
}

var memoryRange = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:秒|s)?\s*[-–—~～至到]\s*(\d+(?:\.\d+)?)\s*(?:秒|s)`)

// The mini-program derives duration from a timeline starting at zero.
// Avoid confirming a different duration than the one the user kept.
func memoryTimeline(p facePlan) int {
	text := p.Prompt
	for _, shot := range p.Shots {
		text += "\n" + shot.Time
	}
	ranges := memoryRange.FindAllStringSubmatch(text, -1)
	start := false
	end := 0.0
	for _, r := range ranges {
		from, _ := strconv.ParseFloat(r[1], 64)
		to, _ := strconv.ParseFloat(r[2], 64)
		start = start || from == 0
		end = max(end, to)
	}
	if !start || len(ranges) < 2 {
		return 0
	}
	return int(math.Ceil(end))
}
