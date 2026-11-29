package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

// A reply at the relay stops when the user stops it (before or while it is
// pending there), and does not stay pending past a chat turn's time.
func TestRelayChatStopsAndTimesOut(t *testing.T) {
	var posts atomic.Int32
	p, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"id":"task_c","status":"processing"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"task_c","status":"processing"}`))
	})
	ctx := context.Background()
	m := core.Model{ID: "chat", Key: "relay-chat", Name: "Chat", Kind: "chat", Available: true, Published: true}
	_, _ = p.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0)
	job := func(key string) core.Job {
		return core.NewJob("user", key, core.JobInput{Kind: "chat", Model: "chat", Prompt: "你好"})
	}
	stopped := job("stopped-first")
	_ = StopChat(ctx, p.Store, stopped.ID, "user")
	if _, err := p.Generate(ctx, stopped); err == nil || err.Error() != "已停止回复" || posts.Load() != 0 {
		t.Fatal("a stopped reply was sent", err, posts.Load())
	}
	pending := job("stopped-later")
	if _, err := p.Generate(ctx, pending); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	_ = StopChat(ctx, p.Store, pending.ID, "user")
	if _, err := p.Generate(ctx, pending); err == nil || err.Error() != "已停止回复" {
		t.Fatal("stop ignored while pending", err)
	}
	late := job("too-long")
	if _, err := p.Generate(ctx, late); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	row, _ := p.Store.Get(ctx, "executions", late.ID)
	var e Execution
	_ = json.Unmarshal(row.Data, &e)
	e.StartedAt = time.Now().Add(-relayChatLimit - time.Minute)
	_, _ = p.Store.Put(ctx, "executions", core.Record{ID: late.ID, Data: core.Data(e)}, row.Version)
	if _, err := p.Generate(ctx, late); err == nil || err.Error() != "回复超时，请重新发送" {
		t.Fatal("a reply stayed pending", err)
	}
}
