package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// attachMade gives a message the picture or the video made in this project
// that it speaks of ("让它动起来", "把刚才那条视频里的女主换成图片1"), or that
// the user tapped: it joins the project's materials and the message, as if
// it had been saved and sent again. The price is the one already shown.
func (a *Server) attachMade(ctx context.Context, user string, in *core.JobInput) {
	use, tapped := core.UsesMade(in.Prompt), a.assetKind(ctx, user, in.About)
	if use.Picture == 0 && use.Video == 0 && tapped != "image" {
		return
	}
	_, session, err := a.projectOf(ctx, user, in.SessionID)
	if err != nil {
		return
	}
	kinds := map[string]string{}
	for _, id := range session.Assets {
		kinds[id] = a.assetKind(ctx, user, id)
	}
	has := func(kind string) bool {
		return slices.ContainsFunc(in.Assets, func(id string) bool { return kinds[id] == kind })
	}
	if has("image") && use.Picture != 0 {
		use.Picture = use.Picture.Named()
	}
	if has("video") {
		use.Video = 0
	}
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Session: in.SessionID, Deleted: "active", Page: 1, Size: 40})
	if err != nil {
		return
	}
	picture, video, set := use.Of(page.Items, kinds)
	switch tapped {
	case "image":
		picture, set = in.About, 1
	case "video":
		if use.Video != 0 {
			video = in.About
		}
	}
	notes := []string{}
	if name := a.joinMade(ctx, user, in, picture, "image"); name != "" {
		note := "用户说的图就是这个项目里刚做好的 @" + name
		if set > 1 {
			note += "（一次出了 " + strconv.Itoa(set) + " 张，这是第 " + strconv.Itoa(min(max(use.Nth, 1), set)) + " 张；正文提一句用的是哪张，想换说「第几张」）"
		}
		notes = append(notes, note)
	}
	if name := a.joinMade(ctx, user, in, video, "video"); name != "" {
		notes = append(notes, "用户说的视频就是这个项目里刚生成好的 @"+name)
	}
	if len(notes) > 0 {
		in.AgentTurn.Made = strings.Join(notes, "；") + "。系统已自动加进项目素材，不用让用户上传。"
	}
}

// joinMade adds a work to the project's materials, and to the message where
// its chat model can take it; its name there, "" when it cannot be used.
func (a *Server) joinMade(ctx context.Context, user string, in *core.JobInput, id, kind string) string {
	if id == "" || a.assetKind(ctx, user, id) != kind || !a.takesReference(ctx, kind) {
		return ""
	}
	for range 4 {
		row, session, err := a.projectOf(ctx, user, in.SessionID)
		if err != nil {
			return ""
		}
		if slices.Contains(session.Assets, id) {
			// The two actors are referenced by the generation plan. Naming
			// their video is enough here, without a new video analysis or
			// treating it as a new upload that resets the dialogue clock.
			if kind == "video" && core.KeepsPair(in.Prompt) {
				return a.materialName(ctx, user, session.Assets, id, kind)
			}
			if m, err := a.model(ctx, in.Model); err == nil && !slices.Contains(in.Assets, id) {
				_, _, direct := core.DirectChat(m.Key)
				if slices.Contains(m.ReferenceTypes, kind) || kind == "video" && direct {
					in.Assets = append(slices.Clone(in.Assets), id)
				}
			}
			return a.materialName(ctx, user, session.Assets, id, kind)
		}
		if len(session.Assets) >= core.MaxAgentAssets {
			return ""
		}
		session.Assets = append(session.Assets, id)
		row.Data = core.Data(session)
		if _, err = a.Store.Put(ctx, "agent_sessions", row, row.Version); err != nil && !errors.Is(err, core.ErrConflict) {
			return ""
		}
	}
	return ""
}

// joinProject has a file of the user's among the project's materials, if there
// is room.
func (a *Server) joinProject(ctx context.Context, user, project, id string) {
	for range 4 {
		row, session, err := a.projectOf(ctx, user, project)
		if err != nil || slices.Contains(session.Assets, id) || len(session.Assets) >= core.MaxAgentAssets {
			return
		}
		session.Assets = append(session.Assets, id)
		row.Data = core.Data(session)
		if _, err = a.Store.Put(ctx, "agent_sessions", row, row.Version); !errors.Is(err, core.ErrConflict) {
			return
		}
	}
}

func (a *Server) projectOf(ctx context.Context, user, id string) (row core.Record, s core.AgentSession, err error) {
	if row, err = a.Store.Get(ctx, "agent_sessions", id); err == nil && (row.Owner != user || json.Unmarshal(row.Data, &s) != nil || s.Deleted) {
		err = core.ErrNotFound
	}
	return row, s, err
}

// assetKind is image, video or audio, "" for no usable file of this user's.
func (a *Server) assetKind(ctx context.Context, user, id string) string {
	kind, risky := a.fileKind(ctx, user, id)
	if risky {
		return ""
	}
	return kind
}

// fileKind is what one of this user's files is; risky: 内容安全 refused it.
func (a *Server) fileKind(ctx context.Context, user, id string) (kind string, risky bool) {
	var v struct{ Type, SecCheck string }
	row, err := a.Store.Get(ctx, "assets", id)
	if id == "" || err != nil || row.Owner != user || json.Unmarshal(row.Data, &v) != nil {
		return "", false
	}
	kind, _, _ = strings.Cut(v.Type, "/")
	return kind, v.SecCheck == "risky"
}

// materialName is a material as the project numbers it: 图片3. Every file of
// the kind counts, also one that may not be used (provider projectMaterials).
func (a *Server) materialName(ctx context.Context, user string, assets []string, id, kind string) string {
	n := 0
	for _, other := range assets {
		if of, _ := a.fileKind(ctx, user, other); of == kind {
			n++
		}
		if other == id {
			break
		}
	}
	return map[string]string{"image": "图片", "video": "视频"}[kind] + strconv.Itoa(n)
}

// takesReference: some model on sale makes a picture or a video from one.
func (a *Server) takesReference(ctx context.Context, kind string) bool {
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	return err == nil && slices.ContainsFunc(rows, func(row core.Record) bool {
		var m core.Model
		return json.Unmarshal(row.Data, &m) == nil && (m.Kind == "image" || m.Kind == "video") && m.Usable() && slices.Contains(m.Effective().ReferenceTypes, kind)
	})
}
