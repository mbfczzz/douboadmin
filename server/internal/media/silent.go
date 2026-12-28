package media

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// A video model given a reference video with its sound puts that sound into
// the film as it is, whatever the prompt says of another voice. A job of the
// Agent's whose prompt has the original's sound gone (core.DropsSourceSound)
// therefore sends its videos without theirs: copied once per video on this
// server by FFmpeg (the stream as it is, no model and no re-encoding) and
// kept under silent/, which an OSS lifecycle rule may clear. Every other job
// sends them as stored.

// ErrSilent and ErrUnreadable are told to the user: the job fails before
// anything is generated, and its points come back. The first may pass (the
// file could not be fetched or kept just now), the second will not.
var (
	ErrSilent     = fmt.Errorf("原视频的声音没能去掉，这次没有生成，请稍后重试")
	ErrUnreadable = fmt.Errorf("原视频的声音去不掉（文件无法解析），这次没有生成：请换一个 MP4 视频，或者不换声音")
)

// silentURL is the video a as a model fetches it, without its sound. A
// server that cannot copy videos (no FFmpeg) sends the original, as before.
func (s *Service) silentURL(ctx context.Context, id string, a Asset) (string, error) {
	if s.Mute == nil {
		slog.Warn("ffmpeg is not installed; the reference video goes with its sound", "asset", id)
		return s.InputURL(ctx, a.Key)
	}
	url, err := s.copied(ctx, id, a.Key, "silent/"+id+".mp4", s.Mute)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err() // the round ended: the next one tries again
		}
		slog.Error("silent reference video", "asset", id, "error", err)
		if strings.Contains(err.Error(), "素材无法解析") { // mixrender.InputError: the file itself
			return "", ErrUnreadable
		}
		return "", ErrSilent
	}
	return url, nil
}
