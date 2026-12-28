package media

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Resizable: OSS image processing takes the original (up to 20 MB, 30000 px
// a side, 250 million pixels); a larger one is shown as it is. A size or
// dimensions not recorded (older files) are not held against it.
func Resizable(size int64, width, height int) bool {
	if size < 0 || size > 20<<20 {
		return false
	}
	return width <= 0 || height <= 0 || (width <= 30000 && height <= 30000 && int64(width)*int64(height) <= 250_000_000)
}

// Thumbnail signs only owned result assets. The original result URL remains
// available for full previews and for stores without image processing.
func (s *Service) Thumbnail(ctx context.Context, result, kind string) (string, error) {
	if kind != "image" && kind != "video" && kind != "mix" {
		return "", nil
	}
	signer, ok := s.Objects.(interface {
		Thumbnail(context.Context, string, string) (string, error)
	})
	if !ok || !strings.HasPrefix(result, "asset:") {
		return "", nil
	}
	row, err := s.Store.Get(ctx, "assets", strings.TrimPrefix(result, "asset:"))
	if err != nil {
		return "", err
	}
	var asset Asset
	if json.Unmarshal(row.Data, &asset) != nil || asset.Key == "" {
		return "", fmt.Errorf("invalid result asset")
	}
	if kind == "image" && !Resizable(asset.Size, asset.Width, asset.Height) {
		return "", nil // too large to scale: the original is shown
	}
	if at, ok := s.Objects.(interface {
		ThumbnailAt(context.Context, string, int) (string, error)
	}); ok && asset.CoverAt > 0 && kind != "image" {
		return at.ThumbnailAt(ctx, asset.Key, int(asset.CoverAt*1000))
	}
	return signer.Thumbnail(ctx, asset.Key, kind)
}

// FrameAt is a video's picture at a time (seconds), signed like a cover:
// a storyboard shows each cut by its own frame. "" where the store takes no
// snapshots or signing fails; the caller keeps the video's cover.
func (s *Service) FrameAt(ctx context.Context, key string, at float64) string {
	signer, ok := s.Objects.(interface {
		ThumbnailAt(context.Context, string, int) (string, error)
	})
	if !ok || key == "" {
		return ""
	}
	url, err := signer.ThumbnailAt(ctx, key, int(at*1000))
	if err != nil {
		return ""
	}
	return url
}

// SmallFrameAt is FrameAt for a grid of many: a small picture where the store
// makes them.
func (s *Service) SmallFrameAt(ctx context.Context, key string, at float64) string {
	if small, ok := s.Objects.(interface {
		SmallFrameAt(context.Context, string, int) (string, error)
	}); ok && key != "" {
		if url, err := small.SmallFrameAt(ctx, key, int(at*1000)); err == nil {
			return url
		}
		return ""
	}
	return s.FrameAt(ctx, key, at)
}
