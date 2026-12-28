package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"fmt"
	"io"
	"testing"
)

type thumbnailStore struct {
	key, kind string
	failure   bool
}

func (*thumbnailStore) Put(context.Context, string, io.Reader, string) error { return nil }
func (*thumbnailStore) URL(context.Context, string) (string, error)          { return "original", nil }
func (s *thumbnailStore) Thumbnail(_ context.Context, key, kind string) (string, error) {
	s.key, s.kind = key, kind
	if s.failure {
		return "", fmt.Errorf("fixture failure")
	}
	return "https://fixture.test/preview", nil
}

func TestThumbnailUsesStoredAssetKeyAndNeverProcessesUnknownURLs(t *testing.T) {
	s := store.NewMemory()
	objects := &thumbnailStore{}
	service := &Service{Store: s, Objects: objects}
	_, err := s.Put(t.Context(), "assets", core.Record{ID: "saved", Data: core.Data(Asset{Key: "results/result.mp4", Type: "video/mp4"})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	url, err := service.Thumbnail(t.Context(), "asset:saved", "video")
	if err != nil || url == "" || objects.key != "results/result.mp4" || objects.kind != "video" {
		t.Fatal(url, err, objects)
	}
	objects.key = ""
	for _, test := range []struct{ ref, kind string }{{"https://remote.test/result", "video"}, {"asset:saved", "chat"}} {
		url, err = service.Thumbnail(t.Context(), test.ref, test.kind)
		if err != nil || url != "" || objects.key != "" {
			t.Fatal(url, err, objects)
		}
	}
	objects.failure = true
	if _, err = service.Thumbnail(t.Context(), "asset:saved", "video"); err == nil {
		t.Fatal("signing failure lost")
	}
}

type coverStore struct {
	thumbnailStore
	ms int
}

func (s *coverStore) ThumbnailAt(_ context.Context, key string, ms int) (string, error) {
	s.key, s.ms = key, ms
	return "https://fixture.test/at", nil
}

// An AI混剪's cover is its best moment (coverAt), kept when it is saved;
// a result without one keeps its first frame.
func TestAMixCoverIsItsBestMoment(t *testing.T) {
	s := store.NewMemory()
	objects := &coverStore{}
	service := &Service{Store: s, Objects: objects}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "mix", Data: core.Data(Asset{Key: "results/m.mp4", Type: "video/mp4", CoverAt: 7.5})}, 0)
	if url, err := service.Thumbnail(t.Context(), "asset:mix", "mix"); err != nil || url != "https://fixture.test/at" || objects.ms != 7500 {
		t.Fatal(url, err, objects.ms)
	}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "plain", Data: core.Data(Asset{Key: "results/p.mp4", Type: "video/mp4"})}, 0)
	if url, _ := service.Thumbnail(t.Context(), "asset:plain", "video"); url != "https://fixture.test/preview" {
		t.Fatal(url)
	}
}

func TestResizableWithinOSSLimits(t *testing.T) {
	for _, c := range []struct {
		size          int64
		width, height int
		want          bool
	}{
		{5 << 20, 4000, 3000, true},
		{0, 0, 0, true}, // not recorded: tried
		{21 << 20, 0, 0, false},
		{5 << 20, 30001, 100, false},
		{5 << 20, 20000, 20000, false}, // 400 million pixels
	} {
		if got := Resizable(c.size, c.width, c.height); got != c.want {
			t.Fatal(c, got)
		}
	}
}

type smallStore struct{ coverStore }

func (s *smallStore) SmallFrameAt(_ context.Context, _ string, ms int) (string, error) {
	return "https://fixture.test/small", nil
}

func TestManyFramesAreSmallWhereTheStoreMakesThem(t *testing.T) {
	for want, s := range map[string]*Service{"https://fixture.test/small": {Objects: &smallStore{}}, "https://fixture.test/at": {Objects: &coverStore{}}, "": {}} {
		if got := s.SmallFrameAt(t.Context(), "k", 1.5); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
