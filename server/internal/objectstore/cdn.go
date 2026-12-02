package objectstore

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Files users open come from 阿里云 CDN (回源 to this private bucket through
// 「OSS 私有 Bucket 回源」) with URL 鉴权 A 方式 instead of OSS signatures.
// Links for outside services (models, WeChat 内容安全), the server's own
// downloads (DirectURL) and the long-lived built-in icons stay OSS-signed.
type cdn struct{ domain, key string }

// WithCDN is the store delivering user-facing links from domain (such as
// cdn.mbygkj.com), signed with the CDN's URL 鉴权 key; without either it is
// the store as it was.
func (o *OSS) WithCDN(domain, key string) *OSS {
	if domain == "" || key == "" {
		return o
	}
	c := *o
	c.cdn = &cdn{domain: domain, key: key}
	return &c
}

var cdnNow = time.Now

// cdnWindow: a file has one link through each window. Clients compare links
// to keep a picture or a playing video; released builds compare them whole
// (auth_key included), so a new link on every list refresh would reload every
// thumbnail and restart the video. Issued at most cdnWindow after its
// timestamp, a link still has 有效时长 (3600 s, never under 1800 s) minus ten
// minutes, more than the clients reuse it.
const cdnWindow = 10 * 60

// sign is the A 方式 link: auth_key=timestamp-rand-uid-md5hash, the hash of
// "URI-timestamp-rand-uid-key"; the CDN accepts it for its own 有效时长 from
// timestamp. rand is 0 as in 阿里云's own example: the timestamp, not the
// nonce, makes a link expire. process (缩略图) goes to OSS as x-oss-process,
// the one parameter the CDN keeps in its cache key.
func (c *cdn) sign(key, process string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	path := "/" + strings.Join(parts, "/")
	query := ""
	if process != "" {
		query = "x-oss-process=" + url.QueryEscape(process) + "&"
	}
	ts := cdnNow().Unix() / cdnWindow * cdnWindow
	return "https://" + c.domain + path + "?" + query + "auth_key=" + authKey(path, ts, "0", c.key)
}

// authKey is 阿里云 CDN's A 方式 value for path (uid 0).
func authKey(path string, ts int64, nonce, key string) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s-%d-%s-0-%s", path, ts, nonce, key)))
	return fmt.Sprintf("%d-%s-0-%x", ts, nonce, sum)
}

// DirectURL is a stored file for the server's own download: OSS-signed for
// 15 minutes, never through the CDN (no cache to fill, no CDN traffic).
func (o *OSS) DirectURL(ctx context.Context, key string) (string, error) {
	return o.presign(ctx, key, "", 15*time.Minute)
}
