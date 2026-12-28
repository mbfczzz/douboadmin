package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"doubo/server/internal/wechat"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// 素材库 (core/mix_library.go): made, filled, cut and tidied here; a mix takes
// it as a pool of slices (mix.pool), so what it was made from stays its own.

func (a *Server) libraryRoutes() {
	a.Mux.HandleFunc("GET /api/mix/libraries", a.auth("user", a.libraries))
	a.Mux.HandleFunc("POST /api/mix/libraries", a.auth("user", a.createLibrary))
	a.Mux.HandleFunc("GET /api/mix/libraries/{id}", a.auth("user", a.library))
	a.Mux.HandleFunc("PUT /api/mix/libraries/{id}", a.auth("user", a.updateLibrary))
}

// librariesReady: the table is there (an API may run before the migration).
func (a *Server) librariesReady(ctx context.Context) bool {
	if a.Media == nil {
		return false
	}
	_, err := a.Store.Get(ctx, "mix_libraries", "")
	return err == nil || errors.Is(err, core.ErrNotFound)
}

// libraryItem is one as the client has it. Files that are gone are left out.
type libraryItem struct {
	ID      string          `json:"id"`
	Version int64           `json:"version"`
	Data    core.MixLibrary `json:"data"`
	Cover   string          `json:"cover"`
	Files   []libraryView   `json:"files,omitempty"` // one library, opened: as Data.Files
}

// libraryView is a material and its slices' pictures ("": use its own cover).
type libraryView struct {
	Asset  core.Record `json:"asset"`
	Frames []string    `json:"frames"`
}

func (a *Server) libraries(w http.ResponseWriter, r *http.Request) {
	rows, err := store.AllRecords(r.Context(), a.Store, "mix_libraries", identity(r).ID)
	if err != nil {
		dbError(w, err)
		return
	}
	out := []libraryItem{}
	for _, row := range rows {
		var l core.MixLibrary
		if json.Unmarshal(row.Data, &l) != nil || l.Deleted {
			continue
		}
		item := libraryItem{ID: row.ID, Version: row.Version, Data: l}
		for _, f := range l.Files {
			if one, asset, err := a.libraryAsset(r.Context(), row.Owner, f.Asset); err == nil {
				item.Cover = a.libraryCover(r.Context(), one, asset)
				break
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(x, y libraryItem) int { return y.Data.ActiveAt.Compare(x.Data.ActiveAt) })
	reply(w, 200, out)
}

func (a *Server) libraryCover(ctx context.Context, row core.Record, asset libraryMaterial) string {
	if asset.clip().Image {
		var v struct{ URL, ThumbnailURL string }
		if row, err := a.signedAsset(ctx, row); err == nil {
			_ = json.Unmarshal(row.Data, &v)
		}
		if v.ThumbnailURL != "" {
			return v.ThumbnailURL
		}
		return v.URL
	}
	return a.Media.SmallFrameAt(ctx, asset.Key, min(1, asset.Duration/2))
}

func (a *Server) createLibrary(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Title string `json:"title"`
	}
	if !decode(w, r, &v) {
		return
	}
	title, ok := a.libraryTitle(w, r, v.Title)
	if !ok {
		return
	}
	rows, err := store.AllRecords(r.Context(), a.Store, "mix_libraries", identity(r).ID)
	if err != nil {
		dbError(w, err)
		return
	}
	have := 0
	for _, row := range rows {
		var l core.MixLibrary
		if json.Unmarshal(row.Data, &l) == nil && !l.Deleted {
			have++
		}
	}
	if have >= core.MaxLibraries {
		fail(w, 400, fmt.Sprintf("最多建 %d 个素材库，请先删掉不用的", core.MaxLibraries))
		return
	}
	l := core.MixLibrary{Title: title, Piece: 2, Files: []core.LibraryFile{}, ActiveAt: time.Now().UTC()}
	row, err := a.Store.Put(r.Context(), "mix_libraries", core.Record{ID: core.NewID(), Owner: identity(r).ID, Data: core.Data(l)}, 0)
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 201, libraryItem{ID: row.ID, Version: row.Version, Data: l})
}

func (a *Server) libraryTitle(w http.ResponseWriter, r *http.Request, title string) (string, bool) {
	if title = clip(strings.TrimSpace(title), 20); title == "" {
		fail(w, 400, "请给素材库起个名字")
		return "", false
	}
	if a.textRisky(r, wechat.SceneForum, title) {
		fail(w, 400, unsafeText)
		return "", false
	}
	return title, true
}

func (a *Server) ownLibrary(w http.ResponseWriter, r *http.Request) (row core.Record, l core.MixLibrary, ok bool) {
	row, err := a.Store.Get(r.Context(), "mix_libraries", r.PathValue("id"))
	if err == nil && (row.Owner != identity(r).ID || json.Unmarshal(row.Data, &l) != nil || l.Deleted) {
		err = core.ErrNotFound
	}
	switch {
	case errors.Is(err, core.ErrNotFound):
		fail(w, 404, "素材库不存在或已删除")
	case err != nil:
		dbError(w, err)
	}
	return row, l, err == nil
}

func (a *Server) library(w http.ResponseWriter, r *http.Request) {
	row, l, ok := a.ownLibrary(w, r)
	if !ok {
		return
	}
	a.replyLibrary(w, r, row, l)
}

func (a *Server) replyLibrary(w http.ResponseWriter, r *http.Request, row core.Record, l core.MixLibrary) {
	ctx := r.Context()
	item := libraryItem{ID: row.ID, Version: row.Version, Data: l, Files: []libraryView{}}
	item.Data.Files, item.Data.Slices = []core.LibraryFile{}, 0
	for _, f := range l.Files {
		one, asset, err := a.libraryAsset(ctx, row.Owner, f.Asset)
		if err == nil {
			one, err = a.signedAsset(ctx, one)
		}
		switch {
		case errors.Is(err, errLibraryGone):
			continue
		case err != nil: // not said to be gone, which a save would then keep
			dbError(w, err)
			return
		}
		frames := make([]string, mixplan.Slices(asset.clip(), l.Piece))
		for k := range frames {
			if !asset.clip().Image {
				frames[k] = a.Media.SmallFrameAt(ctx, asset.Key, min(asset.Duration*0.95, (float64(k)+0.5)*l.Piece))
			}
		}
		item.Data.Files = append(item.Data.Files, f)
		item.Data.Slices += len(frames) - len(f.Off)
		item.Files = append(item.Files, libraryView{Asset: one, Frames: frames})
	}
	reply(w, 200, item)
}

// PUT /api/mix/libraries/{id}: its name, how long a slice is, its files with
// their marks, or that it is deleted; only what is given changes. agreed names
// the files, fetched by a link, that the user says they may use.
func (a *Server) updateLibrary(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Version int64               `json:"version"`
		Title   *string             `json:"title"`
		Piece   *float64            `json:"piece"`
		Files   *[]core.LibraryFile `json:"files"`
		Agreed  []string            `json:"agreed"`
		Deleted bool                `json:"deleted"`
	}
	if !decode(w, r, &v) {
		return
	}
	row, l, ok := a.ownLibrary(w, r)
	if !ok {
		return
	}
	if v.Version != row.Version {
		dbError(w, core.ErrConflict)
		return
	}
	if v.Title != nil {
		if l.Title, ok = a.libraryTitle(w, r, *v.Title); !ok {
			return
		}
	}
	if v.Piece != nil && *v.Piece != l.Piece {
		if !slices.Contains(mixplan.PoolPieces, *v.Piece) {
			fail(w, 400, "请选择可用的切片时长")
			return
		}
		l.Piece = *v.Piece // the slices are others now: none is marked
		for i := range l.Files {
			l.Files[i].Off, l.Files[i].Open, l.Files[i].End = nil, nil, nil
		}
		if v.Files != nil {
			fail(w, 400, "请先改切片时长，再整理碎片")
			return
		}
	}
	was := l.Files
	if v.Files != nil {
		l.Files = libraryFiles(was, *v.Files, v.Agreed)
	}
	if !v.Deleted {
		if err := a.checkLibrary(r.Context(), row.Owner, &l, was); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	l.Deleted, l.ActiveAt = v.Deleted, time.Now().UTC()
	saved, err := a.Store.Put(r.Context(), "mix_libraries", core.Record{ID: row.ID, Owner: row.Owner, Data: core.Data(l)}, row.Version)
	if err != nil {
		dbError(w, err)
		return
	}
	if v.Deleted {
		reply(w, 200, map[string]any{"deleted": true})
		return
	}
	a.replyLibrary(w, r, saved, l)
}
