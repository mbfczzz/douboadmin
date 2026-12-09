package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"net/http"
	"strings"
)

// GET /api/works/materials?kind=image|video&page=: the user's own finished
// works as materials (one per picture or video, as /api/assets/{id} reads
// them), to use again in 创作, AI混剪 and Agent without uploading: none
// deleted, taken down by 内容安全 or whose file is gone. Paged by works.
func (a *Server) workMaterials(w http.ResponseWriter, r *http.Request) {
	q, ok := jobQuery(w, r)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "image" && kind != "video" {
		fail(w, 400, "素材类型无效")
		return
	}
	user, ctx := identity(r).ID, r.Context()
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Works: true, Deleted: "active", Kind: kind, Page: q.Page, Size: q.Size})
	if err != nil {
		dbError(w, err)
		return
	}
	items := []core.Record{}
	for _, j := range page.Items {
		refs, _ := core.ResultRefs(j.Result)
		if a.presentJob(ctx, &j); j.Blocked || j.Deleted {
			continue
		}
		for _, ref := range refs {
			if item, ok := a.workMaterial(ctx, user, ref, kind, j); ok {
				items = append(items, item)
			}
		}
	}
	reply(w, 200, map[string]any{"items": items, "page": page.Page, "size": page.Size, "total": page.Total, "more": page.Page*page.Size < page.Total})
}

// workMaterial: one result file as a material (its own asset row: the
// signed address and cover a reference shows), if it is still usable.
func (a *Server) workMaterial(ctx context.Context, user, ref, kind string, j core.Job) (core.Record, bool) {
	id, isAsset := strings.CutPrefix(ref, "asset:")
	if !isAsset {
		return core.Record{}, false
	}
	row, err := a.Store.Get(ctx, "assets", id)
	if err != nil || row.Owner != user {
		return core.Record{}, false
	}
	var asset media.Asset
	if json.Unmarshal(row.Data, &asset) != nil || asset.SecCheck == "risky" {
		return core.Record{}, false
	}
	typ, _, _ := strings.Cut(asset.Type, "/")
	if (typ != "image" && typ != "video") || (kind != "" && typ != kind) {
		return core.Record{}, false
	}
	data := map[string]any{"type": asset.Type, "size": asset.Size, "duration": asset.Duration, "width": asset.Width, "height": asset.Height,
		"name": workName(j, typ), "work": j.ID, "createdAt": j.CreatedAt}
	if a.Media != nil {
		data["url"], _ = a.Media.URL(ctx, ref)
		data["thumbnailUrl"], _ = a.Media.Thumbnail(ctx, ref, typ)
	}
	return core.Record{ID: id, Owner: user, Data: core.Data(data), CreatedAt: j.CreatedAt}, true
}

// workName: what the work is called where it is used again.
func workName(j core.Job, typ string) string {
	name := strings.TrimSpace(j.TemplateTitle)
	if name == "" {
		name = strings.TrimSpace(j.Input.Prompt)
	}
	if r := []rune(name); len(r) > 16 {
		name = string(r[:16]) + "…"
	}
	if name == "" {
		name = map[string]string{"image": "我的图片作品", "video": "我的视频作品"}[typ]
	}
	return name
}

// blockWorkFiles: a work 内容安全 took down can no longer be used as a
// material either (its result files are marked as a refused upload is).
func (a *Server) blockWorkFiles(ctx context.Context, jobID, reason string) error {
	j, err := a.Store.Job(ctx, jobID)
	if err != nil {
		return nil // gone: nothing to use
	}
	refs, _ := core.ResultRefs(j.Result)
	for _, ref := range refs {
		if id, ok := strings.CutPrefix(ref, "asset:"); ok {
			if row, err := a.Store.Get(ctx, "assets", id); err != nil || strings.Contains(string(row.Data), `"secCheck":"risky"`) {
				continue // gone, or marked already (a start again writes nothing)
			}
			if err := a.markRecord(ctx, "assets", id, "", map[string]any{"secCheck": "risky", "secReason": reason}); err != nil {
				return err
			}
		}
	}
	return nil
}

// BlockTakenDownWorkFiles marks the files of works taken down before their
// files were (at start; safe to run again).
func (a *Server) BlockTakenDownWorkFiles(ctx context.Context) (int, error) {
	rows, err := store.AllRecords(ctx, a.Store, "work_meta", "")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, row := range rows {
		var meta struct {
			Blocked     bool   `json:"blocked"`
			BlockReason string `json:"blockReason"`
		}
		if json.Unmarshal(row.Data, &meta) == nil && meta.Blocked {
			if err := a.blockWorkFiles(ctx, row.ID, meta.BlockReason); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
