package media

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"strings"
)

const maxRelayImageSide = 4096

type relayInputAsset struct {
	row  core.Record
	file Asset
	kind string
}

func (s *Service) validateRelayInputs(ctx context.Context, job core.Job) error {
	modelRow, err := s.Store.Get(ctx, "models", job.Input.Model)
	if err != nil {
		return fmt.Errorf("生成模型不存在")
	}
	var model core.Model
	if json.Unmarshal(modelRow.Data, &model) != nil {
		return fmt.Errorf("生成模型配置无效")
	}
	assets := make([]relayInputAsset, 0, len(job.Input.Assets))
	counts := map[string]int{}
	for _, id := range job.Input.Assets {
		row, err := s.Store.Get(ctx, "assets", id)
		if err != nil || row.Owner != job.UserID {
			return fmt.Errorf("参考素材不可用")
		}
		var file Asset
		if json.Unmarshal(row.Data, &file) != nil {
			return fmt.Errorf("素材记录无效")
		}
		kind := strings.Split(file.Type, "/")[0]
		counts[kind]++
		assets = append(assets, relayInputAsset{row: row, file: file, kind: kind})
	}
	mode := core.NormalizeGenerationMode(job.Input.Mode)
	if mode == "" {
		mode = core.GenerationMode(job.Input.Kind, model.Modes, counts, len(assets))
	}
	// 1. Every picture must be readable before any transformation is created.
	for i := range assets {
		if assets[i].kind != "image" {
			continue
		}
		if !supportedRelayImage(assets[i].file.Type) {
			return fmt.Errorf("参考图片格式不受支持，请重新上传 JPG、PNG 或 WebP 图片")
		}
		if err := s.ensureRelayShape(ctx, &assets[i]); err != nil {
			return err
		}
		size, err := s.ensureRelaySize(ctx, &assets[i])
		if err != nil {
			return err
		}
		if float64(size) > core.ReferenceSizeLimitMB(model, mode, "image")*1024*1024 {
			return fmt.Errorf("参考图片超过当前模型的大小限制")
		}
	}
	// 2. Total and per-file reference-video duration must be known and valid.
	seconds := []float64{}
	for i := range assets {
		if assets[i].kind != "video" {
			continue
		}
		if assets[i].file.Type != "video/mp4" || assets[i].file.Duration <= 0 {
			return fmt.Errorf("参考视频无法解析，请重新上传 MP4 视频")
		}
		seconds = append(seconds, assets[i].file.Duration)
	}
	if err := core.ReferenceVideoTotalError(model, seconds); err != nil {
		return err
	}
	limit := float64(core.RefVideoSeconds(model))
	for i, value := range seconds {
		if value > limit {
			return fmt.Errorf("参考视频%d 时长超过当前模型的限制，请剪短后重新上传", i+1)
		}
	}
	for i := range assets {
		if assets[i].kind != "video" {
			continue
		}
		if assets[i].file.Width < 1 || assets[i].file.Height < 1 {
			return fmt.Errorf("参考视频无法读取画面尺寸，请重新上传 MP4 视频")
		}
		if !s.TakesVideo(assets[i].file.Width, assets[i].file.Height) {
			return fmt.Errorf("参考视频画面比例不符合模型要求，请补边或重新导出后上传")
		}
	}
	// 3. Video byte limits are checked only after duration is valid.
	for i := range assets {
		if assets[i].kind != "video" {
			continue
		}
		size, err := s.ensureRelaySize(ctx, &assets[i])
		if err != nil {
			return err
		}
		if float64(size) > core.ReferenceSizeLimitMB(model, mode, "video")*1024*1024 {
			return fmt.Errorf("参考视频超过当前模型的大小限制，请压缩后重新上传")
		}
	}
	return nil
}

func supportedRelayImage(kind string) bool {
	return kind == "image/jpeg" || kind == "image/png" || kind == "image/webp"
}

func (s *Service) ensureRelayShape(ctx context.Context, asset *relayInputAsset) error {
	shaper, ok := s.Objects.(interface {
		ImageShape(context.Context, string) (int, int, error)
	})
	if !ok {
		if asset.file.Width > 0 && asset.file.Height > 0 {
			return nil
		}
		return fmt.Errorf("无法识别参考图片尺寸，请重新上传图片")
	}
	width, height, err := shaper.ImageShape(ctx, asset.file.Key)
	if err != nil || width < 1 || height < 1 {
		return fmt.Errorf("参考图片无法解析，请重新上传图片")
	}
	asset.file.Width, asset.file.Height = width, height
	s.rememberRelayFacts(ctx, asset.row, map[string]any{"width": width, "height": height})
	return nil
}

func (s *Service) ensureRelaySize(ctx context.Context, asset *relayInputAsset) (int64, error) {
	// A video is checked against the stored object on every submission: its
	// byte limit must not rely on stale metadata. Pictures were already read
	// by image/info above, so their recorded upload size is sufficient.
	if asset.kind != "video" && asset.file.Size > 0 {
		return asset.file.Size, nil
	}
	sizer, ok := s.Objects.(interface {
		ObjectSize(context.Context, string) (int64, error)
	})
	if !ok {
		if asset.file.Size > 0 {
			return asset.file.Size, nil
		}
		return 0, fmt.Errorf("参考素材大小读取失败，请重新上传")
	}
	size, err := sizer.ObjectSize(ctx, asset.file.Key)
	if err != nil || size < 1 {
		return 0, fmt.Errorf("参考素材大小读取失败，请重新上传")
	}
	asset.file.Size = size
	s.rememberRelayFacts(ctx, asset.row, map[string]any{"size": size})
	return size, nil
}

func (s *Service) rememberRelayFacts(ctx context.Context, row core.Record, facts map[string]any) {
	var data map[string]any
	if json.Unmarshal(row.Data, &data) != nil {
		return
	}
	for key, value := range facts {
		data[key] = value
	}
	row.Data = core.Data(data)
	_, _ = s.Store.Put(ctx, "assets", row, row.Version)
}

// relayImageCanvas keeps references inside the relay's broad 2:5–5:2 band.
// It adds canvas only; it never crops the user's subject.
func relayImageCanvas(width, height int) (int, int, bool) {
	if width < 1 || height < 1 {
		return 0, 0, false
	}
	if RelayAspectValid(width, height) {
		return width, height, false
	}
	w, h := int64(width), int64(height)
	tw, th := w, h
	if 5*w < 2*h { // width / height < 0.4
		tw = (2*h + 4) / 5
	} else { // width / height > 2.5
		th = (2*w + 4) / 5
	}
	if largest := max(tw, th); largest > maxRelayImageSide {
		tw = max(1, (tw*maxRelayImageSide+largest-1)/largest)
		th = max(1, (th*maxRelayImageSide+largest-1)/largest)
	}
	return int(tw), int(th), true
}

// TakesVideo: a video of this size can go to the relay, fitted if need be.
func (s *Service) TakesVideo(width, height int) bool {
	return core.FrameTaken(width, height) || s != nil && s.FitsVideos && core.FrameFits(width, height)
}

// RelayAspectValid is the common acceptance band reported by the managed
// relay for reference images and videos.
func RelayAspectValid(width, height int) bool { return core.FrameTaken(width, height) }

func (s *Service) relayImage(ctx context.Context, asset Asset, original string) (string, error) {
	width, height := asset.Width, asset.Height
	if width < 1 || height < 1 {
		shaper, ok := s.Objects.(interface {
			ImageShape(context.Context, string) (int, int, error)
		})
		if !ok {
			return "", fmt.Errorf("无法识别参考图片尺寸，请重新上传图片")
		}
		var err error
		width, height, err = shaper.ImageShape(ctx, asset.Key)
		if err != nil {
			return "", fmt.Errorf("无法识别参考图片尺寸，请重新上传图片")
		}
	}
	targetWidth, targetHeight, changed := relayImageCanvas(width, height)
	if !changed {
		if width < 1 || height < 1 {
			return "", fmt.Errorf("无法识别参考图片尺寸，请重新上传图片")
		}
		return original, nil
	}
	padder, ok := s.Objects.(interface {
		PaddedImageURL(context.Context, string, int, int) (string, error)
	})
	if !ok {
		return "", fmt.Errorf("参考图片比例不符合要求，当前存储无法自动适配")
	}
	u, err := padder.PaddedImageURL(ctx, asset.Key, targetWidth, targetHeight)
	if err != nil {
		return "", fmt.Errorf("参考图片自动适配失败，请裁剪或更换图片")
	}
	return u, nil
}
