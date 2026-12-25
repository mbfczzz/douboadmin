package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixrender"
	"errors"
	"os"
	"path/filepath"
)

type subtitleCleaner interface {
	RemoveSubtitles(ctx context.Context, src, clean, out string, in core.JobInput) (float64, error)
}

func (p *Mix) removeSubtitles(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	tools, ok := p.Renderer.(subtitleCleaner)
	if !ok || len(j.Input.Assets) != 1 {
		return "", p.fail(ctx, row, e, 0, "视频去字幕暂不可用", "")
	}
	if p.Slots != nil {
		select {
		case p.Slots <- struct{}{}:
			defer func() { <-p.Slots }()
		default:
			p.note(ctx, row, e, "等待处理字幕")
			return "", ErrPending
		}
	}
	run, cancel := context.WithTimeout(ctx, renderLimit)
	defer cancel()
	asset, err := p.Media.MixAsset(run, j.UserID, j.Input.Assets[0], "video")
	if err != nil || asset.Seconds <= 0 || outruns(asset.Seconds, j) || !j.Input.Mix.RemoveSubtitles.Valid(asset.Seconds) {
		return "", p.fail(ctx, row, e, 5103, "原片不可用或字幕区域已失效，请重新选择", "")
	}
	dir, err := os.MkdirTemp("", "remove-subtitles-")
	if err != nil {
		return "", ErrRetryLater
	}
	defer os.RemoveAll(dir)
	_ = p.Store.Progress(ctx, j, 10, "正在读取原片…")
	src, _, err := p.Media.MixFetch(run, asset, dir)
	if err != nil {
		return "", ErrRetryLater
	}
	// Subtitles put on here: the video as it was before them, to be shown again where it is they that are boxed.
	clean := ""
	if was, err := p.unsubtitled(run, j, asset.ID); err != nil {
		return "", err
	} else if !j.Input.Mix.RemoveSubtitles.TrackOnly {
		clean = p.before(run, j, was, dir)
	}
	out := filepath.Join(dir, "result.mp4")
	_ = p.Store.Progress(ctx, j, 35, "正在去除字幕…")
	seconds, err := tools.RemoveSubtitles(run, src, clean, out, j.Input)
	var bad *mixrender.InputError
	switch {
	case ctx.Err() != nil:
		return "", ErrRetryLater
	case errors.As(err, &bad):
		message := "无法处理视频，请重新选择原片和字幕区域"
		if bad.Cause == "未找到独立字幕轨" {
			message = "未找到独立字幕轨，请改用框选修补"
		}
		return "", p.fail(ctx, row, e, 5103, message, bad.Cause)
	case err != nil:
		return "", p.fail(ctx, row, e, 0, "去字幕失败，请稍后重试", err.Error())
	}
	return p.saveRendered(ctx, j, row, e, out, seconds, 0, nil, nil)
}
