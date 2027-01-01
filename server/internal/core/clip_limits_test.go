package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Vary each argument independently. Numbers in prompts are especially
// easy to confuse when counts, shot lengths and running times overlap.
func TestClipCountAndLengthCombinations(t *testing.T) {
	for _, form := range []string{
		"分%d段每段%d秒", "分%d段，各%d秒", "做%d集，每集%d秒", "我要%d段，每段%d秒", "切成%d段，每段%d秒",
		"拆为%d段，每一段%d秒", "一共%d段，每一段都是%d秒", "分成%d段拍摄，每段时间为%d秒", "%d段每段%d秒",
	} {
		for n := 2; n <= 7; n++ {
			for sec := 4; sec <= 30; sec++ {
				q := fmt.Sprintf(form, n, sec)
				order := requestedClips(filmText(q))
				if order.conflict || order.count != n || order.each != sec || order.total != n*sec {
					t.Fatalf("%s: %+v", q, order)
				}
			}
		}
	}
}

func TestClipScheduleDistinguishesActionFromRunningTime(t *testing.T) {
	step := &FilmStep{Part: 1, Lengths: []int{5, 10, 15, 20, 30}}
	for _, tc := range []struct {
		want  []int
		cases string
	}{
		{[]int{15, 15, 15}, "总时长45秒，分三段，每段15秒，最后5秒出店名|每段15秒共3段，最后一段8秒后定格|参考素材是30秒，分成3段，每段15秒|视频1是30秒，分成3段拍，3段各15秒|分成3个片段，每个片段15秒|做3集，单集15秒|分成3段拍摄，单段15秒|分成3段拍，每段10到15秒|分三段每段10-15秒|分3段每段不超过15秒"},
		{[]int{10, 10, 10}, "成片总长30秒分3段，每段最多10秒|分三段每段10秒，最后1秒定格|分3段每段10秒，最后两秒上字幕|分三段，每段不要超过10秒|我不要3段15秒，分成3段每段10秒"},
		{[]int{5, 10, 15}, "分3段，分别为5秒、10秒、15秒|分成3段拍，时长依次是5、10、15秒|我要拍3集，第一集5秒，第二集10秒，第三集15秒|分三段，时长5s/10s/15s|分3段，各5秒，10秒，15秒"},
		{[]int{10, 10, 15}, "每段10秒分3段，末段多5秒|第一段、第二段各10秒，第三段15秒，分3段拍"},
		{[]int{10, 10, 5}, "分3段，每段10秒，末段再减5秒"},
		{[]int{5, 30, 30}, "分成三段，第一段5秒，后面你定"},
	} {
		for _, q := range strings.Split(tc.cases, "|") {
			out := (AgentMemory{}).BindFilm(splitFixture(30, 30, 30), filmInput(q, step), filmHave)
			f, _, _ := planFilm(out)
			var lengths []int
			if f != nil {
				for _, p := range f.Parts {
					lengths = append(lengths, p.Seconds)
				}
			}
			if !WantsFilm(q, 30) || !slices.Equal(lengths, tc.want) || PlanKind(out) != "video" {
				t.Errorf("%s: %v, want %v", q, lengths, tc.want)
			}
		}
	}
	for _, q := range []string{"分三段写文案，每段10秒", "分三段写故事，先看看", "把30秒的短片分三段写，每段10秒，只出一个卡片", "分段朗读，别拆成多条视频"} {
		if WantsFilm(q, 60) {
			t.Error(q)
		}
	}
	for _, q := range []string{"分三段每段11到14秒", "分三段每段不超过10秒，总长45秒", "分三段，每段10秒，末段再减15秒", "分成3段拍，每段1分钟"} {
		if got := (AgentMemory{}).BindFilm(splitFixture(30, 30, 30), filmInput(q, step), filmHave); planFence.MatchString(got) {
			t.Error(q, got)
		}
	}
}
