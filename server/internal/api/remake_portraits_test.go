package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemakeDuplicatePortraitsBeforeQuoteAndSubmit(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	put := func(table, id string, data any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: "user-a", Data: core.Data(data)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	upload := func(name string, pixel uint8) string {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, 720, 720))
		img.Set(719, 719, color.RGBA{R: pixel, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		w := uploadRequest(a, token, name, buf.Bytes())
		var out core.Record
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &out) != nil || strings.Contains(w.Body.String(), "imageDigest") {
			t.Fatal(w.Code, w.Body.String())
		}
		row, err := a.Store.Get(ctx, "assets", out.ID)
		var asset media.Asset
		if err != nil || row.Version != 1 || json.Unmarshal(row.Data, &asset) != nil || asset.ImageDigest != fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())) {
			t.Fatal("first asset version must include the image digest", err)
		}
		saved, err := os.ReadFile(filepath.Join(a.Config.MediaDir, asset.Key))
		if err != nil || !bytes.Equal(saved, buf.Bytes()) {
			t.Fatal("upload changed", err)
		}
		return row.ID
	}
	first := upload("face.png", 42)
	again := upload("copy.png", 42)
	second := upload("face.png", 71)
	if first == again {
		t.Fatal("test needs distinct uploads")
	}
	a.Objects = &countingObjects{}
	a.Hot = &hotvideo.Service{Client: &hotvideo.Client{}, Store: a.Store}
	a.Vision = &vision.Client{BaseURL: "https://vision.test", Key: "k", Model: "m"}
	put("assets", "original", media.Asset{Key: "video.mp4", Type: "video/mp4", Size: 4096, Duration: 5, Width: 720, Height: 1280})
	put("models", "m", core.Model{ID: "m", Key: "fixture", Kind: "video", Published: true, Available: true,
		Modes: []string{"omni_ref"}, ReferenceTypes: []string{"video", "image"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}})
	put("hot_breakdowns", core.Digest("v3:m:7301")[:32], hotvideo.BreakdownRecord{VideoID: "7301", Model: "m", Status: "done",
		Result: &vision.Breakdown{Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "男主", Kind: "person"}}}})
	job := core.NewJob("user-a", "portrait", core.JobInput{Kind: "import", Purpose: hotvideo.RemakePurpose, SourceID: "7301", Duration: 5})
	if _, err := a.Store.CreateJob(ctx, job); err != nil {
		t.Fatal(err)
	}
	claim, _ := a.Store.Claim(ctx)
	if err := a.Store.Finish(ctx, claim, "asset:original", ""); err != nil {
		t.Fatal(err)
	}
	const message = "「女主」和「男主」使用了同一张人物图"
	for _, edit := range []bool{false, true} {
		swaps := []hotvideo.Swap{{Name: "女主", Picture: 1}, {Name: "男主", Picture: 2}}
		body := map[string]any{"job": job.ID, "seconds": 5, "limit": 2000, "images": 2, "swaps": swaps, "edit": edit}
		for _, pics := range [][]string{nil, {first, first}, {first, again}} {
			if pics == nil {
				swaps[1].Picture = 1 // a page sending only labels
			} else {
				swaps[1].Picture = 2
			}
			body["pictures"] = pics
			w := call(a, "POST", "/api/remake/prompt", token, "", body)
			if w.Code != 400 || !strings.Contains(w.Body.String(), message) {
				t.Fatal(edit, w.Code, w.Body.String())
			}
		}
		body["pictures"] = []string{first, second}
		w := call(a, "POST", "/api/remake/prompt", token, "", body)
		var draft struct{ Prompt string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &draft) != nil || !strings.Contains(draft.Prompt, core.GroupTimeline) {
			t.Fatal(edit, w.Code, w.Body.String())
		}
		in := core.JobInput{Kind: "video", Model: "m", Duration: 5, Feature: "remake", SourceID: job.ID, Prompt: draft.Prompt,
			Resolution: "720p", Ratio: "9:16", Mode: "omni_ref", Assets: []string{"original", first, again}}
		if edit {
			in.Mode, in.Ratio = core.VideoEdit, ""
		}
		for _, route := range []string{"/api/jobs/quote", "/api/jobs"} {
			w := call(a, "POST", route, token, "duplicate-portraits", in)
			if w.Code != 400 || !strings.Contains(w.Body.String(), message) {
				t.Fatal(route, edit, w.Code, w.Body.String())
			}
		}
	}
	if jobs, err := a.Store.Jobs(ctx, "user-a"); err != nil || len(jobs) != 1 {
		t.Fatal("duplicate portrait created a generation", err)
	}
}

type portraitShapeObjects struct{ countingObjects }

func (*portraitShapeObjects) ImageShape(context.Context, string) (int, int, error) {
	return 480, 720, nil
}

func TestPortraitDigestSurvivesRemoteShapeCorrection(t *testing.T) {
	a, token, _ := setup(t)
	a.Objects = &portraitShapeObjects{}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 720, 480))); err != nil {
		t.Fatal(err)
	}
	w := uploadRequest(a, token, "portrait.png", buf.Bytes())
	var out core.Record
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &out) != nil || strings.Contains(w.Body.String(), "imageDigest") {
		t.Fatal(w.Code, w.Body.String())
	}
	row, err := a.Store.Get(t.Context(), "assets", out.ID)
	var asset media.Asset
	if err != nil || json.Unmarshal(row.Data, &asset) != nil || asset.Width != 480 || asset.Height != 720 ||
		asset.ImageDigest != fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())) {
		t.Fatal("missing image digest or corrected dimensions", err)
	}
}
