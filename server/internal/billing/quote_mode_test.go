package billing

import (
	"doubo/server/internal/core"
	"testing"
)

// The create page labels a quote 按秒 only when the price came from the
// duration × resolution table; flat and per-request prices are 按次.
func TestQuoteDetailReportsPerSecondPricing(t *testing.T) {
	video := core.Model{Kind: "video", Points: 9, Resolutions: []string{"720p"}, Durations: []int{5, 10},
		Settings: core.ModelSettings{PriceMatrix: map[string]map[string]float64{"5s": {"720p": 35}}}}
	in := core.JobInput{Kind: "video", Resolution: "720p", Duration: 5}
	if units, perSecond, err := QuoteDetail(video, in); err != nil || units != 3500 || !perSecond {
		t.Fatal("duration table price not reported as 按秒", units, perSecond, err)
	}
	in.Duration = 10 // no table cell: flat model price
	if units, perSecond, _ := QuoteDetail(video, in); units != 900 || perSecond {
		t.Fatal("flat fallback reported as 按秒", units, perSecond)
	}
	video.Settings = core.ModelSettings{VideoBillingMode: "per_request", PricePerRequestByResolution: map[string]float64{"720p": 20}}
	if units, perSecond, _ := QuoteDetail(video, in); units != 2000 || perSecond {
		t.Fatal("per-request price reported as 按秒", units, perSecond)
	}
	image := core.Model{Kind: "image", Points: 2, Resolutions: []string{"1k"}, Settings: core.ModelSettings{PriceMatrix: map[string]map[string]float64{"default": {"1k": 4}}}}
	if units, perSecond, _ := QuoteDetail(image, core.JobInput{Kind: "image", Resolution: "1k"}); units != 400 || perSecond {
		t.Fatal("image priced 按秒", units, perSecond)
	}
}

// 按次 at every length (flat or per-request prices) starts the editor at
// the longest; any length from the duration table, or 火山方舟 (按量), does not.
func TestPerRequestVideoOnlyWhenEveryLengthIs按次(t *testing.T) {
	flat := core.Model{Kind: "video", Points: 9, Resolutions: []string{"720p"}, Durations: []int{5, 10, 15}}
	perRequest := flat
	perRequest.Settings = core.ModelSettings{VideoBillingMode: "per_request", PricePerRequestByResolution: map[string]float64{"720p": 20}}
	mixed := flat
	mixed.Settings = core.ModelSettings{PriceMatrix: map[string]map[string]float64{"5s": {"720p": 35}}}
	ark := perRequest
	ark.Key = "arkvideo:doubao-seedance-2-0"
	noLengths := perRequest
	noLengths.Durations = nil
	image := core.Model{Kind: "image", Points: 2, Durations: []int{5}}
	for _, c := range []struct {
		name string
		m    core.Model
		want bool
	}{{"flat", flat, true}, {"per request", perRequest, true}, {"one length 按秒", mixed, false}, {"火山方舟", ark, false}, {"no lengths", noLengths, false}, {"image", image, false}} {
		if got := PerRequestVideo(c.m); got != c.want {
			t.Fatal(c.name, got)
		}
	}
}
