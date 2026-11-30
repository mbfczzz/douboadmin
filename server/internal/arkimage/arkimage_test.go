package arkimage

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// Every size is one 方舟 takes (921,600–8,294,400 pixels, ratio 1/16–16, its
// tables' multiples of 16) and lies in the price tier its default assumes
// (0.13 元 up to 2.61M pixels, 0.23 up to 4.63M, 0.52 above).
func TestSizesAreValidAndInTheirPriceTier(t *testing.T) {
	tier := map[string][2]int{"1k": {921600, 2610000}, "2k": {2610001, 4630000}, "4k": {4630001, 8294400}}
	for _, res := range Resolutions {
		for _, ratio := range Ratios {
			size, err := Size(res, ratio)
			var w, h int
			if err != nil || func() error { _, e := fmt.Sscanf(size, "%dx%d", &w, &h); return e }() != nil {
				t.Fatal(res, ratio, size, err)
			}
			px, r := w*h, float64(w)/float64(h)
			var rw, rh float64
			_, _ = fmt.Sscanf(ratio, "%f:%f", &rw, &rh)
			if px < tier[res][0] || px > tier[res][1] || w%16 != 0 || h%16 != 0 || r < rw/rh*0.97 || r > rw/rh*1.03 {
				t.Errorf("%s %s = %s (%d px)", res, ratio, size, px)
			}
		}
	}
	if _, err := Size("2K", "16:9"); err != nil {
		t.Fatal("upper-case resolution", err)
	}
	if _, err := Size("2k", "5:4"); err == nil {
		t.Fatal("an unlisted ratio sent")
	}
}

func TestBodySendsOnePictureWithTheJobsReferences(t *testing.T) {
	in := core.JobInput{Kind: "image", Prompt: "把@图片2 的人放进 ＠图片1 的店里", Resolution: "2k", Ratio: "9:16"}
	body, err := Body("doubao-seedream-5-5-261028", in, nil)
	if err != nil || body["size"] != "1584x2816" || body["watermark"] != false || body["output_format"] != "jpeg" || body["response_format"] != "url" || body["image"] != nil {
		t.Fatal("text only", body, err)
	}
	if body["prompt"] != "把图2 的人放进 图1 的店里" {
		t.Fatal("方舟 names input pictures 图1, 图2", body["prompt"])
	}
	pic := core.Reference{Type: "image", URL: "https://oss/a.jpg"}
	if body, _ = Body("doubao-seedream-5-5-261028", in, []core.Reference{pic}); body["image"] != pic.URL {
		t.Fatal("one picture is a string", body["image"])
	}
	if body, _ = Body("doubao-seedream-5-5-261028", in, []core.Reference{pic, pic}); len(body["image"].([]string)) != 2 {
		t.Fatal("several are a list", body["image"])
	}
	if _, err = Body("doubao-seedream-5-5-261028", in, slices.Repeat([]core.Reference{pic}, 11)); err == nil {
		t.Fatal("11 pictures sent")
	}
	if _, err = Body("doubao-seedream-5-5-261028", in, []core.Reference{{Type: "video", URL: "v"}}); err == nil {
		t.Fatal("a video sent to an image model")
	}
}

// Ensure lists the model with its official capabilities and prices, keeps
// the operator's edits, restores the fixed fields, never revives a deletion.
func TestEnsureKeepsOperatorEditsAndOfficialCapabilities(t *testing.T) {
	ctx, s := context.Background(), store.NewMemory()
	id := ModelID("doubao-seedream-5-5-261028")
	read := func() (core.Model, int64) {
		row, err := s.Get(ctx, "models", id)
		var m core.Model
		if err == nil {
			err = json.Unmarshal(row.Data, &m)
		}
		if err != nil {
			t.Fatal(err)
		}
		return m, row.Version
	}
	if err := Ensure(ctx, s, false); err != nil {
		t.Fatal(err)
	}
	m, version := read()
	if m.Name != "Seedream 5.5 官方" || m.Key != "arkimage:doubao-seedream-5-5-261028" || m.Kind != "image" || m.Available || !m.Published ||
		m.Settings.PriceMatrix["default"]["2k"] != 2.3 || *m.Settings.RefImagePrice != 0.5 || m.Settings.MaxRefImages != 10 || m.Settings.MaxRefImageSizeMB != 30 {
		t.Fatalf("%+v", m)
	}
	if e := m.Effective(); e.Usable() != m.Available || !slices.Equal(e.Resolutions, []string{"1k", "2k", "4k"}) || len(e.Ratios) != 8 || !slices.Equal(e.ReferenceTypes, []string{"image"}) {
		t.Fatalf("effective %+v", e)
	}
	// The operator renames, reprices, narrows resolutions; someone tampers with the capabilities.
	m.Name, m.Settings.PriceMatrix["default"]["2k"], m.Settings.Resolutions = "Seedream 高清", 4, []string{"2k"}
	m.Settings.RefImagePrice, m.Resolutions, m.Key = nil, []string{"8k"}, "relay:seedream"
	if _, err := s.Put(ctx, "models", core.Record{ID: id, Data: core.Data(m)}, version); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(ctx, s, true); err != nil {
		t.Fatal(err)
	}
	m, version = read()
	if m.Name != "Seedream 高清" || m.Settings.PriceMatrix["default"]["2k"] != 4 || m.Key != "arkimage:doubao-seedream-5-5-261028" || !m.Available ||
		!slices.Equal(m.Resolutions, Resolutions) || *m.Settings.RefImagePrice != 0.5 || !slices.Equal(m.Effective().Resolutions, []string{"2k"}) {
		t.Fatalf("%+v", m)
	}
	m.Deleted = true
	_, _ = s.Put(ctx, "models", core.Record{ID: id, Data: core.Data(m)}, version)
	_ = Ensure(ctx, s, true)
	if m, _ = read(); !m.Deleted {
		t.Fatal("a deleted row came back")
	}
}
