package core

import (
	"slices"
	"strings"
	"testing"
)

// A picture that is not wanted any more ends what it was for, and nothing
// else: the video, the others and the other wishes stay.
func TestAPictureLeftOut(t *testing.T) {
	const cup = "女主1|女主换成@图片1，桌上的杯子换成@图片2，背景换成海边|女主1|桌上的杯子换成@图片2；背景换成海边 / 女主1|"
	const two = "女主1 男主2|女主换成@图片1，男主换成@图片2|女主1 男主2 / "
	var rows []string
	for _, q := range strings.Split("不要图片2了|图片2不用了|去掉图片2|图片2不要了|图片2取消|第二张不要了|去掉第二张|不要第二张图了|只用图片1|只用图片1就行|只要第一张|杯子不要换成图片2|杯子的图不要了|去掉杯子的图片|杯子不用图片2了", "|") {
		rows = append(rows, cup+q+"|女主1|背景换成海边 / 女主1|戴墨镜|女主1|戴墨镜；背景换成海边")
	}
	for _, q := range strings.Split("不要图片2了|去掉图片2，只换女主|第二张不要了|只用图片1|男主的图片不要了|去掉男主的照片|不用图片2了，男主保持原样", "|") {
		want := "女主1"
		if strings.Contains(q, "保持") {
			want += "|男主保持原样"
		}
		rows = append(rows, two+"女主1|"+q+"|"+want, two+"女主1 男主2|"+q+"|"+want)
	}
	castTurns(t, strings.Join(append(rows,
		two+"女主1 男主2|只用图片2|男主2 / 男主2|戴墨镜|男主2|戴墨镜",
		two+"女主1 男主2|图片1不要了，背景换成海边|男主2|背景换成海边",
		two+"女主2 男主1|女主不用图片1，用图片2，男主用图片1|女主2 男主1",
		"女主1|女主换成@图片1|女主1 / 女主3|不要图片1了，用图片3|女主3",
		"女主1|女主换成@图片1，衣服换成@图片2的，背景换成海边|女主1|背景换成海边；衣服换成@图片2的 / 女主1|去掉图片2，衣服换成红色|女主1|背景换成海边；衣服换成红色",
	), "\n"))
}

// Without the clothes of another picture they are those of their own photo,
// not the original's.
func TestNotTheClothesOfAnotherPicture(t *testing.T) {
	for q, keeps := range map[string]bool{
		"不要用图片2的衣服": false, "衣服不要用图片2的": false, "衣服不用图片2的，用图片1的": false, "女主不要穿图片2的衣服": false, "别换成图片2的衣服": false, "图片2的衣服不要": false,
		"不要用图片1的衣服": true, "衣服不要用图片1的": true, "衣服用原片的，不用图片2的": true, "衣服用原片的不用图片2的": true, "女主不穿图片1的衣服": true,
	} {
		for _, first := range []string{"", "，衣服换成@图片2的"} {
			m := seenPeople()
			if first != "" {
				turnPlan(t, &m, "女主换成@图片1"+first+editMark, shortPlan, strings.Trim(first, "，"), people("女主1")...)
			} else {
				q = "女主换成@图片1，" + strings.TrimPrefix(q, "女主换成@图片1，")
			}
			if _, edit := turnPlan(t, &m, q+editMark, shortPlan, "", people("女主1")...); strings.Contains(edit, "保留原片服装") != keeps {
				t.Errorf("%s, then %s:\n%s", first, q, edit)
			}
		}
	}
}

// "只用图片1" beside a swap chooses among the pictures. On its own it wants no
// video, as always.
func TestOnlyAPictureKeepsTheVideo(t *testing.T) {
	swap := AgentMemory{}
	turnPlan(t, &swap, "女主换成@图片1"+editMark, shortPlan, "", people("女主1")...)
	for _, tc := range []struct {
		m       AgentMemory
		q       string
		without bool
	}{
		{swap, "只用图片1", false}, {swap, "只使用@图片1和图片2", false}, {swap, "只用图片1，不要原视频", true}, {swap, "只用图片生成", true},
		{AgentMemory{}, "把女主换成图片1，只用图片1", false}, {AgentMemory{}, "只用图片1换女主", false}, {AgentMemory{}, "只用图片1" + editMark, false},
		{AgentMemory{}, "只用图片1", true}, {AgentMemory{}, "只用图片1生成一条视频", true}, {draftMemory(), "只用@图片12", true},
	} {
		m := tc.m
		m.updateRules(tc.q)
		if m.WithoutVideo != tc.without || tc.m.storyboardOnly(tc.q) != tc.without {
			t.Errorf("%s: %v %v", tc.q, m.WithoutVideo, tc.m.storyboardOnly(tc.q))
		}
	}
}

func TestChosenPictures(t *testing.T) {
	for q, out := range map[string]string{
		"不要图片2了": "图片2", "去掉@图片2": "图片2", "图片1和图片2都不用了": "图片1 图片2", "不要换成图片2": "图片2", "只用图片1": "图片2 图片3", "只要图片1和图片3就行": "图片2",
		"只用图片1，背景换成图片2": "图片3", "女主不用图片2，男主用图片2": "", "不要图片2的背景": "", "要不用图片2": "", "要不换成图片2": "", "只要不用图片2就行": "图片2",
		"图片2换成手里的包": "", "只用图片1的脸": "", "女主只用图片1": "", "旁白：“不要图片2了”": "",
	} {
		var got []string
		chosen := choosesPictures(AgentMemory{}.wellPut(q))
		for _, picture := range []string{"图片1", "图片2", "图片3"} {
			if chosen.leavesOut("@" + picture) {
				got = append(got, picture)
			}
		}
		if !slices.Equal(got, strings.Fields(out)) {
			t.Errorf("%s: %v", q, got)
		}
	}
}
