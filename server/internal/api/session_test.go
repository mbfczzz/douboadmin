package api

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedRedisSessionsAndAtomicLimit(t *testing.T) {
	mr := miniredis.RunT(t)
	r1 := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer r1.Close()
	r2 := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer r2.Close()
	a, b := NewSessions(r1), NewSessions(r2)
	ctx := context.Background()
	token, e := a.Create(ctx, "user", "user")
	if e != nil {
		t.Fatal(e)
	}
	v, e := b.Get(ctx, token)
	if e != nil || v.ID != "user" {
		t.Fatal("session not shared", e)
	}
	if e = b.Delete(ctx, token); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Get(ctx, token); e == nil {
		t.Fatal("revocation did not propagate")
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 0 {
				s = b
			}
			ok, e := s.Allow(ctx, "user", 10)
			if e != nil {
				t.Error(e)
			}
			if ok {
				accepted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if accepted.Load() != 10 {
		t.Fatalf("distributed quota accepted %d", accepted.Load())
	}
	mr.FastForward(61 * time.Second)
	ok, e := b.Allow(ctx, "user", 10)
	if e != nil || !ok {
		t.Fatal("quota did not expire", e)
	}
}

// update keeps a session's expiry and never brings back one already gone.
func TestSessionUpdateKeepsExpiryInRedis(t *testing.T) {
	mr := miniredis.RunT(t)
	r := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer r.Close()
	s, ctx := NewSessions(r), context.Background()
	token, _ := s.create(ctx, Identity{ID: "u", Role: "user", Expires: time.Now().Add(24 * time.Hour), PasswordVersion: "v1"})
	mr.FastForward(time.Hour)
	if e := s.update(ctx, token, Identity{ID: "u", Role: "user", Expires: time.Now().Add(23 * time.Hour), PasswordVersion: "v2"}); e != nil {
		t.Fatal(e)
	}
	if v, e := s.Get(ctx, token); e != nil || v.PasswordVersion != "v2" || mr.TTL(tokenKey(token)) != 23*time.Hour {
		t.Fatal(v, e, mr.TTL(tokenKey(token)))
	}
	if e := s.update(ctx, "gone", Identity{ID: "u"}); e != nil || mr.Exists(tokenKey("gone")) {
		t.Fatal("a missing session was created", e)
	}
}

// Password tries count in Redis too: a window from the first try, cleared on demand.
func TestAttemptsCountWithinAWindowInRedis(t *testing.T) {
	mr := miniredis.RunT(t)
	r := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer r.Close()
	s, ctx := NewSessions(r), context.Background()
	for want := 1; want <= 3; want++ {
		n, left, e := s.attempt(ctx, "password:13800138000", 15*time.Minute)
		if e != nil || n != want || left <= 14*time.Minute || left > 15*time.Minute {
			t.Fatal(n, left, e)
		}
	}
	mr.FastForward(15 * time.Minute)
	if n, _, _ := s.attempt(ctx, "password:13800138000", 15*time.Minute); n != 1 {
		t.Fatal("a new window after the old one ends", n)
	}
	if e := s.clearAttempts(ctx, "password:13800138000"); e != nil {
		t.Fatal(e)
	}
	if n, _, _ := s.attempt(ctx, "password:13800138000", 15*time.Minute); n != 1 {
		t.Fatal("cleared", n)
	}
}
