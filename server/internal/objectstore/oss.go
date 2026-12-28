package objectstore

import (
	"context"
	"fmt"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"io"
	"strings"
	"time"
)

type OSS struct {
	client *oss.Client
	bucket string
	cdn    *cdn // user-facing links from the CDN (cdn.go); nil: OSS-signed
}

func New(region, bucket, key, secret string) *OSS {
	cfg := oss.LoadDefaultConfig().WithRegion(region).WithCredentialsProvider(credentials.NewStaticCredentialsProvider(key, secret)).WithReadWriteTimeout(60 * time.Second)
	return &OSS{client: oss.NewClient(cfg), bucket: bucket}
}

func (o *OSS) Put(ctx context.Context, key string, body io.Reader, contentType string) error {
	_, err := o.client.PutObject(ctx, &oss.PutObjectRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key), Body: body, ContentType: oss.Ptr(contentType), Acl: oss.ObjectACLPrivate, ForbidOverwrite: oss.Ptr("true")})
	return err
}

// URL is a stored file as a user opens it (works, uploads, avatars, QR codes).
func (o *OSS) URL(ctx context.Context, key string) (string, error) {
	if o.cdn != nil {
		return o.cdn.sign(key, ""), nil
	}
	return o.presign(ctx, key, "", 15*time.Minute)
}

// presign is an OSS signed GET of key, processed when process is set.
func (o *OSS) presign(ctx context.Context, key, process string, life time.Duration) (string, error) {
	req := &oss.GetObjectRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key)}
	if process != "" {
		req.Process = oss.Ptr(process)
	}
	result, err := o.client.Presign(ctx, req, func(p *oss.PresignOptions) { p.Expires = life })
	if err != nil {
		return "", err
	}
	return result.URL, nil
}

// Only deterministic generated-result keys may be rewritten during crash recovery.
func (o *OSS) PutResult(ctx context.Context, key string, body io.Reader, contentType string) error {
	if !strings.HasPrefix(key, "results/") {
		return fmt.Errorf("invalid result key")
	}
	_, err := o.client.PutObject(ctx, &oss.PutObjectRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key), Body: body, ContentType: oss.Ptr(contentType), Acl: oss.ObjectACLPrivate})
	return err
}

func (o *OSS) InputURL(ctx context.Context, key string) (string, error) {
	r, err := o.client.Presign(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key)}, func(p *oss.PresignOptions) { p.Expires = 2 * time.Hour })
	if err != nil {
		return "", err
	}
	return r.URL, nil
}

// ObjectSize reads stored bytes without downloading the object.
func (o *OSS) ObjectSize(ctx context.Context, key string) (int64, error) {
	result, err := o.client.GetObjectMeta(ctx, &oss.GetObjectMetaRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key)})
	if err != nil {
		return 0, err
	}
	if result.ContentLength < 1 {
		return 0, fmt.Errorf("invalid object size")
	}
	return result.ContentLength, nil
}

// InputImageURL is InputURL for a picture a chat model reads: at most
// 2048 px a side, as JPEG. Such models read about 1300 px anyway, and phone
// originals together can pass a provider's request limit (DeepSeek: 64 MiB
// of pictures per request).
func (o *OSS) InputImageURL(ctx context.Context, key string) (string, error) {
	return o.presign(ctx, key, "image/resize,m_lfit,w_2048,h_2048,limit_1/auto-orient,1/format,jpg/quality,q_85", 2*time.Hour)
}

// Processing parameters must be included before signing private objects.
// List tiles span up to ~520 physical pixels on 3x screens; 640 stays sharp
// without shipping the original.
func (o *OSS) Thumbnail(ctx context.Context, key, kind string) (string, error) {
	process := "image/resize,m_lfit,w_640,h_640,limit_1/auto-orient,1/quality,q_82"
	if kind == "video" || kind == "mix" {
		process = "video/snapshot,t_0,f_jpg,w_640,h_0,m_fast"
	} else if kind != "image" {
		return "", fmt.Errorf("unsupported thumbnail kind")
	}
	if o.cdn != nil {
		return o.cdn.sign(key, process), nil
	}
	return o.presign(ctx, key, process, 15*time.Minute)
}

// ThumbnailAt is a video's frame at ms as its cover (an AI混剪's best moment).
func (o *OSS) ThumbnailAt(ctx context.Context, key string, ms int) (string, error) {
	// The exact frame (not m_fast, which takes the keyframe before it: often
	// the first frame of a cut with cross-fades).
	return o.snapshot(ctx, key, ms, 640)
}

// SmallFrameAt is the same, small: one of the hundreds a 素材库 shows.
func (o *OSS) SmallFrameAt(ctx context.Context, key string, ms int) (string, error) {
	return o.snapshot(ctx, key, ms, 240)
}

func (o *OSS) snapshot(ctx context.Context, key string, ms, width int) (string, error) {
	process := fmt.Sprintf("video/snapshot,t_%d,f_jpg,w_%d,h_0", max(ms, 0), width)
	if o.cdn != nil {
		return o.cdn.sign(key, process), nil
	}
	return o.presign(ctx, key, process, 15*time.Minute)
}

// FrameURL is a video's exact frame at ms as JPEG: as large as the video
// (full), or 720 wide to look at (api/video_frame.go).
func (o *OSS) FrameURL(ctx context.Context, key string, ms int, full bool) (string, error) {
	width := 720
	if full {
		width = 0
	}
	return o.presign(ctx, key, fmt.Sprintf("video/snapshot,t_%d,f_jpg,w_%d,h_0,ar_auto", max(ms, 0), width), 15*time.Minute)
}

// CheckURL is a file as WeChat's 内容安全 fetches it (signed for 2 hours,
// within its size limit): an image scaled to 1280, a video's frame at ms,
// an audio file as it is.
func (o *OSS) CheckURL(ctx context.Context, key, kind string, ms int) (string, error) {
	process := "image/resize,m_lfit,w_1280,h_1280,limit_1/auto-orient,1/format,jpg/quality,q_85"
	switch kind {
	case "video":
		process = fmt.Sprintf("video/snapshot,t_%d,f_jpg,w_720,h_0,m_fast", max(ms, 0))
	case "audio":
		return o.InputURL(ctx, key)
	case "image":
	default:
		return "", fmt.Errorf("unsupported check kind")
	}
	r, err := o.client.Presign(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(o.bucket), Key: oss.Ptr(key), Process: oss.Ptr(process)}, func(p *oss.PresignOptions) { p.Expires = 2 * time.Hour })
	if err != nil {
		return "", err
	}
	return r.URL, nil
}
