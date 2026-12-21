package api

import (
	"context"
	"crypto/sha256"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/wechat"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

func (a *Server) upload(w http.ResponseWriter, r *http.Request) {
	if a.Config.Production && a.Objects == nil {
		if identity(r).Role == "admin" {
			fail(w, 503, "请先在后台系统设置中配置 OSS 存储")
		} else {
			fail(w, 503, errNotReady.Error())
		}
		return
	}
	avatar := r.URL.Query().Get("purpose") == "avatar" || r.URL.Query().Get("purpose") == "cover"
	// Videos may be up to 500 MB (一键复刻 takes whole phone recordings);
	// other files stay at 50 MB, checked once the type is known.
	limit := int64(videoUploadLimit)
	message := "文件不能超过 500 MB"
	if avatar {
		limit = 5 << 20
		message = "图片不能超过 5 MB"
	} else {
		// A large upload outlasts the server's 90-second request window.
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(workUploadWindow))
		_ = rc.SetWriteDeadline(time.Now().Add(workUploadWindow))
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	if e := r.ParseMultipartForm(2 << 20); e != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		fail(w, 400, "上传失败，"+message)
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, e := r.FormFile("file")
	if e != nil {
		fail(w, 400, "请选择文件")
		return
	}
	defer file.Close()
	if header.Size > limit {
		fail(w, 400, message)
		return
	}
	head := make([]byte, 512)
	n, _ := file.Read(head)
	_, _ = file.Seek(0, 0)
	typ := http.DetectContentType(head[:n])
	sniffed := false
	if typ == "application/octet-stream" {
		more := make([]byte, 4096)
		m, _ := io.ReadFull(file, more)
		_, _ = file.Seek(0, 0)
		if sniffed = media.SniffMP3(more[:m]); sniffed {
			typ = "audio/mpeg" // an MP3 without an ID3 tag (a recording)
		}
	}
	if avatar && !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, typ) {
		fail(w, 400, "图片仅支持 JPG、PNG 和 WebP")
		return
	}
	if _, ok := assetExts[typ]; !ok {
		fail(w, 400, "支持 JPG、PNG、WebP、MP4、MP3 和 WAV")
		return
	}
	if !strings.HasPrefix(typ, "video/") && header.Size > fileUploadLimit {
		fail(w, 400, "文件不能超过 50 MB（视频可到 500 MB）")
		return
	}
	// Read here so 参考视频计费 and 生成同款 never fetch a large video again.
	facts := map[string]any{}
	if strings.HasPrefix(typ, "video/") {
		if length, err := media.MP4Duration(file); err == nil && length > 0 {
			facts["duration"] = length
		}
		if w, h, err := media.MP4Shape(file); err == nil {
			facts["width"], facts["height"] = w, h
		}
		_, _ = file.Seek(0, 0)
	} else if strings.HasPrefix(typ, "audio/") {
		length, err := media.AudioDuration(file, typ)
		if err == nil && length > 0 {
			facts["duration"] = length // 参考音频 lengths are checked on submit
		} else if sniffed { // taken for an MP3 by its first frames, yet no length: not one
			fail(w, 400, "支持 JPG、PNG、WebP、MP4、MP3 和 WAV")
			return
		}
		_, _ = file.Seek(0, 0)
	} else if strings.HasPrefix(typ, "image/") {
		// Two uploads of the same picture get different asset IDs. Finish
		// hashing the local multipart file without rereading it from OSS.
		sum := sha256.New()
		reader := io.TeeReader(file, sum)
		if w, h, err := media.ImageShape(reader); err == nil {
			facts["width"], facts["height"] = w, h
		}
		if _, err := io.Copy(io.Discard, reader); err != nil {
			fail(w, 400, "无法读取图片，请重新上传")
			return
		}
		facts["imageDigest"] = fmt.Sprintf("%x", sum.Sum(nil))
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			fail(w, 400, "无法读取图片，请重新上传")
			return
		}
	}
	row, e := a.saveAsset(r.Context(), identity(r).ID, file, header.Filename, typ, header.Size, facts)
	if e != nil {
		if errors.Is(e, errSaveFile) {
			fail(w, 503, "文件保存失败")
		} else {
			dbError(w, e)
		}
		return
	}
	if strings.HasPrefix(typ, "image/") {
		row = a.syncImageShape(r.Context(), row)
	}
	scene := wechat.SceneForum
	if avatar {
		scene = wechat.SceneProfile
	}
	a.checkMedia(r.Context(), identity(r), scene, "asset", row.ID, assetFiles(row))
	if row, e = a.signedAsset(r.Context(), row); e != nil {
		dbError(w, e)
		return
	}
	reply(w, 201, row)
}

func (a *Server) syncImageShape(ctx context.Context, row core.Record) core.Record {
	shaper, ok := a.Objects.(interface {
		ImageShape(context.Context, string) (int, int, error)
	})
	var saved media.Asset
	if !ok || json.Unmarshal(row.Data, &saved) != nil {
		return row
	}
	w, h, err := shaper.ImageShape(ctx, saved.Key)
	if err != nil || w < 1 || h < 1 || w == saved.Width && h == saved.Height {
		return row
	}
	a.keepAssetFacts(ctx, row, map[string]any{"width": w, "height": h})
	if fresh, err := a.Store.Get(ctx, "assets", row.ID); err == nil {
		return fresh
	}
	return row
}

func (a *Server) asset(w http.ResponseWriter, r *http.Request) {
	row, err := a.Store.Get(r.Context(), "assets", r.PathValue("id"))
	if err != nil {
		dbError(w, err)
		return
	}
	if row.Owner != identity(r).ID {
		fail(w, 404, "素材不存在或已删除")
		return
	}
	if row, err = a.signedAsset(r.Context(), row); err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, row)
}

// signedAsset signs the file URL and a small cover (a video's first frame,
// a picture scaled to 640) so reference strips and material rows show a
// thumbnail, not the whole original; previews still use the URL. A picture
// too large for OSS to scale has none (the original is shown).
func (a *Server) signedAsset(ctx context.Context, row core.Record) (core.Record, error) {
	var data map[string]any
	if json.Unmarshal(row.Data, &data) != nil {
		return row, fmt.Errorf("invalid asset")
	}
	delete(data, "imageDigest")
	if a.Objects == nil {
		row.Data = core.Data(data)
		return row, nil
	}
	key, _ := data["key"].(string)
	u, err := a.Objects.URL(ctx, key)
	if err != nil {
		return row, err
	}
	data["url"] = u
	typ, _ := data["type"].(string)
	kind, _, _ := strings.Cut(typ, "/")
	if kind == "image" {
		var asset media.Asset
		if json.Unmarshal(row.Data, &asset) != nil || !media.Resizable(asset.Size, asset.Width, asset.Height) {
			kind = ""
		}
	}
	if kind == "video" || kind == "image" {
		if s, ok := a.Objects.(interface {
			Thumbnail(context.Context, string, string) (string, error)
		}); ok {
			if cover, e := s.Thumbnail(ctx, key, kind); e == nil && cover != "" {
				data["thumbnailUrl"] = cover
			}
		}
	}
	row.Data = core.Data(data)
	return row, nil
}
