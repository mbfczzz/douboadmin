package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"log/slog"
	"runtime/debug"
	"strings"
)

// markedPlan checks the project's edit and face bindings before the reply is saved.
func markedPlan(ctx context.Context, s store.Store, j core.Job, reply string) string {
	return finishAgentPlan(ctx, s, j, reply, nil)
}

func finishAgentPlan(ctx context.Context, s store.Store, j core.Job, reply string, ask reviewCall) (answer string) {
	defer func() { // a fault in what follows costs nobody the answer
		if e := recover(); e != nil {
			slog.Error("reply check panic", "task", j.ID, "error", e, "stack", string(debug.Stack()))
			answer = reply
		}
	}()
	if j.Input.SessionID != "" {
		reply = honestAudio(reply)
	}
	plain, card := turnShows(j)
	reply = core.WithoutTimes(core.OnePlan(core.RepairPlan(core.FencedPlan(reply)))) // a plan the model broke (straight quotes …) still makes a card
	if j.Input.SessionID != "" && filmStep(j) == nil && !postOnly(j) {
		reply = core.PlanCard(reply, j.Input.Prompt) // …and so does one it only wrote out
	}
	if !plain && filmStep(j) == nil {
		reply = core.FirstClip(reply)
	}
	reply = core.HonestNext(core.MissesPlan(reply), card)
	if j.Input.SessionID == "" {
		return core.Written(j.Input, reply)
	}
	j = knownVideo(ctx, s, j)
	if t := j.Input.AgentTurn; t != nil {
		reply = core.PutVideoRight(reply, t.Meant) // the model took another video than the one meant
	}
	if core.HasPostPlan(reply) {
		return postAnswer(ctx, s, j, reply)
	}
	// What the user reads beside it is added last: when each shot runs, and
	// the rows for its light, colours and camera work (core.WithTimes).
	plan := core.FoldShots(checkedPlan(ctx, s, j, reply, ask))
	told := core.SayRest(core.WithTimes(core.SpokenClock(plan), func(size int) int {
		return promptRoom(planModels(ctx, s, "video"), "video", size)
	}))
	told = core.SpeechAdvice(core.ExplainCard(told))
	told = core.SayResolution(told, j.Input.Prompt, func() []core.Model { return videoModels(ctx, s) })
	return saidInstead(j, reelOf(j).Say(told))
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
		note += "\n\n（这条消息附带的素材依次是：" + strings.Join(list, "、") + "）" + notSentNow(j, func(id string) string { return names[id] })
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

// turnShows: the turn is of an older mini-program, which shows a reply as it
// is (plain), or of one with the newest plan card (card).
func turnShows(j core.Job) (plain, card bool) {
	t := j.Input.AgentTurn
	return t != nil && t.Plain, t != nil && t.Card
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

// keepsSound: the server that took the turn cannot send a video without its
// sound.
func keepsSound(j core.Job) bool { return j.Input.AgentTurn != nil && j.Input.AgentTurn.KeepsSound }

// turnQuestion is what a turn asks, marked when an original is to be edited,
// and how many it may be about: a part of a long drama is a new video, a
// cover a picture, and 后期 edits none by generating it again.
func turnQuestion(j core.Job, memory core.AgentMemory, pinned []string, videos int, attached ...string) (string, int) {
	if filmStep(j) != nil || postOnly(j) || coverOf(j) != nil {
		return j.Input.Prompt, 0
	}
	if memory.Videos = attached; memory.NewScene(j.Input.Prompt) || core.AddedRole(j.Input.Prompt) != "" && !core.AgentRemakeEdit(j.Input.Prompt, videos > 0) {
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
