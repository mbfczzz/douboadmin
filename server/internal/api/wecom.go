package api

import (
	"doubo/server/internal/wecom"
	"net/http"
)

// testWecom sends a test message to the 企业微信通知 robot as saved now.
func (a *Server) testWecom(w http.ResponseWriter, r *http.Request) {
	if a.Integrations == nil {
		fail(w, 503, "接入配置服务未初始化，请使用新版启动程序")
		return
	}
	values, err := a.Integrations.Current(r.Context())
	if err != nil {
		fail(w, 503, "无法读取接入配置，请检查数据库和加密密钥文件")
		return
	}
	cfg := wecom.Parse(values)
	if !cfg.Ready() {
		fail(w, 400, "请先填写并保存群机器人 Webhook 地址")
		return
	}
	actor := identity(r).Account
	if a.Audit != nil {
		actor = first(a.Audit.Name(r.Context(), "admin", identity(r).ID), actor)
	}
	if err = wecom.Test(r.Context(), a.Store, a.WecomHTTP, cfg, actor); err != nil {
		fail(w, 502, err.Error())
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
