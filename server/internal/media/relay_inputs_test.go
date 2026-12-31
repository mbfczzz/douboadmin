package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type relayObjects struct {
	inputObjects
	w, h        int
	pads, sizes int
	size        int64
	shapeErr    error
}

func (o *relayObjects) ImageShape(context.Context, string) (int, int, error) {
	return o.w, o.h, o.shapeErr
}

func (o *relayObjects) PaddedImageURL(_ context.Context, key string, w, h int) (string, error) {
	o.pads++
	return fmt.Sprintf("https://oss/%s?pad=%dx%d", key, w, h), nil
}

func (o *relayObjects) ObjectSize(context.Context, string) (int64, error) {
	o.sizes++
	return o.size, nil
}

func TestRelayInputsPadInvalidImageRatiosWithoutChangingArkInputs(t *testing.T) {
	ctx, records := context.Background(), store.NewMemory()
	asset := Asset{Key: "uploads/u/pic.jpg", Type: "image/jpeg", Size: 100}
	_, _ = records.Put(ctx, "assets", core.Record{ID: "pic", Owner: "u", Data: core.Data(asset)}, 0)
	model := core.Model{ID: "model", Kind: "video", Available: true, Published: true}
	_, _ = records.Put(ctx, "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0)
	objects := &relayObjects{w: 367, h: 1000, size: 100}
	service := &Service{Store: records, Objects: objects}
	job := core.Job{UserID: "u", Input: core.JobInput{Model: model.ID, Mode: "omni_ref", Assets: []string{"pic"}}}

	refs, err := service.RelayInputs(ctx, job)
	if err != nil || refs[0].URL != "https://oss/uploads/u/pic.jpg?pad=400x1000" || objects.pads != 1 {
		t.Fatal(refs, objects.pads, err)
	}
	ark, err := service.Inputs(ctx, job)
	if err != nil || ark[0].URL != "https://oss/uploads/u/pic.jpg" {
		t.Fatal("official generation input changed", ark, err)
	}

	objects.w, objects.h, objects.pads = 562, 1000, 0
	row, _ := records.Get(ctx, "assets", "pic")
	asset.Width, asset.Height = 562, 1000
	row.Data = core.Data(asset)
	_, _ = records.Put(ctx, "assets", row, row.Version)
	refs, err = service.RelayInputs(ctx, job)
	if err != nil || refs[0].URL != "https://oss/uploads/u/pic.jpg" || objects.pads != 0 {
		t.Fatal("valid reference changed", refs, objects.pads, err)
	}
	objects.w, objects.h = 1000, 300
	row, _ = records.Get(ctx, "assets", "pic")
	asset.Width, asset.Height = 1000, 300
	row.Data = core.Data(asset)
	_, _ = records.Put(ctx, "assets", row, row.Version)
	refs, err = service.RelayInputs(ctx, job)
	if err != nil || refs[0].URL != "https://oss/uploads/u/pic.jpg?pad=1000x400" {
		t.Fatal("wide reference not padded", refs, err)
	}
}

func TestRelayPreflightChecksDurationBeforeVideoBytes(t *testing.T) {
	ctx, records := context.Background(), store.NewMemory()
	model := core.Model{ID: "model", Kind: "video", Available: true, Published: true, Settings: core.ModelSettings{ReferenceVideoTotal: true, ReferenceVideoTotalSeconds: 10}}
	_, _ = records.Put(ctx, "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0)
	video := Asset{Key: "uploads/u/clip.mp4", Type: "video/mp4", Duration: 11, Width: 540, Height: 960}
	_, _ = records.Put(ctx, "assets", core.Record{ID: "clip", Owner: "u", Data: core.Data(video)}, 0)
	objects := &relayObjects{size: 60 << 20}
	service := &Service{Store: records, Objects: objects}
	job := core.Job{UserID: "u", Input: core.JobInput{Model: model.ID, Mode: "omni_ref", Assets: []string{"clip"}}}

	if _, err := service.RelayInputs(ctx, job); err == nil || objects.sizes != 0 {
		t.Fatal("video bytes were read before total duration was refused", err, objects.sizes)
	}
	video.Duration = 5
	row, _ := records.Get(ctx, "assets", "clip")
	row.Data = core.Data(video)
	_, _ = records.Put(ctx, "assets", row, row.Version)
	if _, err := service.RelayInputs(ctx, job); err == nil || objects.sizes != 1 {
		t.Fatal("oversize video passed", err, objects.sizes)
	}
}

func TestRelayPreflightChecksImagesBeforeVideos(t *testing.T) {
	ctx, records := context.Background(), store.NewMemory()
	model := core.Model{ID: "model", Kind: "video", Available: true, Published: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}}
	_, _ = records.Put(ctx, "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0)
	_, _ = records.Put(ctx, "assets", core.Record{ID: "pic", Owner: "u", Data: core.Data(Asset{Key: "p.jpg", Type: "image/jpeg", Size: 10})}, 0)
	_, _ = records.Put(ctx, "assets", core.Record{ID: "clip", Owner: "u", Data: core.Data(Asset{Key: "v.mp4", Type: "video/mp4"})}, 0)
	objects := &relayObjects{shapeErr: errors.New("broken"), size: 10}
	service := &Service{Store: records, Objects: objects}
	job := core.Job{UserID: "u", Input: core.JobInput{Kind: "video", Model: model.ID, Assets: []string{"clip", "pic"}}}
	if _, err := service.RelayInputs(ctx, job); err == nil || !strings.Contains(err.Error(), "参考图片") || objects.sizes != 0 {
		t.Fatal("video was inspected before the invalid picture", err, objects.sizes)
	}
}

func TestRelayCanvasIsBounded(t *testing.T) {
	w, h, changed := relayImageCanvas(2000, 10000)
	if !changed || w != 1639 || h != 4096 || 5*w < 2*h {
		t.Fatal(w, h, changed)
	}
}

func TestRelayCanvasKeepsBoundaryRatios(t *testing.T) {
	for _, shape := range [][2]int{{400, 1000}, {2500, 1000}, {720, 1280}} {
		if w, h, changed := relayImageCanvas(shape[0], shape[1]); changed || w != shape[0] || h != shape[1] {
			t.Fatal(shape, w, h, changed)
		}
	}
}

// A video out of shape is refused where nobody can fit it, else marked for it.
func TestRelayInputsMarkAVideoOutOfShape(t *testing.T) {
	ctx, records := context.Background(), store.NewMemory()
	model := core.Model{ID: "model", Kind: "video", Available: true, Published: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"video"}}
	_, _ = records.Put(ctx, "models", core.Record{ID: model.ID, Data: core.Data(model)}, 0)
	for id, size := range map[string][2]int{"narrow": {352, 960}, "tall": {720, 1280}, "thread": {100, 960}} {
		_, _ = records.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(Asset{Key: "uploads/u/" + id + ".mp4", Type: "video/mp4", Duration: 5, Width: size[0], Height: size[1]})}, 0)
	}
	service := &Service{Store: records, Objects: &relayObjects{size: 1000}}
	job := func(ids ...string) core.Job {
		return core.Job{UserID: "u", Input: core.JobInput{Kind: "video", Model: model.ID, Mode: "omni_ref", Assets: ids}}
	}
	if _, err := service.RelayInputs(ctx, job("narrow")); err == nil {
		t.Fatal("nobody fits it here")
	}
	service.FitsVideos = true
	refs, err := service.RelayInputs(ctx, job("narrow", "tall"))
	if err != nil || len(refs) != 2 || !refs[0].Unfit || refs[1].Unfit {
		t.Fatal(refs, err)
	}
	if _, err = service.RelayInputs(ctx, job("thread")); err == nil {
		t.Fatal("too narrow to be fitted")
	}
	if refs, err = service.Inputs(ctx, job("narrow")); err != nil || refs[0].Unfit {
		t.Fatal("others than the relay have rules of their own", refs, err)
	}
}
