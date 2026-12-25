package relay

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVideoEditorsRespectManagedRestrictions(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"noedit","modality":"video","params_schema":{"modes":["omni_ref"],"video_edit":false}},
			{"id":"reference-only","modality":"video","params_schema":{"video_edit":true}},
			{"id":"blocked","modality":"video","params_schema":{"video_edit":true,"native_video_edit":true,"ref_limits":{"videos":0}}},
			{"id":"noimage","modality":"video","params_schema":{"video_edit":true,"native_video_edit":true},"managed_constraints":{"omniRefImageEnabled":false}},
			{"id":"a","modality":"video","params_schema":{"video_edit":true,"native_video_edit":true,"duration":["4s","15s"],"resolution":["720p","1080p"],"ref_limits":{"image":4}},
			 "managed_constraints":{"refLimits":{"omniRef.imageCount":2},"durations":["4s",10,16],"resolutions":["720P"]}},
			{"id":"b","modality":"video","params_schema":{"video_edit":true,"native_video_edit":true,"resolution_by_mode":{"video_edit":["1080p"]}},
			 "managed_constraints":{"min_duration":3,"max_duration":12,"max_images":4,"max_total":3}}
		]`))
	}))
	defer s.Close()
	editors, err := New(s.URL, "fixture").VideoEditors(t.Context())
	if err != nil || len(editors) != 4 || editors["reference-only"] == nil || editors["noedit"] != nil || editors["noimage"].Images != 0 {
		t.Fatal(editors, err)
	}
	a, b := editors["a"], editors["b"]
	if a.Images != 2 || !a.SupportsLength(9.01, 10) || a.SupportsLength(3.99, 4) || a.SupportsLength(5, 5) || a.SupportsLength(16, 16) ||
		!a.SupportsResolution("720p") || a.SupportsResolution("1080p") {
		t.Fatal(a)
	}
	if b.Images != 2 || !b.SupportsLength(12, 12) || b.SupportsLength(13, 13) || b.SupportsLength(2, 2) ||
		!b.SupportsResolution("1080p") || b.SupportsResolution("720p") {
		t.Fatal(b)
	}
}

func TestEditOnlyCatalogPreservesOriginalAndReplacement(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"happywan-edit","modality":"video","params_schema":{"modes":["video_edit"],"duration":["4s","45s"],"ref_limits":{"image":50,"video":1,"audio":0}}}]`))
	}))
	defer s.Close()
	rows, err := New(s.URL, "fixture").Catalog(t.Context())
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	m := rows[0].Effective()
	if len(m.ReferenceTypes) != 2 || m.ReferenceTypes[1] != "video" || len(m.Modes) != 1 || m.Modes[0] != "video_edit" {
		t.Fatal(m)
	}
}

// The 原片复刻 cards are edit cards that say which recast_mode they take: an
// edit on one needs a picture, and a prompt of 2000 characters at most. They
// are synced like any card that only edits.
func TestRecastCardsAreEditCardsWithTheirModes(t *testing.T) {
	const cards = `[
		{"id":"video-recast","name":"原片复刻","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"],
		 "resolution":["480p","720p","1080p"],"aspect":["adaptive"],"duration":["4s","30s"],"duration_strict":false,"ref_limits":{"image":30,"video":1,"audio":0,"total":31}}},
		{"id":"video-recast-creative","name":"原片复刻 创意改写","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"recast_modes":["creative_recast"],"duration":["4s","30s"],"ref_limits":{"image":30,"video":1,"audio":0}},
		 "managed_constraints":{"maxPromptChars":800}},
		{"id":"video-recast-lite","name":"原片复刻 Lite","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"],"resolution":["720p","1080p"],"duration":["4s","15s"],"ref_limits":{"image":10,"video":1,"audio":0}}},
		{"id":"no-pictures","modality":"video","params_schema":{"video_edit":true,"recast_modes":["object_swap"]},"managed_constraints":{"omniRefImageEnabled":false}},
		{"id":"happywan-edit","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"duration":["4s","45s"]}}
	]`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(cards)) }))
	defer s.Close()
	c := New(s.URL, "fixture")
	editors, err := c.VideoEditors(t.Context())
	if err != nil || len(editors) != 4 || editors["no-pictures"] != nil {
		t.Fatal(editors, err)
	}
	full, creative, lite, plain := editors["video-recast"], editors["video-recast-creative"], editors["video-recast-lite"], editors["happywan-edit"]
	if len(full.Recast) != 2 || full.Recast[0] != "object_swap" || full.Images != 9 || full.PromptLimit() != 2000 || !full.SupportsLength(29.2, 30) || full.SupportsLength(3, 3) ||
		!full.SupportsResolution("480p") {
		t.Errorf("%+v", full)
	}
	if len(creative.Recast) != 1 || creative.Recast[0] != "creative_recast" || creative.PromptLimit() != 800 {
		t.Errorf("%+v", creative)
	}
	if lite.Images != 9 || !lite.SupportsLength(15, 15) || lite.SupportsLength(16, 16) || lite.SupportsResolution("480p") || !lite.SupportsResolution("1080p") {
		t.Errorf("%+v", lite)
	}
	if len(plain.Recast) != 0 || plain.PromptLimit() != 0 {
		t.Errorf("an edit card of another kind: %+v", plain)
	}
	models, err := c.Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	synced := 0
	for _, m := range models {
		if modes := m.RecastModes(); len(modes) > 0 && m.Key != "no-pictures" {
			if synced++; m.Kind != "video" || len(m.Modes) != 1 || m.Modes[0] != "video_edit" || len(m.ReferenceTypes) == 0 {
				t.Errorf("%+v", m)
			}
		}
	}
	if synced != 3 {
		t.Error("cards synced with their recast modes:", synced)
	}
}
