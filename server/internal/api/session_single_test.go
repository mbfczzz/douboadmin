package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// One device per account: a user's new sign-in ends the one before (told
// apart from an expired one), on every server sharing Redis and without
// Redis; another user and admins are not affected; an update cannot bring
// an ended session back.
func TestASignInElsewhereEndsTheSessionBefore(t *testing.T) {
	mr := miniredis.RunT(t)
	r1, r2 := redis.NewClient(&redis.Options{Addr: mr.Addr()}), redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { r1.Close(); r2.Close() })
	for name, pair := range map[string][2]*Sessions{"redis": {NewSessions(r1), NewSessions(r2)}, "memory": func() [2]*Sessions { s := NewSessions(nil); return [2]*Sessions{s, s} }()} {
		ctx := context.Background()
		phone, tablet := pair[0], pair[1]
		first, _ := phone.Create(ctx, "u1", "user")
		other, _ := phone.Create(ctx, "u2", "user")
		admin, _ := phone.CreateAdmin(ctx, "a1", "admin", "super")
		admin2, _ := tablet.CreateAdmin(ctx, "a1", "admin", "super")
		second, _ := tablet.Create(ctx, "u1", "user")
		if _, err := phone.Get(ctx, first); !errors.Is(err, errSessionReplaced) || !errors.Is(err, core.ErrNotFound) {
			t.Fatal(name, "the first device still signed in", err)
		}
		for _, live := range []string{second, other, admin, admin2} {
			if _, err := phone.Get(ctx, live); err != nil {
				t.Fatal(name, "ended a session it should not", err)
			}
		}
		if err := phone.update(ctx, first, Identity{ID: "u1", Role: "user", Expires: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if _, err := phone.Get(ctx, first); !errors.Is(err, errSessionReplaced) {
			t.Fatal(name, "an update brought it back", err)
		}
		again, _ := phone.Create(ctx, "u1", "user") // back on the first device
		if _, err := tablet.Get(ctx, second); !errors.Is(err, errSessionReplaced) {
			t.Fatal(name, "the tablet still signed in", err)
		}
		if _, err := tablet.Get(ctx, again); err != nil {
			t.Fatal(name, err)
		}
	}
}

// Who signed out, or whose session ran out, signs in again at the first try.
func TestSigningInAfterSigningOut(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { client.Close() })
	for name, s := range map[string]*Sessions{"redis": NewSessions(client), "memory": NewSessions(nil)} {
		ctx := t.Context()
		first, err := s.Create(ctx, "u1", "user")
		if err != nil || s.Delete(ctx, first) != nil {
			t.Fatal(name, err)
		}
		second, err := s.Create(ctx, "u1", "user")
		if err != nil {
			t.Fatal(name, "refused after a sign-out:", err)
		}
		if name == "redis" {
			mr.Del(tokenKey(second)) // it ran out a moment before what points to it
		}
		third, err := s.Create(ctx, "u1", "user")
		if err != nil {
			t.Fatal(name, "refused after the last one ran out:", err)
		}
		if _, err = s.Get(ctx, third); err != nil {
			t.Fatal(name, err)
		}
	}
}

// The device signed in before is told why, in words, and can sign in again;
// pages that only ask whether someone is signed in see no one (not an error).
func TestTheDeviceBeforeIsToldWhy(t *testing.T) {
	a, before, _ := setup(t)
	if _, err := a.Sessions.Create(t.Context(), "user-a", "user"); err != nil {
		t.Fatal(err)
	}
	w := call(a, "GET", "/api/me", before, "", nil)
	if w.Code != 401 || !strings.Contains(w.Body.String(), "SESSION_REPLACED") || !strings.Contains(w.Body.String(), "其他设备登录") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "GET", "/api/config", before, "", nil); w.Code != 200 {
		t.Fatal("config with an ended session", w.Code, w.Body.String())
	}
}

// signedIn is the token a sign-in reply carries (the device's session from
// then on: the one before it has ended).
func signedIn(t *testing.T, body []byte) string {
	t.Helper()
	var v struct{ Token string }
	if json.Unmarshal(body, &v) != nil || v.Token == "" {
		t.Fatal("no session", string(body))
	}
	return v.Token
}
