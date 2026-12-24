package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// What an editor makes of a video in an Agent project stays there, as 后期
// does; and it takes a drama joined whole, longer than any mix.
func TestAnEditorsJobStaysInItsProjectAtAnyLength(t *testing.T) {
	a, user := mixFixture(t, true)
	a.MixTools.CanErase, a.MixTools.CanSeparate = true, true
	for id, seconds := range map[string]float64{"drama": 75.2, "endless": 361, "film": 200} {
		if _, err := a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(media.Asset{Key: "u/" + id + ".mp4", Type: "video/mp4", Duration: seconds, Size: 1 << 20})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for id, owner := range map[string]string{"p1": "user-a", "p2": "user-b"} {
		if _, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: id, Owner: owner, Data: core.Data(core.AgentSession{Title: "雨夜"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := call(a, "GET", "/api/mix/config", user, "", nil).Body.String(); !strings.Contains(got, `"toolSeconds":360`) {
		t.Fatal(got)
	}
	for name, job := range map[string]func() core.JobInput{"subtitles": subtitleJob, "removal": removalJob, "redub": func() core.JobInput { return soundJob("redub") }, "separate": func() core.JobInput { return soundJob("separate") }} {
		quote := func(edit func(*core.JobInput)) (int, string) {
			in := job()
			edit(&in)
			w := call(a, "POST", "/api/jobs/quote", user, "", in)
			return w.Code, w.Body.String()
		}
		for _, bad := range []func(*core.JobInput){
			func(in *core.JobInput) { in.SessionID = "p2" },
			func(in *core.JobInput) { in.Assets, in.Duration = []string{"drama"}, 60 },
			func(in *core.JobInput) { in.Assets, in.Duration = []string{"endless"}, 361 },
		} {
			if code, body := quote(bad); code != 400 {
				t.Error(name, code, body)
			}
		}
		if _, body := quote(func(in *core.JobInput) { in.Assets, in.Duration = []string{"endless"}, 361 }); !strings.Contains(body, "视频超过 6 分钟") {
			t.Error(name, body)
		}
		in := job()
		in.SessionID, in.Assets, in.Duration = "p1", []string{"drama"}, 76
		var q struct{ Units int64 }
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil {
			t.Fatal(name, w.Code, w.Body.String())
		}
		in.ExpectedCostUnits = &q.Units
		var made core.Job
		if w := call(a, "POST", "/api/jobs", user, "editor-"+name, in); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &made) != nil || made.Input.SessionID != "p1" || made.Input.Duration != 76 {
			t.Fatal(name, w.Code, w.Body.String())
		}
		if name != "subtitles" && name != "removal" {
			continue
		}
		// Its picture is encoded anew: over two minutes that is done at 720p, whatever was asked, so the round is not outlasted.
		for video, want := range map[string]string{"drama": "1080p", "film": "720p"} {
			sharp := job()
			sharp.Assets, sharp.Resolution, sharp.Duration = []string{video}, "1080p", map[string]int{"drama": 76, "film": 200}[video]
			if w := call(a, "POST", "/api/jobs/quote", user, "", sharp); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil {
				t.Fatal(name, video, w.Code, w.Body.String())
			}
			sharp.ExpectedCostUnits = &q.Units
			if w := call(a, "POST", "/api/jobs", user, "sharp-"+name+video, sharp); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &made) != nil || made.Input.Resolution != want {
				t.Error(name, video, w.Code, made.Input.Resolution, w.Body.String())
			}
		}
	}
}

// A picture asked for while two others are being read waits for its turn.
func TestASubtitleFrameWaitsForItsTurn(t *testing.T) {
	a, user := mixFixture(t, true)
	a.MixTools.CanErase = true
	a.Media = &media.Service{Store: a.Store}
	a.frameSlots <- struct{}{}
	a.frameSlots <- struct{}{}
	done := make(chan int, 1)
	go func() {
		done <- call(a, "POST", "/api/mix/subtitle-frame", user, "", map[string]any{"assetId": "clip", "at": 1}).Code
	}()
	select {
	case code := <-done:
		t.Fatal("it did not wait", code)
	case <-time.After(150 * time.Millisecond):
	}
	<-a.frameSlots
	select {
	case code := <-done:
		if code == 429 { // the file itself cannot be fetched here
			t.Fatal(code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it never had its turn")
	}
}
