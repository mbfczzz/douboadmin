package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// remakeNoteLimit bounds the request kept with a 一键复刻 from the Agent.
const remakeNoteLimit = 1000

// remakeOrigin checks the Agent project a 一键复刻 began in (the caller's,
// not deleted) and keeps it with the request; none when there is no project.
var originLabel = regexp.MustCompile(`^(图片|视频|音频)\d{1,3}$`)

func (a *Server) remakeOrigin(ctx context.Context, user, project, note string, refs map[string]string) (*core.RemakeOrigin, error) {
	project, note = strings.TrimSpace(project), strings.TrimSpace(note)
	if project == "" {
		return nil, nil
	}
	row, err := a.Store.Get(ctx, "agent_sessions", project)
	var s core.AgentSession
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &s) != nil || s.Deleted {
		return nil, errors.New("创作项目不存在或已删除")
	}
	if len([]rune(note)) > remakeNoteLimit {
		note = string([]rune(note)[:remakeNoteLimit])
	}
	kept := map[string]string{}
	for label, id := range refs {
		if len(kept) < 30 && originLabel.MatchString(label) && id != "" && len(id) <= 64 {
			kept[label] = id
		}
	}
	if len(kept) == 0 {
		kept = nil
	}
	return &core.RemakeOrigin{Project: project, Note: note, Refs: kept}, nil
}
