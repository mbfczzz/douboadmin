package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 修改密码 needs a code texted to the account's verified phone; the first
// password needs only the session.
func TestChangingAPasswordNeedsACodeToTheVerifiedPhone(t *testing.T) {
	a, user, _ := passwordFixture(t)
	sms := a.SMS.(*fakeSMS)
	setPasswordAs(t, a, user, "Abc12345")
	var state struct {
		Set   bool
		Phone string
	}
	if w := call(a, "GET", "/api/me/password", user, "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.Set || state.Phone != "138****8000" {
		t.Fatal(w.Code, w.Body.String())
	}
	change := func(code string) string {
		w := call(a, "PUT", "/api/me/password", user, "", map[string]string{"password": "Newpas99", "code": code})
		if w.Code == 200 {
			return "ok"
		}
		var out struct{ Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.Error
	}
	if w := call(a, "PUT", "/api/me/password", user, "", map[string]string{"password": "Newpas99"}); w.Code != 428 || !strings.Contains(w.Body.String(), "修改密码需要验证手机号") {
		t.Fatal("a stale 未设置 on the page learns a password exists", w.Code, w.Body.String())
	}
	if got := change("123456"); got != "请先获取验证码" {
		t.Fatal(got)
	}
	if w := call(a, "POST", "/api/me/password/code", user, "", nil); w.Code != 200 || sms.phone != "13800138000" {
		t.Fatal("the code goes to the verified phone", w.Code, w.Body.String(), sms.phone)
	}
	wrong := "000000"
	if sms.code == wrong {
		wrong = "111111"
	}
	if got := change(wrong); got != "验证码不正确" {
		t.Fatal(got)
	}
	if _, c, _ := recordOf[smsCode](t.Context(), a.Store, "sms_codes", "user-a"); c.Attempts != 1 {
		t.Fatal("a wrong guess is counted", c.Attempts)
	}
	w := passwordLoginAs(a, "13800138000", "Abc12345")
	if w.Code != 200 {
		t.Fatal("unchanged until the code is right", w.Code)
	}
	user = signedIn(t, w.Body.Bytes()) // this device from now on (the sign-in before has ended)
	if got := change(sms.code); got != "ok" {
		t.Fatal(got)
	}
	resetRateLimits(a) // 5 tries a minute
	if got := change(sms.code); got != "验证码已失效，请重新获取" {
		t.Fatal("a code is used once", got)
	}
	if w := passwordLoginAs(a, "13800138000", "Abc12345"); w.Code != 401 {
		t.Fatal("the old password still works", w.Code)
	}
	w = passwordLoginAs(a, "13800138000", "Newpas99")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	user = signedIn(t, w.Body.Bytes())
	// A code texted to another number (registration) does not change it.
	resetRateLimits(a)
	if w := call(a, "POST", "/api/access/sms", user, "", map[string]string{"phone": "13700137000"}); w.Code != 200 || sms.phone != "13700137000" {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := change(sms.code); got != "验证码已失效，请重新获取" {
		t.Fatal(got)
	}
}

func TestPasswordCodeNeedsAVerifiedPhoneAndSMS(t *testing.T) {
	a, user, other := passwordFixture(t)
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "user-b", Owner: "user-b", Data: core.Data(map[string]string{"nickname": "b", "phone": "13700137000"})}, 0)
	if w := call(a, "POST", "/api/me/password/code", other, "", nil); w.Code != 400 || !strings.Contains(w.Body.String(), "请先完成手机号验证") {
		t.Fatal(w.Code, w.Body.String())
	}
	a.SMS = nil
	if w := call(a, "POST", "/api/me/password/code", user, "", nil); w.Code != 503 {
		t.Fatal("no SMS service", w.Code, w.Body.String())
	}
}

func passwordSession(t *testing.T, a *Server, password string) string {
	t.Helper()
	resetRateLimits(a)
	w := passwordLoginAs(a, "13800138000", password)
	var s struct{ Token string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return s.Token
}

// 修改密码 keeps the session that changed it (the account's only one: a
// sign-in, by password or any other way, ends the one before); the new
// password signs in, ending it in turn.
func TestChangingThePasswordEndsOtherPasswordSessions(t *testing.T) {
	a, wechat, _ := passwordFixture(t)
	setPasswordAs(t, a, wechat, "Abc12345")
	mine := passwordSession(t, a, "Abc12345")
	changePasswordAs(t, a, mine, "Newpas99")
	for token, want := range map[string]int{mine: 200, wechat: 401} {
		if w := call(a, "GET", "/api/me/password", token, "", nil); w.Code != want {
			t.Fatal(token == wechat, w.Code, w.Body.String())
		}
	}
	if w := call(a, "GET", "/api/me", passwordSession(t, a, "Newpas99"), "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "GET", "/api/me", mine, "", nil); w.Code != 401 || !strings.Contains(w.Body.String(), "其他设备登录") {
		t.Fatal(w.Code, w.Body.String())
	}
	// A password changed under a password session (by any path) still ends it.
	current := passwordSession(t, a, "Newpas99")
	row, pw, _ := recordOf[userPassword](t.Context(), a.Store, "user_passwords", "user-a")
	pw.ChangedAt = pw.ChangedAt.Add(time.Second)
	row.Data = core.Data(pw)
	if _, e := a.Store.Put(t.Context(), "user_passwords", row, row.Version); e != nil {
		t.Fatal(e)
	}
	if w := call(a, "GET", "/api/me", current, "", nil); w.Code != 401 || !strings.Contains(w.Body.String(), "密码已修改，请重新登录") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Knowing the password must not take the account: a password session cannot
// move it to another phone (and so 修改密码 by a code to that phone).
func TestPasswordSessionCannotMoveThePhone(t *testing.T) {
	a, wechat, _ := passwordFixture(t)
	setPasswordAs(t, a, wechat, "Abc12345")
	token := passwordSession(t, a, "Abc12345")
	profile := func(token, phone string) *httptest.ResponseRecorder {
		return call(a, "POST", "/api/access/profile", token, "", map[string]string{"name": "测试用户", "phone": phone, "code": "123456"})
	}
	if w := profile(token, "13700137000"); w.Code != 403 || !strings.Contains(w.Body.String(), passwordSessionPhone) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := profile(token, "13800138000"); w.Code != 200 {
		t.Fatal("its own verified phone is fine", w.Code, w.Body.String())
	}
	row, _ := a.Store.Get(t.Context(), "users", "user-a")
	edit := func(token string) *httptest.ResponseRecorder {
		return call(a, "PUT", "/api/me", token, "", map[string]any{"nickname": "test", "phone": "13700137000", "version": row.Version})
	}
	if w := edit(token); w.Code != 403 || !strings.Contains(w.Body.String(), passwordSessionPhone) {
		t.Fatal(w.Code, w.Body.String())
	}
	other, _ := a.Sessions.Create(t.Context(), "user-a", "user") // signed in by 手机号授权 instead
	if w := edit(other); w.Code != 200 {
		t.Fatal("other sign-ins keep their rules", w.Code, w.Body.String())
	}
}
