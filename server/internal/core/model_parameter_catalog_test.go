package core

import (
	"reflect"
	"testing"
)

func TestFixedParameterCatalogAllowsRequestedOptionsAndFiltersLegacyValues(t *testing.T) {
	video := Model{Kind: "video", Published: true, Available: true, Resolutions: []string{"720p", "768P", "8k"}, Ratios: []string{"16:9", "9:21"}, Durations: []int{30, 15, 1, 1, 0, 31, 60, 121}}
	s := ModelSettings{Resolutions: []string{"480p", "720p", "768p", "1080p", "2k", "4k"}, Ratios: ratioOptions}
	for n := 1; n <= 30; n++ {
		s.Durations = append(s.Durations, n)
	}
	s.Durations = append(s.Durations, 45, 60)
	if err := s.Validate(video); err != nil {
		t.Fatal(err)
	}
	if too := (ModelSettings{Durations: []int{MaxVideoSeconds + 1}}); too.Validate(video) == nil {
		t.Fatal("a length past the most 豆播 offers was accepted")
	}
	view := video.Effective()
	if !reflect.DeepEqual(view.Resolutions, []string{"720p", "768P"}) || !reflect.DeepEqual(view.Durations, []int{1, 15, 30, 31, 60}) || !reflect.DeepEqual(view.Ratios, []string{"16:9"}) {
		t.Fatal(view)
	}
	image := Model{Kind: "image", Resolutions: []string{"auto", "1K", "2k", "4k", "8k"}, Qualities: []string{"1", "4", "low", "medium", "high"}}
	view = image.Effective()
	if !reflect.DeepEqual(view.Resolutions, []string{"1K", "2k", "4k"}) || !reflect.DeepEqual(view.Qualities, imageQualityOptions) {
		t.Fatal(view)
	}
	for _, bad := range []ModelSettings{{Resolutions: []string{"auto"}}, {Resolutions: []string{"480p"}}, {Qualities: []string{"1"}}, {Ratios: []string{"9:21"}}} {
		if bad.Validate(image) == nil {
			t.Fatal("invalid image option accepted", bad)
		}
	}
	if (ModelSettings{Resolutions: []string{"1k"}}).Validate(video) == nil {
		t.Fatal("video 1K accepted")
	}
	if !ParameterValuesAllowed("video", "768p", "21:9", "", 30) || !ParameterValuesAllowed("video", "720p", "16:9", "", 45) || ParameterValuesAllowed("video", "720p", "16:9", "", MaxVideoSeconds+1) || ParameterValuesAllowed("image", "auto", "1:1", "low", 0) {
		t.Fatal("request validation differs from catalog")
	}
}

func TestVideoSettingsLimitOnlyNewDurations(t *testing.T) {
	m := Model{Kind: "video", Durations: []int{5, 75}, Settings: ModelSettings{Durations: []int{5, 90}}}
	for _, durations := range [][]int{{5, 60}, {5, 60, 90}} {
		if err := (ModelSettings{Durations: durations}).Validate(m); err != nil {
			t.Fatal(durations, err)
		}
	}
	for _, durations := range [][]int{{61}, {75}, {90, 120}, nil} {
		if err := (ModelSettings{Durations: durations}).Validate(m); err == nil {
			t.Fatalf("unexpectedly enabled a new duration over 60s: %v", durations)
		}
	}
	if !reflect.DeepEqual(m.Effective().Durations, []int{5, 90}) {
		t.Fatal("existing model durations changed")
	}
}

// The lengths a model offers, as said to its users: runs, in order, once.
func TestLengthRuns(t *testing.T) {
	for want, lengths := range map[string][]int{
		"45": {45}, "4–30、45": append(func() (l []int) {
			for n := 30; n >= 4; n-- {
				l = append(l, n)
			}
			return
		}(), 45), "5、6、10": {10, 6, 5, 5}, "": nil,
	} {
		if got := LengthRuns(lengths); got != want {
			t.Fatalf("%v: %q, want %q", lengths, got, want)
		}
	}
}
