package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"time"
)

// pictureShot is what a picture shows (asked of 视频理解 once per picture
// and model, kept in video_notes like a video's note), as its one "shot":
// scored with the videos' shots, and matched to the script's sentences.
func (p *Mix) pictureShot(ctx context.Context, j core.Job, a media.MixAsset) (mixplanShot, bool) {
	model := p.Vision.ModelID()
	row, err := p.Store.Get(ctx, "video_notes", a.ID)
	var n videoNote
	switch {
	case err == nil:
		_ = json.Unmarshal(row.Data, &n)
		if n.Model == model && n.Status == "done" && n.Note != "" {
			return mixplanShot{Shot: mixplan.Shot{Score: 5}, said: n.Note, picture: true}, true
		}
		if n.Model == model && n.Status == "failed" && time.Since(n.At) < videoNoteRetry {
			return mixplanShot{}, false
		}
	case !errors.Is(err, core.ErrNotFound):
		return mixplanShot{}, false
	}
	url, err := p.Media.MixInputURL(ctx, a)
	if err != nil {
		return mixplanShot{}, false
	}
	scene, err := p.Vision.Scene(ctx, url)
	n = videoNote{Model: model, Status: "done", Note: scene, StartedAt: time.Now().UTC(), At: time.Now().UTC()}
	if err != nil || scene == "" {
		n.Status, n.Note, n.Error = "failed", "", "图片暂时没能看懂"
	}
	_, _ = p.Store.Put(ctx, "video_notes", core.Record{ID: a.ID, Owner: j.UserID, Data: core.Data(n)}, row.Version)
	return mixplanShot{Shot: mixplan.Shot{Score: 5}, said: scene, picture: true}, n.Status == "done"
}
