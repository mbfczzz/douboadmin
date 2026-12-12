package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// videoWatcher has a video watched once per 视频理解 model and keeps what it
// saw (video_notes): the Agent tells its chat model the note, AI混剪 uses
// the shots. One watch at a time per video; a failure waits videoNoteRetry.
type videoWatcher struct {
	Vision *vision.Client
	Store  store.Store
}

var errVideoUnwatched = errors.New("视频暂时没能读取")

// watch returns the video's finished note, watching it now (onWatch first)
// when no one has.
func (w videoWatcher) watch(ctx context.Context, owner, assetID, url string, size int64, seconds float64, onWatch func()) (videoNote, error) {
	modelID := w.Vision.ModelID()
	for {
		row, err := w.Store.Get(ctx, "video_notes", assetID)
		var n videoNote
		if err == nil {
			_ = json.Unmarshal(row.Data, &n)
			// Notes saved before status existed are finished ones too.
			if n.Model == modelID && (n.Status == "done" || n.Status == "") && n.Note != "" {
				return n, nil
			}
			if n.Model == modelID && n.Status == "failed" && time.Since(n.At) < videoNoteRetry {
				return n, errVideoUnwatched
			}
			if n.Model == modelID && n.Status == "running" && time.Since(n.StartedAt) < videoNoteStale {
				select {
				case <-ctx.Done():
					return n, errVideoUnwatched
				case <-time.After(videoNotePoll):
				}
				continue
			}
		} else if !errors.Is(err, core.ErrNotFound) {
			return n, errVideoUnwatched
		}
		claim := videoNote{Model: modelID, Status: "running", StartedAt: time.Now().UTC()}
		claimed, err := w.Store.Put(ctx, "video_notes", core.Record{ID: assetID, Owner: owner, Data: core.Data(claim)}, row.Version)
		if errors.Is(err, core.ErrConflict) {
			continue
		}
		if err != nil {
			return n, errVideoUnwatched
		}
		if onWatch != nil {
			onWatch()
		}
		video := vision.Link(url, size)
		video.Seconds = seconds
		b, err := w.Vision.Breakdown(ctx, video)
		if err != nil {
			claim.Status, claim.Error, claim.At = "failed", err.Error(), time.Now().UTC()
			w.save(ctx, claimed, claim)
			return claim, errVideoUnwatched
		}
		claim.Status, claim.Note, claim.Shots, claim.Error, claim.At = "done", noteOf(b), b.Shots, "", time.Now().UTC()
		w.save(ctx, claimed, claim)
		return claim, nil
	}
}

func (w videoWatcher) save(ctx context.Context, row core.Record, n videoNote) {
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	row.Data = core.Data(n)
	_, _ = w.Store.Put(done, "video_notes", row, row.Version)
}

// noteOf is what the chat model is told: summary, hook, structure, style,
// sound, selling points, who and what is in it, and each shot.
func noteOf(b vision.Breakdown) string {
	lines := []string{"概要：" + b.Summary, "开头：" + b.Hook, "结构：" + b.Structure, "风格：" + b.Style}
	if b.Music != "" {
		lines = append(lines, "声音："+b.Music)
	}
	if len(b.SellingPoints) > 0 {
		lines = append(lines, "亮点："+strings.Join(b.SellingPoints, "；"))
	}
	// Looks are written once per subject; the shots name them as 【称呼】.
	if len(b.Subjects) > 0 {
		cast := make([]string, len(b.Subjects))
		for i, s := range b.Subjects {
			cast[i] = s.Name
			if s.Look != "" {
				cast[i] += "（" + s.Look + "）"
			}
		}
		lines = append(lines, "人物与商品："+strings.Join(cast, "；"))
	}
	for _, s := range b.Shots {
		shot := fmt.Sprintf("%g–%g秒 %s，%s", s.Start, s.End, s.Scene, s.Action)
		if s.Camera != "" { // 拆解反推 and remakes need the camera work too
			shot += "（运镜：" + s.Camera + "）"
		}
		if s.Speech != "" {
			shot += "（台词：" + s.Speech + "）"
		}
		if s.Caption != "" {
			shot += "（画面文字：" + s.Caption + "）"
		}
		lines = append(lines, shot)
	}
	return boundedNote(lines)
}

// Reserve space for later shots instead of cutting the ending off. Keep
// both ends of a long line (time/subject and outcome). The structured
// shots saved for editing are always complete.
func boundedNote(lines []string) string {
	clean := strings.NewReplacer("【", "", "】", "")
	total := len(lines) - 1
	for i, line := range lines {
		lines[i] = clean.Replace(line)
		total += len([]rune(lines[i]))
	}
	if total <= videoNoteRunes {
		return strings.Join(lines, "\n")
	}
	// For unusually dense breakdowns sample the timeline, including its end.
	const maxLines = videoNoteRunes / 25
	if len(lines) > maxLines {
		for i := range maxLines {
			lines[i] = lines[i*(len(lines)-1)/(maxLines-1)]
		}
		lines = lines[:maxLines]
	}
	left := videoNoteRunes - len(lines) + 1
	for i, line := range lines {
		n := left / (len(lines) - i)
		r := []rune(line)
		if len(r) <= n {
			left -= len(r)
			continue
		}
		head := n * 2 / 3
		lines[i] = string(r[:head]) + "…" + string(r[len(r)-(n-head-1):])
		left -= n
	}
	return strings.Join(lines, "\n")
}

var shotLine = regexp.MustCompile(`^(\d+(?:\.\d+)?)–(\d+(?:\.\d+)?)秒 (.+)$`)

// shotsOf are the note's shots; a note kept before shots were stored gives
// them back from its own "a–b秒 …" lines.
func shotsOf(n videoNote) []vision.Shot {
	if len(n.Shots) > 0 {
		return n.Shots
	}
	out := []vision.Shot{}
	for _, line := range strings.Split(n.Note, "\n") {
		if m := shotLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			start, _ := strconv.ParseFloat(m[1], 64)
			end, _ := strconv.ParseFloat(m[2], 64)
			if end > start {
				out = append(out, vision.Shot{Start: start, End: end, Scene: m[3]})
			}
		}
	}
	return out
}
