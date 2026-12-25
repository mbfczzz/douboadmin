package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"errors"
)

// What a 后期 job needs to be there before anything is made for it: the files
// it was given, and where the subtitles it takes off are.

// passing: a file could not be asked after just now (the store, or the
// round's own end): that says nothing of the file, and the job is tried again.
func passing(ctx context.Context, err error) bool {
	return err != nil && (ctx.Err() != nil || errors.Is(err, media.ErrBusy))
}

// postGone names what the job was given besides its videos and has been
// deleted since: its music, its logo, a sound an earlier round made.
func (p *Mix) postGone(ctx context.Context, j core.Job) (what string, err error) {
	edit, mix := j.Input.Post(), j.Input.Mix
	gone := func(ref string, kinds ...string) bool {
		if ref == "" || err != nil {
			return false
		}
		_, lost := p.Media.MixAsset(ctx, j.UserID, ref, kinds...)
		if passing(ctx, lost) {
			err = ErrRetryLater
		}
		return lost != nil && err == nil
	}
	switch {
	case gone(mix.MusicAsset(), "audio", "video"):
		return "背景音乐已删除或无法读取，请重新上传后再试", nil
	case edit.Logo != nil && gone(edit.Logo.Image, "image"):
		return "logo 图片已删除或无法读取，请重新上传后再试", nil
	}
	for _, ref := range edit.Made {
		if gone(ref, "audio", "video") {
			return "之前配好的声音已删除，请重新提交这次处理", nil
		}
	}
	return "", err
}

// postStrips are where each video's subtitles are burned in, as the whole
// video was seen (video_read.go); one without any is left as it is. clean:
// the videos that are shown as they were before subtitles were put on here.
func (p *Mix) postStrips(ctx context.Context, j core.Job, videos []media.MixAsset, clean map[int]string, row *core.Record, e Execution) (map[int]vision.Strip, error) {
	strips := map[int]vision.Strip{}
	if !j.Input.Post().Erase {
		return strips, nil
	}
	for i, a := range videos {
		if clean[i] != "" { // they were put on here: no model is asked where (mix_clean.go)
			continue
		}
		if left(ctx) < soundRound { // cut off midway, the look would be lost
			return nil, ErrPending
		}
		_ = p.Store.Progress(ctx, j, 12, "正在看字幕位置…")
		seen, err := p.ReadVideo(ctx, j.UserID, a.ID, false, nil)
		if passing(ctx, err) || ctx.Err() != nil {
			return nil, ErrRetryLater
		}
		if err != nil {
			return nil, p.fail(ctx, row, e, 0, "暂时没看清字幕在哪里，请稍后重试", err.Error())
		}
		if seen.Captioned() {
			strips[i] = seen.Caption
		}
	}
	return strips, nil // none seen: the pictures themselves are gone through for lines that come and go (postWork)
}
