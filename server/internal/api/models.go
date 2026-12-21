package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
)

func (a *Server) model(ctx context.Context, id string) (core.Model, error) {
	r, err := a.Store.Get(ctx, "models", id)
	var m core.Model
	if err == nil {
		err = json.Unmarshal(r.Data, &m)
	}
	return m.Effective(), err
}

func (a *Server) models(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("page") {
		a.modelPage(w, r)
		return
	}
	rows, err := store.AllRecords(r.Context(), a.Store, "models", "")
	if err != nil {
		dbError(w, err)
		return
	}
	out := []core.Record{}
	jobs, err := a.Store.Jobs(r.Context(), "")
	if err != nil {
		dbError(w, err)
		return
	}
	counts := map[string]int{}
	for _, j := range jobs {
		counts[j.Input.Model]++
	}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) == nil && !m.Deleted {
			m.RecentJobs = counts[m.ID]
			row.Data = core.Data(m)
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		var x, y core.Model
		_ = json.Unmarshal(out[i].Data, &x)
		_ = json.Unmarshal(out[j].Data, &y)
		if x.Sort == y.Sort {
			return out[i].ID < out[j].ID
		}
		return x.Sort < y.Sort
	})
	reply(w, 200, out)
}

func (a *Server) checkRemakeEditSetting(ctx context.Context, original core.Model, settings core.ModelSettings) error {
	if settings.RemakeVideoEdit == nil || !*settings.RemakeVideoEdit {
		return nil
	}
	next := original
	next.Settings = settings
	next = next.Effective()
	if !next.RemakeEditEnabled() || !slices.Contains(next.ReferenceTypes, "video") {
		return errors.New("视频编辑需要支持原片输入的中转模型，请检查生成模式和参考视频权限")
	}
	// Unrelated operations, including taking a model offline, must not
	// depend on the current availability of Managed.
	if !original.RemakeEditEnabled() {
		cards := a.editCatalog(ctx, true)
		if cards == nil {
			return errors.New("暂时无法核实中转站的视频编辑能力，请稍后再试")
		}
		if cards[original.Key] == nil {
			return errors.New("中转站未开放视频编辑，请核对供应商线路的视频编辑开关")
		}
	}
	return nil
}

func (a *Server) saveModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int64      `json:"version"`
		Data    core.Model `json:"data"`
	}
	if !decode(w, r, &in) {
		return
	}
	old, err := a.Store.Get(r.Context(), "models", r.PathValue("id"))
	if err != nil {
		dbError(w, err)
		return
	}
	var m core.Model
	if json.Unmarshal(old.Data, &m) != nil {
		fail(w, 500, "模型数据无效")
		return
	}
	d := in.Data
	// A pre-upgrade admin client may omit either flag when saving other settings.
	if d.Settings.VideoTimeoutMinutes == nil {
		d.Settings.VideoTimeoutMinutes = m.Settings.VideoTimeoutMinutes
	}
	if d.Settings.RemakeReference == nil {
		d.Settings.RemakeReference = m.Settings.RemakeReference
	}
	if d.Settings.RemakeVideoEdit == nil {
		d.Settings.RemakeVideoEdit = m.Settings.RemakeVideoEdit
	}
	// Older forms omit priority. Preserve it only within the same usable mode.
	priority := d.Settings.RemakePreferred
	if priority == nil {
		priority = m.Settings.RemakePreferred
	}
	if priority != nil && *priority {
		next := m
		next.Settings = d.Settings
		next = next.Effective()
		ref := !next.EditOnly() && slices.Contains(next.Modes, "omni_ref") && (d.Settings.RemakeReference == nil || *d.Settings.RemakeReference)
		eligible := next.Kind == "video" && slices.Contains(next.ReferenceTypes, "video") && (ref || next.RemakeEditEnabled())
		if d.Settings.RemakePreferred == nil {
			if eligible && next.RemakeEditEnabled() == m.RemakeEditEnabled() {
				d.Settings.RemakePreferred = priority
			}
		} else if !eligible {
			fail(w, 400, "请先开启可用的参考复刻或视频编辑，再设置复刻优先")
			return
		}
	}
	if err := d.Settings.Validate(m); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(d.Name) == "" || len([]rune(d.Name)) > 100 || d.Sort < 0 || d.Points < 0 || math.IsNaN(d.Points) || math.IsInf(d.Points, 0) || d.Points > 1e9 {
		fail(w, 400, "名称、排序或积分设置无效")
		return
	}
	if d.Published && (!m.Supported() || !m.Available) {
		fail(w, 400, "此模型暂不能上架到小程序")
		return
	}
	if err := a.checkRemakeEditSetting(r.Context(), m, d.Settings); err != nil {
		fail(w, 400, err.Error())
		return
	}
	// Upstream keys and capability definitions cannot be forged by an admin form.
	m.Name = strings.TrimSpace(d.Name)
	m.Sort = d.Sort
	m.Points = d.Points
	m.Published = d.Published
	m.Settings = d.Settings
	row, err := a.Store.Put(r.Context(), "models", core.Record{ID: old.ID, Data: core.Data(m)}, in.Version)
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, row)
}

func (a *Server) syncModels(w http.ResponseWriter, r *http.Request) {
	if !a.Relay.Ready() {
		fail(w, 503, "请先在服务端配置中转地址和密钥")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), catalogTimeout)
	defer cancel()
	models, err := a.Relay.Catalog(ctx)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	// Only models 豆播 does not have yet are added (上架 when supported);
	// a model already here, by its ID, is left exactly as it is: its name,
	// shelf state, prices, capabilities and availability are the operator's.
	var added, kept, conflicts int
	for _, m := range models {
		if _, _, direct := core.DirectChat(m.Key); direct || core.ArkDirect(m.Key) || core.MixModel(m.Key) {
			continue // a relay key looking like a built-in model's is never taken for one
		}
		_, e := a.Store.Get(ctx, "models", m.ID)
		switch {
		case e == nil:
			kept++
			continue
		case !errors.Is(e, core.ErrNotFound):
			dbError(w, e)
			return
		}
		prepareImportedModel(&m, core.Model{})
		if _, e = a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); e != nil {
			conflicts++
			continue
		}
		added++
	}
	reply(w, 200, map[string]int{"total": len(models), "created": added, "kept": kept, "conflicts": conflicts})
}

func (a *Server) deleteRecord(ns string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Version int64 `json:"version"`
		}
		if !decode(w, r, &in) {
			return
		}
		row, err := a.Store.Get(r.Context(), ns, r.PathValue("id"))
		if err != nil {
			dbError(w, err)
			return
		}
		var v map[string]any
		if json.Unmarshal(row.Data, &v) != nil {
			fail(w, 500, "记录格式无效")
			return
		}
		v["deleted"] = true
		v["published"] = false
		row.Data = core.Data(v)
		if _, err = a.Store.Put(r.Context(), ns, row, in.Version); err != nil {
			dbError(w, err)
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}
}
