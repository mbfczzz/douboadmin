package core

import (
	"strings"
	"testing"
)

// Each note on two people, as one-click remakes send it and as the Agent
// reads it: whose hair, build and clothes stay the original's.
func TestCastClausesFollowTheirPerson(t *testing.T) {
	const all = "发型、身形、服装"
	faces := []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}
	for _, tc := range []struct{ note, woman, man string }{
		{"女主换成@图片1，衣服不变，男主换成@图片2", "服装", ""},
		{"女主换成@图片1，衣服别换，男主换成@图片2，头发不变", "服装", "发型"},
		{"女主换成@图片1，头发和衣服都不变，男主换成@图片2", "发型、服装", ""},
		{"女主换成@图片1，只换脸，男主换成@图片2，整个人换", all, ""},
		{"女主换成@图片1，男主换成@图片2，女主只换脸，衣服别换", all, ""},
		{"女主换成@图片1，男主换成@图片2，女主只换脸，男主整个人换", all, ""},
		{"女主换成@图片1，男主换成@图片2，女主只换脸，衣服都不变", all, "服装"},
		{"女主换成@图片1，男主换成@图片2，女主的衣服别换，男主只换脸", "服装", all},
		{"女主换成@图片1，男主换成@图片2，别换女主的发型和衣服", "发型、服装", ""},
		{"女主换成@图片1，男主换成@图片2，女主和男主都只换脸", all, all},
		{"女主换成@图片1，男主换成@图片2，女主的衣服保留原片", "服装", ""},
		{"女主换成@图片1，男主换成@图片2，女主的发型用原来的", "发型", ""},
		{"女主换成@图片1，男主换成@图片2，保留女主原来的衣服", "服装", ""},
		{"女主换成@图片1，男主换成@图片2，衣服都不变，女主的发型也不变", "发型、服装", "服装"},
		// said once for both
		{"女主换成@图片1，男主换成@图片2，衣服不变", "服装", "服装"},
		{"女主换成@图片1，男主换成@图片2，两个人的头发都别换", "发型", "发型"},
		{"女主换成@图片1，男主换成@图片2，都只换脸", all, all},
		{"女主换成@图片1，男主换成@图片2，店员的衣服不变", "", ""},
		{"女主换成@图片1，男主换成@图片2，不光换脸", "", ""},
	} {
		remake := EditInstructions{Source: "视频1", people: faces}
		if err := remake.Request(tc.note); err != nil {
			t.Fatal(tc.note, err)
		}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, faceReplacement{Faces: faces, VideoMode: "motion"}, tc.note, false)
		for i, e := range []EditInstructions{remake, agent} {
			if woman, man := keptOf(e, "女主"), keptOf(e, "男主"); woman != tc.woman || man != tc.man {
				t.Errorf("%d %s\n女主 %q, want %q\n男主 %q, want %q", i, tc.note, woman, tc.woman, man, tc.man)
			}
		}
	}
	twins := EditInstructions{Source: "视频1"}
	twins.AddPerson("女生", "图片1")
	twins.AddPerson("眼镜女生", "图片2")
	if err := twins.Request("眼镜女生换成@图片2，衣服不变，女生换成@图片1"); err != nil || keptOf(twins, "女生") != "" || keptOf(twins, "眼镜女生") != "服装" {
		t.Error(twins.alias.shown(twins.castStyle), err)
	}
}

func keptOf(e EditInstructions, role string) string {
	if e.castStyle != "" {
		return e.priorCastFeatures()[e.alias.hidden(role)]
	}
	var kept []string
	for _, f := range []struct {
		on   bool
		name string
	}{{e.KeepHair, "发型"}, {e.KeepBody, "身形"}, {e.KeepOutfit, "服装"}} {
		if f.on {
			kept = append(kept, f.name)
		}
	}
	return strings.Join(kept, "、")
}
