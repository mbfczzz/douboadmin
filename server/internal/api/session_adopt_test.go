package api

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// Sign-ins made before one device per account: at start, a user's latest
// stays and the others end as replaced; a user on one device keeps it; a
// sign-in made since is the one kept; admins are left alone; again, nothing
// changes.
func TestSignInsFromBeforeComeUnderOneDevice(t *testing.T) {
	mr := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rc.Close() })
	ctx := context.Background()
	old := func(id, role string, age time.Duration) string { // as stored before: no pointer
		token := id + role + age.String()
		b, _ := json.Marshal(Identity{ID: id, Account: id, Role: role, Expires: time.Now().Add(24*time.Hour - age)})
		if err := rc.Set(ctx, tokenKey(token), b, 24*time.Hour-age).Err(); err != nil {
			t.Fatal(err)
		}
		return token
	}
	twoOld, twoNew := old("two", "user", 5*time.Hour), old("two", "user", time.Hour)
	alone := old("one", "user", 2*time.Hour)
	since1, since2 := old("since", "user", 3*time.Hour), old("since", "user", 2*time.Hour)
	admin1, admin2 := old("a1", "admin", time.Hour), old("a1", "admin", 2*time.Hour)
	s := NewSessions(rc)
	signedInSince, _ := s.Create(ctx, "since", "user") // after the deploy, before the adoption ran
	users, ended, err := s.AdoptSignIns(ctx)
	if err != nil || users != 3 || ended != 3 {
		t.Fatal(users, ended, err)
	}
	for token, want := range map[string]error{twoOld: errSessionReplaced, twoNew: nil, alone: nil, since1: errSessionReplaced, since2: errSessionReplaced, signedInSince: nil, admin1: nil, admin2: nil} {
		if _, err := s.Get(ctx, token); !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Fatal(token, err, want)
		}
	}
	// From now on the rule holds for them too.
	if _, err := s.Create(ctx, "one", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, alone); !errors.Is(err, errSessionReplaced) {
		t.Fatal("the device before stays signed in", err)
	}
	if users, ended, err := s.AdoptSignIns(ctx); err != nil || ended != 0 || users != 3 {
		t.Fatal("ran again", users, ended, err)
	}
}

// Without Redis (development) the same.
func TestSignInsFromBeforeComeUnderOneDeviceInMemory(t *testing.T) {
	s := NewSessions(nil)
	for _, token := range []string{"x1", "x2"} {
		s.local[tokenKey(token)] = Identity{ID: "x", Role: "user", Expires: time.Now().Add(time.Hour)}
	}
	s.local[tokenKey("x2")] = Identity{ID: "x", Role: "user", Expires: time.Now().Add(2 * time.Hour)}
	if _, ended, err := s.AdoptSignIns(context.Background()); err != nil || ended != 1 {
		t.Fatal(ended, err)
	}
	if _, err := s.Get(context.Background(), "x1"); !errors.Is(err, errSessionReplaced) {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), "x2"); err != nil {
		t.Fatal(err)
	}
}
