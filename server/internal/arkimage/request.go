package arkimage

import (
	"context"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/core"
	"fmt"
	"regexp"
	"time"
)

// 方舟 names input pictures 图1, 图2 (in the order sent); the editor writes
// @图片1. Both count within the job's own pictures.
var mention = regexp.MustCompile(`[@＠]\s*图片\s*(\d+)`)

// Body is the 图片生成 request: one picture, the size from the resolution
// and ratio, JPEG (a 4K PNG can pass our 30 MB result limit), no watermark.
func Body(modelID string, in core.JobInput, refs []core.Reference) (map[string]any, error) {
	size, err := Size(in.Resolution, in.Ratio)
	if err != nil {
		return nil, err
	}
	images := []string{}
	for _, r := range refs {
		if r.Type != "image" {
			return nil, fmt.Errorf("图片模型只能参考图片")
		}
		images = append(images, r.URL)
	}
	if spec, ok := find(modelID); ok && len(images) > spec.MaxRefs {
		return nil, fmt.Errorf("%s 最多参考 %d 张图片", spec.Name, spec.MaxRefs)
	}
	body := map[string]any{"model": modelID, "prompt": mention.ReplaceAllString(in.Prompt, "图$1"), "size": size,
		"response_format": "url", "output_format": "jpeg", "watermark": false}
	switch len(images) {
	case 0:
	case 1:
		body["image"] = images[0]
	default:
		body["image"] = images
	}
	return body, nil
}

func find(id string) (Spec, bool) {
	for _, s := range Models {
		if s.ID == id {
			return s, true
		}
	}
	return Spec{}, false
}

// Made is what 图片生成 answered: the picture's link (valid 24 hours; ""
// when none was made, so nothing is charged, Err then saying why if 方舟
// did) and the pictures 方舟 reports making and reading, which the job is
// charged for (InputImages -1: not reported).
type Made struct {
	URL                 string
	Images, InputImages int
	Err                 *arkvideo.APIError
}

// Generate makes one picture.
func Generate(ctx context.Context, c *arkvideo.Client, body map[string]any, timeout time.Duration) (Made, error) {
	var reply struct {
		Data []struct {
			URL   string             `json:"url"`
			Error *arkvideo.APIError `json:"error"`
		} `json:"data"`
		Usage struct {
			Generated int  `json:"generated_images"`
			Input     *int `json:"input_images"`
		} `json:"usage"`
	}
	if err := c.Post(ctx, "/images/generations", body, &reply, timeout); err != nil {
		return Made{}, err
	}
	made := Made{Images: reply.Usage.Generated, InputImages: -1}
	if reply.Usage.Input != nil {
		made.InputImages = *reply.Usage.Input
	}
	if len(reply.Data) > 0 {
		made.URL, made.Err = reply.Data[0].URL, reply.Data[0].Error
	}
	return made, nil
}
