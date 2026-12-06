package objectstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
)

type imageInfoValue struct {
	Value string `json:"value"`
}

// ImageShape reads dimensions through OSS image/info without downloading the
// original. Orientation 5–8 displays with width and height exchanged.
func (o *OSS) ImageShape(ctx context.Context, key string) (int, int, error) {
	result, err := o.client.GetObject(ctx, &oss.GetObjectRequest{
		Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key), Process: oss.Ptr("image/info"),
	})
	if err != nil {
		return 0, 0, err
	}
	defer result.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(result.Body, 64<<10))
	if err != nil {
		return 0, 0, err
	}
	return parseImageShape(raw)
}

func parseImageShape(raw []byte) (int, int, error) {
	var info struct {
		Width       imageInfoValue `json:"ImageWidth"`
		Height      imageInfoValue `json:"ImageHeight"`
		Orientation imageInfoValue `json:"Orientation"`
	}
	if json.Unmarshal(raw, &info) != nil {
		return 0, 0, fmt.Errorf("invalid image info")
	}
	w, ew := strconv.Atoi(info.Width.Value)
	h, eh := strconv.Atoi(info.Height.Value)
	if ew != nil || eh != nil || w < 1 || h < 1 {
		return 0, 0, fmt.Errorf("invalid image shape")
	}
	orientation, _ := strconv.Atoi(info.Orientation.Value)
	if orientation >= 5 && orientation <= 8 {
		w, h = h, w
	}
	return w, h, nil
}

// PaddedImageURL makes a relay-only view of the original on demand. The
// private source object stays untouched; auto-orient runs before a white
// canvas is added, and the signed URL lasts for the generation submission.
func (o *OSS) PaddedImageURL(ctx context.Context, key string, width, height int) (string, error) {
	if width < 1 || height < 1 || width > 4096 || height > 4096 {
		return "", fmt.Errorf("invalid padded image shape")
	}
	process := fmt.Sprintf("image/auto-orient,1/resize,m_pad,w_%d,h_%d,color_FFFFFF/quality,q_95", width, height)
	return o.presign(ctx, key, process, 2*time.Hour)
}
