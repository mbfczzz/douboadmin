package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (a *Server) validateSubtitleRemoval(ctx context.Context, user string, model core.Model, in *core.JobInput) error {
	m := in.Mix
	box := m.RemoveSubtitles
	if !a.MixTools.CanErase || box == nil || m.Style != "remove-subtitles" ||
		m.Sound != nil || m.Subtitles != nil || m.Captions || m.Transcribe || m.Trim || m.Arrange ||
		m.Narration || m.Music != "" || !m.KeepOriginalAudio || m.Batch != "" || m.Variant != 0 {
		return fmt.Errorf("去字幕需单独处理原片，请重新选择")
	}
	if len(in.Assets) != 1 || !slices.Contains(model.Resolutions, in.Resolution) ||
		(box.TrackOnly && in.Resolution != model.Resolutions[0]) {
		return fmt.Errorf("请选择一条视频和有效的清晰度")
	}
	seconds, tier, err := a.subtitleSource(ctx, user, in.Assets[0], model)
	if err != nil {
		return err
	}
	if tier != in.Duration || !box.Valid(seconds) {
		return fmt.Errorf("请检查字幕区域和处理时间范围")
	}
	longPicture(seconds, model, in)
	in.Prompt = "视频去字幕"
	if box.TrackOnly {
		in.Prompt = "移除独立字幕轨"
	}
	in.Ratio, in.TemplateID, in.Quality, in.Mode, in.Voice = "", "", "", "", ""
	m.TTSModel, m.MusicVolume = "", 0
	noMadeSound(m)
	return a.checkSession(ctx, user, in)
}

// A single, private frame for positioning and comparing the patch. No
// video is produced here. Full renders go through quote and submission.
func (a *Server) subtitleFrame(w http.ResponseWriter, r *http.Request) {
	var v struct {
		AssetID string                `json:"assetId"`
		At      float64               `json:"at"`
		Box     *core.SubtitleRemoval `json:"box"`
	}
	if !decode(w, r, &v) {
		return
	}
	user := identity(r).ID
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	model, ready := a.mixReady(ctx)
	if !ready || !a.MixTools.CanErase || a.Media == nil {
		fail(w, 503, "视频去字幕暂未开放")
		return
	}
	seconds, _, err := a.subtitleSource(ctx, user, v.AssetID, model)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if v.At < 0 || v.At >= seconds || (v.Box != nil && (v.Box.TrackOnly || !v.Box.Valid(seconds) ||
		v.At < v.Box.Start || v.Box.End > 0 && v.At > v.Box.End)) {
		fail(w, 400, "请选择处理时段内的有效画面")
		return
	}
	if !a.frameLimit.allow(user, time.Now()) {
		fail(w, 429, "取帧太频繁，请稍后再试")
		return
	}
	select { // one at a time waits for its turn
	case a.frameSlots <- struct{}{}:
		defer func() { <-a.frameSlots }()
	case <-ctx.Done():
		fail(w, 429, "正在处理其他画面，请稍后再试")
		return
	}
	dir, err := os.MkdirTemp("", "subtitle-frame-")
	if err != nil {
		fail(w, 503, "暂时无法取帧")
		return
	}
	defer os.RemoveAll(dir)
	asset, err := a.Media.MixAsset(ctx, user, v.AssetID, "video")
	if err != nil {
		fail(w, 400, "视频不可用")
		return
	}
	path, _, err := a.Media.MixFetch(ctx, asset, dir)
	if err != nil {
		fail(w, 502, "原片读取失败，请稍后重试")
		return
	}
	// Subtitles put on here: the preview is the video before them, as the job will show it (provider/mix_clean.go).
	clean := ""
	if was, _ := provider.Unsubtitled(ctx, a.Store, user, strings.TrimPrefix(v.AssetID, "asset:"), time.Time{}); was != "" && v.Box != nil {
		if before, err := a.Media.MixAsset(ctx, user, was, "video"); err == nil {
			clean, _, _ = a.Media.MixFetch(ctx, before, dir)
		}
	}
	frame, err := a.MixTools.SubtitlePreview(ctx, path, clean, filepath.Join(dir, "preview.jpg"), v.At, v.Box)
	if err != nil || len(frame.JPEG) == 0 || len(frame.JPEG) > 512<<10 {
		fail(w, 422, "暂时无法读取这一帧，请换个时间点重试")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	reply(w, 200, map[string]any{"width": frame.Width, "height": frame.Height, "hasTrack": frame.HasTrack,
		"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frame.JPEG)})
}
