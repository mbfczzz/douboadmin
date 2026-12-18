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
