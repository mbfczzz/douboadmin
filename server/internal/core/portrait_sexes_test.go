package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// A woman's photo does not go to 男主 because the plan has the two the wrong way round.
func TestEachOfTwoTakesThePhotoOfTheirSex(t *testing.T) {
	have := map[string]bool{"图片1": true, "图片2": true, "视频1": true}
	plan := func(him, her string) string {
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": "参考@视频1复刻，男主换成@" + him + "，女主换成@" + her + "。", "editVideo": "@视频1", "duration": 12,
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "男主", "image": "@" + him}, map[string]string{"role": "女主", "image": "@" + her}}}})) + "\n```"
	}
	photos := func(reply string) (him, her string) {
		var p struct{ FaceReplacement faceReplacement }
		b := planFence.FindAllStringSubmatch(reply, -1)
		if len(b) == 0 || json.Unmarshal([]byte(b[len(b)-1][2]), &p) != nil {
			return "", ""
		}
		for _, f := range p.FaceReplacement.Faces {
			if isHer(f.Role) {
				her = strings.TrimPrefix(f.Image, "@")
			} else {
				him = strings.TrimPrefix(f.Image, "@")
			}
		}
		return him, her
	}
	for q, want := range map[string][2]string{
		"图1是女士，图2是男士，替换视频人物":      {"图片2", "图片1"},
		"图1是女孩子，图2是男孩子，替换视频人物":    {"图片2", "图片1"},
		"图片1是老板娘，图片2是老板，替换视频里的人物": {"图片2", "图片1"},
		"图片1是老板，图片2是老板娘，替换视频里的人物": {"图片1", "图片2"},
		"图1是男士，图2是女士，替换视频人物":      {"图片1", "图片2"},
	} {
		for _, reply := range []string{plan("图片1", "图片2"), plan("图片2", "图片1")} {
			got := AgentMemory{Pictures: []string{"图片1", "图片2"}, Videos: []string{"视频1"}}.PrepareVideoPlan(reply, q, have, "视频1")
			if him, her := photos(got); him != want[0] || her != want[1] {
				t.Errorf("%s: him %s, her %s in\n%s", q, him, her, got)
			}
		}
	}
}

// What somebody wears, holds or does by the other one's photo exchanges no faces, nor does
// a complaint that the last plan had them so.
func TestOnlyWhoTheyBecomeTellsWhosePhotoItIs(t *testing.T) {
	photos := func(cast []faceReference, q string) string {
		p := facePlan{Prompt: cast[0].Role + "换成" + cast[0].Image + "，" + cast[1].Role + "换成" + cast[1].Image}
		got := (AgentMemory{}).uncross(&p, cast, personFirst(q, true))
		return got[0].Image + got[1].Image
	}
	for q, want := range map[string]string{
		"女主穿图片2的衣服，男主穿图片1的衣服": "@图片1@图片2", "女主的发型按图片2，男主的发型按图片1": "@图片1@图片2", "女主用图片2的发型，男主用图片1的发型": "@图片1@图片2",
		"女主动作参考图片2，男主动作参考图片1": "@图片1@图片2", "女主手里拿图片2的公文包，男主手里拿图片1的花": "@图片1@图片2", "女主的背景用图片2，男主的背景用图片1": "@图片1@图片2",
		"不对，女主不是图片2，男主不是图片1": "@图片1@图片2", "错了，女主变成了图片2，男主变成了图片1": "@图片1@图片2", "你把女主换成了图片2，男主换成了图片1，搞反了": "@图片1@图片2",
		"女主换成图片2，男主换成图片1": "@图片2@图片1", "图片2给女主，图片1给男主": "@图片2@图片1", "女主是图片2里的女孩，男主是图片1里的男孩": "@图片2@图片1", "图片2演女主，图片1演男主": "@图片2@图片1",
	} {
		if got := photos([]faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}, q); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
	// A plan that has names of its own for the two, crossed.
	for q, want := range map[string]string{"图片1是女主，图片2是男主": "@图片1@图片2", "图片2是女主角，图片1是男主角": "@图片2@图片1", "图片1是女士，图片2是男士": "@图片1@图片2"} {
		if got := photos([]faceReference{{"红衣女子", "@图片2"}, {"黑衣男士", "@图片1"}}, q); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}
