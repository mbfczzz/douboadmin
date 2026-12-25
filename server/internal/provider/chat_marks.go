package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"regexp"
	"slices"
	"strings"
)

// markedPlan checks the project's edit and face bindings before the reply is saved.
func markedPlan(ctx context.Context, s store.Store, j core.Job, reply string) string {
	return finishAgentPlan(ctx, s, j, reply, nil)
}

func finishAgentPlan(ctx context.Context, s store.Store, j core.Job, reply string, ask reviewCall) string {
	reply = core.HonestNext(core.RepairPlan(reply)) // a plan the model broke (straight quotes …) still makes a card
	if j.Input.SessionID == "" {
		return reply
	}
	if core.HasPostPlan(reply) {
		return postAnswer(ctx, s, j, reply)
	}
	return reelOf(j).Say(checkedPlan(ctx, s, j, core.OnePlan(reply), ask))
}

func checkedPlan(ctx context.Context, s store.Store, j core.Job, reply string, ask reviewCall) string {
	j = filmAnswer(ctx, s, j, reply)
	const unavailable = "项目素材暂时无法核对，请刷新项目后重试。"
	session, err := loadSession(ctx, s, j)
	if err != nil {
		if planBlock.MatchString(reply) {
			return unavailable
		}
		return reply
	}
	files := projectMaterials(ctx, s, j, session.AgentSession)
	if !files.complete(session.AgentSession, j.Input) && planBlock.MatchString(reply) {
		return unavailable
	}
	names := files.names
	have := map[string]bool{}
	for _, name := range names {
		have[name] = true
	}
	attached := core.TurnFiles(j.Input, names, materialWords["video"])
	pinned, _ := core.TurnSkill(core.AgentPinned(session.ForTurn(j.Input)), j.Input.Prompt)
	editors, editable := turnEdit(j)
	var memory core.AgentMemory
	if len(editors) > 0 || strings.Contains(reply, "```") {
		memory = projectMemory(ctx, s, j, names).Answered(reply)
	}
	question, _ := turnQuestion(j, memory, pinned, videosIn(have), attached...)
	retry := memory.FaceRetryTip(j.Input.Prompt, editors, editable, videosIn(have))
	reply = core.MarkMaterials(reply, have)
	validation := j.Input
	validation.Prompt = core.MaterialQuestion(j.Input, names)
	current := memory.TurnPicture(j.Input, names)
	if current != "" && !core.AgentTextOnly(question) {
		reply = core.RepairSharedPicture(reply, current, false)
		// If roles differ, never silently substitute the new picture for a
		// different subject, or expose an unrequested old picture to generation.
		for _, name := range core.AgentReferencedNames("", reply) {
			if strings.HasPrefix(name, "图片") && name != current {
				return "这次只附带了" + current + "，方案中还出现了" + name + "。为避免用错图，请确认只用本次图片，或说明两张图各自的用途。"
			}
		}
	}
	var draft string
	var seen map[string]pictureNote // what the pictures were seen to be
	if strings.Contains(reply, "```") {
		seen = seenPictures(ctx, s, j.UserID, names)
		memory.Looks, memory.Pictures = personLooks(seen), core.TurnFiles(j.Input, names, materialWords["image"])
	}
	reviewedScope := false
	advice := memory.EditAdvice(j.Input.Prompt, editors, editable, videosIn(have))
	if !strings.Contains(reply, "```") || core.AgentTextOnly(question) {
		reply = memory.PrepareVideoPlan(reply, question, have, attached...)
	} else {
		if filmStep(j) != nil {
			draft = memory.BindFilm(reply, j.Input, have)
		} else {
			draft = memory.RestorePlan(reply, j.Input, question)
		}
		reply = memory.PrepareVideoPlan(draft, question, have, attached...)
		reply = memory.CheckPlanSources(reply, validation, have, current, files.pictureKeys...)
	}
	if planBlock.MatchString(reply) {
		said := validation.Prompt + "\n" + memory.Heard() // now or earlier, of what a picture is for
		if issue := pictureMisuse(reply, said, seen); issue != "" {
			return issue
		}
		if draft != "" && ask != nil {
			change, scope, issue := reviewAgentPlan(ctx, s, j, memory, reply, files, seen, ask)
			if issue != "" {
				return issue
			}
			if scope != "" { // rebuild BOTH modes through the original binding logic
				change = memory.PrepareVideoPlan(draft, question+"，"+scope, have, attached...)
			}
			if planBlock.MatchString(change) && memory.CheckPlanSources(change, validation, have, current, files.pictureKeys...) == change &&
				pictureMisuse(change, said, seen) == "" {
				reply = change
				reviewedScope = scope != ""
			}
		}
	}
	if draft != "" {
		advice = core.AgentEditing(question) && strings.Contains(reply, `"editMode":true`)
		if planBlock.MatchString(reply) && (!advice || core.SkipModeAdvice(j.Input.Prompt)) {
			reply = cleanModeIntro(reply)
		}
	}
	if core.SkipModeAdvice(j.Input.Prompt) || retry == "" && !advice {
		return reply
	}
	source := memory.AdviceOriginal(j.Input.Prompt, reply, len(files.seconds))
	if source == "" || !slices.Contains(editable, source) {
		return reply
	}
	prefer := memory.PreferReference(j.Input.Prompt) && !reviewedScope
	if retry == core.RetryReference || retry == "" && prefer {
		if !canReferencePerson(videoModels(ctx, s), files.seconds, source) {
			if retry != "" {
				if cleaned := cleanModeIntro(reply); cleaned != "" {
					return cleaned
				}
				return "当前未确认有匹配的参考模型。可以先核对人物与参考图的对应关系，或补充清晰的正脸照。"
			}
			return recommendMode(reply, editors, false, recastTip(j, reply))
		}
	}
	if retry != "" {
		return faceRetryTip(reply, retry)
	}
	return recommendMode(reply, editors, prefer, recastTip(j, reply))
}

func faceRetryTip(reply, tip string) string {
	original := reply
	reply = cleanModeIntro(reply)
	mode := "编辑模式"
	if tip == core.RetryReference {
		mode = "参考模式"
	}
	if strings.TrimSpace(original) == "" {
		return original
	}
	if strings.Contains(planBlock.ReplaceAllString(reply, ""), mode) {
		return reply
	}
	if planBlock.MatchString(reply) {
		return tip + "\n\n" + reply
	}
	return strings.TrimSpace(reply) + "\n\n" + tip
}

// nameAttachments tells a relay chat model the project names of what this
// message carries (it sees the pictures, not their names; plans must say
// @图片3 for the project's third picture, not count from this message).
func nameAttachments(ctx context.Context, s store.Store, j core.Job, body map[string]any) {
	if j.Input.SessionID == "" || len(j.Input.Assets) == 0 {
		return
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return
	}
	names := projectMaterials(ctx, s, j, session.AgentSession).names
	list, sounds := []string{}, []string{} // what it sees, and audio (named only)
	for _, id := range j.Input.Assets {
		if n := names[id]; strings.HasPrefix(n, materialWords["audio"]) {
			sounds = append(sounds, n)
		} else if n != "" {
			list = append(list, n)
		}
	}
	messages, _ := body["messages"].([]any)
	if len(list)+len(sounds) == 0 || len(messages) == 0 {
		return
	}
	note := ""
	if len(list) > 0 {
		note += "\n\n（这条消息附带的素材依次是：" + strings.Join(list, "、") + "）"
	}
	if len(sounds) > 0 { // as direct chat says it
		note += "\n\n（这条消息附带的音频：" + strings.Join(sounds, "、") + "；你听不到内容，方案里按名字引用）"
	}
	message, _ := messages[len(messages)-1].(map[string]any)
	switch content := message["content"].(type) {
	case string:
		message["content"] = content + note
	case []any:
		for _, part := range content {
			if text, ok := part.(map[string]any); ok && text["type"] == "text" {
				words, _ := text["text"].(string)
				text["text"] = words + note
				return
			}
		}
	}
}

// turnEdit: the models able to edit this project's videos (编辑模式) and
// those videos' project names, decided when the turn was sent; none for an
// older client.
func turnEdit(j core.Job) (editors, videos []string) {
	if t := j.Input.AgentTurn; t != nil && t.Step == nil && !postOnly(j) && coverOf(j) == nil {
		return t.Editors, t.EditVideos
	}
	return nil, nil
}

// turnRecasts: the 原片复刻 models there are, with or without a video of the
// project for them (core/agent_recast.go).
func turnRecasts(j core.Job) []core.RecastModel {
	if t := j.Input.AgentTurn; t != nil && t.Step == nil && !postOnly(j) && coverOf(j) == nil {
		return t.Recasts
	}
	return nil
}

// recastTip leads a reply whose plan was made for 复刻模式 (core.RecastTip).
func recastTip(j core.Job, reply string) string {
	if models := turnRecasts(j); len(models) > 0 {
		return core.RecastTip(reply, models, j.Input.AgentTurn.RecastOwn)
	}
	return ""
}

// turnQuestion is what a turn asks, marked when an original is to be edited,
// and how many it may be about: a part of a long drama is a new video, a
// cover a picture, and 后期 edits none by generating it again.
func turnQuestion(j core.Job, memory core.AgentMemory, pinned []string, videos int, attached ...string) (string, int) {
	if filmStep(j) != nil || postOnly(j) || coverOf(j) != nil {
		return j.Input.Prompt, 0
	}
	editors, editable := turnEdit(j)
	return memory.EditTurn(memory.VideoQuestion(pinned, j.Input.Prompt), j.Input.Prompt, editors, editable, videos, attached...), videos
}

func videosIn(have map[string]bool) int {
	n := 0
	for name := range have {
		if strings.HasPrefix(name, materialWords["video"]) {
			n++
		}
	}
	return n
}

// Replace only a leading mode recommendation, never quoted dialogue or JSON.
var modeIntro = regexp.MustCompile(`^\s*(?:这次|本次|本轮|这版|我)?(?:建议|推荐|优先|采用|使用|选择)(?:优先)?(?:使用|用|选择|采用)?[「“]?(?:编辑|参考)模式[」”]?(?:，可选模型有[^。\n]*)?[。！\n]`)

func cleanModeIntro(reply string) string {
	return strings.TrimSpace(modeIntro.ReplaceAllString(reply, ""))
}

// The model may return a plan alone. Keep the recommendation outside its
// JSON so it never becomes part of the generation prompt.
func recommendMode(reply string, editors []string, preferRef bool, recast string) string {
	if len(editors) == 0 || strings.TrimSpace(reply) == "" {
		return reply
	}
	reply = cleanModeIntro(reply)
	prose := planBlock.ReplaceAllString(reply, "")
	if preferRef {
		if strings.Contains(prose, "参考模式") {
			return reply
		}
		return core.ReferenceTip + "\n\n" + reply
	}
	tip, said := core.EditTip, "编辑模式"
	if recast != "" { // made for 复刻模式: where to confirm it, and how long it takes
		tip, said = recast, "已按复刻模式出方案"
	}
	if strings.Contains(prose, said) {
		return reply
	}
	return tip + "\n\n" + reply
}
