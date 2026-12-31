package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type Objects interface {
	Put(context.Context, string, io.Reader, string) error
	URL(context.Context, string) (string, error)
}
type Asset struct {
	URL         string `json:"url"`
	Key         string `json:"key"`
	Type        string `json:"type"`
	Size        int64  `json:"size"`
	ImageDigest string `json:"imageDigest,omitempty"`
	// Duration of a video in seconds, read from the file when it is saved
	// (reference-length checks and 参考视频计费 never fetch it again).
	Duration float64 `json:"duration,omitempty"`
	// Displayed size of a video (rotation applied), read when it is saved
	// (生成同款 keeps the original's shape).
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// SecCheck is present on user uploads after asynchronous content review.
	SecCheck string `json:"secCheck,omitempty"`
	// CoverAt is the second of a video result its cover is taken from (an
	// AI混剪's best moment); 0: the first frame.
	CoverAt float64 `json:"coverAt,omitempty"`
	// FrameOf is the video a picture was cut from (截帧, or the end of a part
	// of a long drama), or a sound for the voices in it; FrameAt the second.
	FrameOf string  `json:"frameOf,omitempty"`
	FrameAt float64 `json:"frameAt,omitempty"`
}

// PictureKey compares exact uploads, falling back to the selected asset
// on older records. Similar dimensions or matching names prove nothing.
func (a Asset) PictureKey(id string) string {
	if a.ImageDigest != "" {
		return "digest:" + a.ImageDigest
	}
	return "asset:" + id
}

type Service struct {
	Store      store.Store
	Objects    Objects
	Dir        string
	HTTP       *http.Client
	ModelIcons *BuiltinIcons
	BrandIcons *BuiltinIcons
	UIArt      *BuiltinIcons
	// Mute copies a video without its sound track (FFmpeg); nil without it.
	Mute func(ctx context.Context, video, out string) error
	// FitsVideos: a reference video too narrow or too wide for the relay is
	// fitted on this server before it goes there (provider.SourceVideos).
	FitsVideos bool
}

func (s *Service) Inputs(ctx context.Context, j core.Job) ([]core.Reference, error) {
	return s.inputs(ctx, j, false, false)
}

// RelayInputs is Inputs plus the relay's reference-image compatibility
// layer. Official Ark generation keeps its own documented input contract.
func (s *Service) RelayInputs(ctx context.Context, j core.Job) ([]core.Reference, error) {
	if j.Input.Kind != "audio" { // a sound model's video has its own limits (core.SoundVideo)
		if err := s.validateRelayInputs(ctx, j); err != nil {
			return nil, err
		}
	}
	return s.inputs(ctx, j, false, true)
}

// ChatInputs are Inputs for a chat model: pictures at most 2048 px as JPEG
// (OSS InputImageURL) where the store can make them, which it can for
// originals up to 20 MB (larger ones go as they are); videos as they are.
func (s *Service) ChatInputs(ctx context.Context, j core.Job) ([]core.Reference, error) {
	return s.inputs(ctx, j, true, false)
}

func (s *Service) inputs(ctx context.Context, j core.Job, chat, relay bool) ([]core.Reference, error) {
	out, silent := []core.Reference{}, !chat && core.DropsSourceSound(j.Input)
	for _, id := range j.Input.Assets {
		r, err := s.Store.Get(ctx, "assets", id)
		if err != nil || r.Owner != j.UserID {
			return nil, fmt.Errorf("参考素材不可用")
		}
		var a Asset
		if json.Unmarshal(r.Data, &a) != nil {
			return nil, fmt.Errorf("素材记录无效")
		}
		kind := strings.Split(a.Type, "/")[0]
		u, err := s.InputURL(ctx, a.Key)
		if err == nil && kind == "video" && silent {
			u, err = s.silentURL(ctx, id, a)
		}
		if err != nil {
			return nil, err
		}
		if resized, ok := s.Objects.(interface {
			InputImageURL(context.Context, string) (string, error)
		}); ok && chat && kind == "image" && a.Size > 0 && Resizable(a.Size, a.Width, a.Height) { // OSS resizes originals up to 20 MB
			if u, err = resized.InputImageURL(ctx, a.Key); err != nil {
				return nil, fmt.Errorf("无法读取参考素材")
			}
		}
		if relay && kind == "image" {
			if u, err = s.relayImage(ctx, a, u); err != nil {
				return nil, err
			}
		}
		unfit := relay && kind == "video" && a.Width > 0 && !core.FrameTaken(a.Width, a.Height)
		out = append(out, core.Reference{URL: u, Type: kind, Unfit: unfit})
	}
	return out, nil
}

// InputURL is a public, signed address of a stored file that an outside
// model service can fetch.
func (s *Service) InputURL(ctx context.Context, key string) (string, error) {
	if s.Objects == nil {
		return "", fmt.Errorf("参考素材需要配置 OSS 公网存储后才能提交给模型")
	}
	u, err := s.Objects.URL(ctx, key)
	if signer, ok := s.Objects.(interface {
		InputURL(context.Context, string) (string, error)
	}); ok {
		u, err = signer.InputURL(ctx, key)
	}
	if err != nil {
		return "", fmt.Errorf("无法读取参考素材")
	}
	return u, nil
}

// Save transfers relay results to owned storage. Deterministic IDs make retries safe.
func (s *Service) Save(ctx context.Context, j core.Job, u string) (string, error) {
	if j.Input.Kind == "image" && strings.HasPrefix(u, "[") {
		return s.saveImages(ctx, j, u)
	}
	id := ResultID(j.ID)
	if _, err := s.Store.Get(ctx, "assets", id); err == nil {
		return "asset:" + id, nil
	}
	if strings.HasPrefix(u, "data:") {
		return s.saveInline(ctx, j, u)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", err
	}
	client := s.HTTP
	if client == nil {
		client = PublicClient()
	}
	res, err := client.Do(req)
	if err != nil {
		return "", resultDownloadError(err, 0)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("结果下载 HTTP %d", res.StatusCode)
	}
	tmp, err := os.CreateTemp("", "doubo-result-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	limit := int64(500 << 20) // a long 4K video
	if j.Input.Kind == "image" {
		limit = 30 << 20
	}
	size, err := copyGeneratedResult(tmp, res.Body, res.ContentLength, limit)
	if err != nil {
		return "", err
	}
	return s.storeResult(ctx, j, tmp, size)
}

func (s *Service) URL(ctx context.Context, result string) (string, error) {
	if !strings.HasPrefix(result, "asset:") {
		return result, nil
	}
	r, err := s.Store.Get(ctx, "assets", strings.TrimPrefix(result, "asset:"))
	if err != nil {
		return "", err
	}
	var a Asset
	if json.Unmarshal(r.Data, &a) != nil {
		return "", fmt.Errorf("作品记录无效")
	}
	if s.Objects != nil {
		return s.Objects.URL(ctx, a.Key)
	}
	return a.URL, nil
}
