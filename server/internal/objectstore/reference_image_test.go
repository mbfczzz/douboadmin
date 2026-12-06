package objectstore

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestImageShapeReadsOrientation(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		w, h int
	}{{`{"ImageWidth":{"value":"360"},"ImageHeight":{"value":"980"}}`, 360, 980},
		{`{"ImageWidth":{"value":"980"},"ImageHeight":{"value":"360"},"Orientation":{"value":"6"}}`, 360, 980}} {
		w, h, err := parseImageShape([]byte(tc.raw))
		if err != nil || w != tc.w || h != tc.h {
			t.Fatal(w, h, err)
		}
	}
	if _, _, err := parseImageShape([]byte(`{"ImageWidth":{"value":"0"}}`)); err == nil {
		t.Fatal("invalid shape accepted")
	}
}

func TestPaddedImageURLSignsProcessingBeforeTheRequest(t *testing.T) {
	s := New("cn-shanghai", "fixture-bucket", "fixture-key", "fixture-secret")
	raw, err := s.PaddedImageURL(context.Background(), "uploads/u/pic.jpg", 400, 1000)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	process := u.Query().Get("x-oss-process")
	for _, part := range []string{"auto-orient,1", "m_pad", "w_400", "h_1000", "color_FFFFFF"} {
		if !strings.Contains(process, part) {
			t.Fatal(process)
		}
	}
	if u.Query().Get("x-oss-signature") == "" || u.Query().Get("x-oss-expires") != "7200" {
		t.Fatal("processed input is not privately signed", raw)
	}
	if _, err := s.PaddedImageURL(context.Background(), "x", 0, 100); err == nil {
		t.Fatal("invalid canvas accepted")
	}
}
