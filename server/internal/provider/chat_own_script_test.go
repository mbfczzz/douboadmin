package provider

import (
	"strings"
	"testing"
)

const ownScript = "图是出镜女主\n男坐在沙发上说：这套房子写的是你的名字。\n女冷笑着说：你就不怕我走吗？\n男：这些都是我为你备好的嫁妆。\n以上是台词，给我出一个剧情反转，多镜头，有运镜的完整视频"

// A script of its own, in a project with a drama: neither the model nor the
// plan is given anything of the drama, then or in the talk after it.
func TestAScriptOfItsOwnBesideADrama(t *testing.T) {
	d := filmProjectOf(t)
	d.begin()
	ask := d.reelAsk(ownScript, "actor")
	j := projectTurn(t.Context(), d, ask, true)
	system, note := d.told(j)
	if filmStep(j) != nil || strings.Contains(system, "【连续剧情】") || strings.Contains(note, "本轮是第") {
		t.Fatal(system, note)
	}
	if !strings.Contains(note, "共 3 句") {
		t.Error("not all of the user's lines are told:", note)
	}
	// The model takes it for the next part all the same.
	part := filmPlan(map[string]any{"title": "房子", "part": 2, "prompt": "@图片2 是女主。男开口说：“这套房子写的是你的名字。”女开口说：“你就不怕我走吗？”男开口说：“这些都是我为你备好的嫁妆。”"})
	answer := markedPlan(t.Context(), d, j, part)
	if !planBlock.MatchString(answer) || strings.Contains(answer, `"part"`) || strings.Contains(answer, `"film"`) || strings.Contains(answer, "【衔接】") {
		t.Fatal(answer)
	}
	d.save(ask, answer)
	for _, q := range []string{"男人第一段台词漏掉了", "不要和其他视频混合，这是独立的新视频", "你又搞乱了", "前后不要有空白", "不要有卡，不要有卡"} {
		j := projectTurn(t.Context(), d, d.reelAsk(q), true)
		if _, note := d.told(j); filmStep(j) != nil || strings.Contains(note, "本轮是第") {
			t.Errorf("%s: %+v %s", q, filmStep(j), note)
		}
		if q[len(q)-3:] == "卡" && !strings.Contains(d.request(j), "【不要出现】用户不要：卡") {
			t.Error(d.request(j))
		}
	}
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("接着拍第2段"), true)); s == nil || s.Part != 2 {
		t.Errorf("the drama is not taken up again: %+v", s)
	}
}

// A number that the model wrote into a line is asked about once at most.
func TestASpokenNumberIsNotAskedAgain(t *testing.T) {
	d := filmProjectOf(t)
	plan := "好的。\n```plan\n" + `{"kind":"video","title":"店","duration":10,"ratio":"9:16","resolution":"720p","prompt":"镜头1：@图片1 门头。镜头2：旁白说：“后厨一整排灶（@图片2）”","shots":[]}` + "\n```"
	ask := d.reelAsk("每个分镜都有口播")
	first := markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), plan)
	if planBlock.MatchString(first) || !strings.Contains(first, "当参考素材用｜不当素材，只当文字") {
		t.Fatal(first)
	}
	d.save(ask, first)
	for q, uses := range map[string]bool{"当参考素材用": true, "不当素材，只当文字": false, "只保留文字": false} {
		got := markedPlan(t.Context(), d, projectTurn(t.Context(), d, d.reelAsk(q), true), plan)
		if !planBlock.MatchString(got) || strings.Contains(got, "@图片2") != uses {
			t.Errorf("%s: %s", q, got)
		}
	}
}
