package provider

import (
	"doubo/server/internal/core"
	"sync"
	"time"
)

// A job that waits for a place asks again every few seconds (worker.Run); one
// not heard of for this long waits no more.
const lineForgets = 30 * time.Second

// MixLine knows who waits for a place to render on this server (Mix.Slots),
// so that a batch's later videos (core.MixInput.Later) let everybody else go
// first: nobody waits longer behind a batch of ten than behind one of five.
type MixLine struct {
	mu    sync.Mutex
	asked map[string]time.Time // when each of the others last asked
}

// lets reports whether j may take a place that is free. A later video gives
// way only as long as the others have to be done, then takes its chance too.
func (l *MixLine) lets(j core.Job, now time.Time) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, at := range l.asked {
		if now.Sub(at) > lineForgets {
			delete(l.asked, id)
		}
	}
	if j.Input.Mix.Later() {
		return len(l.asked) == 0 || now.Sub(j.CreatedAt) > core.JobTimeLimitFor(j.Input)/core.LaterTimes
	}
	if l.asked == nil {
		l.asked = map[string]time.Time{}
	}
	l.asked[j.ID] = now
	return true
}

func (l *MixLine) leaves(j core.Job) {
	if l != nil {
		l.mu.Lock()
		delete(l.asked, j.ID)
		l.mu.Unlock()
	}
}

// place takes a place to render, to be left when done; with none for j now it
// is nil, and j asks again in its next round.
func (p *Mix) place(j core.Job) (leave func()) {
	if p.Slots == nil {
		return func() {}
	}
	if !p.Line.lets(j, time.Now()) {
		return nil
	}
	select {
	case p.Slots <- struct{}{}:
		p.Line.leaves(j)
		return func() { <-p.Slots }
	default:
		return nil
	}
}
