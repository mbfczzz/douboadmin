package main

import (
	"doubo/server/internal/provider"
	"doubo/server/internal/settings"
	"doubo/server/internal/store"
	"path/filepath"
	"slices"
	"testing"
)

// 换人时遮住原片五官 stays off until an operator chooses one of the ways that the
// provider knows; what it is set to elsewhere would silently do nothing.
func TestSourceFacesAreCoveredOnlyWhenChosen(t *testing.T) {
	m := settings.New(store.NewMemory(), filepath.Join(t.TempDir(), "integration.key"), settings.Values{})
	if v, err := m.LoadStartup(t.Context()); err != nil || v["SWAP_FACE_COVER"] != "off" {
		t.Fatal(v["SWAP_FACE_COVER"], err)
	}
	states, err := m.States(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	var offered []string
	for _, s := range states {
		for _, f := range s.Fields {
			if f.Key == "SWAP_FACE_COVER" && s.ID == "vision" && f.Kind == "select" {
				for _, o := range f.Options {
					offered = append(offered, o.Value)
				}
			}
		}
	}
	if !slices.Equal(offered, []string{"off", provider.CoverReference, provider.CoverAll}) {
		t.Fatal(offered)
	}
}
