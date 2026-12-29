package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"net/http"
)

// payer is who pays in WeChat, and at which mini-program: whoever is signed in
// now, else as the account first came by WeChat. An account opened by phone code
// or password has only the first. "" when neither is known.
func (a *Server) payer(r *http.Request) (openID, appID string, err error) {
	who := identity(r)
	if who.WeChatOpenID != "" {
		return who.WeChatOpenID, who.WeChatAppID, nil
	}
	row, err := a.Store.Get(r.Context(), "wechat_identities", who.ID)
	if errors.Is(err, core.ErrNotFound) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var saved struct{ OpenID, AppID string }
	err = json.Unmarshal(row.Data, &saved)
	return saved.OpenID, saved.AppID, err
}
