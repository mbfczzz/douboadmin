package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func tokenFrom(r *http.Request) string {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if c, e := r.Cookie("doubo_session"); e == nil && token == "" {
		token = c.Value
	}
	return token
}

// The registration and activation steps themselves stay reachable.
var activationSteps = map[string]bool{"/api/access": true, "/api/access/sms": true, "/api/access/profile": true,
	"/api/access/direct": true, "/api/access/join": true, "/api/auth/logout": true,
	"/api/me/password": true, "/api/me/password/code": true}

func activationExempt(path string) bool { return activationSteps[path] }
func (a *Server) allowActivation(w http.ResponseWriter, r *http.Request, user string, registered bool) (bool, bool) {
	if !a.Config.RequireActivation || activationExempt(r.URL.Path) {
		return true, false
	}
	if !registered {
		reply(w, 403, map[string]any{"code": "ACTIVATION_REQUIRED", "error": a.profileRequiredMessage(), "access": accessView{Access: core.Access{Status: "pending"}, ProfileRequired: true, PhoneVerificationRequired: a.registrationRequired()}})
		return false, false
	}
	access, e := a.Partners.Access(r.Context(), user)
	if e != nil {
		dbError(w, e)
		return false, false
	}
	if access.Active {
		return true, false
	}
	preview := canBrowse(access, registered)
	if preview && browseReads[r.Pattern] {
		return true, true
	}
	message := access.Message
	if message == "" {
		message = core.ErrActivationRequired.Error()
	}
	reply(w, 403, map[string]any{"code": "ACTIVATION_REQUIRED", "error": message, "access": accessView{Access: access, CanBrowse: preview, PhoneVerificationRequired: a.registrationRequired()}})
	return false, false
}
func (a *Server) business(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.Config.RequireActivation {
			h(w, r)
			return
		}
		a.auth("", h)(w, r)
	}
}
func (a *Server) fullConfig(r *http.Request) (bool, error) {
	if actor, err := a.Sessions.Get(r.Context(), tokenFrom(r)); err == nil && actor.Role == "admin" {
		row, e := a.Store.Get(r.Context(), "admin_accounts", actor.ID)
		if errors.Is(e, core.ErrNotFound) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		var account core.AdminAccount
		if json.Unmarshal(row.Data, &account) != nil {
			return false, nil
		}
		return account.Role == core.SuperAdminRole && !account.Disabled && !account.Archived && actor.PasswordVersion == passwordVersion(account.PasswordChangedAt), nil
	}

	if !a.Config.RequireActivation {
		return true, nil
	}
	id, e := a.Sessions.Get(r.Context(), tokenFrom(r))
	if errors.Is(e, core.ErrNotFound) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if id.Role == "admin" {
		return true, nil
	}
	if id.Role != "user" {
		return false, nil
	}
	if current, e := a.passwordSessionCurrent(r.Context(), id); e != nil || !current {
		return false, e
	}
	flags, e := a.userState(r.Context(), id.ID)
	if e != nil {
		return false, e
	}
	if flags.Disabled || !flags.Registered {
		return false, nil
	}
	access, e := a.Partners.Access(r.Context(), id.ID)
	return canBrowse(access, flags.Registered), e
}
func (a *Server) myAccess(w http.ResponseWriter, r *http.Request) {
	if !a.Config.RequireActivation {
		reply(w, 200, core.Access{Active: true, Status: "active"})
		return
	}
	access, e := a.accessFor(r.Context(), identity(r).ID, clientCapability(r, capabilityVisitorBrowse))
	if e != nil {
		dbError(w, e)
		return
	}
	reply(w, 200, access)
}

// registeredOnly refuses the activation step before the registration step.
func (a *Server) registeredOnly(w http.ResponseWriter, r *http.Request) bool {
	flags, e := a.userState(r.Context(), identity(r).ID)
	if e != nil {
		dbError(w, e)
		return false
	}
	if !flags.Registered {
		reply(w, 403, map[string]string{"code": "PROFILE_REQUIRED", "error": a.profileRequiredMessage()})
		return false
	}
	return true
}

func (a *Server) directAccess(w http.ResponseWriter, r *http.Request) {
	if !a.registeredOnly(w, r) {
		return
	}
	if !clientCapability(r, capabilityVisitorBrowse) {
		fail(w, http.StatusConflict, "请更新小程序后使用普通注册，或使用服务商邀请码登记")
		return
	}
	_, settings, err := a.signup(r.Context())
	if err != nil {
		dbError(w, err)
		return
	}
	if !settings.OpenSignup {
		fail(w, http.StatusForbidden, "当前未开放普通用户注册，请使用服务商邀请码登记")
		return
	}
	access, err := a.Partners.RegisterDirectVisitor(r.Context(), identity(r).ID)
	if err != nil {
		partnerError(w, err)
		return
	}
	reply(w, http.StatusOK, accessView{Access: access, CanBrowse: canBrowse(access, true), OpenSignup: true})
}
func (a *Server) joinAccess(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code   string `json:"code"`
		Method string `json:"method"`
	}
	if !decode(w, r, &input) || !a.registeredOnly(w, r) {
		return
	}
	ok, e := a.Sessions.Allow(r.Context(), "join:"+identity(r).ID, 10)
	if e != nil {
		dbError(w, e)
		return
	}
	if !ok {
		fail(w, 429, "加入尝试过于频繁，请稍后重试")
		return
	}
	access, e := a.Partners.Join(r.Context(), identity(r).ID, input.Code, input.Method)
	if e != nil {
		partnerError(w, e)
		return
	}
	view := accessView{Access: access, CanBrowse: canBrowse(access, true), PhoneVerificationRequired: a.registrationRequired()}
	reply(w, 200, compatibleAccessView(view, clientCapability(r, capabilityVisitorBrowse)))
}
