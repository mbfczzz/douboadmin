package core

import (
	"encoding/json"
	"strings"
)

type faceReference struct {
	Role  string `json:"role"`
	Image string `json:"image"`
}

type faceReplacement struct {
	VideoMode string          `json:"videoMode"`
	Faces     []faceReference `json:"faces"`
}

type facePlan struct {
	Duration        json.RawMessage `json:"duration"`
	EditNotes       string          `json:"editNotes"`
	Kind            string          `json:"kind"`
	Prompt          string          `json:"prompt"`
	EditVideo       string          `json:"editVideo"`
	FaceReplacement json.RawMessage `json:"faceReplacement"`
	Shots           []struct {
		Time     string          `json:"time"`
		Scene    string          `json:"scene"`
		Asset    string          `json:"asset"`
		Line     string          `json:"line"`
		OnCamera json.RawMessage `json:"onCamera"`
	} `json:"shots"`
}

// PrepareAgentVideoPlan binds a remake to its source and validates face
// replacements before the reply is saved and shown as a generation card.
func PrepareAgentVideoPlan(reply, question string, have map[string]bool, attached ...string) string {
	return (AgentMemory{}).PrepareVideoPlan(reply, question, have, attached...)
}

func (m AgentMemory) PrepareVideoPlan(reply, question string, have map[string]bool, attached ...string) string {
	if AgentTextOnly(question) {
		// A misplaced plan fence would otherwise turn the draft under review
		// into a billable generation button. Keep its prompt as ordinary text.
		return planFence.ReplaceAllStringFunc(reply, func(block string) string {
			m := planFence.FindStringSubmatch(block)
			if m[1] != "plan" && !strings.Contains(m[2], `"prompt"`) {
				return block
			}
			var plan facePlan
			if json.Unmarshal([]byte(m[2]), &plan) == nil && plan.Prompt != "" {
				return plan.Prompt
			}
			return m[2]
		})
	}
	retry := reportedFaceMiss(question)
	hasVideo := false
	for material := range have {
		hasVideo = hasVideo || strings.HasPrefix(material, "视频")
	}
	directions := scopeDirections(unmarked(question))
	needsBinding := retry || AgentFaceIntent(directions, hasVideo) || hasVideo && requestsIdentityChange(directions)
	remake := AgentRemakeEdit(question, hasVideo)
	selected := selectedSubjects(question)
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		body := reply[b[4]:b[5]]
		if !(b[2] >= 0 && reply[b[2]:b[3]] == "plan") && !strings.Contains(body, `"prompt"`) {
			continue
		}
		var plan facePlan
		if json.Unmarshal([]byte(body), &plan) != nil {
			if remake || needsBinding || strings.Contains(body, `"faceReplacement"`) {
				return "这版编辑方案还没整理完整。请让我按你的素材重新出一版。"
			}
			return reply
		}
		if plan.Kind == "image" || plan.Kind == "图片" {
			if len(selected) > 0 {
				return "这版没有按所选主体编辑原视频，请让我重写视频方案。"
			}
			return reply
		}
		face := len(plan.FaceReplacement) > 0
		if !face && hasVideo && containsFaceDirective(plan.Prompt) {
			return "当前支持人物主体替换，不能单独编辑面部。请确认要替换的角色和人物图，我会把保留的造型写进方案。"
		}
		if !face && (needsBinding || hasVideo && checkPortraitLists(currentAssignments(directions), nil) != "") {
			return "这版还没明确绑定要替换的人脸。请告诉我哪个角色用哪张清晰人脸图，我会重写方案。"
		}
		// Even a plain video plan may have dropped the user's no-subtitle
		// request. Keep its prefix outside the source and face instructions.
		visual := plan.Prompt
		var timingNote string
		var corrected map[int]string
		if !face && !remake && plan.EditVideo == "" && len(selected) == 0 {
			visual = completeNumberedScenes(plan)
			visual, timingNote, corrected = bindSceneDialogue(plan, visual, unmarked(question))
		}
		if vids := videoMentions(visual); len(vids) == 1 { // clients switch 参考/编辑 at the start
			visual = sourceFirst(visual, vids[0])
		}
		full := agentSubtitleText(visual, unmarked(question))
		if !face && !remake && plan.EditVideo == "" && full == plan.Prompt && timingNote == "" && len(corrected) == 0 {
			return reply
		}
		var ref faceReplacement
		if face {
			if json.Unmarshal(plan.FaceReplacement, &ref) != nil {
				return "这版方案还缺少明确的人脸参考。请给要替换的角色指定一张清晰正脸图。"
			}
		}
		for i := range ref.Faces {
			ref.Faces[i].Role = portraitRole(ref.Faces[i].Role)
			if err := checkPortraitScope(directions, ref.Faces[i].Role, len(ref.Faces)); err != nil {
				return err.Error()
			}
		}
		if issue := checkSelectedSubjects(selected, question, plan, ref, have); issue != "" {
			return issue
		}
		reference := remake && AgentReferenceRemake(question)
		edit := remake || plan.EditVideo != "" || ref.VideoMode == "motion"
		if edit && storyboardOnly(question) {
			return "你这次选择了只用文字分镜。这版还带了原视频，请让我按你选择的方式重写。"
		}
		binding := ""
		if face {
			if edit && ref.VideoMode == "storyboard" {
				return "这版用了文字重拍方案，请让我按你指定的原视频重写编辑方案。"
			}
			var issue string
			binding, issue = facePlanBinding(plan, ref, have, retry && !remake)
			if issue == "" {
				issue = checkMotionBindings(question, plan, ref)
			}
			if issue != "" {
				return issue
			}
		}
		prompt, noSubtitles := strings.CutPrefix(full, noSubtitlePrefix+"\n")
		var instructions EditInstructions
		if edit {
			if strings.TrimSpace(prompt) == "" {
				return "这版还缺少要修改的内容，请让我按原片重写编辑方案。"
			}
			source, issue := editVideoSource(plan, question, have, attached)
			if issue != "" {
				return issue
			}
			plan.EditVideo = "@" + source
			if binding != "" {
				var prior string
				if len(ref.Faces) > 1 && m.follows(unmarked(question)) && m.Active().Kind == "video" {
					prior = m.Active().Prompt
				}
				instructions = agentIdentityInstructions(plan, ref, unmarked(question), noSubtitles, prior)
				// Shot transcripts alone do not request spoken lines in a remake.
				if !wantsPersonDialogue(unmarked(question), plan) {
					instructions.Dialogue = ""
				}
				var err error
				prompt, err = instructions.PersonPrompt(true, MaxPlanPromptChars)
				if err != nil {
					return err.Error()
				}
				noSubtitles = false // Both versions already carry the optional caption line.
			} else {
				prompt = videoSourcePrompt(source, prompt, "", reference)
			}
		} else if face {
			// A storyboard may already start with our generated identity row.
			for strings.HasPrefix(prompt, binding+"\n") {
				prompt = strings.TrimPrefix(prompt, binding+"\n")
			}
			if strings.HasPrefix(prompt, legacyStorySubjectLead) {
				prompt = trimLegacyStoryBinding(prompt, ref.Faces)
			}
			if strings.HasPrefix(prompt, legacyStorySubjectLead) || len(renderedPortraits(prompt)) > 0 || containsFaceDirective(prompt) {
				return "这版文字分镜与当前主体替换要求冲突，请按选中的角色和人物图重新整理。"
			}
			prompt = binding + "\n" + prompt
		}
		if len([]rune(prompt)) > MaxPlanPromptChars {
			return "方案加入素材绑定后过长，请让我精简分镜后再生成。"
		}
		if noSubtitles {
			prompt = noSubtitlePrefix + "\n" + prompt
			if len([]rune(prompt)) > MaxPlanPromptChars {
				return "添加无字幕约束后方案过长，请让我精简内容后重新出方案。"
			}
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(body), &fields)
		fields["prompt"], _ = json.Marshal(prompt)
		syncDialoguePreview(fields, corrected)
		delete(fields, "editPrompt")
		delete(fields, "editNotes")
		if edit && face {
			compact, err := instructions.renderAgent(plan)
			if err != nil {
				return err.Error()
			}
			if compact == "" {
				return "有素材未能对应到具体用途，请说明各张图片或音频的用途后再生成。"
			}
			fields["editPrompt"] = Data(compact)
			fields["faceReplacement"] = Data(ref)
			// Older clients append shots to short prompts. Keep the timing in duration.
			if seconds := memoryTimeline(plan); seconds > 0 {
				fields["duration"] = Data(seconds)
			}
			fields["shots"] = Data([]string{})
		}
		delete(fields, "editMode") // only the server says a plan is in 编辑模式
		if reference {
			delete(fields, "editVideo")
		} else if edit {
			fields["editVideo"], _ = json.Marshal(plan.EditVideo)
			if AgentEditing(question) { // 编辑模式: the client submits a native edit (pages/agent/edit-mode)
				fields["editMode"] = json.RawMessage("true")
			}
		}
		updated, _ := json.Marshal(fields)
		header := reply[:b[0]]
		if timingNote != "" && !strings.Contains(header, timingNote) {
			header = strings.TrimSpace(strings.TrimSpace(header)+"\n\n"+timingNote) + "\n\n"
		}
		const warning = "这版保留原视频作参考，成片可能仍带有原人物的外观特征。"
		if face && strings.HasSuffix(strings.TrimSpace(header), warning) {
			header = strings.TrimSuffix(strings.TrimSpace(header), warning)
		}
		if edit && face && !AgentEditing(question) {
			header = strings.TrimSpace(header) + "\n\n" + warning + "\n\n"
		}
		return header + reply[b[0]:b[4]] + string(updated) + reply[b[5]:]
	}
	return reply
}

func reportedFaceMiss(question string) bool {
	for _, text := range []string{"脸没换", "脸没变", "脸没有换", "五官没变", "只换了衣服，还是原来的人"} {
		if strings.Contains(question, text) {
			return true
		}
	}
	return false
}

const legacyStorySubjectLead = legacySubjectPriority + "按对应人物图替换角色。" + FaceReplacementPriority + "【人脸参考】"
const storyFaceRule = "【人脸参考】各被替换角色每次出镜时的脸型、五官和面部轮廓均以对应人物图为准，侧脸和表情变化时保持一致。"

func facePlanBinding(plan facePlan, ref faceReplacement, have map[string]bool, retry bool) (string, string) {
	const missing = "这版方案还缺少明确的人脸参考。请给要替换的角色指定一张清晰正脸图，再让我按分镜重写。"
	if strings.TrimSpace(plan.Prompt) == "" || len(ref.Faces) == 0 {
		return "", missing
	}
	roles := map[string]bool{}
	owners := PortraitOwners{}
	var cast EditInstructions
	for _, face := range ref.Faces {
		role, image := strings.TrimSpace(face.Role), strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		if role == "" || strings.ContainsAny(role, "@\r\n") || len(videoMentions(role)) > 0 || roles[role] || !strings.HasPrefix(image, "图片") || !have[image] {
			return "", missing
		}
		roles[role] = true
		if err := owners.Bind(role, image); err != nil {
			return "", err.Error()
		}
		cast.AddPerson(role, image)
	}
	prefix := cast.subjectLine("", subjectPriority) + storyFaceRule
	switch ref.VideoMode {
	case "storyboard":
		if len(videoMentions(plan.Prompt+"\n"+shotText(plan))) > 0 {
			return "", "这版仍把原片列为生成素材，容易沿用原人物。请让我保留人物参考图，用文字分镜重写这一版。"
		}
	case "motion":
		if retry {
			return "", "上次复刻没换成功，这版仍带着原片，可能继续沿用原人物。请让我用人物参考图和文字分镜重写。确实要保留原视频作生成素材时，也可以单独告诉我。"
		}
	default:
		return "", "这版没有说清原片的用途。请让我用人物照片和文字分镜重写，或明确指定要保留作参考的视频。"
	}
	return prefix, ""
}

func shotText(plan facePlan) string {
	var text strings.Builder
	for _, shot := range plan.Shots {
		text.WriteString(shot.Time + "\n" + shot.Scene + "\n" + shot.Asset + "\n" + shot.Line + "\n")
	}
	return text.String()
}
