package core

import (
	"strings"
	"testing"
)

// The original's scene is left out of what a remake follows only for another
// one, not for something in it, nor when the user says it stays.
func TestSceneFollowedUnlessReplaced(t *testing.T) {
	for _, tc := range []struct {
		note   string
		stays  bool
		repeat bool // in 【修改】
	}{
		{"背景不用换", true, false}, {"不要换背景", true, false}, {"背景用原来的", true, false}, {"背景跟原来一样", true, false}, {"背景照旧", true, false},
		{"背景和原视频一样", true, false}, {"场景就用视频里的", true, false}, {"背景要原来的", true, false},
		{"去掉背景里的路人", true, true}, {"背景里的灯换成红色", true, true}, {"背景虚化", true, true}, {"背景亮一点", true, true},
		{"背景换成海边", false, true}, {"背景要海边", false, true}, {"场景在办公室", false, true}, {"背景去掉", false, true}, {"换个背景", false, true},
		{"不要用原来的背景", false, true}, {"背景跟原来的不一样", false, true},
	} {
		for _, own := range []bool{true, false} {
			var p string
			if own {
				p, _ = personPlan(t, PrepareAgentVideoPlan(portraitCard(tc.note, faceReference{"女主", "@图片1"}), "女主换成@图片1，"+tc.note+editMark, map[string]bool{"视频1": true, "图片1": true}))
			} else {
				e := EditInstructions{Source: "视频1"}
				e.AddPerson("女主", "图片1")
				if err := e.Request(tc.note); err != nil {
					t.Fatal(err)
				}
				p, _ = e.PersonPrompt(true, 2000)
			}
			if strings.HasPrefix(p, "参考@视频1的场景、") != tc.stays || own && strings.Contains(p, "【修改】"+tc.note) != tc.repeat {
				t.Errorf("%s:\n%s", tc.note, p)
			}
		}
	}
}
