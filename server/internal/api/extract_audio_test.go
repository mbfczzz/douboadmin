package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/speech"
	"encoding/json"
	"strings"
	"testing"
)

// 音频提取 is offered once 豆包语音, storage and FFmpeg are there; it hears
// only the caller's own audio file, up to 30 minutes.
func TestAudioExtractionTakesOnlyTheUsersOwnAudio(t *testing.T) {
	a, one, two := setup(t)
	body := map[string]any{"assetId": "voice"}
	if w := call(a, "POST", "/api/extract/audio", one, "", body); w.Code != 503 {
		t.Fatal("offered without speech recognition", w.Code)
	}
	var cfg struct{ ExtractAudio bool }
	_ = json.Unmarshal(call(a, "GET", "/api/config", "", "", nil).Body.Bytes(), &cfg)
	if cfg.ExtractAudio {
		t.Fatal("advertised without speech recognition")
	}
	a.Speech = &speech.Client{Key: "k", BaseURL: "http://127.0.0.1:1"}
	a.Objects = &countingObjects{}
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects}
	a.MixTools = mixrender.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}
	_ = json.Unmarshal(call(a, "GET", "/api/config", "", "", nil).Body.Bytes(), &cfg)
	if !cfg.ExtractAudio {
		t.Fatal("not advertised")
	}
	put := func(id, typ string, seconds float64) {
		_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"key": "uploads/" + id, "type": typ, "size": 1, "duration": seconds})}, 0)
	}
	put("clip", "video/mp4", 10)
	put("long", "audio/mpeg", 31*60)
	for _, c := range []struct {
		token, id, want string
	}{{one, "clip", "MP3 或 WAV"}, {one, "long", "最长 30 分钟"}, {two, "voice", "不可用"}} {
		if w := call(a, "POST", "/api/extract/audio", c.token, "", map[string]any{"assetId": c.id}); w.Code != 400 || !strings.Contains(w.Body.String(), c.want) {
			t.Fatal(c.id, w.Code, w.Body.String())
		}
	}
}
