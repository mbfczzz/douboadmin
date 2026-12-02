package objectstore

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Display images (template covers) are resized by OSS before download and
// their signed URL is reused for a while: original uploads can be several
// MB, and a fresh signature on every list request defeats the client's
// image cache. CDN links are already the same through a window (cdn.go).
const (
	imageURLLife  = 30 * time.Minute
	imageURLReuse = 20 * time.Minute
)

type signedURL struct {
	url    string
	expiry time.Time
}

var imageURLs sync.Map // store instance|bucket|key|width → signedURL

func (o *OSS) ImageURL(ctx context.Context, key string, width int) (string, error) {
	if width < 64 || width > 2048 {
		return "", fmt.Errorf("invalid image width")
	}
	// Original format kept (PNG covers keep their transparency).
	process := fmt.Sprintf("image/resize,m_lfit,w_%d,limit_1/auto-orient,1/quality,q_82", width)
	if o.cdn != nil {
		return o.cdn.sign(key, process), nil
	}
	// The store instance is part of the key: rotated credentials build a new
	// store, so URLs signed with the old key are never handed out again.
	id := fmt.Sprintf("%p|%s|%s|%d", o, o.bucket, key, width)
	if v, ok := imageURLs.Load(id); ok && time.Until(v.(signedURL).expiry) > imageURLLife-imageURLReuse {
		return v.(signedURL).url, nil
	}
	u, err := o.presign(ctx, key, process, imageURLLife)
	if err != nil {
		return "", err
	}
	imageURLs.Store(id, signedURL{u, time.Now().Add(imageURLLife)})
	return u, nil
}
