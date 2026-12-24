package api

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

var errSaveFile = errors.New("asset file not saved")

// Upload limits: videos (a whole phone recording for 一键复刻) and the rest.
const (
	videoUploadLimit = 500 << 20
	fileUploadLimit  = 50 << 20
)

var assetExts = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "video/mp4": ".mp4", "audio/mpeg": ".mp3", "audio/wave": ".wav", "audio/x-wav": ".wav"}

// saveAsset stores an uploaded file for owner (OSS, or local media in
// development) and records it as that user's asset.
func (a *Server) saveAsset(ctx context.Context, owner string, file io.Reader, name, typ string, size int64, facts map[string]any) (core.Record, error) {
	return a.saveAssetAs(ctx, core.NewID(), owner, file, name, typ, size, facts)
}

func (a *Server) saveAssetAs(ctx context.Context, id, owner string, file io.Reader, name, typ string, size int64, facts map[string]any) (core.Record, error) {
	key := "uploads/" + owner + "/" + id + assetExts[typ]
	assetURL := ""
	var e error
	if a.Objects != nil {
		// A file kept under an id of its own making (a video's last frame) may be there from a try that
		// ended before its record was written: the store refuses to write it twice, and it is the same file.
		if e = a.Objects.Put(ctx, key, file, typ); e != nil && strings.Contains(e.Error(), "FileAlreadyExists") {
			e = nil
		}
	} else if a.Config.Production {
		e = errors.New("OSS 存储尚未配置")
	} else {
		full := filepath.Join(a.Config.MediaDir, filepath.FromSlash(key))
		if e = os.MkdirAll(filepath.Dir(full), 0700); e == nil {
			var out *os.File
			out, e = os.OpenFile(full, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
			if e == nil {
				_, e = io.Copy(out, file)
				if ce := out.Close(); e == nil {
					e = ce
				}
			}
		}
		assetURL = "/media/" + key
	}
	if e != nil {
		slog.Error("upload failure", "error", e)
		return core.Record{}, errSaveFile
	}
	// Save measured facts, including the image digest, with the first version.
	// A later metadata update may lose a race with an asynchronous review.
	data := map[string]any{"name": filepath.Base(name), "url": assetURL, "key": key, "type": typ, "size": size}
	maps.Copy(data, facts)
	return a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: owner, Data: core.Data(data)}, 0)
}
