package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReferenceSwapMotionComesFromTheOriginal(t *testing.T) {
	for _, roles := range [][]string{{"女主"}, {"女主", "男主"}} {
		e := EditInstructions{Source: "视频1", Places: "（街道、庭院）", Notes: []string{"保留原片动作"}}
		for i, role := range roles {
			e.AddPerson(role, []string{"图片1", "图片2"}[i])
		}
		ref, err := e.PersonPrompt(true, 2000)
		if err != nil || strings.Count(ref, originalMotion) != 1 || !strings.Contains(ref, e.Places) ||
			!samePortraitCast(renderedPortraits(ref), e.people) {
			t.Fatal(err, ref)
		}
		old := strings.Replace(ref, originalMotion, "", 1)
		limit := utf8.RuneCountInString(old + "\n" + RemoveCaptionLine)
		if small, err := e.PersonPrompt(true, limit); err != nil || small != old {
			t.Fatal(err, small)
		}
		if edit, err := e.PersonPrompt(false, 2000); err != nil || strings.Contains(edit, originalMotion) {
			t.Fatal(err, edit)
		}
		for _, change := range []string{"把庭院换成草原", "背景用@图片1的", "姿势也按@图片1", "男主转身挥手", "运镜改为缓慢推进", "静音"} {
			e.Notes = []string{change}
			if got, err := e.PersonPrompt(true, 2000); err != nil || strings.Contains(got, originalMotion) || !strings.Contains(got, change) {
				t.Fatal(change, err, got)
			}
		}
	}
}
