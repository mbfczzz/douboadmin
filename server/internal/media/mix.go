package media

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// mixFileLimit: the largest material a mix fetches (uploads stop at 500 MB).
const mixFileLimit = 500 << 20

// MixAsset is a material of an AI混剪 (provider/mix.go): what planning
// needs, without fetching the file.
type MixAsset struct {
	ID, Key string
	Image   bool
	Seconds float64 // a video's length, measured on upload (0 not known)
	Size    int64
}

// MixAsset is one of the owner's files of a kind (image, video, audio).
// ErrBusy: the store could not be asked just now; the file may well be there.
var ErrBusy = errors.New("素材暂时读不到")

func (s *Service) MixAsset(ctx context.Context, owner, id string, kinds ...string) (MixAsset, error) {
	id = strings.TrimPrefix(id, "asset:")
	var a Asset
	r, err := s.Store.Get(ctx, "assets", id)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return MixAsset{}, ErrBusy
	}
	if err == nil && r.Owner != owner {
		err = core.ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(r.Data, &a)
	}
	if err != nil || a.Key == "" {
		return MixAsset{}, fmt.Errorf("素材不可用")
	}
	for _, k := range kinds {
		if strings.HasPrefix(a.Type, k+"/") {
			return MixAsset{ID: id, Key: a.Key, Image: strings.HasPrefix(a.Type, "image/"), Seconds: a.Duration, Size: a.Size}, nil
		}
	}
	return MixAsset{}, fmt.Errorf("素材类型不支持")
}

// MixInputURL is the material as the 视频理解 model fetches it (signed).
func (s *Service) MixInputURL(ctx context.Context, a MixAsset) (string, error) {
	return s.InputURL(ctx, a.Key)
}

// MixPutAudio keeps a video's extracted sound (mix-audio/, removable by an
// OSS lifecycle rule once heard) and returns it as 语音识别 fetches it.
func (s *Service) MixPutAudio(ctx context.Context, a MixAsset, path string) (string, error) {
	if s.Objects == nil {
		return "", fmt.Errorf("语音转文字需要 OSS 存储")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	key := "mix-audio/" + a.ID + ".m4a"
	if err := s.Objects.Put(ctx, key, f, "audio/mp4"); err != nil && !strings.Contains(err.Error(), "FileAlreadyExists") {
		return "", err
	}
	return s.InputURL(ctx, key)
}

// MixFetch is the material as a local file: copied from storage into dir
// (temp: the caller removes it once used), or the file itself without OSS.
func (s *Service) MixFetch(ctx context.Context, a MixAsset, dir string) (path string, temp bool, err error) {
	if s.Objects == nil {
		path = filepath.Join(s.Dir, filepath.FromSlash(a.Key))
		if _, err := os.Stat(path); err != nil {
			return "", false, fmt.Errorf("素材不可用")
		}
		return path, false, nil
	}
	signer, ok := s.Objects.(interface {
		DirectURL(context.Context, string) (string, error)
	})
	if !ok {
		return "", false, fmt.Errorf("存储不支持读取原文件")
	}
	url, err := signer.DirectURL(ctx, a.Key)
	if err != nil {
		return "", false, err
	}
	path = filepath.Join(dir, a.ID+filepath.Ext(a.Key))
	if err := download(ctx, url, path); err != nil {
		_ = os.Remove(path)
		return "", false, err
	}
	return path, true, nil
}

func download(ctx context.Context, url, path string) error {
	get, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(get, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("读取素材失败：HTTP %d", res.StatusCode)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, mixFileLimit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > mixFileLimit {
		err = fmt.Errorf("素材超过 500 MB")
	}
	return err
}

// SaveMix keeps a rendered cut as the job's result (the same asset a retry
// finds again).
func (s *Service) SaveMix(ctx context.Context, j core.Job, path string, coverAt float64) (string, error) {
	ref, err := s.saveMix(ctx, j, path)
	if err != nil || coverAt <= 0 {
		return ref, err
	}
	// The cover: the cut's best moment (best effort; else its first frame).
	if row, e := s.Store.Get(ctx, "assets", strings.TrimPrefix(ref, "asset:")); e == nil {
		var a Asset
		if json.Unmarshal(row.Data, &a) == nil && a.CoverAt == 0 {
			a.CoverAt = coverAt
			row.Data = core.Data(a)
			_, _ = s.Store.Put(ctx, "assets", row, row.Version)
		}
	}
	return ref, nil
}

func (s *Service) saveMix(ctx context.Context, j core.Job, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	return s.storeResult(ctx, j, f, info.Size())
}
