package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
)

// A finished video the user goes on from or has worked over is watched whole
// once (vision.Read) and what was seen is kept: where it ends, the second the
// next part starts from best, what is said, where its subtitles are. The
// platform pays for this one look, and only when the user asks for more of
// that video.

// ReadVideo, set at start, is what is in one of a user's videos, seen whole;
// known: only what was seen of it before.
var ReadVideo func(ctx context.Context, owner, video string, known bool, onWatch func()) (vision.Reading, error)

// ReadVideo reads one of owner's videos for the Agent.
func (p *Mix) ReadVideo(ctx context.Context, owner, video string, known bool, onWatch func()) (vision.Reading, error) {
	w := videoWatcher{Vision: p.Vision, Store: p.Store}
	if known {
		return w.kept(ctx, owner, video)
	}
	a, err := p.Media.MixAsset(ctx, owner, video, "video")
	if errors.Is(err, media.ErrBusy) {
		return vision.Reading{}, err // the store could not be asked: the video may well be there
	}
	if err != nil || !w.readable(a) {
		return vision.Reading{}, errVideoUnwatched
	}
	return w.read(ctx, owner, a, func(ctx context.Context) (string, error) { return p.Media.MixInputURL(ctx, a) }, onWatch)
}

// readID is that note's record, beside the breakdown a 一键复刻 may keep of
// the same video under its own id.
func readID(asset string) string { return core.Digest(asset + ":read")[:32] }

// read returns the reading of one of owner's videos, watching it now
// (onWatch first) when no one has.
func (w videoWatcher) read(ctx context.Context, owner string, a media.MixAsset, link func(context.Context) (string, error), onWatch func()) (vision.Reading, error) {
	var r vision.Reading
	n, err := w.once(ctx, owner, readID(a.ID), onWatch, func(n *videoNote) error {
		url, err := link(ctx)
		if err != nil {
			return err
		}
		seen, err := w.Vision.Read(ctx, linked(url, a.Size, a.Seconds))
		if err == nil {
			n.Note = string(core.Data(seen))
		}
		return err
	})
	if err == nil && json.Unmarshal([]byte(n.Note), &r) != nil {
		err = errVideoUnwatched
	}
	return r, err
}

// kept is a reading made before, whichever model it was.
func (w videoWatcher) kept(ctx context.Context, owner, video string) (r vision.Reading, err error) {
	var n videoNote
	row, err := w.Store.Get(ctx, "video_notes", readID(video))
	if err == nil && (row.Owner != owner || json.Unmarshal(row.Data, &n) != nil || n.Status != "done" || json.Unmarshal([]byte(n.Note), &r) != nil) {
		err = errVideoUnwatched
	}
	return r, err
}

// readable: a video the model can be shown.
func (w videoWatcher) readable(a media.MixAsset) bool {
	return w.Vision.Ready() && w.Store != nil && a.Size <= videoMaxBytes
}
