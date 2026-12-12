package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/wechat"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Agent 创作项目: a skill, its materials, and the jobs carrying its id. The
// conversation is GET /api/jobs?session=id (chat turns and generations).

func (a *Server) agentSkills(w http.ResponseWriter, r *http.Request) {
	if clientCapability(r, capabilityAgentSkills) {
		all := []core.AgentSkill{}
		for _, s := range core.AgentSkillsByCategory() {
			if !a.Hot.Ready() { // 抖音 data off: no account to read, a video is uploaded instead of a link
				if s.ID == "douyin" {
					continue
				}
				s = core.AgentSkillUploaded(s)
			}
			all = append(all, s)
		}
		reply(w, 200, a.withSoundSkills(r, a.withSubtitleSkill(r, all)))
		return
	}
	// Older mini-programs: the four they know, as they knew them (their own
	// follow-ups from the plan, no examples).
	known := []core.AgentSkill{}
	for _, s := range core.AgentSkills {
		if s.Legacy {
			s.Examples, s.FollowUps = nil, nil
			known = append(known, s)
		}
	}
	reply(w, 200, known)
}

func (a *Server) agentSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := store.AllRecords(r.Context(), a.Store, "agent_sessions", identity(r).ID)
	if err != nil {
		dbError(w, err)
		return
	}
	type item struct {
		ID      string            `json:"id"`
		Version int64             `json:"version"`
		Data    core.AgentSession `json:"data"`
	}
	out := []item{}
	for _, row := range rows {
		var s core.AgentSession
		if json.Unmarshal(row.Data, &s) == nil && !s.Deleted {
			s = a.sessionView(r, s)
			out = append(out, item{row.ID, row.Version, s})
		}
	}
	slices.SortFunc(out, func(x, y item) int { return y.Data.ActiveAt.Compare(x.Data.ActiveAt) })
	if len(out) > 50 {
		out = out[:50]
	}
	reply(w, 200, out)
}

func (a *Server) createAgentSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Skill string `json:"skill"`
		Title string `json:"title"`
	}
	if !decode(w, r, &in) {
		return
	}
	skill, ok := core.AgentSkillByID(in.Skill)
	if !ok {
		fail(w, 400, "请选择创作类型")
		return
	}
	title := strings.TrimSpace(in.Title)
	if a.textRisky(r, wechat.SceneForum, title) {
		fail(w, 400, unsafeText)
		return
	}
	if title == "" {
		title = skill.Name
	}
	// Skill stays one an older mini-program knows (it reads only that).
	s := core.AgentSession{Title: clip(title, 30), Skill: skill.ID, Assets: []string{}, ActiveAt: time.Now().UTC()}
	if !skill.Legacy {
		s.Skill = "general"
	}
	// Pinned only for a mini-program that knows pinning (an older one's works as before).
	if clientCapability(r, capabilityAgentSkills) {
		s.Skills = core.AgentPinned(core.AgentSession{Skill: skill.ID})
	}
	row, err := a.Store.Put(r.Context(), "agent_sessions", core.Record{ID: core.NewID(), Owner: identity(r).ID, Data: core.Data(s)}, 0)
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 201, row)
}

// A project with its materials signed for thumbnails.
func (a *Server) agentSession(w http.ResponseWriter, r *http.Request) {
	row, s, ok := a.ownSession(w, r)
	if !ok {
		return
	}
	s = a.sessionView(r, s)
	assets := []core.Record{}
	for _, id := range s.Assets {
		if asset, err := a.Store.Get(r.Context(), "assets", id); err == nil && asset.Owner == row.Owner {
			var v struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(asset.Data, &v) == nil && strings.HasPrefix(v.Type, "audio/") && !clientCapability(r, capabilityAgentAudio) {
				fail(w, 409, agentAudioUpdate)
				return
			}
			if asset, err = a.signedAsset(r.Context(), asset); err == nil {
				assets = append(assets, asset)
			}
		}
	}
	// Both client generations derive reference numbers from array order.
	if len(assets) != len(s.Assets) {
		fail(w, 503, "项目素材未能完整读取，已保留原有记录，请稍后重试")
		return
	}
	reply(w, 200, map[string]any{"id": row.ID, "version": row.Version, "data": s, "assets": assets})
}

// Rename, replace the materials, or delete (data.deleted) with a version check.
func (a *Server) updateAgentSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int64     `json:"version"`
		Title   *string   `json:"title"`
		Skills  *[]string `json:"skills"` // the skills pinned (replacing the list)
		Assets  *[]string `json:"assets"`
		Deleted bool      `json:"deleted"`
	}
	if !decode(w, r, &in) {
		return
	}
	row, s, ok := a.ownSession(w, r)
	if !ok {
		return
	}
	if in.Title != nil {
		if s.Title = clip(strings.TrimSpace(*in.Title), 30); s.Title == "" {
			fail(w, 400, "请输入项目名称")
			return
		}
		if a.textRisky(r, wechat.SceneForum, s.Title) {
			fail(w, 400, unsafeText)
			return
		}
	}
	if in.Skills != nil {
		pinned, err := a.agentPinned(*in.Skills)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		s.Skills = pinned
	}
	if in.Assets != nil {
		audio, err := a.sessionAssets(r.Context(), row.Owner, *in.Assets)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if audio && !clientCapability(r, capabilityAgentAudio) {
			fail(w, 409, agentAudioUpdate)
			return
		}
		if err := a.keepsSent(r.Context(), row.Owner, row.ID, s.Assets, *in.Assets); errors.Is(err, errSentMaterials) {
			fail(w, 400, err.Error()) // not 409: the page must not retry with the same list
			return
		} else if err != nil {
			dbError(w, err)
			return
		}
		s.Assets = *in.Assets
	}
	s.Deleted = in.Deleted
	s.ActiveAt = time.Now().UTC()
	out, err := a.Store.Put(r.Context(), "agent_sessions", core.Record{ID: row.ID, Owner: row.Owner, Data: core.Data(s)}, in.Version)
	if err != nil {
		dbError(w, err)
		return
	}
	if s.Skills != nil {
		s = a.sessionView(r, s)
		out.Data = core.Data(s)
	}
	reply(w, 200, out)
}

func (a *Server) ownSession(w http.ResponseWriter, r *http.Request) (core.Record, core.AgentSession, bool) {
	var s core.AgentSession
	row, err := a.Store.Get(r.Context(), "agent_sessions", r.PathValue("id"))
	if err == nil && (row.Owner != identity(r).ID || json.Unmarshal(row.Data, &s) != nil || s.Deleted) {
		err = core.ErrNotFound
	}
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			fail(w, 404, "创作项目不存在或已删除")
		} else {
			dbError(w, err)
		}
		return row, s, false
	}
	return row, s, true
}

// sessionAssets checks a project's materials (pictures, videos and audio
// the user owns, none twice); audio: whether there is any.
func (a *Server) sessionAssets(ctx context.Context, user string, ids []string) (audio bool, err error) {
	if len(ids) > core.MaxAgentAssets {
		return false, fmt.Errorf("每个项目最多 %d 个素材", core.MaxAgentAssets)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		row, err := a.Store.Get(ctx, "assets", id)
		var v struct {
			Type string `json:"type"`
		}
		if err != nil || row.Owner != user || seen[id] || json.Unmarshal(row.Data, &v) != nil {
			return false, fmt.Errorf("素材不可用")
		}
		switch strings.Split(v.Type, "/")[0] {
		case "image", "video":
		case "audio":
			audio = true
		default:
			return false, fmt.Errorf("项目素材只支持图片、视频和音频")
		}
		seen[id] = true
	}
	return audio, nil
}

// Jobs naming a project must name one of the caller's; chat in a project is
// always an Agent turn (its history comes from the project).
func (a *Server) checkSession(ctx context.Context, user string, in *core.JobInput) error {
	in.AgentTurn = nil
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

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
