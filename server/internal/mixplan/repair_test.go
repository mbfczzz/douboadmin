package mixplan

import (
	"strings"
	"testing"
)

func TestRepairFitsLinesAndPreservesStrictValidation(t *testing.T) {
	clips := []Clip{{Seconds: 3, Shots: []Shot{{End: 3}}}, {Image: true, Shots: []Shot{{}}}}
	choices := []Selection{
		{Asset: 1, Shot: 1, Score: 7, Seconds: 0.4, Text: "门口的招牌，今天终于亮起来了。这段文字太长了不得不截短"},
		{Asset: 1, Shot: 1, Score: 8, Seconds: 2, Text: "重复"},
		{Asset: 2, Shot: 1, Score: 8, Seconds: 8, Text: "一杯\n奶茶"},
	}
	f, why := Repair(clips, choices, 5)
	if !f.Valid(2, 5) || len(f.Scenes) != 2 || f.Duration() != 5 || !strings.Contains(why, "重复") || strings.Contains(f.Script(), "不得不") || f.Scenes[1].Text != "一杯 奶茶" {
		t.Fatal(f, why)
	}
	if len(Sequence(clips, choices[:1], 5).Scenes) > 0 {
		t.Fatal("strict validation was relaxed")
	}
}
