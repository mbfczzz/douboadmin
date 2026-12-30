package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A copy of a source video is made once, of its owner's file only. Why there is
// none is said as the writer says it, and nothing is kept then.
func TestACopyOfASourceVideoIsMadeOnceForItsOwner(t *testing.T) {
	s, objects, _ := silentService(t)
	made := 0
	write := func(_ context.Context, src, out string) error {
		made++
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return os.WriteFile(out, append([]byte("covered "), data...), 0o600)
	}
	const key = "ready/clip-covered-1.mp4"
	if url, size := s.KeptCopy(t.Context(), key); url != "" || size != 0 {
		t.Fatal("there is none yet:", url, size)
	}
	for range 2 {
		if url, err := s.SourceCopy(t.Context(), "u", "clip", key, write); err != nil || url != "https://oss/"+key {
			t.Fatal(url, err)
		}
	}
	if made != 1 || objects.kept[key] != "covered picture+sound of /uploads/u/clip.mp4" {
		t.Fatal(made, objects.kept)
	}
	if url, size := s.KeptCopy(t.Context(), key); url != "https://oss/"+key || size != int64(len(objects.kept[key])) {
		t.Fatal(url, size)
	}
	for id, owner := range map[string]string{"clip": "someone else", "gone": "u"} {
		if url, err := s.SourceCopy(t.Context(), owner, id, "ready/theirs.mp4", write); err == nil || url != "" {
			t.Error("made a copy of what is not theirs:", owner, id, url)
		}
	}
	refused := errors.New("nothing to change")
	if _, err := s.SourceCopy(t.Context(), "u", "clip", "ready/clip-even-1.mp4", func(context.Context, string, string) error { return refused }); !errors.Is(err, refused) {
		t.Error(err)
	}
	if made != 1 || len(objects.kept) != 1 {
		t.Error("more was made or kept than one copy:", made, objects.kept)
	}
	// A picture made of a file is kept as one.
	picture := func(_ context.Context, _, out string) error {
		if filepath.Ext(out) != ".jpg" {
			t.Error("FFmpeg goes by the name:", out)
		}
		return os.WriteFile(out, []byte("head"), 0o600)
	}
	if url, err := s.SourceCopy(t.Context(), "u", "clip", "ready/clip-head-v1.jpg", picture); err != nil || url != "https://oss/ready/clip-head-v1.jpg" || objects.kinds["ready/clip-head-v1.jpg"] != "image/jpeg" || objects.kinds[key] != "video/mp4" {
		t.Error(url, err, objects.kinds)
	}
	s.Objects = nil
	if url, err := s.SourceCopy(t.Context(), "u", "clip", key, write); err == nil {
		t.Error("a copy without a place to keep it:", url)
	}
	if url, size := s.KeptCopy(t.Context(), key); url != "" || size != 0 {
		t.Error("a copy where none are kept:", url, size)
	}
}
