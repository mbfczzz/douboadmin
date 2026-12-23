package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"fmt"
	"io"
	"testing"
)

type frameObjects struct{ asked []string }

func (*frameObjects) Put(context.Context, string, io.Reader, string) error { return nil }
func (*frameObjects) URL(context.Context, string) (string, error) {
	return "https://frames.test/original", nil
}
func (o *frameObjects) ThumbnailAt(_ context.Context, key string, ms int) (string, error) {
	o.asked = append(o.asked, fmt.Sprintf("%s@%d", key, ms))
	return fmt.Sprintf("https://frames.test/%s?t=%d", key, ms), nil
}

// A storyboard shows each cut of a video by the frame at its middle; a
// picture, a missing number and another user's file get none.
func TestEachCutOfAVideoShowsItsOwnFrame(t *testing.T) {
	a, user := mixFixture(t, true)
	objects := &frameObjects{}
	a.Media = &media.Service{Store: a.Store, Objects: objects}
	scenes := []mixplan.BoardScene{{Asset: 1, Start: 0, Seconds: 2}, {Asset: 2, Seconds: 3}, {Asset: 1, Start: 6, Seconds: 3}, {Asset: 3, Seconds: 1}, {Asset: 9, Seconds: 1}}
	frames := a.sceneFrames(t.Context(), "user-a", []string{"clip", "pic", "theirs"}, scenes, map[int]string{})
	want := []string{"https://frames.test/u/v.mp4?t=1000", "", "https://frames.test/u/v.mp4?t=7500", "", ""}
	if fmt.Sprint(frames) != fmt.Sprint(want) {
		t.Fatalf("%q", frames)
	}
	if fmt.Sprint(objects.asked) != "[u/v.mp4@1000 u/v.mp4@7500]" {
		t.Fatal("read beyond the owner's videos", objects.asked)
	}
	// The versions of one request share what was read: no second lookup.
	if got := a.sceneFrames(t.Context(), "user-a", []string{"clip"}, scenes[:1], map[int]string{1: "u/read.mp4"}); fmt.Sprint(got) != "[https://frames.test/u/read.mp4?t=1000]" {
		t.Fatal("read a material again", got)
	}
	// Pictures only, or a store without snapshots: nothing new for old clients.
	if a.sceneFrames(t.Context(), user, []string{"pic"}, scenes[1:2], map[int]string{}) != nil {
		t.Fatal("a picture got a frame")
	}
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects}
	if a.sceneFrames(t.Context(), "user-a", []string{"clip"}, scenes[:1], map[int]string{}) != nil {
		t.Fatal("a store without snapshots signed a frame")
	}
}

// The mix page shows its price before anything is asked, as the
// confirmation prices it: only the models it will call.
func TestAMixIsEstimatedLikeItsQuote(t *testing.T) {
	a, user := mixFixture(t, true)
	base := estimateURL(core.JobInput{Kind: "mix", Model: core.MixModelID, Resolution: "720p", Ratio: "9:16", Duration: 30})
	for _, c := range []struct {
		query        string
		code         int
		units, voice int64
	}{
		{"", 200, 0, 0},                                // cut on this server: free
		{"&tts=tts", 200, 500, 500},                    // its 配音
		{"&tts=tts&style=auto", 200, 548, 500},         // and AI's two planning calls at most
		{"&tts=tts&style=auto&board=1", 200, 500, 500}, // a chosen plan is not planned again
		{"&preview=3", 200, 144, 0},                    // three plan previews, two calls each at most
	} {
		w := call(a, "GET", base+c.query, user, "", nil)
		var got struct{ Units, VoiceUnits int64 }
		if w.Code != c.code || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Units != c.units || got.VoiceUnits != c.voice {
			t.Errorf("%s: %d %s", c.query, w.Code, w.Body.String())
		}
	}
	for _, in := range []core.JobInput{
		{Kind: "mix", Model: core.MixModelID, Resolution: "720p", Ratio: "9:16", Duration: 25},
		{Kind: "mix", Model: core.MixModelID, Resolution: "720p", Ratio: "4:3", Duration: 30},
	} {
		if w := call(a, "GET", estimateURL(in), user, "", nil); w.Code != 400 {
			t.Errorf("%+v: %d", in, w.Code)
		}
	}
}
