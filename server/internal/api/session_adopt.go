package api

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"
)

// AdoptSignIns brings the sign-ins made before one device per account
// (they have no pointer) under it, at start: per user, the latest stays
// (pointed at, unless a sign-in since took its place) and every other is
// ended as replaced (its device is told 账号已在其他设备登录). A user with
// one sign-in only gets the pointer. Safe to run again, and on several
// servers at once. Admin sessions are left alone.
func (s *Sessions) AdoptSignIns(ctx context.Context) (users, ended int, err error) {
	type live struct {
		key     string
		expires time.Time
	}
	groups := map[string][]live{}
	add := func(key string, v Identity) {
		if v.Role == "user" && !v.Replaced && v.Expires.After(time.Now()) {
			groups[v.ID] = append(groups[v.ID], live{key, v.Expires})
		}
	}
	if s.Redis == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for k, v := range s.local {
			add(k, v)
		}
	} else {
		iter := s.Redis.Scan(ctx, 0, "doubo:session:*", 500).Iterator()
		for iter.Next(ctx) {
			var v Identity
			if b, e := s.Redis.Get(ctx, iter.Val()).Bytes(); e == nil && json.Unmarshal(b, &v) == nil {
				add(iter.Val(), v)
			}
		}
		if err = iter.Err(); err != nil {
			return 0, 0, err
		}
	}
	for id, list := range groups {
		slices.SortFunc(list, func(a, b live) int { return b.expires.Compare(a.expires) }) // latest first
		kept := list[0].key
		if s.Redis == nil {
			if current, ok := s.users[id]; ok {
				kept = current
			} else {
				s.users[id] = kept
			}
		} else {
			if err = s.Redis.SetNX(ctx, userSessionKey(id), kept, time.Until(list[0].expires)).Err(); err != nil {
				return users, ended, err
			}
			if kept, err = s.Redis.Get(ctx, userSessionKey(id)).Result(); err != nil {
				return users, ended, err // (a sign-in since: its session is the one kept)
			}
		}
		users++
		for _, l := range list {
			if l.key == kept {
				continue
			}
			if s.Redis == nil {
				v := s.local[l.key]
				v.Replaced = true
				s.local[l.key] = v
			} else {
				gone, _ := json.Marshal(Identity{ID: id, Role: "user", Replaced: true, Expires: l.expires})
				if err = s.Redis.SetArgs(ctx, l.key, gone, redisXX(time.Until(l.expires))).Err(); errors.Is(err, redis.Nil) {
					err = nil // expired meanwhile: nothing to end
					continue
				} else if err != nil {
					return users, ended, err
				}
			}
			ended++
		}
	}
	return users, ended, nil
}
