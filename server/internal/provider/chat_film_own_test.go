package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// A user with a drama in the project sends a new picture and asks for a video
// of it: the model is told nothing of the next part, no picture is taken of
// the last one, and the plan is of that picture alone, even where the model
// writes it as the next part. 接着拍 still goes on with the drama.
func TestAPictureBesideADramaIsNoPartOfIt(t *testing.T) {
	d, first := waitingPart(t)
	taken := func(fields map[string]any) string {
		fields["title"], fields["prompt"], fields["film"], fields["duration"] = "仓库口播", "【衔接】以@图片2为首帧，老板开口说话。\n镜头1：他抓起一把辣椒。\n镜头2：他笑着点头。", rainFilm, 10
		return filmPlan(fields)
	}
	for i, q := range []string{"根据这张图片生成视频", "我想根据这张图片生成一个视频", "跟之前的视频没关系，用这张图重新生成"} {
		d.cut = nil
		ask := d.reelAsk(q, "actor")
		j := projectTurn(t.Context(), d, ask, true)
		if system, note := d.told(j); filmStep(j) != nil || len(d.cut) > 0 || strings.Contains(system, "【连续剧情】") || strings.Contains(note, "本轮是第") {
			t.Fatalf("%s: told of the next part\n%s\n%s", q, system, note)
		}
		for _, reply := range []string{taken(map[string]any{}), taken(map[string]any{"part": 3, "from": first})} {
			answer := markedPlan(t.Context(), d, j, reply)
			if !planBlock.MatchString(answer) || !strings.Contains(answer, "以@图片2为首帧，老板开口说话。") {
				t.Fatalf("%s: %s", q, answer)
			}
			if strings.Contains(answer, "【衔接】") || strings.Contains(answer, `"part"`) || strings.Contains(answer, `"from"`) || core.PlansPart(answer) {
				t.Errorf("%s: planned as the next part\n%s", q, answer)
			}
			if i == 0 {
				d.save(ask, answer)
				ask = d.reelAsk(q, "actor")
			}
		}
	}
	for _, q := range []string{"台词短一点", "重新来", "换个文案"} { // of that video
		if j := projectTurn(t.Context(), d, d.reelAsk(q), true); filmStep(j) != nil {
			t.Errorf("%s: %+v", q, filmStep(j))
		}
	}
	if s := filmStep(projectTurn(t.Context(), d, d.reelAsk("接着拍"), true)); s == nil || s.Part != 2 || s.From != first {
		t.Errorf("the drama goes on: %+v", s)
	}
}

// "不要图片N" of the very picture that the next part would start from: it is
// not put back, neither now nor on the turns after, until it is asked for.
func TestTheLastPictureCanBeRefused(t *testing.T) {
	d, _ := waitingPart(t)
	s := filmStep(projectTurn(t.Context(), d, d.reelAsk("冲突再强一点"), true))
	if s == nil || s.Frame == "" {
		t.Fatal(s)
	}
	tail := s.Frame
	part := func() string {
		return filmPlan(map[string]any{"title": "追赶", "prompt": "她冲进雨里，追上出租车。"})
	}
	for _, q := range []string{"不要" + tail, "去掉它，重新出方案", "你很蠢啊", "重新出方案"} {
		ask := d.reelAsk(q)
		j := projectTurn(t.Context(), d, ask, true)
		answer := markedPlan(t.Context(), d, j, part())
		if s = filmStep(j); s == nil || s.Frame != "" || !s.Apart || !planBlock.MatchString(answer) || strings.Contains(answer, "@"+tail) || strings.Contains(answer, "【衔接】") {
			t.Fatalf("%s: %+v\n%s", q, s, answer)
		}
		d.save(ask, answer)
	}
	if s = filmStep(projectTurn(t.Context(), d, d.reelAsk("还是用@"+tail+"开场"), true)); s == nil || s.Frame != tail {
		t.Fatalf("asked for again: %+v", s)
	}
}

// What is asked for one of the drama's people is of its next part, also
// where the plan does not say which part it is.
func TestAWishForTheCastStaysInTheDrama(t *testing.T) {
	d, _ := waitingPart(t)
	j := projectTurn(t.Context(), d, d.reelAsk("把图里的衣服给林晚穿上", "actor"), true)
	if answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "换装", "prompt": "镜头缓缓推近，衣服换成@图片2里的外套。"})); !strings.Contains(answer, `"part":2`) {
		t.Fatal(answer)
	}
}
