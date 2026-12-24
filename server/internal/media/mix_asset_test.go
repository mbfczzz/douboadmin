package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"testing"
)

// downStore cannot be asked just now.
type downStore struct{ store.Store }

func (downStore) Get(context.Context, string, string) (core.Record, error) {
	return core.Record{}, errors.New("connection refused")
}

// A material of a cut is one of the owner's own files of the kind asked for.
// A store that cannot be asked is not a file that is gone: the job waits.
func TestAMixMaterialIsTheOwnersFileOfThatKind(t *testing.T) {
	ctx, records := context.Background(), store.NewMemory()
	for id, row := range map[string]core.Record{
		"clip":  {Owner: "user-a", Data: core.Data(Asset{Type: "video/mp4", Key: "u/v.mp4", Duration: 12.5, Size: 9})},
		"pic":   {Owner: "user-a", Data: core.Data(Asset{Type: "image/jpeg", Key: "u/p.jpg"})},
		"empty": {Owner: "user-a", Data: core.Data(Asset{Type: "video/mp4"})},
		"other": {Owner: "user-b", Data: core.Data(Asset{Type: "video/mp4", Key: "b/v.mp4"})},
	} {
		row.ID = id
		if _, err := records.Put(ctx, "assets", row, 0); err != nil {
			t.Fatal(err)
		}
	}
	s := &Service{Store: records}
	if a, err := s.MixAsset(ctx, "user-a", "asset:clip", "image", "video"); err != nil || a != (MixAsset{ID: "clip", Key: "u/v.mp4", Seconds: 12.5, Size: 9}) {
		t.Fatal(a, err)
	}
	if a, err := s.MixAsset(ctx, "user-a", "pic", "image"); err != nil || !a.Image {
		t.Fatal(a, err)
	}
	for id, want := range map[string]string{"none": "素材不可用", "other": "素材不可用", "empty": "素材不可用", "pic": "素材类型不支持"} {
		if _, err := s.MixAsset(ctx, "user-a", id, "video"); err == nil || err.Error() != want || errors.Is(err, ErrBusy) {
			t.Errorf("%s: %v, want %s", id, err, want)
		}
	}
	down := &Service{Store: downStore{records}}
	if _, err := down.MixAsset(ctx, "user-a", "clip", "video"); !errors.Is(err, ErrBusy) {
		t.Fatal("a store that could not be asked:", err)
	}
}
