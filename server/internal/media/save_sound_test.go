package media

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// MP3 without an ID3 tag, and a dubbed video, are both a sound turn's result.
func TestSaveTakesWhatASoundModelReturns(t *testing.T) {
	dir := t.TempDir()
	s := &Service{Store: store.NewMemory(), Dir: dir}
	bare := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 600)...)
	film := append([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), make([]byte, 600)...)
	for name, tc := range map[string]struct {
		data []byte
		in   core.JobInput
		ok   bool
	}{
		"mp3":     {bare, core.JobInput{Kind: "audio"}, true},
		"dubbed":  {film, core.JobInput{Kind: "audio", Mode: core.SoundTranslate, Assets: []string{"v"}}, true},
		"tts mp4": {film, core.JobInput{Kind: "audio"}, false},
		"image":   {bare, core.JobInput{Kind: "image"}, false},
	} {
		path := filepath.Join(dir, "in")
		if err := os.WriteFile(path, tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		_, err := s.SaveLocal(t.Context(), core.Job{ID: name, UserID: "u", Input: tc.in}, path)
		if tc.ok != (err == nil) || !tc.ok && !errors.Is(err, ErrResultType) {
			t.Error(name, err)
		}
	}
}
