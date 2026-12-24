package api

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"errors"
	"image/jpeg"
	"strconv"
	"strings"
)

// FrameOf keeps a picture of a user's video as a picture of theirs, once for
// each second of it (0: its end): the next part of a long drama starts from
// it (provider.FrameOf). Nothing is generated and no points are taken.
func (a *Server) FrameOf(ctx context.Context, owner, video string, at float64) (string, error) {
	id := core.FrameID(video, at)
	if kept, err := a.ownCut(ctx, owner, id); err == nil || !errors.Is(err, core.ErrNotFound) {
		return kept, err
	}
	src, err := a.ownVideo(ctx, owner, video)
	if err != nil {
		return "", err
	}
	var frame []byte
	name := "视频最后一帧.jpg"
	if at > 0 {
		name = "视频第 " + strconv.FormatFloat(at, 'f', -1, 64) + " 秒.jpg"
		if frame, err = a.readFrame(ctx, owner, src, at, true); err == nil && blackPicture(frame) {
			err = errors.New("nothing is seen at this second")
		}
	} else {
		frame, at, err = a.endFrame(ctx, owner, src)
	}
	if err != nil {
		return "", err
	}
	_, err = a.keepFrame(ctx, id, Identity{ID: owner, Role: "user"}, video, at, name, frame)
	if errors.Is(err, core.ErrConflict) { // cut by another turn meanwhile
		return a.ownCut(ctx, owner, id)
	}
	return id, err
}

// ownVideo is a video of the user's to go on from.
func (a *Server) ownVideo(ctx context.Context, owner, id string) (src media.Asset, err error) {
	row, err := a.Store.Get(ctx, "assets", id)
	if err == nil && (row.Owner != owner || json.Unmarshal(row.Data, &src) != nil || src.Key == "" || !strings.HasPrefix(src.Type, "video/") || src.SecCheck == "risky") {
		err = errors.New("not a video of this user's to go on from")
	}
	return src, err
}

// ownCut is what was cut from a video of the user's before, if it may be used.
func (a *Server) ownCut(ctx context.Context, owner, id string) (string, error) {
	row, err := a.Store.Get(ctx, "assets", id)
	if err != nil {
		return "", err
	}
	var kept media.Asset
	if row.Owner != owner || json.Unmarshal(row.Data, &kept) != nil || kept.SecCheck == "risky" {
		return "", errors.New("this file cannot be used")
	}
	return id, nil
}

// endFrame is the last picture of a video that shows something: one that
// fades to black is read a little earlier. Always from the file itself (the
// store's own snapshot of an end may be seconds before it).
func (a *Server) endFrame(ctx context.Context, owner string, src media.Asset) ([]byte, float64, error) {
	last, err := a.cutFrame(ctx, owner, src, lastPicture, true)
	if err != nil || !blackPicture(last) {
		return last, src.Duration, err
	}
	for _, back := range []float64{0.7, 1.5, 3} {
		if at := src.Duration - back; at > 0 {
			if frame, err := a.readFrame(ctx, owner, src, at, true); err == nil && !blackPicture(frame) {
				return frame, at, nil
			}
		}
	}
	return last, src.Duration, nil
}

// blackPicture: hardly any of it is lit.
func blackPicture(data []byte) bool {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	b, lit, all := img.Bounds(), 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += max(b.Dy()/64, 1) {
		for x := b.Min.X; x < b.Max.X; x += max(b.Dx()/64, 1) {
			r, g, bl, _ := img.At(x, y).RGBA()
			if all++; (299*r+587*g+114*bl)/1000>>8 > 28 {
				lit++
			}
		}
	}
	return lit*50 < all
}
