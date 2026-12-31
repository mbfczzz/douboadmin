package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"slices"
	"strings"
)

// A picture is shown to the chat model with the message that brings it. One that
// speaks of a picture and brings none ("我刚发的图你没看吧") is of the last sent,
// unless it says which ("用我发的图1"): the model, seeing none or only a frame of
// the film, talked of that instead.

// picturesAgain adds those pictures to such a turn.
func picturesAgain(ctx context.Context, s store.Store, j core.Job, sees bool) core.Job {
	t := j.Input.AgentTurn
	if !sees || t == nil || t.Again != nil || j.Input.SessionID == "" || len(j.Input.Assets) > 0 || !core.AsksOfPicture(j.Input.Prompt) {
		return j
	}
	shown, only := lastPictures(ctx, s, j), false
	if names, places := core.PicturesCalled(j.Input.Prompt); len(names) > 0 {
		if called := calledPictures(ctx, s, j, shown, names, places); len(called) > 0 {
			shown = called
		}
	} else if all := allPictures(ctx, s, j); len(all) > 0 && core.MeansFirstPicture(j.Input.Prompt) {
		shown = all[:1]
	} else {
		only = core.MeansLastPicture(j.Input.Prompt) || !slices.ContainsFunc(all, func(id string) bool { return !slices.Contains(shown, id) })
	}
	if len(shown) > 0 {
		turn := *t
		turn.Again, turn.OnlyAgain = shown[:min(len(shown), 4)], only
		j.Input.AgentTurn = &turn
	}
	return j
}

// allPictures are those of the project, the first one first.
func allPictures(ctx context.Context, s store.Store, j core.Job) (all []string) {
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return nil
	}
	for _, id := range session.Assets {
		if row, err := s.Get(ctx, "assets", id); err == nil && row.Owner == j.UserID && pictureRow(row) {
			all = append(all, id)
		}
	}
	return all
}

// lastPictures is what the last message that brought any did.
func lastPictures(ctx context.Context, s store.Store, j core.Job) (sent []string) {
	for _, before := range latestJobs(ctx, s, j, 20) {
		if before.Input.Kind != "chat" {
			continue
		}
		for _, id := range before.Input.Assets {
			if row, err := s.Get(ctx, "assets", id); err == nil && row.Owner == j.UserID && pictureRow(row) {
				sent = append(sent, id)
			}
		}
		if len(sent) > 0 {
			return sent
		}
	}
	return nil
}

// calledPictures are those a message calls by number. 第二张 may be the project's second or
// that of the last ones sent: the model is shown both, and reads which is meant.
func calledPictures(ctx context.Context, s store.Store, j core.Job, last, names []string, places []int) (called []string) {
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return nil
	}
	files := projectMaterials(ctx, s, j, session.AgentSession).names
	for _, name := range names {
		for _, id := range session.Assets {
			if files[id] == name && !slices.Contains(called, id) {
				called = append(called, id)
			}
		}
	}
	for _, n := range places {
		if len(last) > 1 && n <= len(last) && !slices.Contains(called, last[n-1]) {
			called = append(called, last[n-1])
		}
	}
	return called
}

func pictureRow(row core.Record) bool {
	var v struct{ Type string }
	return json.Unmarshal(row.Data, &v) == nil && strings.HasPrefix(v.Type, "image/")
}

func withAgain(j core.Job) core.Job {
	if t := j.Input.AgentTurn; t != nil && len(t.Again) > 0 {
		j.Input.Assets = slices.Clone(j.Input.Assets)
		for _, id := range t.Again {
			if !slices.Contains(j.Input.Assets, id) {
				j.Input.Assets = append(j.Input.Assets, id)
			}
		}
	}
	return j
}

// notSentNow tells which of the pictures the user did not send with this message.
func notSentNow(j core.Job, name func(id string) string) (note string) {
	t := j.Input.AgentTurn
	if t == nil {
		return ""
	}
	if s := t.Step; s != nil && s.Seen && s.Picture != "" {
		note += "（" + name(s.Picture) + "是上一段成片里的画面，不是用户发的图）"
	}
	var again []string
	for _, id := range t.Again {
		again = append(again, name(id))
	}
	if len(again) > 0 {
		meant := ""
		if t.OnlyAgain {
			meant = "，他这次说的就是它"
		}
		note += "（" + strings.Join(again, "、") + "是用户前面发的图" + meant + "，已重新附上：照着图回答，不说没收到）"
	}
	return note
}
