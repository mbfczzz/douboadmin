package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

var referenceImageTypes = []string{"image/jpeg", "image/png", "image/webp"}

// validateReferenceImage proves that a supplier can read the picture before
// quote/submission. Ratio correction belongs to the worker's relay layer.
func (a *Server) validateReferenceImage(ctx context.Context, row core.Record, asset *media.Asset) error {
	if !slices.Contains(referenceImageTypes, asset.Type) {
		return fmt.Errorf("参考图片格式不受支持，请重新上传 JPG、PNG 或 WebP 图片")
	}
	if asset.Width < 1 || asset.Height < 1 {
		shaper, ok := a.Objects.(interface {
			ImageShape(context.Context, string) (int, int, error)
		})
		if !ok {
			if a.Config.Production {
				return fmt.Errorf("无法识别参考图片尺寸，请重新上传图片")
			}
			return nil
		}
		width, height, err := shaper.ImageShape(ctx, asset.Key)
		if err != nil || width < 1 || height < 1 {
			return fmt.Errorf("参考图片无法解析，请重新上传图片")
		}
		asset.Width, asset.Height = width, height
		a.keepAssetFacts(ctx, row, map[string]any{"width": width, "height": height})
	}
	return nil
}

// referenceAssetSize resolves historical records that predate stored sizes.
// Production fails closed: an unknown size cannot bypass a supplier limit.
func (a *Server) referenceAssetSize(ctx context.Context, row core.Record, asset *media.Asset, kind string) (int64, error) {
	label := map[string]string{"video": "视频", "image": "图片", "audio": "音频"}[kind]
	if label == "" {
		label = "素材"
	}
	if asset.Size > 0 {
		return asset.Size, nil
	}
	sizer, ok := a.Objects.(interface {
		ObjectSize(context.Context, string) (int64, error)
	})
	if !ok {
		if a.Config.Production {
			return 0, fmt.Errorf("参考%s大小读取失败，请重新上传", label)
		}
		return 0, nil
	}
	size, err := sizer.ObjectSize(ctx, asset.Key)
	if err != nil || size < 1 {
		return 0, fmt.Errorf("参考%s大小读取失败，请重新上传", label)
	}
	asset.Size = size
	a.keepAssetFacts(ctx, row, map[string]any{"size": size})
	return size, nil
}

func (a *Server) validateReferenceVideoAspect(ctx context.Context, m core.Model, row core.Record, asset *media.Asset, index int) error {
	if asset.Width < 1 || asset.Height < 1 {
		size, err := a.referenceAssetSize(ctx, row, asset, "video")
		if err != nil {
			return err
		}
		width, height, err := a.measureReferenceVideoShape(ctx, asset.Key, size)
		if err != nil {
			if !a.Config.Production {
				return nil
			}
			return fmt.Errorf("参考视频%d 无法读取画面尺寸，请重新上传 MP4 视频", index)
		}
		asset.Width, asset.Height = width, height
		a.keepAssetFacts(ctx, row, map[string]any{"width": width, "height": height})
	}
	if taken := core.FrameTaken(asset.Width, asset.Height); taken || !core.ArkDirect(m.Key) && a.Media.TakesVideo(asset.Width, asset.Height) {
		return nil
	}
	shape := "窄长"
	if asset.Width > asset.Height {
		shape = "扁宽"
	}
	return fmt.Errorf("参考视频%d 的画面太%s（%d×%d），当前模型做不了。请在手机相册里把多余的黑边或边缘裁掉，再重新上传", index, shape, asset.Width, asset.Height)
}

func (a *Server) measureReferenceVideoShape(ctx context.Context, key string, size int64) (int, int, error) {
	var file io.ReadSeeker
	if a.Objects != nil {
		u, err := a.directURL(ctx, key)
		if err != nil {
			return 0, 0, err
		}
		file = &rangeFile{ctx: ctx, url: u, size: size}
	} else {
		opened, err := os.Open(filepath.Join(a.Config.MediaDir, filepath.FromSlash(key)))
		if err != nil {
			return 0, 0, err
		}
		defer opened.Close()
		file = opened
	}
	return media.MP4Shape(file)
}
