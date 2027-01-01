package core

import (
	"encoding/json"
	"maps"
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
	Duration, Part, Film json.RawMessage // only ever read
	EditNotes            string          `json:"editNotes"`
	Kind                 string          `json:"kind"`
	Prompt               string          `json:"prompt"`
	EditVideo            string          `json:"editVideo"`
	FaceReplacement      json.RawMessage `json:"faceReplacement"`
	heard, recalled      string          // see last_draft.go
	request              string          // with what it says of the sound, which is told apart
	lines, asks          []string        // to be said, see plan_lines.go
	several              bool            // pictures in the message
	sound                soundPlan       // how it has the original's sound (source_sound.go)
	retold               bool            // see earlier_wishes.go
	alias                castAlias
	Shots                []planShot `json:"shots"`
}

type planShot struct {
	Time     string          `json:"time"`
	Scene    string          `json:"scene"`
	Asset    string          `json:"asset"`
	Line     string          `json:"line"`
	OnCamera json.RawMessage `json:"onCamera"`
}

// PrepareAgentVideoPlan binds a remake to its source and validates face
// replacements before the reply is saved and shown as a generation card.
func PrepareAgentVideoPlan(reply, question string, have map[string]bool, attached ...string) string {
	return (AgentMemory{}).PrepareVideoPlan(reply, question, have, attached...)
}

func (m AgentMemory) PrepareVideoPlan(reply, question string, have map[string]bool, attached ...string) (prepared string) {
	if m.now == nil {
		m = m.Hearing(unmarked(question))
	}
	reply, question = tightTold.ReplaceAllString(reply, ""), bothToo(wellQuoted(AsGiven(question)))
	var alias castAlias
	defer func() { prepared = alias.shown(prepared) }()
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
	hasVideo := anyVideo(have)
	question = personFirst(question, hasVideo)
	directions := scopeDirections(unmarked(question))
	needsBinding := retry || AgentFaceIntent(directions, hasVideo) || hasVideo && requestsIdentityChange(directions)
	remake := AgentRemakeEdit(question, hasVideo)
	selected := selectedSubjects(question)
	if film, part, _ := planFilm(reply); film != nil && part > 0 { // a part of a long drama is a new video: no original is changed
		hasVideo, retry, needsBinding, remake, selected = false, false, false, false, nil
	}
	reply = withoutHollowCast(reply, needsBinding)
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
				return "这版方案没写完整，需要重新出一版。"
			}
			return reply
		}
		plan.EditNotes = apiece(bothToo(wellQuoted(underHeads(plan.EditNotes))))
		if plan.Kind == "image" || plan.Kind == "图片" {
			if len(selected) > 0 {
				return "这版出成了图片，没有改你选的视频，需要重新出一版。"
			}
			return reply
		}
		if m.plannedScene(plan, unmarked(question)) {
			hasVideo, needsBinding, remake = false, false, false
		}
		if len(plan.FaceReplacement) == 0 && !retry && (needsBinding || hasVideo) {
			if cast := m.forgotten(&plan, unmarked(question), needsBinding, have); len(cast) > 0 {
				ref := faceReplacement{"motion", cast}
				if m.storyboardOnly(question) {
					ref.VideoMode = "storyboard"
				}
				plan.FaceReplacement = Data(ref)
			}
		}
		face := len(plan.FaceReplacement) > 0
		if !face && hasVideo && containsFaceDirective(plan.Prompt) {
			return "换人时会把整个人换成照片里的样子，不能只改脸。要换谁、用哪张照片？想保留发型或衣服也可以告诉我。"
		}
		if !face && (needsBinding || hasVideo && checkPortraitLists(currentAssignments(directions), nil) != "") {
			return "还差一步：要把视频里的谁换成哪张照片？比如「女主换成@图片1」。照片用清晰的正脸效果最好。"
		}
		// Even a plain video plan may have dropped the user's no-subtitle
		// request. Keep its prefix outside the source and face instructions.
		visual := plan.Prompt
		var cardNote string
		var corrected map[int]string
		aside := "" // of the original's sound, beside the plan (sound_row.go)
		if !face && !remake && plan.EditVideo == "" && len(selected) == 0 {
			visual, cardNote, corrected = m.spoken(plan, question)
		}
		if vids := videoMentions(visual); len(vids) == 1 { // clients switch 参考/编辑 at the start
			visual = sourceFirst(visual, vids[0])
		}
		full := agentSubtitleText(visual, m.withCaptions(unmarked(question)))
		if !face && !remake && plan.EditVideo == "" && full == plan.Prompt && cardNote == "" && len(corrected) == 0 {
			return reply
		}
		var ref faceReplacement
		if face {
			if json.Unmarshal(plan.FaceReplacement, &ref) != nil {
				return missingPortrait
			}
			if ref.VideoMode == "motion" && len(selected) == 0 {
				var issue string
				if ref.Faces, issue = m.castOf(&plan, ref.Faces, unmarked(question), have); issue != "" {
					return issue
				}
			}
		}
		told := m.nameCast(&plan, ref, unmarked(question), len(selected) > 0)
		alias = m.hideCast(&plan, ref, selected, &question, &told, &directions)
		plan.alias = alias
		for _, face := range ref.Faces {
			if err := checkPortraitScope(m.beyondLast(directions, ref.Faces, face), face.Role, len(ref.Faces)); err != nil {
				return err.Error()
			}
		}
		if issue := checkSelectedSubjects(selected, question, plan, ref, have); issue != "" {
			return issue
		}
		reference := remake && AgentReferenceRemake(question)
		edit := remake || plan.EditVideo != "" || ref.VideoMode == "motion"
		if edit && m.storyboardOnly(question) {
			return "你说了只用文字分镜，这版却还带着原视频，需要重写一版。"
		}
		binding := ""
		if face {
			if edit && ref.VideoMode == "storyboard" {
				return "这版写成了从头重拍，没有改你指定的原视频，需要重新出一版。"
			}
			plan.Prompt = m.withoutLastSwap(plan.Prompt, unmarked(question), ref.Faces)
			var issue string
			binding, issue = facePlanBinding(plan, ref, have, retry && !remake)
			if issue == "" {
				issue = m.checkCast(question, plan, ref)
			}
			if issue != "" {
				return issue
			}
		}
		prompt, noSubtitles := strings.CutPrefix(full, noSubtitlePrefix+"\n")
		var instructions EditInstructions
		if edit {
			if strings.TrimSpace(prompt) == "" {
				return "这版没写要改什么，需要重新出一版。"
			}
			source, issue := editVideoSource(plan, question, have, attached)
			if issue != "" {
				return issue
			}
			plan.EditVideo = "@" + source
			if binding != "" {
				m.noSounds = soundless(maps.Keys(have))
				plan.sound = m.soundPlan(&told, &plan)
				asked := m.turn(&plan, ref.Faces, told)
				instructions = agentIdentityInstructions(plan, ref, asked, noSubtitles, m.Active().Prompt)
				if aside = instructions.aside(); asksLines(aside) {
					return aside
				}
				for _, face := range ref.Faces {
					instructions.SetLook(face.Image, m.Looks[strings.TrimPrefix(strings.TrimSpace(face.Image), "@")])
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
				return "这版的分镜和要换的人对不上，需要重新出一版。"
			}
			prompt = binding + "\n" + prompt
		}
		if len([]rune(prompt)) > MaxPlanPromptChars {
			return planTooLong
		}
		if noSubtitles {
			prompt = noSubtitlePrefix + "\n" + prompt
			if len([]rune(prompt)) > MaxPlanPromptChars {
				return planTooLong
			}
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(body), &fields)
		fields["prompt"], _ = json.Marshal(prompt)
		syncDialoguePreview(fields, corrected, prompt)
		delete(fields, "editPrompt")
		delete(fields, "editNotes")
		if edit && face {
			compact, err := instructions.renderAgent(plan)
			if err != nil {
				return err.Error()
			}
			if compact == "" {
				return "有图片或音频没说清用在哪里。告诉我各自的用途，我再出一版。"
			}
			fields["editPrompt"] = Data(compact)
			if cardNote = m.unused(compact, unmarked(question)); aside != "" {
				cardNote = strings.TrimSpace(cardNote + "\n\n" + aside)
			}
			fields["faceReplacement"] = Data(ref)
			// Older clients append shots to short prompts. Keep the timing in duration.
			if seconds := memoryTimeline(plan); seconds > 0 {
				fields["duration"] = Data(seconds)
			}
			fields["shots"] = Data([]string{})
		}
		delete(fields, "editMode") // only the server says a plan is in 编辑模式, or made for 复刻模式
		delete(fields, "recast")
		delete(fields, "prefer")
		if reference {
			delete(fields, "editVideo")
		} else if edit {
			fields["editVideo"], _ = json.Marshal(plan.EditVideo)
			if AgentEditing(question) { // 编辑模式: the client submits a native edit (pages/agent/edit-mode)
				fields["editMode"] = json.RawMessage("true")
				way, issue := m.recastField(question, plan.EditVideo, prompt, string(fields["editPrompt"]))
				if issue != "" {
					return issue
				}
				if way != "" { // 复刻模式: the card opens on such a model (agent_recast.go)
					fields["recast"] = Data(way)
				}
			}
		}
		updated, _ := json.Marshal(fields)
		header := reply[:b[0]]
		if cardNote != "" && !strings.Contains(header, cardNote) {
			header = strings.TrimSpace(strings.TrimSpace(header)+"\n\n"+cardNote) + "\n\n"
		}
		const warning = "这版保留原视频作参考，成片可能仍带有原人物的外观特征。"
		header = traceTold.ReplaceAllString(header, "") // in the model's words too ("这版保留 @视频1 作参考，…")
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
