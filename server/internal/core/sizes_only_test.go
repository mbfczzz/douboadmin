package core

import (
	"strings"
	"testing"
)

// The way a card recommends stays when only the length or the shape changes. One for
// 复刻模式, which goes by the original's, then recommends 参考模式, that can do it.
func TestASizeChangesNoRecommendation(t *testing.T) {
	plan := func(prefer string) Job {
		return Job{ID: "p", Result: "```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "prompt": "参考@视频1复刻。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。" + FaceReplacementPriority + "\n【重申】" + PersonTimeline, "editMode": true, "editVideo": "@视频1", "prefer": prefer})) + "\n```"}
	}
	for _, q := range strings.Split("改成15秒，|把视频缩短至15秒。|时长改成30秒|比例换成9:16|横屏，1080p|改成竖版|视频再长一点|再短一些吧", "|") {
		for prefer, want := range map[string]bool{"ref": true, "edit": false, "recast": true} {
			m := AgentMemory{Draft: planWork(plan(prefer))}
			if got := m.PreferReference(q); got != want {
				t.Errorf("%s after %s: %v", q, prefer, got)
			}
		}
	}
	// Anything more is read as it was.
	for q, want := range map[string]bool{"背景换成海边": false, "用参考复刻": true, "用编辑模式重试": false, "把男主也换成@图片2": true, "改成15秒，只改背景": false} {
		if got := (AgentMemory{Draft: planWork(plan("ref"))}).PreferReference(q); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
}
