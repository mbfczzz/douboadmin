package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// One device per account (老板要求：同一账号同一时间只在一台设备使用): a
// user's new sign-in replaces their session before; the device still using
// that one is told so (SESSION_REPLACED) and signs in again. Admin sessions
// are not limited.

// errSessionReplaced is a session ended by a sign-in elsewhere; it is
// also "not found" to everything that only asks whether one is live.
var errSessionReplaced = fmt.Errorf("%w: 账号已在其他设备登录", core.ErrNotFound)

const replacedMessage = "账号已在其他设备登录，请重新登录"

func userSessionKey(id string) string { return "doubo:user-session:" + id }

// updateScript rewrites a live session, keeping its expiry; a session gone
// or replaced is left as it is.
const updateScript = `
local v = redis.call('GET', KEYS[1])
if not v or string.find(v, '"replaced":true', 1, true) then return 0 end
redis.call('SET', KEYS[1], ARGV[1], 'KEEPTTL')
return 1`

func (s *Sessions) createUser(ctx context.Context, token string, v Identity) error {
	key, ttl := tokenKey(token), int((24 * time.Hour).Seconds())
	gone, _ := json.Marshal(Identity{ID: v.ID, Role: v.Role, Replaced: true, Expires: v.Expires})
	if s.Redis != nil {
		// One key per command (a clustered Redis needs that): the new session,
		// then the user's pointer swapped to it (GETSET: each session before
		// is handed back exactly once, however many sign in at once), then
		// the one handed back marked replaced if it is still there.
		b, _ := json.Marshal(v)
		day := time.Duration(ttl) * time.Second
		if err := s.Redis.Set(ctx, key, b, day).Err(); err != nil {
			return err
		}
		before, err := s.Redis.GetSet(ctx, userSessionKey(v.ID), key).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return err
		}
		if err := s.Redis.Expire(ctx, userSessionKey(v.ID), day).Err(); err != nil {
			return err
		}
		if before != "" && before != key {
			// Signed out of, or expired: nothing is left to end, and Redis says so
			// with Nil. Every sign-in after a sign-out failed on it once.
			if err := s.Redis.SetArgs(ctx, before, gone, redis.SetArgs{Mode: "XX", TTL: day}).Err(); err != nil && !errors.Is(err, redis.Nil) {
				return err
			}
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range s.local { // (without Redis) expired sessions go
		if old.Expires.Before(time.Now()) {
			delete(s.local, k)
		}
	}
	if before, ok := s.users[v.ID]; ok && before != key {
		if old, live := s.local[before]; live {
			old.Replaced = true
			s.local[before] = old
		}
	}
	s.local[key], s.users[v.ID] = v, key
	return nil
}

// redisXX: overwrite only an existing key, for ttl.
func redisXX(ttl time.Duration) redis.SetArgs {
	return redis.SetArgs{Mode: "XX", TTL: max(ttl, time.Second)}
}
