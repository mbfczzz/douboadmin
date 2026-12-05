package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/templateimport"
	"net/http"
	"slices"
	"strings"
)

var preferredAutoTemplateModelKeys = map[int]string{
	15: "seedance-2.0-S10", // Sd 2.0 特价2
	30: "seedance_v2.5",    // Sd 2.5 特价1
}

// autoTemplateModel: a pack's 「auto」 default model is the first live video
// model, in 模型管理 order, that takes the template (its length, ratio, mode
// and pictures, as the user's model picker) and passes the same checks as
// saving it; its resolution becomes the model's own when it lacks the
// template's. Users may still pick another model when they make it. None fits:
// a draft, to be given a model before it can be published.
func (a *Server) autoTemplateModel(r *http.Request, item *templateimport.Item, models []core.Model) error {
	ordered := make([]core.Model, 0, len(models))
	for _, m := range models {
		ordered = append(ordered, m.Effective())
	}
	slices.SortStableFunc(ordered, func(x, y core.Model) int {
		if x.Sort != y.Sort {
			return x.Sort - y.Sort
		}
		return strings.Compare(x.ID, y.ID)
	})
	// The template packs use a duration-specific default selected by the
	// operator. Keep model order as the fallback when that route is missing,
	// disabled or incompatible with this particular recipe.
	if preferred := preferredAutoTemplateModelKeys[item.Data.Duration]; preferred != "" {
		slices.SortStableFunc(ordered, func(x, y core.Model) int {
			xPreferred, yPreferred := x.Key == preferred, y.Key == preferred
			if xPreferred == yPreferred {
				return 0
			}
			if xPreferred {
				return -1
			}
			return 1
		})
	}
	for _, m := range ordered {
		if !item.Data.AcceptsModel(m) {
			continue
		}
		t := item.Data
		t.Model = m.ID
		if len(m.Resolutions) > 0 {
			i := slices.IndexFunc(m.Resolutions, func(v string) bool { return strings.EqualFold(v, t.Resolution) })
			t.Resolution = m.Resolutions[max(i, 0)]
		}
		if a.validateTemplate(r, &t) == nil {
			item.Data, item.Model = t, m.ID
			return nil
		}
	}
	item.Data.Model, item.Data.Published = "", false
	item.Reason = "没有已上架且适合此模板（时长、画幅、参考图）的视频模型，已存为草稿，选好模型后才能上架"
	return a.validateTemplate(r, &item.Data)
}
