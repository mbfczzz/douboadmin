package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

// silentStore keeps what is put into it, and serves the originals.
type silentStore struct {
	inputObjects
	origin string
	kept   map[string]string
	kinds  map[string]string // of what is kept
	full   bool              // a put is refused: another round made the file meanwhile
}

func (o *silentStore) Put(_ context.Context, key string, body io.Reader, kind string) error {
	if o.full {
		return errors.New("FileAlreadyExists")
	}
	data, err := io.ReadAll(body)
	o.kept[key], o.kinds[key] = string(data), kind
	return err
}

func (o *silentStore) DirectURL(_ context.Context, key string) (string, error) {
	return o.origin + "/" + key, nil
}

func (o *silentStore) ObjectSize(_ context.Context, key string) (int64, error) {
	if strings.HasPrefix(key, "uploads/") { // the originals are there
		return 9, nil
	}
	if _, ok := o.kept[key]; !ok {
		return 0, errors.New("NoSuchKey")
	}
	return int64(len(o.kept[key])), nil
}

const (
	revoiced = "参考@视频1的场景复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【声音】去掉原声。改成男声。台词：“你好”\n【重申】女主全片一致。"
	silenced = "参考@视频1复刻。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【声音】静音。"
	asItIs   = "参考@视频1的场景复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。\n【约束】声音和台词沿用原片。\n【声音】背景音乐换成轻快的。"
)

func silentService(t *testing.T) (*Service, *silentStore, *[]string) {
	t.Helper()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("picture+sound of " + r.URL.Path))
	}))
	t.Cleanup(origin.Close)
	records, objects, muted := store.NewMemory(), &silentStore{origin: origin.URL, kept: map[string]string{}, kinds: map[string]string{}}, &[]string{}
	for id, a := range map[string]Asset{"clip": {Key: "uploads/u/clip.mp4", Type: "video/mp4", Size: 9, Duration: 12, Width: 720, Height: 1280}, "face": {Key: "uploads/u/face.jpg", Type: "image/jpeg", Size: 9, Width: 720, Height: 1280}} {
		if _, err := records.Put(t.Context(), "assets", core.Record{ID: id, Owner: "u", Data: core.Data(a)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := records.Put(t.Context(), "models", core.Record{ID: "model", Data: core.Data(core.Model{ID: "model", Kind: "video", Available: true, Published: true})}, 0); err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: records, Objects: objects, Mute: func(_ context.Context, video, out string) error {
		data, err := os.ReadFile(video)
		*muted = append(*muted, string(data))
		if err != nil {
			return err
		}
		return os.WriteFile(out, []byte(strings.Replace(string(data), "+sound", "", 1)), 0o600)
	}}
	return s, objects, muted
}

// silentJob is a video that the Agent planned in a project.
func silentJob(prompt, mode string) core.Job {
	return core.Job{UserID: "u", Input: core.JobInput{Kind: "video", Mode: mode, Model: "model", SessionID: "project", Prompt: prompt, Assets: []string{"clip", "face"}}}
}

// A film whose sound is made anew is sent its video without the original's,
// copied once; every other job, and the pictures, go as they were.
func TestAVideoGoesWithoutItsSoundOnlyWhenThePromptSaysSo(t *testing.T) {
	s, objects, muted := silentService(t)
	urls := func(j core.Job) []string {
		t.Helper()
		refs, err := s.Inputs(t.Context(), j)
		if err != nil || len(refs) != 2 || refs[0].Type != "video" || refs[1].Type != "image" {
			t.Fatal(refs, err)
		}
		return []string{refs[0].URL, refs[1].URL}
	}
	original := []string{"https://oss/uploads/u/clip.mp4", "https://oss/uploads/u/face.jpg"}
	for name, j := range map[string]core.Job{
		"the original's sound stays":    silentJob(asItIs, "omni_ref"),
		"a prompt that names no sound":  silentJob("参考@视频1的场景复刻成片，女主换成@图片1。", "omni_ref"),
		"a remake that replaces nobody": silentJob("参考@视频1的镜头和节奏复刻一条同款。\n【声音】静音。", "omni_ref"), // the model wrote it
		"an edit keeps what it has":     silentJob(revoiced, core.VideoEdit),
		"a chat turn reads the video":   {UserID: "u", Input: core.JobInput{Kind: "chat", SessionID: "project", Prompt: revoiced, Assets: []string{"clip", "face"}}},
		"a prompt typed by hand":        {UserID: "u", Input: core.JobInput{Kind: "video", Mode: "omni_ref", Prompt: revoiced, Assets: []string{"clip", "face"}}},
		"一键复刻 has its silent clip":      {UserID: "u", Input: core.JobInput{Kind: "video", Mode: "omni_ref", Feature: "remake", SourceID: "hot", Prompt: "参考@视频1复刻。\n【声音】静音。", Assets: []string{"clip", "face"}}},
	} {
		if got := urls(j); !slices.Equal(got, original) || len(*muted) != 0 || len(objects.kept) != 0 {
			t.Fatalf("%s: %v, muted %d", name, got, len(*muted))
		}
	}
	want := []string{"https://oss/silent/clip.mp4", original[1]}
	for round := range 3 { // each round of a job, and every later job on this video
		if got := urls(silentJob(revoiced, "omni_ref")); !slices.Equal(got, want) {
			t.Fatalf("round %d: %v", round, got)
		}
	}
	if len(*muted) != 1 || (*muted)[0] != "picture+sound of /uploads/u/clip.mp4" || objects.kept["silent/clip.mp4"] != "picture of /uploads/u/clip.mp4" {
		t.Fatal(*muted, objects.kept)
	}
	// The same for a film that is to be silent; the original is still there
	// with its sound for whoever does not ask.
	if got := urls(silentJob(silenced, "")); got[0] != want[0] {
		t.Fatal(got)
	}
	if got := urls(silentJob(asItIs, "omni_ref")); !slices.Equal(got, original) {
		t.Fatal(got)
	}
	// The relay's way to the files (its own checks first) is the same.
	for prompt, video := range map[string]string{revoiced: want[0], asItIs: original[0]} {
		if refs, err := s.RelayInputs(t.Context(), silentJob(prompt, "omni_ref")); err != nil || len(refs) != 2 || refs[0].URL != video || refs[1].URL != original[1] {
			t.Fatal(refs, err)
		}
	}
	if len(*muted) != 1 {
		t.Fatal(*muted)
	}
}

// The job fails before anything is generated when the copy cannot be made;
// a round that ran out of time says so, and is tried again; a server without
// FFmpeg sends the original, as it always did.
func TestASilentCopyThatCannotBeMade(t *testing.T) {
	s, objects, _ := silentService(t)
	job := silentJob(revoiced, "omni_ref")
	s.Mute = func(context.Context, string, string) error { return errors.New("exit status 1") }
	if _, err := s.Inputs(t.Context(), job); !errors.Is(err, ErrSilent) || len(objects.kept) != 0 {
		t.Fatal(err, objects.kept)
	}
	// A file that is no video will not pass later: the user is told to change it.
	s.Mute = func(context.Context, string, string) error {
		return errors.New("素材无法解析：moov atom not found")
	}
	if _, err := s.Inputs(t.Context(), job); !errors.Is(err, ErrUnreadable) || len(objects.kept) != 0 {
		t.Fatal(err, objects.kept)
	}
	ended, cancel := context.WithCancel(t.Context())
	s.Mute = func(context.Context, string, string) error { cancel(); return errors.New("killed") }
	if _, err := s.Inputs(ended, job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.Mute = nil
	if refs, err := s.Inputs(t.Context(), job); err != nil || refs[0].URL != "https://oss/uploads/u/clip.mp4" {
		t.Fatal(refs, err)
	}
	// Two rounds at once: the one that comes second finds the file kept.
	s2, objects2, _ := silentService(t)
	objects2.full = true
	if refs, err := s2.Inputs(t.Context(), job); err != nil || refs[0].URL != "https://oss/silent/clip.mp4" {
		t.Fatal(refs, err)
	}
}
