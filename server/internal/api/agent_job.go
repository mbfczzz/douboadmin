package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Jobs naming a project must name one of the caller's; chat in a project is
// always an Agent turn (its history comes from the project).
func (a *Server) checkSession(ctx context.Context, user string, in *core.JobInput) error {
	in.AgentTurn = nil
	if in.Part != 0 && (in.Kind != "video" || in.SessionID == "" || in.Part < 0 || in.Part > core.MaxFilmParts) {
		return fmt.Errorf("剧情段号无效，请从项目里的方案重新生成")
	}
	if in.About != "" && (in.Kind != "chat" || in.SessionID == "" || a.mixAsset(ctx, user, in.About, "video", "image") != nil) {
		return fmt.Errorf("这个作品已不可用，请重新选择")
	}
	if in.SessionID == "" {
		return nil
	}
	row, err := a.Store.Get(ctx, "agent_sessions", in.SessionID)
	var s core.AgentSession
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &s) != nil || s.Deleted {
		return fmt.Errorf("创作项目不存在或已删除")
	}
	if in.Kind == "chat" {
		// A stale client may still have an unsent file another device
		// replaced. Never give that file the new one's project number.
		for _, id := range in.Assets {
			if !slices.Contains(s.Assets, id) {
				return fmt.Errorf("项目素材已变更，请重新打开项目后再发送")
			}
		}
		in.Purpose = "agent"
		in.AgentTurn = &core.AgentTurn{Skills: a.activeAgentSkills(s.Skills)}
		a.directs(ctx, user, in)
	}
	if len(in.Revises) > 64 || in.Revises != "" && in.Kind != "chat" {
		return fmt.Errorf("要修改的消息无效")
	}
	return nil
}

// touchSession moves a project to the top of the list when it gets a job.
func (a *Server) touchSession(ctx context.Context, id string) {
	if id == "" {
		return
	}
	row, err := a.Store.Get(ctx, "agent_sessions", id)
	var s core.AgentSession
	if err != nil || json.Unmarshal(row.Data, &s) != nil {
		return
	}
	s.ActiveAt = time.Now().UTC()
	_, _ = a.Store.Put(ctx, "agent_sessions", core.Record{ID: row.ID, Owner: row.Owner, Data: core.Data(s)}, row.Version)
}
