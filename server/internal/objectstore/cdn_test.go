package objectstore

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 阿里云's own A 方式 example: /video/standard/test.mp4, 1444435200, rand 0,
// uid 0, key aliyuncdnexp1234.
func TestAuthKeyMatchesTheDocumentedExample(t *testing.T) {
	if got := authKey("/video/standard/test.mp4", 1444435200, "0", "aliyuncdnexp1234"); got != "1444435200-0-0-23bf85053008f5c0e791667a313e28ce" {
		t.Fatal(got)
	}
}

func TestUserLinksComeFromTheCDNOthersStayOnOSS(t *testing.T) {
	ctx := context.Background()
	cdnNow = func() time.Time { return time.Unix(1764000000, 0) }
	t.Cleanup(func() { cdnNow = time.Now })
	plain := New("cn-shanghai", "fixture-bucket", "fixture-key", "fixture-secret")
	if plain.WithCDN("", "k") != plain || plain.WithCDN("cdn.test", "") != plain {
		t.Fatal("a half-set CDN changed the store")
	}
	s := plain.WithCDN("cdn.test", "secretKey123")
	check := func(link, wantPath, wantProcess string) {
		t.Helper()
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Host != "cdn.test" || u.EscapedPath() != wantPath {
			t.Fatal(link)
		}
		q := u.Query()
		if q.Get("x-oss-process") != wantProcess || q.Get("x-oss-signature") != "" {
			t.Fatal("process or an OSS signature", link)
		}
		parts := strings.Split(q.Get("auth_key"), "-")
		ts, _ := strconv.ParseInt(parts[0], 10, 64)
		if len(parts) != 4 || ts != 1764000000 || parts[2] != "0" || q.Get("auth_key") != authKey(wantPath, ts, parts[1], "secretKey123") {
			t.Fatal("auth_key", q.Get("auth_key"))
		}
	}
	link, _ := s.URL(ctx, "uploads/wx-1/a b.mp4")
	check(link, "/uploads/wx-1/a%20b.mp4", "")
	thumb, _ := s.Thumbnail(ctx, "results/r.mp4", "video")
	check(thumb, "/results/r.mp4", "video/snapshot,t_0,f_jpg,w_640,h_0,m_fast")
	cover, _ := s.ImageURL(ctx, "assets/cover.png", 720)
	check(cover, "/assets/cover.png", "image/resize,m_lfit,w_720,limit_1/auto-orient,1/quality,q_82")
	if again, _ := s.ImageURL(ctx, "assets/cover.png", 720); again != cover {
		t.Fatal("cover link not reused: client image caches would miss")
	}
	// One link per file through a window: the released build compares links
	// whole and would reload (or restart a video) on every new one.
	cdnNow = func() time.Time { return time.Unix(1764000000+cdnWindow-1, 0) }
	if same, _ := s.URL(ctx, "uploads/wx-1/a b.mp4"); same != link {
		t.Fatal("a new link within the window", same, link)
	}
	cdnNow = func() time.Time { return time.Unix(1764000000+cdnWindow, 0) }
	next, _ := s.URL(ctx, "uploads/wx-1/a b.mp4")
	if next == link || !strings.Contains(next, fmt.Sprintf("auth_key=%d-", 1764000000+cdnWindow)) {
		t.Fatal("the next window keeps the old link", next)
	}
	// Outside services, the server's own downloads and the 24-hour icons: OSS.
	for name, get := range map[string]func() (string, error){
		"direct": func() (string, error) { return s.DirectURL(ctx, "uploads/a.mp4") },
		"input":  func() (string, error) { return s.InputURL(ctx, "uploads/a.mp4") },
		"check":  func() (string, error) { return s.CheckURL(ctx, "uploads/a.jpg", "image", 0) },
		"icon":   func() (string, error) { return s.IconURL(ctx, "system/model-icons/a.png") },
	} {
		link, err := get()
		if u, _ := url.Parse(link); err != nil || !strings.HasSuffix(u.Host, "aliyuncs.com") || u.Query().Get("x-oss-signature") == "" {
			t.Fatal(name, link, err)
		}
	}
	if u, _ := plain.URL(ctx, "uploads/a.mp4"); !strings.Contains(u, "aliyuncs.com") {
		t.Fatal("without a CDN links are OSS-signed", u)
	}
}

func TestASmallFrameIsTheSameMomentOnlySmaller(t *testing.T) {
	s := New("cn-shanghai", "fixture-bucket", "fixture-key", "fixture-secret").WithCDN("cdn.test", "secretKey123")
	for want, make := range map[string]func(context.Context, string, int) (string, error){"w_640": s.ThumbnailAt, "w_240": s.SmallFrameAt} {
		link, err := make(t.Context(), "u/v.mp4", 4500)
		if u, _ := url.Parse(link); err != nil || u.Query().Get("x-oss-process") != "video/snapshot,t_4500,f_jpg,"+want+",h_0" {
			t.Error(link, err)
		}
	}
}
