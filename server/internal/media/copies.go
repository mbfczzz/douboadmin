package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KeptCopy is the address of a copy that was made before and its size, 0 if
// there is none.
func (s *Service) KeptCopy(ctx context.Context, key string) (string, int64) {
	sizer, ok := s.Objects.(interface {
		ObjectSize(context.Context, string) (int64, error)
	})
	if !ok {
		return "", 0
	}
	size, err := sizer.ObjectSize(ctx, key)
	if err != nil || size <= 0 {
		return "", 0
	}
	url, err := s.InputURL(ctx, key)
	if err != nil {
		return "", 0
	}
	return url, size
}

// copied is the address of a copy of a video, or of a picture (.jpg) made of one,
// as a model fetches it: made once by write, on this server, and kept under key. What is kept so can be made
// again, so an OSS lifecycle rule may clear it.
func (s *Service) copied(ctx context.Context, id, source, key string, write func(ctx context.Context, src, out string) error) (string, error) {
	if url, size := s.KeptCopy(ctx, key); size > 0 {
		return url, nil
	}
	dir, err := os.MkdirTemp("", "copy-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	src, _, err := s.MixFetch(ctx, MixAsset{ID: id, Key: source}, dir)
	if err != nil {
		return "", err
	}
	out, kind := filepath.Join(dir, "copied"+filepath.Ext(key)), "video/mp4"
	if filepath.Ext(key) == ".jpg" {
		kind = "image/jpeg"
	}
	if err = write(ctx, src, out); err != nil {
		return "", err
	}
	f, err := os.Open(out)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err = s.Objects.Put(ctx, key, f, kind); err != nil && !strings.Contains(err.Error(), "FileAlreadyExists") { // another round made it meanwhile
		return "", err
	}
	return s.InputURL(ctx, key)
}

// SourceCopy is a copy of one of a user's own videos or photos, made by write for
// a model and kept under key (provider/source_video.go).
func (s *Service) SourceCopy(ctx context.Context, owner, id, key string, write func(ctx context.Context, src, out string) error) (string, error) {
	row, err := s.Store.Get(ctx, "assets", id)
	var a Asset
	if err != nil || row.Owner != owner || json.Unmarshal(row.Data, &a) != nil || a.Key == "" || s.Objects == nil {
		return "", fmt.Errorf("原视频不可用")
	}
	return s.copied(ctx, id, a.Key, key, write)
}
