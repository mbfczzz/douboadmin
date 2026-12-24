package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/wechat"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 截帧: one picture out of the user's own video, to look at (a small one,
// as data) or to keep as a picture material (save: full size). Nothing is
// generated, no model is called and no points are taken.

// framesPerMinute: each rest of the picker's slider reads one frame.
const framesPerMinute = 60

const frameLimitBytes = 30 << 20

// maxFrameAt: no video here is longer, whatever its file says of itself.
const maxFrameAt = 4 * 3600

var errFrameBusy = errors.New("截帧太频繁，请稍后再试")

// stillsReady: the store hands out a video's pictures, or FFmpeg cuts them here.
func (a *Server) stillsReady() bool {
	_, snaps := a.Objects.(interface {
		FrameURL(context.Context, string, int, bool) (string, error)
	})
	return snaps || a.MixTools.FFmpeg != ""
}

func (a *Server) videoFrame(w http.ResponseWriter, r *http.Request) {
	var v struct {
		At   float64 `json:"at"`
		Save bool    `json:"save"`
	}
	if !decode(w, r, &v) {
		return
	}
	id := identity(r)
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	row, err := a.Store.Get(ctx, "assets", r.PathValue("id"))
	var src media.Asset
	if err != nil || row.Owner != id.ID || json.Unmarshal(row.Data, &src) != nil || src.Key == "" || !strings.HasPrefix(src.Type, "video/") {
		fail(w, 404, "视频不存在或已删除")
		return
	}
	if src.SecCheck == "risky" {
		fail(w, 400, "视频未通过内容安全检测，不能截帧")
		return
	}
	if v.At < 0 || v.At > maxFrameAt || (src.Duration > 0 && v.At >= src.Duration) {
		fail(w, 400, "请选择视频时长内的画面")
		return
	}
	if !a.stillLimit.allow(id.ID, time.Now()) {
		fail(w, 429, "截帧太频繁，请稍后再试")
		return
	}
	jpeg, err := a.readFrame(ctx, id.ID, src, v.At, v.Save)
	if errors.Is(err, errFrameBusy) {
		fail(w, 429, err.Error())
		return
	}
	if err != nil {
		slog.Warn("video frame", "asset", row.ID, "at", v.At, "error", err)
		fail(w, 422, "这一秒的画面没读到，请换个时间点重试")
		return
	}
	if !v.Save {
		w.Header().Set("Cache-Control", "private, no-store")
		reply(w, 200, map[string]any{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)})
		return
	}
	name := "视频截图 " + strconv.FormatFloat(v.At, 'f', 1, 64) + " 秒.jpg"
	still, err := a.keepFrame(ctx, core.NewID(), id, row.ID, v.At, name, jpeg)
	if err != nil {
		if errors.Is(err, errSaveFile) {
			fail(w, 503, "截图保存失败，请稍后重试")
		} else {
			dbError(w, err)
		}
		return
	}
	if still, err = a.signedAsset(ctx, still); err != nil {
		dbError(w, err)
		return
	}
	reply(w, 201, still)
}

// keepFrame saves a picture of a video as the user's material, checked as an
// upload is.
func (a *Server) keepFrame(ctx context.Context, asset string, id Identity, video string, at float64, name string, jpeg []byte) (core.Record, error) {
	facts := map[string]any{"imageDigest": fmt.Sprintf("%x", sha256.Sum256(jpeg)), "frameOf": video, "frameAt": at}
	if width, height, err := media.ImageShape(bytes.NewReader(jpeg)); err == nil {
		facts["width"], facts["height"] = width, height
	}
	still, err := a.saveAssetAs(ctx, asset, id.ID, bytes.NewReader(jpeg), name, "image/jpeg", int64(len(jpeg)), facts)
	if err == nil {
		a.checkMedia(ctx, id, wechat.SceneForum, "asset", still.ID, assetFiles(still))
	}
	return still, err
}

// readFrame asks the store for the picture, which never fetches the video
// here. Past the last picture the store answers with the last key frame,
// seconds earlier, and no error: the end is cut from the file itself by
// FFmpeg, as is what the store cannot read.
func (a *Server) readFrame(ctx context.Context, user string, src media.Asset, at float64, full bool) ([]byte, error) {
	store, ok := a.Objects.(interface {
		FrameURL(context.Context, string, int, bool) (string, error)
	})
	tail := src.Duration <= 0 || at >= src.Duration-0.5
	if ok && (!tail || a.MixTools.FFmpeg == "") {
		link, err := store.FrameURL(ctx, src.Key, int(at*1000), full)
		if err == nil {
			var data []byte
			if data, err = fetchFrame(ctx, link); err == nil {
				return data, nil
			}
		}
		if a.MixTools.FFmpeg == "" {
			return nil, err
		}
	}
	return a.cutFrame(ctx, user, src, at, full)
}

// lastPicture asks cutFrame for a video's end, whatever length it claims.
const lastPicture = -1

func (a *Server) cutFrame(ctx context.Context, user string, src media.Asset, at float64, full bool) (data []byte, err error) {
	err = a.cutVideo(ctx, user, src, func(dir, input string) error {
		out := filepath.Join(dir, "still.jpg")
		if at != lastPicture && (src.Duration <= 0 || at < src.Duration-0.11) {
			if data, err = a.MixTools.Still(ctx, input, out, at, full); err == nil {
				return nil
			}
		}
		// The slider's last stop, or past the last picture (the sound may run on).
		from := max(src.Duration-3, 0)
		if data, err = a.MixTools.LastStill(ctx, input, out, from, full); err != nil && from > 0 && ctx.Err() == nil {
			data, err = a.MixTools.LastStill(ctx, input, out, 0, full)
		}
		return err
	})
	return data, err
}

// cutVideo has FFmpeg take something out of a user's video: the file, and a
// folder to work in, are there while cut runs.
func (a *Server) cutVideo(ctx context.Context, user string, src media.Asset, cut func(dir, input string) error) error {
	if a.MixTools.FFmpeg == "" {
		return errors.New("ffmpeg is not installed")
	}
	if !a.frameLimit.allow(user, time.Now()) {
		return errFrameBusy
	}
	select { // one at a time waits for its turn
	case a.frameSlots <- struct{}{}:
		defer func() { <-a.frameSlots }()
	case <-ctx.Done():
		return errFrameBusy
	}
	dir, err := os.MkdirTemp("", "video-frame-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(a.Config.MediaDir, filepath.FromSlash(src.Key))
	if a.Objects != nil {
		if input, err = a.fetchOriginal(ctx, src.Key, filepath.Join(dir, "source")); err != nil {
			if link := (*url.Error)(nil); errors.As(err, &link) {
				err = link.Err // its text would hold the signed address
			}
			return err
		}
	}
	return cut(dir, input)
}

func fetchFrame(ctx context.Context, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("snapshot not reached") // its text would hold the signed address
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, frameLimitBytes+1))
	if err != nil {
		return nil, errors.New("snapshot not read")
	}
	if res.StatusCode != http.StatusOK || len(data) > frameLimitBytes || http.DetectContentType(data) != "image/jpeg" {
		return nil, fmt.Errorf("snapshot HTTP %d", res.StatusCode)
	}
	return data, nil
}
