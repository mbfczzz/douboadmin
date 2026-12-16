package api

import (
	"context"
	"doubo/server/internal/media"
	"doubo/server/internal/provider"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// extractAudioSeconds bounds an audio file 文案提取 listens to.
const extractAudioSeconds = 30 * 60

// extractAudioReady: 音频提取 is offered (豆包语音 set up, and this server
// can read the sound with FFmpeg and keep it for the recognizer to fetch).
func (a *Server) extractAudioReady() bool {
	return a.Speech.Ready() && a.Objects != nil && a.Media != nil && a.MixTools.Ready()
}

// POST /api/extract/audio: 文案提取 from the user's own audio file (an MP3
// or WAV sent in a chat). Speech recognition only (understanding, not
// generation); the file is heard once and the words kept with it. Asked
// again every few seconds until done, as 配字幕's 原声识别.
func (a *Server) extractAudio(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AssetID string `json:"assetId"`
	}
	if !decode(w, r, &input) {
		return
	}
	user := identity(r).ID
	if !a.extractAudioReady() {
		fail(w, 503, "音频转文字暂未开放")
		return
	}
	if !a.transcriptLimit.allow(user, time.Now()) {
		fail(w, 429, "识别请求太频繁，请稍后再试")
		return
	}
	if problem := a.audioForExtract(r.Context(), user, input.AssetID); problem != "" {
		fail(w, 400, problem)
		return
	}
	select {
	case a.transcriptSlots <- struct{}{}:
		defer func() { <-a.transcriptSlots }()
	default:
		reply(w, 202, map[string]string{"status": "running"})
		return
	}
	// Sending the sound (download, FFmpeg, upload) finishes even if the
	// phone stops waiting: the next ask finds it sent, not half done.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 55*time.Second)
	defer cancel()
	mixer := provider.Mix{Store: a.Store, Media: a.Media, Renderer: a.MixTools, Speech: a.Speech}
	lines, done, err := mixer.Transcript(ctx, user, input.AssetID)
	switch {
	case err != nil:
		fail(w, 502, "音频识别失败，请稍后重试")
	case !done:
		reply(w, 202, map[string]string{"status": "running"})
	default:
		said := make([]string, 0, len(lines))
		for _, l := range lines {
			said = append(said, l.Text)
		}
		reply(w, 200, map[string]any{"status": "done", "text": strings.Join(said, "\n")})
	}
}

// audioForExtract: the caller's own audio file, its length known and within
// what is listened to; "" when it is.
func (a *Server) audioForExtract(ctx context.Context, user, id string) string {
	row, err := a.Store.Get(ctx, "assets", strings.TrimPrefix(id, "asset:"))
	var asset media.Asset
	switch {
	case err != nil || row.Owner != user || json.Unmarshal(row.Data, &asset) != nil || asset.Key == "":
		return "音频不可用，请重新上传"
	case !strings.HasPrefix(asset.Type, "audio/"):
		return "请上传 MP3 或 WAV 音频"
	case asset.Duration > extractAudioSeconds:
		return "音频最长 30 分钟，请剪短后再试"
	}
	return ""
}
