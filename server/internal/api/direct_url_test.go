package api

import (
	"context"
	"io"
	"strings"
	"testing"
)

type cdnObjects struct{}

func (cdnObjects) Put(context.Context, string, io.Reader, string) error { return nil }
func (cdnObjects) URL(_ context.Context, key string) (string, error) {
	return "https://cdn.test/" + key + "?auth_key=1", nil
}
func (cdnObjects) DirectURL(_ context.Context, key string) (string, error) {
	return "https://bucket.oss-cn-shanghai.aliyuncs.com/" + key, nil
}

// The server's own downloads (一键复刻's original, a video's size) read OSS
// itself, never the CDN users are sent to.
func TestServerDownloadsBypassTheCDN(t *testing.T) {
	a, _, _ := setup(t)
	a.Objects = cdnObjects{}
	if u, _ := a.directURL(t.Context(), "uploads/v.mp4"); u != "https://bucket.oss-cn-shanghai.aliyuncs.com/uploads/v.mp4" {
		t.Fatal(u)
	}
	// A share code's QR picture: the CDN for users, OSS for the image the
	// server streams itself (下载分享卡片).
	shown, _ := a.qrURL(t.Context(), "ABCD2345", false)
	streamed, _ := a.qrURL(t.Context(), "ABCD2345", true)
	if !strings.HasPrefix(shown, "https://cdn.test/system/share-codes/") || !strings.HasPrefix(streamed, "https://bucket.oss-cn-shanghai.aliyuncs.com/system/share-codes/") {
		t.Fatal(shown, streamed)
	}
	a.Objects = &countingObjects{} // a store without DirectURL: its URL
	if _, err := a.directURL(t.Context(), "uploads/v.mp4"); err != nil {
		t.Fatal(err)
	}
}
