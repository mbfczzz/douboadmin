package api

import (
	"crypto/subtle"
	"doubo/server/internal/core"
	"doubo/server/internal/passwordpolicy"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// 我的 › 设置 › 登录密码, under the rule every 豆播 login password follows
// (docs/password-policy.md). The account must own a verified phone, the
// number password sign-in uses. The first password needs only the session
// (signing in verified the phone); 修改 also needs a code texted to that
// phone. Either one clears a lockout: the owner proved who they are.
var errPasswordNoPhone = errors.New("请先完成手机号验证后再设置密码")

const errCodeNeeded = "修改密码需要验证手机号，请先获取验证码"

// passwordState: 已设置 or 未设置, and the number a 修改 code goes to.
func (a *Server) passwordState(w http.ResponseWriter, r *http.Request) {
	id := identity(r).ID
	_, pw, e := recordOf[userPassword](r.Context(), a.Store, "user_passwords", id)
	if e != nil && !errors.Is(e, core.ErrNotFound) {
		dbError(w, e)
		return
	}
	_, p, e := recordOf[struct {
		VerifiedPhone string `json:"verifiedPhone"`
	}](r.Context(), a.Store, "users", id)
	if e != nil {
		dbError(w, e)
		return
	}
	reply(w, 200, map[string]any{"set": pw.Hash != "", "phone": maskPhone(p.VerifiedPhone)})
}

// sendPasswordCode texts the 修改密码 code to the account's verified phone.
func (a *Server) sendPasswordCode(w http.ResponseWriter, r *http.Request) {
	id, phone := identity(r).ID, ""
	if !a.smsReady() && !a.smsDebug() {
		fail(w, 503, "短信服务暂不可用，请稍后再试")
		return
	}
	e := a.Store.Atomic(r.Context(), func(tx store.Transaction) (e error) {
		phone, e = ownsVerifiedPhone(tx, id)
		return e
	})
	if errors.Is(e, errPasswordNoPhone) {
		fail(w, 400, e.Error())
		return
	}
	if e != nil {
		dbError(w, e)
		return
	}
	if !a.allowAll(w, r, "发送过于频繁，请 60 秒后再试", limit{"sms-ip:" + clientIP(r), 10}, limit{"sms-user:" + id, 1}, limit{"sms-phone:" + phone, 1}) {
		return
	}
	if out, ok := a.sendUserCode(w, r, id, phone); ok {
		reply(w, 200, out)
	}
}

func (a *Server) setPassword(w http.ResponseWriter, r *http.Request) {
	var v struct{ Password, Code string }
	if !decode(w, r, &v) {
		return
	}
	if e := passwordpolicy.Validate(v.Password); e != nil {
		fail(w, 400, e.Error())
		return
	}
	if v.Code != "" && !smsDigits.MatchString(v.Code) {
		fail(w, 400, "请输入 6 位验证码")
		return
	}
	id := identity(r).ID
	if !a.allowAll(w, r, "操作过于频繁，请稍后再试", limit{"password-set:" + id, 5}) {
		return
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(v.Password), bcrypt.DefaultCost)
	if e != nil {
		fail(w, 500, "密码设置失败")
		return
	}
	problem, changed, phone := "", time.Now().UTC(), ""
	e = a.Store.Atomic(r.Context(), func(tx store.Transaction) (e error) {
		problem = ""
		// After an account deletion, never before it (which clears the password).
		if e = lockIdentity(tx); e != nil {
			return e
		}
		if phone, e = ownsVerifiedPhone(tx, id); e != nil {
			return e
		}
		row, e := tx.Lock("user_passwords", core.Record{ID: id, Owner: id, Data: core.Data(userPassword{})})
		if e != nil {
			return e
		}
		var old userPassword
		if json.Unmarshal(row.Data, &old) != nil {
			return errors.New("密码记录异常")
		}
		if old.Hash != "" {
			if problem, e = useCode(tx, id, phone, v.Code); problem != "" || e != nil {
				return e // a wrong guess is still counted
			}
		}
		pw := userPassword{Hash: string(hash), ChangedAt: changed}
		_, e = tx.Put("user_passwords", core.Record{ID: id, Owner: id, Data: core.Data(pw)}, row.Version)
		return e
	})
	switch {
	case errors.Is(e, errPasswordNoPhone):
		fail(w, 400, e.Error())
	case e != nil:
		dbError(w, e)
	case problem == errCodeNeeded:
		fail(w, 428, problem) // the page shows 未设置 from an older read: it shows the code field
	case problem != "":
		fail(w, 400, problem)
	default:
		// The owner proved who they are: a lock from wrong tries goes (best
		// effort: it ends by itself within 15 minutes).
		_ = a.Sessions.clearAttempts(r.Context(), passwordTries(phone))
		// Other password sign-ins end; the one that changed it stays.
		if s := identity(r); s.PasswordVersion != "" {
			s.PasswordVersion = passwordVersion(changed)
			if e = a.Sessions.update(r.Context(), tokenFrom(r), s); e != nil {
				dbError(w, e)
				return
			}
		}
		reply(w, 200, map[string]bool{"ok": true})
	}
}

// useCode checks and spends the code texted to user at phone; problem
// explains a refusal, and a wrong guess is counted.
func useCode(tx store.Transaction, user, phone, code string) (string, error) {
	if code == "" {
		return errCodeNeeded, nil
	}
	row, e := tx.Lock("sms_codes", core.Record{ID: user})
	if errors.Is(e, core.ErrNotFound) {
		return "请先获取验证码", nil
	}
	if e != nil {
		return "", e
	}
	var c smsCode
	if json.Unmarshal(row.Data, &c) != nil {
		return "", errors.New("验证码记录异常")
	}
	switch {
	case c.Phone != phone || c.Digest == "" || time.Now().After(c.ExpiresAt):
		return "验证码已失效，请重新获取", nil
	case c.Attempts >= smsMaxAttempts:
		return "验证码错误次数过多，请重新获取", nil
	}
	problem := ""
	if subtle.ConstantTimeCompare([]byte(c.Digest), []byte(smsDigest(user, phone, code))) != 1 {
		c.Attempts, problem = c.Attempts+1, "验证码不正确"
	} else {
		c.Digest = "" // a code is used once
	}
	_, e = tx.Put("sms_codes", core.Record{ID: user, Owner: user, Data: core.Data(c)}, row.Version)
	return problem, e
}

// ownsVerifiedPhone is the user's verified phone, which phone_owners must
// give to the user.
func ownsVerifiedPhone(tx store.Transaction, user string) (string, error) {
	row, e := tx.Get("users", user)
	if e != nil {
		return "", e
	}
	var p struct {
		VerifiedPhone string `json:"verifiedPhone"`
		Archived      bool   `json:"archived"`
	}
	if json.Unmarshal(row.Data, &p) != nil {
		return "", errors.New("用户资料异常")
	}
	if p.VerifiedPhone == "" || p.Archived {
		return "", errPasswordNoPhone
	}
	owner, e := tx.Get("phone_owners", p.VerifiedPhone)
	var o phoneOwner
	if errors.Is(e, core.ErrNotFound) || (e == nil && (json.Unmarshal(owner.Data, &o) != nil || o.User != user)) {
		return "", errPasswordNoPhone
	}
	return p.VerifiedPhone, e
}
