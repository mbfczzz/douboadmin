package provider

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"strings"
	"testing"
	"time"
)

// One video is worked on at a time. The other jobs ask again, so that none of
// them holds a worker, but not for ever; what is there already needs no turn.
func TestJobsWaitForTheirTurnWithoutHoldingAWorker(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9))
	s := NewSourceVideos(CoverAll, studio, studio, nil)
	j, refs := swapJob("omni_ref", swapPrompt)
	s.turn <- struct{}{} // another job has it
	j.CreatedAt = time.Now()
	if prompt, out, err := s.Ready(t.Context(), j, anyModel, refs); !errors.Is(err, ErrPending) || prompt != "" || out != nil || len(studio.keys) > 0 {
		t.Fatal(prompt, out, err)
	}
	j.CreatedAt = time.Now().Add(-core.JobTimeLimitFor(j.Input) / turnShare)
	if prompt, out := readied(t, s, j, anyModel, refs); prompt != swapPrompt || out[1].URL != "https://clip" {
		t.Error("it has waited long enough, and goes as it is:", prompt, out)
	}
	<-s.turn
	j.CreatedAt = time.Now()
	if _, out := readied(t, s, j, anyModel, refs); len(studio.keys) != 1 || !strings.HasSuffix(out[1].URL, studio.keys[0]) || len(s.turn) != 0 {
		t.Fatal("its turn, which it leaves to the next:", out, studio.keys, len(s.turn))
	}
	s.turn <- struct{}{}
	studio.kept = map[string]int64{studio.keys[0]: 1000}
	if prompt, out := readied(t, s, j, anyModel, refs); prompt == swapPrompt || !strings.HasSuffix(out[1].URL, studio.keys[0]) || len(studio.keys) != 1 {
		t.Error("the copy is there:", prompt, out, studio.keys)
	}
	studio.kept[studio.keys[0]] = 60 << 20
	if prompt, out := readied(t, s, j, anyModel, refs); prompt != swapPrompt || out[1].URL != "https://clip" {
		t.Error("the copy is there, too large for this model:", prompt, out)
	}
}

// A round that ends in the middle of it has sent nothing: the next one goes on.
func TestARoundThatEndsIsTakenUpAgain(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9))
	studio.fails = "copy"
	j, refs := swapJob("omni_ref", swapPrompt)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	s := NewSourceVideos(CoverAll, studio, studio, nil)
	if prompt, out, err := s.Ready(ended, j, anyModel, refs); !errors.Is(err, ErrPending) || prompt != "" || out != nil {
		t.Error(prompt, out, err)
	}
	if len(s.turn) != 0 {
		t.Error("its turn was not left")
	}
}

// A copy is one for the same faces in the same video, with or without its sound.
func TestCopiesAreKeptApart(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9))
	keys := map[string]bool{}
	silent := strings.Replace(swapPrompt, "【约束】画面稳定。", "【声音】去掉原声。改成男声。", 1)
	for _, prompt := range []string{swapPrompt, swapPrompt, strings.Replace(swapPrompt, "黑衣女生", "红衣女生", 1), silent} {
		j, refs := swapJob("omni_ref", prompt)
		j.Input.SessionID = "project"
		readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, anyModel, refs)
	}
	if !studio.silent {
		t.Error("a film whose sound is made anew is sent its video without the original's")
	}
	for _, key := range studio.keys {
		keys[key] = true
	}
	if len(studio.keys) != 4 || len(keys) != 3 {
		t.Error(studio.keys)
	}
	edit, refs := swapJob("video_edit", swapPrompt) // it has all pictures of a fast video, a reference but half
	if readied(t, NewSourceVideos(CoverAll, studio, studio, nil), edit, anyModel, refs); len(studio.keys) != 5 || keys[studio.keys[4]] {
		t.Error("an edit has a copy of its own:", studio.keys)
	}
}
