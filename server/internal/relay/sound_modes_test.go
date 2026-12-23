package relay

import (
	"doubo/server/internal/core"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestCatalogKeepsTheSoundModesLeftOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[
{"id":"seed-audio-1.5","modality":"audio","credit_cost":8,"params_schema":{"audio_modes":["omni_dubbing","tts","video_translation","audio_separation"]},"managed_constraints":{"modes":[]}},
{"id":"translator","modality":"audio","credit_cost":8,"params_schema":{"audio_modes":["omni_dubbing","tts","video_translation","audio_separation"]},"managed_constraints":{"modes":["video_translation"]}}]}`))
	}))
	defer srv.Close()
	models, err := New(srv.URL, "key").Catalog(t.Context())
	if err != nil || !slices.Equal(models[0].Modes, core.SoundModes) || !slices.Equal(models[1].Modes, []string{core.SoundTranslate}) {
		t.Fatal(models, err)
	}
	if !models[0].Supported() || !models[1].Supported() {
		t.Fatal("not importable")
	}
}
