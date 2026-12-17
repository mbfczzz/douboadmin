package mixplan

import (
	"slices"
	"testing"
)

func TestDistinctLanesBeforeQuotingShortMaterials(t *testing.T) {
	for name, style := range Styles {
		for _, tc := range []struct {
			sources []Clip
			want    []int
		}{
			{[]Clip{{Path: "a", Image: true}}, []int{0}},
			{[]Clip{{Path: "a", Image: true}, {Path: "b", Image: true}, {Path: "c", Image: true}}, []int{0, 1, 2}},
			{[]Clip{{Path: "a", Seconds: 5}, {Path: "b", Seconds: 5}, {Path: "c", Seconds: 5}}, []int{0, 1, 2}},
			{[]Clip{{Path: "a", Seconds: 25}, {Path: "b", Seconds: 25}, {Path: "c", Seconds: 25}}, []int{0, 1, 2, 3, 4}},
		} {
			got := DistinctLanes(tc.sources, 30, style, 5)
			if !slices.Equal(got, tc.want) {
				t.Fatal(name, got, tc.want)
			}
			t.Logf("%s %d sources (%v s) -> %v", name, len(tc.sources), tc.sources[0].Seconds, got)
		}
	}
}

func TestBoardBoundsLocksAndQuality(t *testing.T) {
	clips := []Clip{{Path: "a", Seconds: 10}, {Path: "b", Image: true}}
	head := BoardScene{Asset: 1, Seconds: 3, Text: "开头", Locked: true}
	tail := BoardScene{Asset: 2, Seconds: 3, Text: "结尾", Locked: true}
	original := Board{Scenes: []BoardScene{head, tail}, Logo: "logo"}
	middle := BoardScene{Asset: 1, Start: 5, Seconds: 3, Text: "细节"}
	b := Board{Scenes: []BoardScene{{}, middle, {}}}
	if !b.KeepLocks(original) || b.Scenes[0] != head || b.Scenes[2] != tail || b.Logo != "logo" {
		t.Fatal(b)
	}
	f, err := b.Film(clips, 10)
	if err != nil || f.Script() != "开头\n细节\n结尾" {
		t.Fatal(f, err)
	}
	pieces, _ := f.Timeline(clips, nil, 0, []float64{2.7, 5.9})
	if pieces[0].Out != 3 || pieces[1].In != 5 || pieces[1].Out != 8 {
		t.Fatal(pieces)
	}
	close := Board{Scenes: slices.Clone(b.Scenes)}
	close.Scenes[1].Start += 0.2
	close.Scenes[1].Text = "更换台词"
	if CompareBoards([]Board{b}, close, true) == nil {
		t.Fatal("tiny offset accepted")
	}
	close.Scenes[1].Start = 7
	if err := CompareBoards([]Board{b}, close, true); err != nil {
		t.Fatal(err)
	}
	close.Scenes[1].Text = middle.Text
	if CompareBoards([]Board{b}, close, true) == nil {
		t.Fatal("duplicate script")
	}
	for _, s := range []BoardScene{
		{Asset: 1, Start: 2, Seconds: 2, Text: "重叠"},
		{Asset: 1, Start: 9, Seconds: 2, Text: "越界"},
		{Asset: 1, Start: 6, Seconds: 1, Text: "文案实在是太长了"},
		{Asset: 2, Seconds: 6, Text: "图片超时"},
		{Asset: 3, Seconds: 2, Text: "不存在"},
	} {
		if _, err := (Board{Scenes: []BoardScene{head, s}}).Film(clips, 15); err == nil {
			t.Fatal(s)
		}
	}
}
