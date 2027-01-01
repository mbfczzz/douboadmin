package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Give the server a wrong but plausible proposal. Check what reaches the
// user and the generator, not just what the request parser recognized.
func TestScheduleWhenTheModelReusesWholeLengthForEachPart(t *testing.T) {
	var lengths []int
	for i := 4; i <= 60; i++ {
		lengths = append(lengths, i)
	}
	m := AgentMemory{Draft: MemoryWork{JobID: "draft", Kind: "video", Duration: 36, Prompt: "学生在公园观察候鸟。"}}
	step := &FilmStep{Part: 1, Lengths: lengths}
	for _, tc := range []struct {
		q    string
		want []int
	}{
		{"分3段，每段15秒", []int{15, 15, 15}},
		{"总长45秒，三段各15秒", []int{15, 15, 15}},
		{"三段各15秒，女主用图1", []int{15, 15, 15}},
		{"分3段每段10秒，第二段时长再改成5秒", []int{10, 5, 10}},
		{"分三段，各12秒，视频作为参考", []int{12, 12, 12}},
		{"分成三段，每一段10秒", []int{10, 10, 10}},
		{"分成3段拍，一段8秒", []int{8, 8, 8}},
		{"分两段做，每段都是12秒", []int{12, 12}},
		{"3段分别生成，每段20秒", []int{20, 20, 20}},
		{"总共三段，每段15秒，先给第一段", []int{15, 15, 15}},
		{"做成4段，每段12秒", []int{12, 12, 12, 12}},
		{"36秒分成三段拍，前两段各10秒，最后16秒", []int{10, 10, 16}},
		{"前2段各15秒，最后一段10秒，分3段拍", []int{15, 15, 10}},
		{"整条30秒拆成三段，不是每段30秒", []int{10, 10, 10}},
		{"我不是要每段36秒，我是说三段合在一起才36秒", []int{12, 12, 12}},
		{"一共拍三条连续的，每条15秒", []int{15, 15, 15}},
		{"总时长40秒，拆成两段来生成", []int{20, 20}},
		{"整条片子时长45秒，要分成三条独立拍摄", []int{15, 15, 15}},
		{"拆两条视频来拍，一共30秒", []int{15, 15}},
	} {
		t.Run(tc.q, func(t *testing.T) {
			if !WantsFilm(tc.q, 60) {
				t.Fatal("missed separate clip request")
			}
			n := len(tc.want)
			offer := splitFixture(slices.Repeat([]int{30}, n)...)
			got := m.BindFilm(offer, filmInput(tc.q, step), filmHave)
			f, part, _ := planFilm(got)
			if part != 1 || f == nil || len(f.Parts) != n {
				t.Fatal(got)
			}
			p, _, _ := lastFilmPlan(got)
			for i, s := range tc.want {
				if f.Parts[i].Seconds != s {
					t.Fatal(got)
				}
			}
			if planSeconds(p) != tc.want[0] || memoryTimeline(p) != tc.want[0] || !strings.Contains(p.Prompt, "等我36秒") ||
				!strings.Contains(got, fmt.Sprintf("共 %d 秒", sumParts(f.Parts))) || !strings.Contains(p.Prompt, "@图片1") {
				t.Error(got)
			}
		})
	}
}

func TestSchedulesNeitherGuessNorOverrideConstraints(t *testing.T) {
	for _, q := range []string{"分三段写出故事，不要分段生成", "开头中间结尾三段，一条30秒", "别做成3集，只要1条36秒", "做4条不同的短视频，每条10秒", "老师说：“分3段，每段15秒。”做成20秒视频", "每镜头3秒，共3个镜头", "先分段发给我看，暂时不拍"} {
		if WantsFilm(q, 60) {
			t.Error(q)
		}
	}
	for _, q := range []string{"整条30秒，分3段，每段20秒", "分3段，每段18秒", "分4段，每段15秒", "3段分别拍，第一段15秒，第一段30秒，总长60秒"} {
		got := (AgentMemory{}).BindFilm(splitFixture(15, 15, 15), filmInput(q, &FilmStep{Part: 1, Lengths: []int{10, 15, 20, 30}}), filmHave)
		if planFence.MatchString(got) {
			t.Errorf("unconfirmed schedule for %s: %s", q, got)
		}
	}
}
func TestSourceFactsDoNotOverrideOutputSettings(t *testing.T) {
	for _, q := range []string{"只参考光线，成片12秒，参考素材30秒", "参考视频30秒，要做12秒的短片", "视频1是26秒，我要的是12秒", "我要12秒，不要照参考视频26秒做", "竖版12秒，原视频是横屏30秒", "成片12秒，图片1是女生，参考片共2分钟"} {
		var spec MemorySpec
		if spec.adjust(q) != lengthNamed || spec.Duration != 12 || FilmSeconds(q) != 12 || WantsFilm(q, 15) {
			t.Error(q, spec, FilmSeconds(q))
		}
	}
	s := MemorySpec{Duration: 24, Ratio: "9:16", Resolution: "1080p"}
	s.adjust("只借鉴场景，参考素材是横屏30秒，原片720p")
	if s.Duration != 24 || s.Ratio != "9:16" || s.Resolution != "1080p" {
		t.Error(s)
	}
	for _, q := range []string{"把原片改成15秒", "按照原视频的15秒拍", "按原片15秒来做"} {
		var s MemorySpec
		if s.adjust(q) != lengthNamed || s.Duration != 15 {
			t.Error(q, s)
		}
	}
}
