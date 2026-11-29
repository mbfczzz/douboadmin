package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// The Agent is told the lengths the published video models make, as runs.
func TestAgentKnowsTheVideoLengths(t *testing.T) {
	s := store.NewMemory()
	put := func(id string, m core.Model) {
		_, _ = s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0)
	}
	if videoLengths(t.Context(), s) != "" {
		t.Fatal("no video model, nothing to say")
	}
	put("a", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}})
	put("b", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{10, 30, 60}})
	put("c", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{20, 21}})
	put("off", core.Model{Kind: "video", Published: false, Available: true, Durations: []int{25}})
	put("pic", core.Model{Kind: "image", Published: true, Available: true, Durations: []int{2}})
	got := videoLengths(t.Context(), s)
	if !strings.Contains(got, "（秒）：4–15、20、21、30。") {
		t.Fatal(got)
	}
	if lengthRuns([]int{5}) != "5" || lengthRuns([]int{3, 1, 2}) != "1–3" {
		t.Fatal(lengthRuns([]int{3, 1, 2}))
	}
}
