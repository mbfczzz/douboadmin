package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"fmt"
	"io"
	"testing"
)

type thumbnailObjects struct {
	fail  bool
	calls int
}

func (*thumbnailObjects) Put(context.Context, string, io.Reader, string) error { return nil }
func (*thumbnailObjects) URL(context.Context, string) (string, error) {
	return "https://fixture.test/original", nil
}
func (s *thumbnailObjects) Thumbnail(context.Context, string, string) (string, error) {
	s.calls++
	if s.fail {
		return "", fmt.Errorf("fixture thumbnail error")
	}
	return "https://fixture.test/signed-small", nil
}

func TestJobThumbnailDecoratesCompletedAuthorizedResults(t *testing.T) {
	a, _, _ := setup(t)
	objects := &thumbnailObjects{}
	a.Media = &media.Service{Store: a.Store, Objects: objects}
	_, err := a.Store.Put(t.Context(), "assets", core.Record{ID: "thumbnail-result", Data: core.Data(media.Asset{Key: "results/image.jpg", Type: "image/jpeg"})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		role, status string
		fail, want   bool
	}{
		{"admin", "succeeded", false, true},
		{"user", "succeeded", false, true},
		{"guest", "succeeded", false, false},
		{"admin", "running", false, false},
		{"admin", "succeeded", true, false},
	} {
		objects.fail = scenario.fail
		j := core.Job{ID: "job-one", UserID: "user-a", Status: scenario.status, Input: core.JobInput{Kind: "image", Model: "demo-image"}, Result: "asset:thumbnail-result"}
		ctx := context.WithValue(t.Context(), identityKey, Identity{Role: scenario.role, ID: "user-a"})
		a.presentJob(ctx, &j)
		if (j.ThumbnailURL != "") != scenario.want || j.Result != "https://fixture.test/original" {
			t.Fatal(scenario, j)
		}
		if scenario.role == "user" {
			other := context.WithValue(t.Context(), identityKey, Identity{Role: "user", ID: "other-user"})
			a.presentJob(other, &j)
			if j.ThumbnailURL != "" {
				t.Fatal("thumbnail was exposed to another user")
			}
		}
	}
}

// An imported original (一键复刻 preparation) is a video: it gets a cover.
func TestImportJobThumbnailIsAVideoSnapshot(t *testing.T) {
	a, _, _ := setup(t)
	a.Media = &media.Service{Store: a.Store, Objects: &thumbnailObjects{}}
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "original", Data: core.Data(media.Asset{Key: "imports/v.mp4", Type: "video/mp4"})}, 0)
	j := core.Job{ID: "job-import", UserID: "user-a", Status: "succeeded", Input: core.JobInput{Kind: "import", Model: "hot-import", Purpose: "remake"}, Result: "asset:original"}
	a.presentJob(context.WithValue(t.Context(), identityKey, Identity{Role: "user", ID: "user-a"}), &j)
	if j.ThumbnailURL == "" || j.ResultAssetID != "original" {
		t.Fatalf("%+v", j)
	}
}

// A shared video carries its first frame: the page shows it as the cover
// that opens the player.
func TestSharedVideoCarriesItsCover(t *testing.T) {
	a, user, _ := setup(t)
	ctx := t.Context()
	a.Media = &media.Service{Store: a.Store, Objects: &thumbnailObjects{}}
	_, _ = a.Store.Put(ctx, "users", core.Record{ID: "user-a", Data: core.Data(map[string]any{"disabled": false})}, 0)
	_, _ = a.Store.Put(ctx, "assets", core.Record{ID: "clip", Owner: "user-a", Data: core.Data(media.Asset{Key: "results/clip.mp4", Type: "video/mp4"})}, 0)
	j := core.NewJob("user-a", "video-share", core.JobInput{Kind: "video", Model: "demo-image"})
	_, _ = a.Store.CreateJob(ctx, j)
	claimed, _ := a.Store.Claim(ctx)
	if e := a.Store.Finish(ctx, claimed, "asset:clip", ""); e != nil {
		t.Fatal(e)
	}
	w := call(a, "POST", "/api/shares", user, "", map[string]any{"jobId": j.ID, "title": "视频作品"})
	var share struct{ Token string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &share) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	var work struct{ Result, ThumbnailURL string }
	w = call(a, "GET", "/api/shares/"+share.Token, "", "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &work) != nil || work.Result != "https://fixture.test/original" || work.ThumbnailURL != "https://fixture.test/signed-small" {
		t.Fatal(w.Code, w.Body.String())
	}
}
