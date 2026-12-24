package api

import (
	"bytes"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// spokenVideo is a six second video of the user's with this sound.
func spokenVideo(t *testing.T, a *Server, id, sound string) {
	t.Helper()
	drawnVideo(t, a, id, "testsrc=size=180x320:rate=10:duration=6")
	full := filepath.Join(a.Config.MediaDir, "uploads/user-a/"+id+".mp4")
	if out, err := exec.Command(a.MixTools.FFmpeg, "-nostdin", "-loglevel", "error", "-y", "-i", full, "-f", "lavfi", "-i", sound,
		"-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", full+".2.mp4").CombinedOutput(); err != nil {
		t.Skip("cannot give the video a sound: ", string(out))
	}
	if err := os.Rename(full+".2.mp4", full); err != nil {
		t.Fatal(err)
	}
}

// The voices of a part are cut from its video once, whoever goes on from it.
func TestAPartsVoicesAreKeptOnce(t *testing.T) {
	a, _, _ := setup(t)
	spokenVideo(t, a, "v", "sine=frequency=300:duration=6")
	id, err := a.SoundOf(t.Context(), "user-a", "v", 1, 4)
	if err != nil || id != core.SoundID("v") {
		t.Fatal(id, err)
	}
	row, err := a.Store.Get(t.Context(), "assets", id)
	var kept media.Asset
	if err != nil || row.Owner != "user-a" || json.Unmarshal(row.Data, &kept) != nil || kept.Type != "audio/wave" || kept.FrameOf != "v" || kept.FrameAt != 1 || math.Abs(kept.Duration-4) > 0.1 {
		t.Fatalf("%v %+v", err, kept)
	}
	data, err := os.ReadFile(filepath.Join(a.Config.MediaDir, kept.Key))
	if length, _ := media.AudioDuration(bytes.NewReader(data), kept.Type); err != nil || math.Abs(length-4) > 0.1 {
		t.Fatal(length, err)
	}
	a.MixTools = mixrender.Tools{} // nothing is cut again
	if again, err := a.SoundOf(t.Context(), "user-a", "v", 1, 4); again != id || err != nil {
		t.Fatal(again, err)
	}
	if other, err := a.SoundOf(t.Context(), "user-b", "v", 1, 4); err == nil {
		t.Fatal("another user's voices", other)
	}
}

func TestNoVoicesToKeep(t *testing.T) {
	a, _, _ := setup(t)
	drawnVideo(t, a, "mute", "testsrc=size=180x320:rate=10:duration=3")
	spokenVideo(t, a, "still", "anullsrc=duration=6")
	spokenVideo(t, a, "v", "sine=frequency=300:duration=6")
	frameVideo(t, a, "theirs", "user-b", nil)
	for video, from := range map[string]float64{"mute": 0, "still": 0, "v": 5, "theirs": 0, "none": 0} { // v: a second is left
		if id, err := a.SoundOf(t.Context(), "user-a", video, from, 4); err == nil {
			t.Error(video, id)
		} else if _, err := a.Store.Get(t.Context(), "assets", core.SoundID(video)); err == nil {
			t.Error(video, "left a sound")
		}
	}
}
