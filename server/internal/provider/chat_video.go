package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Chat models cannot watch videos. A video a message names is watched once
// by the 视频理解 model (the one 一键复刻 uses) and passed on as text; the
// note is kept per video, so asking about it again is instant.

const (
	videoNoteRunes = 1500             // within billing's per-material allowance
	videoMaxBytes  = vision.FileLimit // over 50 MB is uploaded through 方舟's Files API
	videoNoteStale = 10 * time.Minute // a large video is uploaded before it is watched
	videoNoteRetry = 5 * time.Minute  // a failed video is not watched again sooner
	videoNotePoll  = 500 * time.Millisecond
)

type videoNote struct {
	Model     string        `json:"model"`
	Status    string        `json:"status"` // running | done | failed
	Note      string        `json:"note"`
	Shots     []vision.Shot `json:"shots,omitempty"` // for AI混剪 (video_watch.go)
	Error     string        `json:"error"`
	StartedAt time.Time     `json:"startedAt"`
	At        time.Time     `json:"at"`
}

// videoNote is what the chat model is told about one video.
func (p *DirectChat) videoNote(ctx context.Context, j core.Job, assetID, url string) string {
	label := materialLabel(ctx, p, j, assetID)
	if !p.Vision.Ready() {
		return "【" + label + "】暂时看不到这个视频的画面；请告诉用户暂时无法查看视频，并请用户描述视频内容，不要提及任何配置或服务原因。"
	}
	size, seconds := assetSize(ctx, p, assetID)
	if size > videoMaxBytes {
		return "【" + label + "】视频超过 512MB，无法观看；请告诉用户剪短或压缩后重新上传。"
	}
	watched := false
	n, err := videoWatcher{Vision: p.Vision, Store: p.Store}.watch(ctx, j.UserID, assetID, url, size, seconds, func() {
		watched = true
		_ = p.Store.Progress(ctx, j, 5, "正在观看"+label+"…")
	})
	if err != nil {
		return videoNoteFailure(label)
	}
	if watched {
		_ = p.Store.Progress(ctx, j, 10, "")
	}
	if j.Input.Purpose == "extract-video" && len(n.Shots) > 0 {
		return videoNoteText(label, transcriptNote(n.Shots))
	}
	return videoNoteText(label, n.Note)
}

// Transcription needs the original words. The creative summary, scene
// directions and camera moves must not be transcribed as dialogue.
func transcriptNote(shots []vision.Shot) string {
	var lines []string
	for _, shot := range shots {
		speech := strings.TrimSpace(shot.Speech)
		if speech != "" {
			lines = append(lines, "台词："+speech)
		}
		if text := strings.TrimSpace(shot.Caption); text != "" && text != speech {
			lines = append(lines, "画面文字："+text)
		}
	}
	if len(lines) == 0 {
		return "没有识别到台词或画面文字。"
	}
	return boundedNote(lines, videoNoteRunes)
}

func videoNoteText(label, note string) string {
	return "【" + label + " 的内容（由视频理解模型观看后整理）】\n" + note
}

func videoNoteFailure(label string) string {
	return "【" + label + "】这次暂时没能读取视频画面；请如实告诉用户稍后再试，不要提及内部原因。"
}

// materialLabel is the name the user sees: 视频2 is the project's second
// video, 图片3 its third picture (as plans refer to them).
func materialLabel(ctx context.Context, p *DirectChat, j core.Job, assetID string) string {
	word := materialWords[assetType(ctx, p, assetID)]
	if word == "" {
		word = "素材"
	}
	session, err := loadSession(ctx, p.Store, j)
	if err != nil {
		return word
	}
	n, typ := 0, assetType(ctx, p, assetID)
	for _, id := range session.Assets {
		if assetType(ctx, p, id) == typ {
			n++
		}
		if id == assetID {
			return fmt.Sprintf("%s%d", word, n)
		}
	}
	return word
}

func assetType(ctx context.Context, p *DirectChat, id string) string {
	var a struct {
		Type string `json:"type"`
	}
	if row, err := p.Store.Get(ctx, "assets", id); err == nil {
		_ = json.Unmarshal(row.Data, &a)
	}
	return strings.Split(a.Type, "/")[0]
}

// assetSize is the video's size and, when it was read at upload, its length.
func assetSize(ctx context.Context, p *DirectChat, id string) (int64, float64) {
	var a struct {
		Size     int64   `json:"size"`
		Duration float64 `json:"duration"`
	}
	if row, err := p.Store.Get(ctx, "assets", id); err == nil {
		_ = json.Unmarshal(row.Data, &a)
	}
	return a.Size, a.Duration
}
