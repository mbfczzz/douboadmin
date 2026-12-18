package api

import (
	"doubo/server/internal/core"
	"net/http/httptest"
	"strings"
	"testing"
)

const caps107 = "visitor-browse-v1,video-token-pricing-v1,image-usage-pricing-v1,agent-audio-v1"

func catalogGET(a *Server, path, token, caps string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set(capabilityHeader, caps)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w
}

func TestEditOnlyCatalogCompatibility(t *testing.T) {
	a, user, _ := setup(t)
	for _, id := range []string{"only-edit", "restricted-edit", "mixed-video"} {
		m := core.Model{ID: id, Key: id, Name: id, Kind: "video", Published: true, Available: true,
			Modes: []string{"t2v", core.VideoEdit}, Durations: []int{10}, Resolutions: []string{"720p"}}
		switch id {
		case "only-edit":
			m.Modes = []string{"video-edit"}
		case "restricted-edit":
			m.Settings.Modes = []string{core.VideoEdit}
		}
		tpl := core.Template{Kind: "video", Published: true, Title: id, Category: id,
			GenerationOptions: core.GenerationOptions{Model: id}}
		for table, data := range map[string]any{"models": m, "templates": tpl} {
			if _, err := a.Store.Put(t.Context(), table, core.Record{ID: id, Data: core.Data(data)}, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, caps := range []string{caps107, caps107 + ",agent-edit-v1", "", caps107 + ",agent-edit-v10"} {
		modern := caps == caps107+",agent-edit-v1"
		for _, path := range []string{"/api/config", "/api/templates", "/api/templates?page=1&size=20"} {
			w := catalogGET(a, path, user, caps)
			body := w.Body.String()
			if w.Code != 200 || !strings.Contains(body, "mixed-video") ||
				strings.Contains(body, "only-edit") != modern || strings.Contains(body, "restricted-edit") != modern {
				t.Errorf("%s caps=%q status=%d only=%t restricted=%t mixed=%t", path, caps, w.Code,
					strings.Contains(body, "only-edit"), strings.Contains(body, "restricted-edit"), strings.Contains(body, "mixed-video"))
			}
		}
		w := catalogGET(a, "/api/templates/restricted-edit", user, caps)
		if modern && w.Code != 200 || !modern && (w.Code != 404 || !strings.Contains(w.Body.String(), "请更新小程序")) {
			t.Errorf("template detail caps=%q status=%d", caps, w.Code)
		}
	}
}
