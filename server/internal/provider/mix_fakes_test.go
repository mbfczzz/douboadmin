package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The AI混剪 test doubles: the user's files (fakeMixMedia) and FFmpeg
// (fakeRenderer).
type fakeMixMedia struct {
	missing string // an asset id that is gone
	gone    string // an asset found but whose file cannot be fetched
	saved   int
	fetched []string
	held    int // originals on disk at once, at most
	coverAt float64
}

func (m *fakeMixMedia) MixAsset(_ context.Context, _, id string, kinds ...string) (media.MixAsset, error) {
	id = strings.TrimPrefix(id, "asset:")
	if id == m.missing {
		return media.MixAsset{}, errors.New("素材不可用")
	}
	kind := map[bool]string{true: "image", false: "video"}[id == "p" || id == "p2"]
	if id == "bgm" || id == "voice" {
		kind = "audio"
	}
	if !slices.Contains(kinds, kind) {
		return media.MixAsset{}, errors.New("素材类型不支持")
	}
	return media.MixAsset{ID: id, Key: "k/" + id, Image: id == "p" || id == "p2", Seconds: map[string]float64{"v": 20, "w": 10}[id], Size: 1 << 20}, nil
}
func (m *fakeMixMedia) MixInputURL(_ context.Context, a media.MixAsset) (string, error) {
	return "https://oss.test/" + a.ID, nil
}
func (m *fakeMixMedia) MixPutAudio(_ context.Context, a media.MixAsset, _ string) (string, error) {
	return "https://oss.test/mix-audio/" + a.ID + ".m4a", nil
}
func (m *fakeMixMedia) MixFetch(_ context.Context, a media.MixAsset, dir string) (string, bool, error) {
	if a.ID == m.gone {
		return "", false, errors.New("HTTP 404")
	}
	m.fetched = append(m.fetched, a.ID)
	return dir + "/" + a.ID, true, nil
}
func (m *fakeMixMedia) SaveMix(_ context.Context, j core.Job, path string, coverAt float64) (string, error) {
	m.coverAt = coverAt
	m.saved++
	return "asset:cut-" + j.ID[:4], nil
}

type fakeRenderer struct {
	got      mixrender.Job
	pieces   []mixplan.Piece
	renders  int
	voice    float64
	fail     error
	produced float64
	beats    []float64
	cut      map[string]mixplan.Piece
	mute     bool   // the videos have no sound track
	frame    [2]int // a frame's shape (none: no frame)
}

func (r *fakeRenderer) Ready() bool { return true }
func (r *fakeRenderer) Duration(context.Context, string) (float64, error) {
	return r.voice, nil
}
func (r *fakeRenderer) HasAudio(context.Context, string) bool { return !r.mute }
func (r *fakeRenderer) Frame(_ context.Context, _ string, _ float64, _ bool, out string) (int, int, error) {
	if r.frame[0] > 0 {
		_ = os.WriteFile(out, []byte("jpeg"), 0o600)
	}
	return r.frame[0], r.frame[1], nil
}
func (r *fakeRenderer) ExtractAudio(context.Context, string, string) error {
	return nil
}
func (r *fakeRenderer) Beats(context.Context, string, float64) ([]float64, error) {
	return r.beats, nil
}
func (r *fakeRenderer) Segment(_ context.Context, p mixplan.Piece, _ mixrender.Job, out string) (float64, error) {
	r.pieces = append(r.pieces, p)
	if r.cut != nil {
		r.cut[filepath.Base(out)] = p // the segment's number is its place in the cut
	}
	return (p.Seconds() + p.Tail), r.fail
}
func (r *fakeRenderer) Join(_ context.Context, j mixrender.Job, segs []string, _ []float64, _ string) (float64, error) {
	r.got, r.renders = j, r.renders+1
	return r.produced, nil
}
