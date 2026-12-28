package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// A batch of ten puts no more in front of anyone than a batch of five did:
// its later videos wait while anybody else does, then are cut.
func TestABatchsLaterVideosLetEverybodyElseGoFirst(t *testing.T) {
	s := store.NewMemory()
	r := &fakeRenderer{produced: 20}
	places := make(chan struct{}, 1)
	p := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Slots: places, Line: &MixLine{}}
	job := func(id string, variant int) core.Job {
		j := mixJob(t, s)
		mix := *j.Input.Mix
		mix.Narration, mix.TTSModel, mix.Captions, mix.Variant = false, "", false, variant
		j.ID, j.CreatedAt, j.Input.Voice, j.Input.Mix = id, time.Now(), "", &mix
		return j
	}
	waits := func(j core.Job) bool {
		before := r.renders
		_, err := p.Generate(t.Context(), j)
		if err != nil && !errors.Is(err, ErrPending) || (err != nil) != (r.renders == before) {
			t.Fatal(j.ID, err, r.renders)
		}
		return err != nil
	}
	later, other := job("later", 5), job("other", 4)
	places <- struct{}{} // somebody renders
	if !waits(later) || !waits(other) {
		t.Fatal("cut without a place")
	}
	<-places
	if !waits(later) || execution(t, s, "later").Note != "等待其他混剪完成" {
		t.Fatal("a later video went before one that waits")
	}
	if waits(other) || waits(later) || len(places) != 0 {
		t.Fatal("everybody is cut once the one in front is", len(places))
	}
	if first := job("alone", 9); waits(first) {
		t.Fatal("with nobody else waiting, a later video goes at once")
	}
}

func TestTheLineForgetsWhoLeftAndLetsNobodyWaitForEver(t *testing.T) {
	now := time.Now()
	at := func(id string, variant int, made time.Time) core.Job {
		return core.Job{ID: id, CreatedAt: made, Input: core.JobInput{Kind: "mix", VideoTimeoutMinutes: core.LaterMinutes(0), Mix: &core.MixInput{Variant: variant}}}
	}
	line := &MixLine{}
	if !line.lets(at("removal", 0, now), now) || line.lets(at("later", 7, now), now.Add(6*time.Second)) {
		t.Fatal("whatever is made here comes before a later video")
	}
	if !line.lets(at("later", 7, now), now.Add(lineForgets+time.Second)) || len(line.asked) != 0 {
		t.Fatal("waits for a job that ended or was deleted")
	}
	line.lets(at("busy", 0, now), now)
	if line.lets(at("later", 7, now.Add(-39*time.Minute)), now) || !line.lets(at("later", 7, now.Add(-41*time.Minute)), now) {
		t.Fatal("a later video gives way for as long as the others have, no longer")
	}
	if none := (*MixLine)(nil); !none.lets(at("later", 9, now), now) {
		t.Fatal("no line: whoever asks")
	}
	var all sync.WaitGroup
	p := &Mix{Slots: make(chan struct{}, 2), Line: line}
	for i := range 40 {
		all.Go(func() {
			if leave := p.place(at(fmt.Sprint(i), i%10, now)); leave != nil {
				leave()
			}
		})
	}
	all.Wait()
	if len(p.Slots) != 0 {
		t.Fatal("a place was not given back")
	}
}
