package api

import (
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

const catalogTimeout = 40 * time.Second

// publicModel is a model as the mini-program reads it: PerRequest (按次 at
// every length) starts its editor at the longest length.
type publicModel struct {
	core.Model
	PerRequest bool `json:"perRequest,omitempty"`
	// RecastModes: the ways of a 原片复刻 model, which is listed under 复刻模式.
	RecastModes []string `json:"recastModes,omitempty"`
}

func (a *Server) config(w http.ResponseWriter, r *http.Request) {
	full, e := a.fullConfig(r)
	if e != nil {
		dbError(w, e)
		return
	}
	if !full {
		reply(w, 200, map[string]any{"brandIcon": a.brandIcon(r.Context()), "uiArt": a.uiArtURLs(r.Context()), "activationRequired": true, "demo": false, "demoLogin": a.demoLoginEnabled(), "wechatLogin": a.Config.WeChatAppID != "" && a.Config.WeChatSecret != "", "wechatPhoneLogin": a.Config.WeChatAppID != "" && a.Config.WeChatSecret != "", "models": []core.Model{}, "categories": []string{}, "relayConfigured": a.Relay.Ready(), "mixAvailable": false, "mixMessage": "混剪功能暂未开放", "storage": a.Config.Storage})
		return
	}
	rows, err := store.AllRecords(r.Context(), a.Store, "models", "")
	if err != nil {
		dbError(w, err)
		return
	}
	models := []publicModel{}
	visibleModels := map[string]bool{}
	for _, row := range rows {
		var m core.Model
		// The fixed Seedance / Seedream models are made at 火山方舟, relay or not
		// (Available only while its key is set).
		if json.Unmarshal(row.Data, &m) == nil && m.Usable() && (a.Relay.Ready() || directChat(m) || core.ArkDirect(m.Key)) {
			m = m.Effective()
			if !m.Usable() || !clientSupportsModel(r, m) || core.MixModel(m.Key) || m.Sounds() {
				continue
			}
			m.Settings.CostUSD = ""
			m.Settings.MaxPromptChars = m.Settings.PromptLimit(m.Kind)
			m.Icon = m.DisplayIcon()
			if a.Media != nil && a.Media.ModelIcons != nil {
				m.Icon = a.Media.ModelIcons.URL(r.Context(), m.Icon)
			}
			m.Settings.ErrorHints = nil
			m.ReferenceRules = publicReferenceRules(m)
			m.ResolutionByMode = publicModeResolutions(m)
			recast := m.RecastModes()
			m.ParamsSchema = nil
			m.PriceModifiers = nil
			models = append(models, publicModel{Model: m, PerRequest: billing.PerRequestVideo(m), RecastModes: recast})
			visibleModels[row.ID] = true
		}
	}
	sort.Slice(models, func(i, j int) bool {
		if models[i].Sort == models[j].Sort {
			return models[i].ID < models[j].ID
		}
		return models[i].Sort < models[j].Sort
	})
	templates, err := store.AllRecords(r.Context(), a.Store, "templates", "")
	if err != nil {
		dbError(w, err)
		return
	}
	categories := []string{"推荐"}
	seen := map[string]bool{"推荐": true}
	for _, row := range templates {
		var t core.Template
		if json.Unmarshal(row.Data, &t) == nil && t.Kind == "video" && t.Published && !t.Deleted && visibleModels[t.Model] && t.Category != "" && !seen[t.Category] {
			categories = append(categories, t.Category)
			seen[t.Category] = true
		}
	}
	if err = a.sortTemplateCategories(r.Context(), categories[1:]); err != nil {
		dbError(w, err)
		return
	} // 推荐 stays first
	completion := ""
	if a.Config.CompletionReady {
		completion = a.Config.CompletionTemplateID
	}
	reply(w, 200, map[string]any{"brandIcon": a.brandIcon(r.Context()), "uiArt": a.uiArtURLs(r.Context()), "demo": false, "demoLogin": a.demoLoginEnabled(), "wechatLogin": a.Config.WeChatAppID != "" && a.Config.WeChatSecret != "", "wechatPhoneLogin": a.Config.WeChatAppID != "" && a.Config.WeChatSecret != "",
		"activationRequired": a.Config.RequireActivation, "storage": a.Config.Storage, "models": models, "categories": categories, "relayConfigured": a.Relay.Ready(), "mixAvailable": false, "mixMessage": "混剪功能暂未开放", "completionTemplateId": completion,
		"remakeVideoEdit": a.Relay.Ready(), "voiceInput": a.voiceReady(), "extractAudio": a.extractAudioReady()}) // 按住说话: 豆包语音 configured; 文案提取's 音频提取
}

// DeepSeek / 豆包 chat models are called directly, relay or not.
func directChat(m core.Model) bool {
	_, _, ok := core.DirectChat(m.Key)
	return ok
}
