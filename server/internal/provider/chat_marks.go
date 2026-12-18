package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
)

// markedPlan checks the project's edit and face bindings before the reply is saved.
func markedPlan(ctx context.Context, s store.Store, j core.Job, reply string) string {
	reply = core.RepairPlan(reply) // a plan the model broke (straight quotes …) still makes a card
	if j.Input.SessionID == "" {
		return reply
	}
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
	var attached []string
	for _, id := range j.Input.Assets {
		if name := names[id]; strings.HasPrefix(name, materialWords["video"]) {
			attached = append(attached, name)
		}
	}
	pinned, _ := core.TurnSkill(core.AgentPinned(session.ForTurn(j.Input)), j.Input.Prompt)
	editors, editable := turnEdit(j)
	var memory core.AgentMemory
	if len(editors) > 0 || strings.Contains(reply, "```") {
		memory = projectMemory(ctx, s, j, names)
	}
	question := memory.EditTurn(memory.VideoQuestion(pinned, j.Input.Prompt), j.Input.Prompt, editors, editable, videosIn(have))
	retry := memory.FaceRetryAdvice(j.Input.Prompt, editors, editable, videosIn(have))
	reply = core.MarkMaterials(reply, have)
	current := core.SingleTurnPicture(j.Input, names)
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
	if !strings.Contains(reply, "```") || core.AgentTextOnly(question) {
		reply = core.PrepareAgentVideoPlan(reply, question, have, attached...)
		if retry {
			return faceRetryTip(reply)
		}
		if memory.EditAdvice(j.Input.Prompt, editors, editable, videosIn(have)) || core.AgentEditing(question) {
			return recommendEdit(reply, editors)
		}
		return reply
	}
	reply = memory.RestorePlan(reply, j.Input, question)
	reply = core.PrepareAgentVideoPlan(reply, question, have, attached...)
	reply = memory.CheckPlanSources(reply, j.Input, have, current)
	if retry {
		return faceRetryTip(reply)
	}
	if core.AgentEditing(question) && strings.Contains(reply, `"editMode":true`) {
		return recommendEdit(reply, editors)
	}
	return reply
}

func faceRetryTip(reply string) string {
	if strings.TrimSpace(reply) == "" || strings.Contains(planBlock.ReplaceAllString(reply, ""), "编辑模式") {
		return reply
	}
	const tip = "可以引用原视频和清晰的正脸照，在方案卡选择「编辑模式」重试。确认人物和图片一一对应后，再点「确认生成」。"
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
	if t := j.Input.AgentTurn; t != nil {
		return t.Editors, t.EditVideos
	}
	return nil, nil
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

// The model may return a plan alone. Keep the recommendation outside its
// JSON so it never becomes part of the generation prompt.
func recommendEdit(reply string, editors []string) string {
	if len(editors) == 0 || strings.TrimSpace(reply) == "" || strings.Contains(planBlock.ReplaceAllString(reply, ""), "编辑模式") {
		return reply
	}
	return "建议使用编辑模式，可选模型有" + strings.Join(editors, "、") + "。具体可用模型以确认生成时为准。\n\n" + reply
}
