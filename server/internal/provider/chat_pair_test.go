package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestPairAndTurnTimesSurviveAnExtraReactionShot(t *testing.T) {
	d := filmProjectOf(t)
	d.put("models", "other", "", core.Model{Key: "v2", Kind: "video", Available: true, Published: true,
		Durations: []int{13}, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}})
	const question = "下午还去看球吗？"
	const answer = "先把订好的蛋糕送到爷爷家，然后我们一起骑车去体育馆，路上还可以顺便看看花园里的小猫。"
	const first = "镜头1：男生说：“" + question + "”\n镜头2：女生回答：“" + answer + "”"
	plan := func(prompt string, extra bool) string {
		rows := []map[string]string{
			{"time": "0-6秒", "line": question, "scene": "男生发问"},
			{"time": "6-13秒", "line": answer, "scene": "女生回答"},
		}
		if extra {
			rows[1]["time"] = "6-11秒"
			rows = append(rows, map[string]string{"time": "11-13秒", "scene": "男生点头"})
		}
		return filmPlan(map[string]any{"kind": "video", "prompt": prompt, "duration": 13, "shots": rows})
	}
	j := d.turn("拍13秒短剧，女生参考@图片1。\n0-3秒 男生说：“"+question+"”\n3-13秒 女生回答：“"+answer+"”", "oldpic")
	j.Input.AgentTurn = &core.AgentTurn{Card: true}
	prev := "女生参考@图片1。\n" + first
	d.save(j, markedPlan(t.Context(), d, j, plan(prev, false)))
	video := d.turn(prev, "oldpic")
	video.Input.Kind, video.Input.Duration = "video", 13
	d.save(video, "asset:source")
	now := d.turn("改一下上面的视频，人物还是这两个人，坐在树下聊天，轮流切特写")
	now.Input.AgentTurn = &core.AgentTurn{Card: true, Film: true, Made: "刚做好的 @视频2。",
		Editors: []string{"editor"}, EditVideos: []string{"视频1", "视频2"}}
	now = projectTurn(t.Context(), d, now, false)
	if now.Input.AgentTurn.Meant.Open() {
		t.Fatal("the turn chose another video", now.Input.AgentTurn.Meant)
	}
	raw := plan("女生参考@图片1，男生由模型生成，两人在树下。\n"+first+"\n镜头3：男生安静地点头。", true)
	if note := d.request(now); !strings.Contains(note, "两位演员都要沿用") {
		t.Error(note)
	}
	got := markedPlan(t.Context(), d, now, raw)
	for _, want := range []string{"@视频2", "@图片1", "树下", "0-3秒", "3-12秒", "12-13秒", "03—12秒", "12—13秒"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, no := range []string{"由模型生成", "6-11秒", "会念得很赶", "@视频1", "faceReplacement"} {
		if strings.Contains(got, no) {
			t.Errorf("unexpected %s", no)
		}
	}
	for _, words := range []string{question, answer} {
		if strings.Count(core.PlanPrompt(got), words) != 1 {
			t.Errorf("lost or repeated %s", words)
		}
	}
	if t.Failed() {
		t.Log(got)
	}
}
