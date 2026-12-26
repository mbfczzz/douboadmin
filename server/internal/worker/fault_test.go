package worker

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"doubo/server/internal/store"
	"errors"
	"strings"
	"testing"
	"time"
)

// faulty breaks down on the tasks whose prompt says so.
type faulty struct{}

func (faulty) Generate(_ context.Context, j core.Job) (string, error) {
	if strings.Contains(j.Input.Prompt, "fault") {
		panic("index out of range")
	}
	return "好的", nil
}

// A fault in one task is the end of that task: those after it still run.
func TestAFaultEndsOnlyItsTask(t *testing.T) {
	s := store.NewMemory()
	first := core.NewJob("u", "first", core.JobInput{Kind: "chat", Prompt: "fault"})
	next := core.NewJob("u", "next", core.JobInput{Kind: "chat", Prompt: "你好"})
	next.CreatedAt = first.CreatedAt.Add(time.Millisecond)
	for _, j := range []core.Job{first, next} {
		if _, err := s.CreateJob(t.Context(), j); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); RunChat(ctx, s, faulty{}) }()
	for stored := next; stored.Status != "succeeded" && ctx.Err() == nil; time.Sleep(20 * time.Millisecond) {
		stored, _ = s.Job(t.Context(), next.ID)
	}
	broken, _ := s.Job(t.Context(), first.ID)
	after, _ := s.Job(t.Context(), next.ID)
	if broken.Status != "failed" || broken.Error == "" || after.Status != "succeeded" || after.Result != "好的" {
		t.Fatal(broken.Status, broken.Error, after.Status, after.Result)
	}
	cancel()
	<-done
}

// A picture or a video may be paid for already: it is taken up again, and
// ends by its time limit. Nothing else would end a chat turn or an import.
func TestAFaultLosesNoPaidTask(t *testing.T) {
	for kind, later := range map[string]bool{"video": true, "image": true, "mix": true, "chat": false, "import": false} {
		_, err := generate(t.Context(), faulty{}, core.NewJob("u", kind, core.JobInput{Kind: kind, Prompt: "fault"}))
		if err == nil || errors.Is(err, provider.ErrRetryLater) != later {
			t.Error(kind, err)
		}
	}
}
