package api

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/wechat"
	"errors"
	"os"
	"path/filepath"
)

// SoundOf keeps a stretch of a user's video in which its people speak as a
// sound of theirs, once for each video: the next part of a long drama takes
// their voices from it (provider.SoundOf). Nothing is generated and no points
// are taken.
func (a *Server) SoundOf(ctx context.Context, owner, video string, from, seconds float64) (string, error) {
	id := core.SoundID(video)
	if kept, err := a.ownCut(ctx, owner, id); err == nil || !errors.Is(err, core.ErrNotFound) {
		return kept, err
	}
	src, err := a.ownVideo(ctx, owner, video)
	if err != nil {
		return "", err
	}
	var sound []byte
	err = a.cutVideo(ctx, owner, src, func(dir, input string) error {
		out := filepath.Join(dir, "voice.wav")
		if err := a.MixTools.SoundClip(ctx, input, out, from, seconds); err != nil {
			return err
		}
		if !a.MixTools.Audible(ctx, out) {
			return errors.New("nothing is heard in it")
		}
		sound, err = os.ReadFile(out)
		return err
	})
	if err != nil {
		return "", err
	}
	length, err := media.AudioDuration(bytes.NewReader(sound), "audio/wave")
	if err != nil || length < core.MinRefAudioSeconds {
		return "", errors.New("too short to tell a voice by")
	}
	kept, err := a.saveAssetAs(ctx, id, owner, bytes.NewReader(sound), "视频里的说话声.wav", "audio/wave", int64(len(sound)),
		map[string]any{"duration": length, "frameOf": video, "frameAt": from})
	if errors.Is(err, core.ErrConflict) { // cut by another turn meanwhile
		return a.ownCut(ctx, owner, id)
	}
	if err == nil {
		a.checkMedia(ctx, Identity{ID: owner, Role: "user"}, wechat.SceneForum, "asset", id, assetFiles(kept))
	}
	return id, err
}
