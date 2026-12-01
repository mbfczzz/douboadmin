package api

import (
	"context"
	"time"
)

// attempt counts one more try on key within window (which starts with the
// first try) and returns the count and the window's time left. Counting
// comes before the check it guards, so parallel tries cannot pass a limit.
func (s *Sessions) attempt(ctx context.Context, key string, window time.Duration) (int, time.Duration, error) {
	if s.Redis != nil {
		n, e := s.Redis.Eval(ctx, `local n=redis.call('INCR',KEYS[1]); if n==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end; return {n, redis.call('PTTL',KEYS[1])}`, []string{"doubo:attempt:" + key}, window.Milliseconds()).Int64Slice()
		if e != nil || len(n) != 2 {
			return 0, 0, e
		}
		return int(n[0]), time.Duration(n[1]) * time.Millisecond, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	b := s.limits["attempt:"+key]
	if b.Until.Before(now) {
		b = bucket{Until: now.Add(window)}
	}
	b.Count++
	s.limits["attempt:"+key] = b
	return b.Count, b.Until.Sub(now), nil
}

// clearAttempts forgets key's tries (a right password, a new password).
func (s *Sessions) clearAttempts(ctx context.Context, key string) error {
	if s.Redis != nil {
		return s.Redis.Del(ctx, "doubo:attempt:"+key).Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.limits, "attempt:"+key)
	return nil
}
