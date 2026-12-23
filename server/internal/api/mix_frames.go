package api

import (
	"context"
	"doubo/server/internal/mixplan"
)

// sceneFrames signs each cut's own picture for the storyboard: a video's
// frame at the middle of the cut, so cuts of one video no longer all show
// its cover. Only the request's owned assets are read. Pictures, stores
// without video snapshots and signing failures leave "" (the client shows
// the material itself); none at all is nil, so older clients see nothing new.
// keys holds the videos already read (by number, "" for none), shared by a
// request's versions so each material is read once.
func (a *Server) sceneFrames(ctx context.Context, user string, assets []string, scenes []mixplan.BoardScene, keys map[int]string) []string {
	frames := make([]string, len(scenes))
	found := false
	for i, s := range scenes {
		if s.Asset < 1 || s.Asset > len(assets) {
			continue
		}
		key, seen := keys[s.Asset]
		if !seen {
			if m, err := a.Media.MixAsset(ctx, user, assets[s.Asset-1], "video"); err == nil {
				key = m.Key
			}
			keys[s.Asset] = key
		}
		if key != "" {
			frames[i] = a.Media.FrameAt(ctx, key, s.Start+s.Seconds/2)
			found = found || frames[i] != ""
		}
	}
	if !found {
		return nil
	}
	return frames
}
