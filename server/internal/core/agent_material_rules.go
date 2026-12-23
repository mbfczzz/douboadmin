package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Exclusions survive confirmation unless the user attached that kind again.
type MaterialUse struct {
	WithoutVideo, WithoutImage, WithoutAudio bool
}

func (u *MaterialUse) allow(label string) {
	switch {
	case strings.HasPrefix(label, "图片"):
		u.WithoutImage = false
	case strings.HasPrefix(label, "视频"):
		u.WithoutVideo = false
	case strings.HasPrefix(label, "音频"):
		u.WithoutAudio = false
	}
}

// A preference about a reference is distinct from editing content inside
// it. E.g. removing subtitles in the original must not discard that clip.
const materialObject = `(?:参考素材|参考文件|素材|原视频|参考视频|视频素材|原片|视频|原图|参考图片|参考图|图片素材|图片|照片|音频素材|参考音频|音频|背景音乐|配乐|音乐|BGM|文字分镜|文字|分镜)`
const materialItem = `(?:[@＠]\s*)?` + materialObject + `(?:\s*[0-9]+)?`

var (
	materialCommand = regexp.MustCompile(`(只用|只使用|仅用|仅使用|只参考|仅参考|只保留|不带|不引用|不再使用|不再引用|不再用|不要|不用|无需|不使用|去掉|移除|删除|取消|恢复|重新使用|继续使用|保留|引用|参考|用|使用|编辑|别用|不加)(?:再|任何|全部|所有|引用|使用|之前的|原来的|上传的|添加|带上|的|\s)*(` + materialItem + `(?:\s*(?:和|与|、|及|以及|加|配|\+)\s*` + materialItem + `)*)`)
	materialNames   = regexp.MustCompile(materialObject)
	onePicture      = regexp.MustCompile(`(?:图|图片|照片)\s*[0-9]+$`)
	itsMusic        = regexp.MustCompile(`^(?:(?:背景)?音乐|配乐|BGM)$`)
)

func (m *MaterialUse) materialRules(q string) {
	// Keep “分别用图片” positive in the material preference scan.
	q = strings.ReplaceAll(currentAssignments(q), "分别", "各自")
	// A request may select one picture and exclude a different picture.
	// Count references by type so mentioning a picture cannot undo a video exclusion.
	counts := map[string]int{}
	refs := sourceRequests(q)
	for _, ref := range refs {
		counts[ref.kind]++
	}
	for _, ref := range refs {
		if !ref.exclude || counts[ref.kind] != 1 {
			continue
		}
		switch ref.kind {
		case "视频":
			m.WithoutVideo = true
		case "音频":
			m.WithoutAudio = true
		}
	}
	for _, part := range memoryClause.Split(q, -1) {
		if containsAny(part, "只看分镜", "只按分镜", "只按文字分镜", "只根据文字", "不上传原片", "原视频只用于理解", "视频仅供分析", "视频只用于分析") {
			m.WithoutVideo = true
		}
		for _, ix := range materialCommand.FindAllStringSubmatchIndex(part, -1) {
			verb, object := part[ix[2]:ix[3]], part[ix[4]:ix[5]]
			tail := strings.TrimSpace(part[ix[1]:])
			if analysisOnly(tail) || startsWithAny(tail, "中", "里", "的", "字幕", "文字", "水印", "背景", "颜色", "动作", "场景", "人物", "节奏", "原声", "音轨", "声音", "编号", "时长", "封面", "比例", "分辨率", "风格", "提示词", "画面", "分镜", "播放", "素材库", "参考图") {
				continue
			}
			if endsWithAny(part[:ix[0]], "不要", "不用", "别", "不", "无需", "不能", "请勿") {
				continue
			}
			only := startsWithAny(verb, "只", "仅") && !startsWithAny(tail, "和", "与", "、", "及", "加", "配")
			omit := startsWithAny(verb, "不", "别", "无", "去", "移", "删", "取消")
			// Excluding one numbered file does not exclude its whole type, and
			// a project has more pictures than the one it names.
			if omit {
				if ref := explicitFile.FindStringSubmatch(object); ref != nil && counts[ref[1]] > 1 || onePicture.MatchString(object) {
					continue
				}
			}
			if only && itsMusic.MatchString(object) { // of the video's own sound
				continue
			}
			if only && !containsAny(object, "分镜") {
				m.WithoutImage, m.WithoutVideo, m.WithoutAudio = true, true, true
			}
			for _, kind := range materialNames.FindAllString(object, -1) {
				switch kind {
				case "参考素材", "参考文件", "素材":
					m.WithoutImage, m.WithoutVideo, m.WithoutAudio = omit, omit, omit
				case "文字分镜", "分镜":
					if only {
						m.WithoutVideo = true
					}
				case "文字":
					// Only text supplies no references.
				case "原视频", "参考视频", "视频素材", "原片", "视频":
					m.WithoutVideo = omit
				case "原图", "参考图片", "参考图", "图片素材", "图片", "照片":
					m.WithoutImage = omit
				default:
					m.WithoutAudio = omit
				}
			}
		}
	}
}

// onlyThese is a picture chosen, by its number, among others.
var onlyThese = regexp.MustCompile(`(?:只|仅)(?:使用|用|参考|保留)(\s*[@＠]?\s*(?:图片?|照片)\s*[0-9０-９]+)`)

// materialRules of a project: where someone in a video is replaced, "只用图片1"
// leaves out other pictures, not the video.
func (m *AgentMemory) materialRules(q string) {
	if onlyThese.MatchString(q) && (len(m.lastCast()) > 0 || AgentEditing(q) || AgentFaceIntent(q, true)) {
		q = onlyThese.ReplaceAllString(q, "用$1")
	}
	m.MaterialUse.materialRules(q)
}

func (m AgentMemory) storyboardOnly(question string) bool {
	m.MaterialUse = MaterialUse{}
	m.materialRules(question)
	return m.WithoutVideo
}

func (m MaterialUse) excluded(ref string) bool {
	return m.WithoutImage && strings.HasPrefix(ref, "图片") ||
		m.WithoutAudio && strings.HasPrefix(ref, "音频") ||
		m.WithoutVideo && strings.HasPrefix(ref, "视频")
}

// Check the final card after face/edit binding. Old clients can add
// references from shot previews even if the main prompt omits them.
func (m AgentMemory) CheckPlanSources(reply string, in JobInput, have map[string]bool, current string, pictureKeys ...string) string {
	carry := m.follows(in.Prompt)
	if !carry {
		m = AgentMemory{}
	}
	m.materialRules(in.Prompt)
	blocks := planFence.FindAllStringSubmatch(reply, -1)
	if len(blocks) == 0 {
		return reply
	}
	var p facePlan
	if json.Unmarshal([]byte(blocks[len(blocks)-1][2]), &p) != nil || p.Prompt == "" {
		return reply
	}
	if invalidPlanNumber(p.Prompt + "\n" + p.EditVideo + "\n" + shotText(p)) {
		return "方案含无效素材编号，请确认本项目中要使用的素材。"
	}
	if len(pictureKeys) > 0 && len(p.FaceReplacement) > 0 && p.Kind != "image" && p.Kind != "图片" {
		var cast faceReplacement
		if json.Unmarshal(p.FaceReplacement, &cast) != nil {
			return "请检查人物与参考图的对应关系。"
		}
		if err := checkPortraitFiles(cast.Faces, pictureKeys); err != nil {
			return err.Error()
		}
		// Here "第几张" has been resolved to this turn's project numbers.
		if issue := checkPortraitLists(currentAssignments(in.Prompt), cast.Faces); issue != "" {
			return issue
		}
	}
	if ref := speechOnlyReference(p); ref != "" {
		return ref + " 只出现在台词或文字里，提交时可能会把它作为参考素材一起发送。请确认要使用这份素材，还是只保留文字。"
	}
	if issue := checkBindings(in.Prompt, p, current); issue != "" {
		return issue
	}
	for _, ref := range planSources(p) {
		if !have[ref] {
			return "项目中没有" + ref + "，请核对素材后重新出方案。"
		}
		if m.excluded(ref) {
			return "你已排除这类素材，但方案还引用了" + ref + "。请让我去掉该引用后重新整理方案。"
		}
	}
	return reply
}

// A preview may carry a different file than the prompt. An explicit
// user selection takes precedence over a previous plan.
func (m AgentMemory) stalePreview(p facePlan, in JobInput) bool {
	if len(in.Assets) != 0 {
		return false
	}
	explicit := AgentReferencedNames(in.Prompt, "")
	for _, ref := range planSources(p) {
		if _, ok := m.Files[ref]; ok || slices.Contains(explicit, ref) {
			continue
		}
		if strings.HasPrefix(ref, "图片") && len(m.ofKind("图片")) > 0 && len(pictureRefs(in.Prompt)) == 0 {
			return true
		}
		if strings.HasPrefix(ref, "音频") && len(m.ofKind("音频")) > 0 && !strings.Contains(in.Prompt, "音频") {
			return true
		}
	}
	return false
}

// Match fields consumed by the editor, not incidental numbers in a title.
func planSources(p facePlan) []string {
	return appendMaterialNames(nil, canonicalFiles(p.Prompt+"\n"+p.EditVideo+"\n"+shotText(p)), false)
}

// The client scans the whole prompt and may append a missing shots.line.
// If a material is named only in spoken copy, it would be sent without
// a real visual/audio assignment. Never fix this by editing the quotation.
func speechOnlyReference(p facePlan) string {
	var text, lines strings.Builder
	text.WriteString(p.Prompt + "\n" + p.EditVideo)
	for _, shot := range p.Shots {
		text.WriteString("\n" + shot.Scene)
		lines.WriteString("\n" + shot.Line)
	}
	all := text.String()
	plain := spokenInstruction.ReplaceAllStringFunc(instructions(all), func(s string) string {
		// “旁白：@音频1” can be an explicit voice reference. Quoted
		// speech has already been removed by instructions.
		var audio []string
		for _, name := range AgentReferencedNames(s, "") {
			if strings.HasPrefix(name, "音频") {
				audio = append(audio, "@"+name)
			}
		}
		return strings.Join(audio, " ")
	})
	if all == plain && !strings.ContainsAny(lines.String(), "@＠") {
		return ""
	}
	used := appendMaterialNames(nil, plain, false)
	for _, ref := range appendMaterialNames(nil, all+lines.String(), false) {
		if !slices.Contains(used, ref) {
			return ref
		}
	}
	return ""
}
