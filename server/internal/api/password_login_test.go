package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// passwordFixture: user-a signed in, owning 13800138000 as its verified number.
func passwordFixture(t *testing.T) (*Server, string, string) {
	a, user, other := setup(t)
	a.SMS = &fakeSMS{}
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "user-a", Owner: "user-a", Data: core.Data(registeredProfile("test"))}, 0)
	_, _ = a.Store.Put(t.Context(), "phone_owners", core.Record{ID: "13800138000", Data: core.Data(phoneOwner{"user-a"})}, 0)
	return a, user, other
}

func passwordLoginAs(a *Server, phone, password string) *httptest.ResponseRecorder {
	return call(a, "POST", "/api/auth/password/login", "", "", map[string]string{"phone": phone, "password": password, "source": "miniprogram"})
}

func setPasswordAs(t *testing.T, a *Server, token, password string) {
	t.Helper()
	if w := call(a, "PUT", "/api/me/password", token, "", map[string]string{"password": password}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// resetRateLimits starts a new minute for the per-minute limits; password
// tries (attempt:…, 15 minutes) are kept.
func resetRateLimits(a *Server) {
	a.Sessions.mu.Lock()
	defer a.Sessions.mu.Unlock()
	for k := range a.Sessions.limits {
		if !strings.HasPrefix(k, "attempt:") {
			delete(a.Sessions.limits, k)
		}
	}
}

// changePasswordAs is 修改密码: a code texted to the verified phone, then the new one.
func changePasswordAs(t *testing.T, a *Server, token, password string) {
	t.Helper()
	resetRateLimits(a)
	if w := call(a, "POST", "/api/me/password/code", token, "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	code := a.SMS.(*fakeSMS).code
	if w := call(a, "PUT", "/api/me/password", token, "", map[string]string{"password": password, "code": code}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func storedPassword(t *testing.T, a *Server) (core.Record, userPassword) {
	row, pw, e := recordOf[userPassword](t.Context(), a.Store, "user_passwords", "user-a")
	if e != nil {
		t.Fatal(e)
	}
	return row, pw
}

func editProfile(t *testing.T, a *Server, change func(map[string]any)) {
	row, _ := a.Store.Get(t.Context(), "users", "user-a")
	var p map[string]any
	_ = json.Unmarshal(row.Data, &p)
	change(p)
	if _, e := a.Store.Put(t.Context(), "users", core.Record{ID: row.ID, Owner: row.Owner, Data: core.Data(p)}, row.Version); e != nil {
		t.Fatal(e)
	}
}

func TestPasswordLoginWorksOnceTheOwnerSetsOne(t *testing.T) {
	a, user, _ := passwordFixture(t)
	hasPassword := func() bool {
		var state struct{ Set bool }
		w := call(a, "GET", "/api/me/password", user, "", nil)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || strings.Contains(w.Body.String(), "$2a$") {
			t.Fatal(w.Code, w.Body.String())
		}
		return state.Set
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 || !strings.Contains(w.Body.String(), "手机号或密码不正确") || hasPassword() {
		t.Fatal("no password set yet", w.Code, w.Body.String())
	}
	for _, weak := range []string{"Abc1234", "abc12345", "ABC12345", "Abc 1234", "Abc1234!", "Abc123456", "密码Abc12"} {
		if w := call(a, "PUT", "/api/me/password", user, "", map[string]string{"password": weak}); w.Code != 400 || !strings.Contains(w.Body.String(), "密码必须为8位") {
			t.Fatal(weak, w.Code, w.Body.String())
		}
	}
	setPasswordAs(t, a, user, "Abc12345")
	if !hasPassword() {
		t.Fatal("设置 does not know the password is set")
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12346"); w.Code != 401 || !strings.Contains(w.Body.String(), "手机号或密码不正确") {
		t.Fatal("wrong password", w.Code, w.Body.String())
	}
	if w := passwordLoginAs(a, "13900139000", "Abc12345"); w.Code != 401 || !strings.Contains(w.Body.String(), "手机号或密码不正确") {
		t.Fatal("an unknown number answers the same", w.Code, w.Body.String())
	}
	w := passwordLoginAs(a, " 13800138000 ", "Abc12345")
	var s struct{ Token, UserID, Provider string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s.UserID != "user-a" || s.Provider != "password" {
		t.Fatal(w.Code, w.Body.String())
	}
	me := call(a, "GET", "/api/me", s.Token, "", nil)
	if me.Code != 200 {
		t.Fatal("the session works", me.Code)
	}
	if row, _ := a.Store.Get(t.Context(), "users", "user-a"); strings.Contains(string(row.Data), "$2a$") || strings.Contains(me.Body.String(), "$2a$") || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatal("the hash left user_passwords")
	}
	// Changing it (on this device: the password sign-in ended the one
	// before): the old one stops working.
	changePasswordAs(t, a, s.Token, "Newpas99")
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 {
		t.Fatal("the old password still works", w.Code)
	}
	if w := passwordLoginAs(a, "13800138000", "Newpas99"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// 5 tries per number in 15 minutes, counted for every number before the
// password is compared: a lock says nothing about an account, and a burst
// cannot pass it. A right password, or a new one, clears the count.
func TestPasswordLoginLocksAfterFiveTries(t *testing.T) {
	a, user, _ := passwordFixture(t)
	setPasswordAs(t, a, user, "Abc12345")
	for range 2 {
		passwordLoginAs(a, "13800138000", "Wrong123")
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for i := range 5 {
		if w := passwordLoginAs(a, "13800138000", "Wrong123"); w.Code != 401 {
			t.Fatal("the count restarted after the right password", i, w.Code)
		}
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 429 || !strings.Contains(w.Body.String(), "15 分钟后再试，或使用验证码登录") {
		t.Fatal("locked even for the right password", w.Code, w.Body.String())
	}
	// A number without an account (or without a password) locks the same way.
	for i := range 6 {
		want := 401
		if i == 5 {
			want = 429
		}
		if w := passwordLoginAs(a, "13900139000", "Wrong123"); w.Code != want {
			t.Fatal("an unknown number", i, w.Code)
		}
	}
	// Signed in another way, changing it (the phone verified again) unlocks it.
	user, _ = a.Sessions.Create(t.Context(), "user-a", "user") // signed in again (the password sign-in ended it)
	changePasswordAs(t, a, user, "Abc12345")
	resetRateLimits(a)
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestParallelPasswordGuessesStopAtFive(t *testing.T) {
	a, user, _ := passwordFixture(t)
	setPasswordAs(t, a, user, "Abc12345")
	codes := make(chan int, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- passwordLoginAs(a, "13800138000", "Wrong123").Code
		}()
	}
	wg.Wait()
	close(codes)
	seen := map[int]int{}
	for c := range codes {
		seen[c]++
	}
	if seen[401] != 5 || seen[429] != 3 {
		t.Fatal("five compared, the rest refused", seen)
	}
}

func TestPasswordLoginNeedsALiveAccountOwningTheVerifiedNumber(t *testing.T) {
	a, user, other := passwordFixture(t)
	setPasswordAs(t, a, user, "Abc12345")
	editProfile(t, a, func(p map[string]any) { p["disabled"] = true })
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 403 || !strings.Contains(w.Body.String(), "ACCOUNT_DISABLED") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12346"); w.Code != 401 {
		t.Fatal("only the right password learns the account is disabled", w.Code, w.Body.String())
	}
	editProfile(t, a, func(p map[string]any) { p["disabled"], p["verifiedPhone"] = false, "" })
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 {
		t.Fatal("an unverified number", w.Code, w.Body.String())
	}
	editProfile(t, a, func(p map[string]any) { p["verifiedPhone"], p["archived"] = "13800138000", true })
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 {
		t.Fatal("a deleted account", w.Code, w.Body.String())
	}
	// Setting one needs a verified number the account owns.
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "user-b", Owner: "user-b", Data: core.Data(map[string]string{"nickname": "b", "phone": "13700137000"})}, 0)
	if w := call(a, "PUT", "/api/me/password", other, "", map[string]string{"password": "Abc12345"}); w.Code != 400 || !strings.Contains(w.Body.String(), "请先完成手机号验证") {
		t.Fatal(w.Code, w.Body.String())
	}
	editProfile(t, a, func(p map[string]any) { p["archived"] = false })
	row, _ := a.Store.Get(t.Context(), "users", "user-b")
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "user-b", Owner: "user-b", Data: core.Data(registeredProfile("b"))}, row.Version)
	if w := call(a, "PUT", "/api/me/password", other, "", map[string]string{"password": "Abc12345"}); w.Code != 400 {
		t.Fatal("another account owns the number", w.Code, w.Body.String())
	}
}

func TestDeletingAnAccountDropsItsPassword(t *testing.T) {
	a, user, _ := passwordFixture(t)
	setPasswordAs(t, a, user, "Abc12345")
	row, _ := a.Store.Get(t.Context(), "users", "user-a")
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	if w := call(a, "DELETE", "/api/admin/users/user-a", admin, "", map[string]any{"version": row.Version, "reason": "用户申请注销"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, pw := storedPassword(t, a); pw.Hash != "" {
		t.Fatal("the deleted account's password was kept", pw)
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// An account made the usual way (手机号授权) keeps its WeChat login and,
// once it sets a password, also signs in with the phone and password.
func TestPasswordLoginAfterTheUsualFirstSignIn(t *testing.T) {
	a, _ := phoneLoginFixture(t)
	a.Config.RequireActivation, a.Billing.RequireActivation = false, false
	login := func(body map[string]string) (s struct{ Token, UserID, Provider string }) {
		w := call(a, "POST", "/api/auth/wechat", "", "", body)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return s
	}
	first := login(map[string]string{"code": "wx-code", "phoneCode": "phone-code"})
	if w := passwordLoginAs(a, "13900139000", "Abc12345"); w.Code != 401 {
		t.Fatal("no password until the owner sets one", w.Code)
	}
	setPasswordAs(t, a, first.Token, "Abc12345")
	w := passwordLoginAs(a, "13900139000", "Abc12345")
	var s struct{ UserID string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s.UserID != first.UserID {
		t.Fatal(w.Code, w.Body.String())
	}
	if again := login(map[string]string{"code": "wx-code"}); again.UserID != first.UserID {
		t.Fatal("WeChat login moved to another account", again.UserID)
	}
}
