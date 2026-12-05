package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

const templateCategoryOrderNS = "template_category_order"

type templateCategoryOrder struct {
	Items []string `json:"items"`
}

func (a *Server) templateCategoryNames(ctx context.Context) ([]string, error) {
	rows, err := store.AllRecords(ctx, a.Store, "templates", "")
	if err != nil {
		return nil, err
	}
	seen, categories := map[string]bool{}, []string{}
	for _, row := range rows {
		var t core.Template
		if json.Unmarshal(row.Data, &t) == nil && t.Kind == "video" && !t.Deleted && t.Category != "" && !seen[t.Category] {
			seen[t.Category] = true
			categories = append(categories, t.Category)
		}
	}
	return categories, nil
}

func (a *Server) templateCategoryOrder(ctx context.Context) ([]string, int64, error) {
	row, err := a.Store.Get(ctx, templateCategoryOrderNS, "global")
	if errors.Is(err, core.ErrNotFound) {
		return slices.Clone(core.TemplateCategoryOrder), 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var value templateCategoryOrder
	if err = json.Unmarshal(row.Data, &value); err != nil {
		return nil, 0, err
	}
	return value.Items, row.Version, nil
}

func (a *Server) sortTemplateCategories(ctx context.Context, categories []string) error {
	order, _, err := a.templateCategoryOrder(ctx)
	if err == nil {
		core.SortCategoriesBy(categories, order)
	}
	return err
}

func (a *Server) templateCategoryOrderView(w http.ResponseWriter, r *http.Request) {
	items, err := a.templateCategoryNames(r.Context())
	if err != nil {
		dbError(w, err)
		return
	}
	order, version, err := a.templateCategoryOrder(r.Context())
	if err != nil {
		dbError(w, err)
		return
	}
	core.SortCategoriesBy(items, order)
	reply(w, 200, map[string]any{"items": items, "version": version})
}

func (a *Server) saveTemplateCategoryOrder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Version int64    `json:"version"`
		Items   []string `json:"items"`
	}
	if !decode(w, r, &input) {
		return
	}
	current, err := a.templateCategoryNames(r.Context())
	if err != nil {
		dbError(w, err)
		return
	}
	want, seen := map[string]bool{}, map[string]bool{}
	for _, name := range current {
		want[name] = true
	}
	// Every category in use, in any order; besides them only the operator's
	// own (core.TemplateCategoryOrder) not used yet, so one that gets its
	// first template later still has its place (批量分类 saves them all).
	covered := 0
	for _, name := range input.Items {
		if name == "" || seen[name] || (!want[name] && !slices.Contains(core.TemplateCategoryOrder, name)) {
			fail(w, 400, "模板分类已变化，请重新打开排序窗口")
			return
		}
		seen[name] = true
		if want[name] {
			covered++
		}
	}
	if covered != len(current) || len(input.Items) > 200 {
		fail(w, 400, "模板分类已变化，请重新打开排序窗口")
		return
	}
	row, err := a.Store.Put(r.Context(), templateCategoryOrderNS, core.Record{ID: "global", Data: core.Data(templateCategoryOrder{Items: input.Items})}, input.Version)
	if err != nil {
		dbError(w, fmt.Errorf("%w：分类顺序已被修改，请重新打开排序窗口", err))
		return
	}
	if info := auditFrom(r.Context()); info != nil {
		info.targetType, info.targetID, info.detail = "template_category", "global", fmt.Sprintf("调整模板分类顺序，共 %d 个", len(input.Items))
	}
	reply(w, 200, map[string]any{"items": input.Items, "version": row.Version})
}
