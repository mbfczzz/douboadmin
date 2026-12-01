package api

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// 手机号 + 密码登录 is an option beside 手机号授权 and 验证码 for an account
// that has already signed in with its phone and set a password in 设置. It
// never creates or links an account (the first sign-in always verifies the
// phone), and the bcrypt hash lives only in user_passwords, never in a
// profile or a reply.
type userPassword struct {
	Hash      string    `json:"hash"`
	ChangedAt time.Time `json:"changedAt"`
}

// 5 tries per number in 15 minutes (from the first), counted for every
// number before the password is compared: the lock says nothing about
// whether an account exists, and parallel guesses cannot pass it. A right
// password or a new one clears the count.
const (
	passwordMaxTries = 5
	passwordLockout  = 15 * time.Minute
)

func passwordTries(phone string) string { return "password:" + phone }

// dummyHash keeps a number without a password as slow to answer as a wrong one.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("doubo-no-password"), bcrypt.DefaultCost)
	return h
})

func (a *Server) passwordLogin(w http.ResponseWriter, r *http.Request) {
	var v struct{ Phone, Password, Source, WechatCode string }
	if !decode(w, r, &v) {
		return
	}
	v.Phone, v.Source = strings.TrimSpace(v.Phone), loginSource(v.Source)
	if !mainlandPhone.MatchString(v.Phone) || v.Password == "" || len(v.Password) > 64 || !validSource(v.Source) || len(v.WechatCode) > 256 {
		fail(w, 400, "请输入正确的手机号和密码")
		return
	}
	if !a.allowAll(w, r, "登录尝试过于频繁", limit{"password-login-ip:" + clientIP(r), 30}, limit{"password-login:" + v.Phone, 10}) {
		return
	}
	tries, left, e := a.Sessions.attempt(r.Context(), passwordTries(v.Phone), passwordLockout)
	if e != nil {
		fail(w, 503, "登录服务不可用")
		return
	}
	if tries > passwordMaxTries {
		fail(w, 429, fmt.Sprintf("密码错误次数过多，请 %d 分钟后再试，或使用验证码登录", int(math.Ceil(left.Minutes()))))
		return
	}
	user, disabled, e := a.passwordAccount(r.Context(), v.Phone)
	var pw userPassword
	if e == nil && user != "" {
		if _, pw, e = recordOf[userPassword](r.Context(), a.Store, "user_passwords", user); errors.Is(e, core.ErrNotFound) {
			e = nil
		}
	}
	if e != nil {
		dbError(w, e)
		return
	}
	hash := []byte(pw.Hash)
	if pw.Hash == "" {
		hash = dummyHash()
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(v.Password)) != nil || pw.Hash == "" {
		fail(w, 401, "手机号或密码不正确")
		return
	}
	if e = a.Sessions.clearAttempts(r.Context(), passwordTries(v.Phone)); e != nil {
		fail(w, 503, "登录服务不可用")
		return
	}
	// Only the right password learns that the account is disabled.
	if disabled {
		dbError(w, core.ErrUserDisabled)
		return
	}
	a.userLogin(w, r, Identity{ID: user, PasswordVersion: passwordVersion(pw.ChangedAt)}, v.Source, v.WechatCode, "password", false)
}

// A password sign-in proves the password alone, so it ends when the password
// changes (修改密码) or goes with a deleted account, and it never moves the
// account to another phone: that, and then 修改密码 by a code to the new
// number, would take the account. 手机号授权 / 验证码 sessions carry no version.
const passwordSessionPhone = "使用密码登录时不能更换手机号，请用手机号授权或验证码登录后再操作"

func (a *Server) passwordSessionCurrent(ctx context.Context, v Identity) (bool, error) {
	if v.Role != "user" || v.PasswordVersion == "" {
		return true, nil
	}
	_, pw, e := recordOf[userPassword](ctx, a.Store, "user_passwords", v.ID)
	if errors.Is(e, core.ErrNotFound) {
		return false, nil
	}
	return e == nil && pw.Hash != "" && passwordVersion(pw.ChangedAt) == v.PasswordVersion, e
}

// keepsPhone: a password session may only name the verified phone it has.
func (a *Server) keepsPhone(ctx context.Context, v Identity, phone string) (bool, error) {
	if v.PasswordVersion == "" {
		return true, nil
	}
	_, p, e := recordOf[struct {
		VerifiedPhone string `json:"verifiedPhone"`
	}](ctx, a.Store, "users", v.ID)
	return e == nil && p.VerifiedPhone == phone, e
}

// passwordAccount is the live account that owns phone as its verified
// number, or "" (a password never signs in to an unverified number).
func (a *Server) passwordAccount(ctx context.Context, phone string) (string, bool, error) {
	_, owner, e := recordOf[phoneOwner](ctx, a.Store, "phone_owners", phone)
	if errors.Is(e, core.ErrNotFound) || (e == nil && owner.User == "") {
		return "", false, nil
	}
	if e != nil {
		return "", false, e
	}
	_, p, e := recordOf[struct {
		VerifiedPhone string `json:"verifiedPhone"`
		Disabled      bool   `json:"disabled"`
		Archived      bool   `json:"archived"`
	}](ctx, a.Store, "users", owner.User)
	if errors.Is(e, core.ErrNotFound) || (e == nil && (p.Archived || p.VerifiedPhone != phone)) {
		return "", false, nil
	}
	return owner.User, p.Disabled, e
}
