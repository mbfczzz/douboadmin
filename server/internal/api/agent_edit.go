package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
)

// 编辑模式 in the Agent: a video in the user's project edited by the relay's
// native video editing (the models the admin turned 视频编辑 on for), not
// generated again from it. The Agent recommends it when it reads a request
// to replace a person in a video; 确认生成 submits it as mode video_edit.

const capabilityAgentEdit = "agent-edit-v1"

// videoForEdit is one of the user's own MP4 videos, as an edit source.
func (a *Server) videoForEdit(ctx context.Context, user, id string) (editSource, error) {
	var source editSource
	row, err := a.Store.Get(ctx, "assets", id)
	var asset media.Asset
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &asset) != nil || asset.Type != "video/mp4" {
		return source, fmt.Errorf("编辑模式需要项目里的 MP4 视频")
	}
	seconds, err := a.referenceSeconds(ctx, core.JobInput{Assets: []string{id}})
	if err != nil || len(seconds) != 1 || seconds[0] <= 0 {
		return source, errReferenceLength
	}
	return editSource{id: id, size: asset.Size, length: seconds[0], seconds: int(math.Ceil(seconds[0]))}, nil
}

// agentEditOptions: the models that can edit this video natively now (the
// relay's catalog read fresh within a minute), as 一键复刻's edit options.
func (a *Server) agentEditOptions(w http.ResponseWriter, r *http.Request) {
	source, err := a.videoForEdit(r.Context(), identity(r).ID, r.PathValue("asset"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	a.writeEditOptions(w, r, source)
}

// agentEditors names the models that may edit a video of this project and
// those videos (as the project numbers them: 视频N), by settings alone (视频编辑
// on, usable, the video's recorded length and size). Nothing is downloaded or
// measured here (a chat send must stay quick): a video whose length was not
// recorded on upload is left out. Kept with the turn, so a retried send asks
// the same; the relay's own support is checked when the user confirms.
func (a *Server) agentEditors(ctx context.Context, user string, s core.AgentSession) (names, videos []string, recasts []core.RecastModel) {
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	if err != nil {
		return nil, nil, nil
	}
	var models []core.Model
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) == nil && m.RemakeEditEnabled() && m.Usable() {
			models = append(models, m.Effective())
		}
	}
	if len(models) == 0 { // the default: nothing of the project is read
		return nil, nil, nil
	}
	for _, m := range models { // 原片复刻 (core/recast.go): told of whether or not a video is there for it
		if r, ok := core.RecastModelOf(m); ok && len(recasts) < 3 {
			recasts = append(recasts, r)
		}
	}
	n, live := 0, a.lastEditors()
	for _, id := range s.Assets {
		row, err := a.Store.Get(ctx, "assets", id)
		var asset media.Asset
		if err != nil || row.Owner != user || json.Unmarshal(row.Data, &asset) != nil || !strings.HasPrefix(asset.Type, "video/") {
			continue
		}
		n++ // numbered as the Agent numbers the project's videos
		if asset.Type != "video/mp4" || asset.Duration <= 0 {
			continue
		}
		source := editSource{id: id, size: asset.Size, length: asset.Duration, seconds: int(math.Ceil(asset.Duration))}
		name, fit := fmt.Sprintf("视频%d", n), false
		for _, m := range models {
			if source.fits(m) {
				fit = true
				if !slices.Contains(names, m.Name) && len(names) < 4 {
					names = append(names, m.Name)
				}
				if i := slices.IndexFunc(recasts, func(r core.RecastModel) bool { return r.Name == m.Name }); i >= 0 && len(m.RecastModes()) > 0 {
					recasts[i].Fits = true
					if live == nil && asset.Duration >= float64(slices.Min(m.Durations)) || live != nil && source.allows(m, live[m.Key]) {
						recasts[i].Videos = append(recasts[i].Videos, name) // one that it is to be recommended for
					}
				}
			}
		}
		if fit {
			videos = append(videos, name)
		}
	}
	if len(videos) == 0 {
		return nil, nil, recasts
	}
	return names, videos, recasts
}

// fits is allows without the relay's card: what the model's own settings permit.
func (s editSource) fits(m core.Model) bool {
	return slices.Contains(m.ReferenceTypes, "video") && slices.Contains(m.Durations, s.seconds) &&
		s.length <= float64(core.RefVideoSeconds(m)) && core.ReferenceVideoTotalError(m, []float64{s.length}) == nil &&
		float64(s.size) <= core.ReferenceSizeLimitMB(m, core.VideoEdit, "video")*1024*1024
}

// agentEditSource is the source of an Agent project's edit job: its first
// material, a video of the user's.
func (a *Server) agentEditSource(ctx context.Context, user string, in core.JobInput) (editSource, error) {
	_, s, err := a.projectOf(ctx, user, in.SessionID)
	if err != nil {
		return editSource{}, fmt.Errorf("这个项目打不开了，请重新打开再试")
	}
	source, err := a.videoForEdit(ctx, user, in.Assets[0])
	if err != nil {
		return source, err
	}
	if !slices.Contains(s.Assets, source.id) { // another original picked on the card: it is one of the project's from now on
		a.joinProject(ctx, user, in.SessionID, source.id)
	}
	if source.seconds != in.Duration {
		return source, fmt.Errorf("编辑模式跟随原片时长 %d 秒，请重新确认", source.seconds)
	}
	return source, nil
}

func (a *Server) agentEditorsFor(ctx context.Context, user, session string) (names, videos []string, recasts []core.RecastModel) {
	row, err := a.Store.Get(ctx, "agent_sessions", session)
	var s core.AgentSession
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &s) != nil {
		return nil, nil, nil
	}
	return a.agentEditors(ctx, user, s)
}
