package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const teaPlan = "镜头1：女主坐在窗边喝茶。女主开口说：“你来啦”"

// A plan without the picture that the user chose is put right by the Agent, in one call.
func TestAPictureLeftOutIsPutInByItself(t *testing.T) {
	s := story(t)
	materialNote(t, s, "actor", "人物照", "长发女生")
	job, calls := s.turn("女主用@图片2，拍一段喝茶的", "actor"), 0
	got := finishAgentPlan(t.Context(), s, job, "窗边那一眼最值得看。\n"+memoryPlan(teaPlan), func(_ context.Context, guide, data string) (string, error) {
		calls++
		var m core.PlanMend
		if guide != core.MendGuide || json.Unmarshal([]byte(data), &m) != nil || !strings.Contains(m.Reason, "没用上") || m.Available["图片2"] != "人物照：长发女生" || strings.Join(m.Attached, "") != "图片2" || m.Prompt != teaPlan {
			t.Errorf("%s\n%s", guide, data)
		}
		return `{"fixes":[{"before":"女主坐在","after":"女主（长相、发型以@图片2为准）坐在"}]}`, nil
	})
	if calls != 1 || !strings.Contains(got, "女主（长相、发型以@图片2为准）坐在窗边") || !strings.Contains(got, "窗边那一眼最值得看。") || strings.Contains(got, "没用上") || strings.Contains(got, "接下来") {
		t.Fatal(calls, got)
	}
}

// Where it cannot be, the user is told as before, and no second call is made.
func TestWhatCannotBePutRightIsToldAsBefore(t *testing.T) {
	const q = "女主用@图片2，拍一段喝茶的"
	s := story(t)
	turn := func() core.Job {
		j := s.turn(q, "actor")
		j.Input.AgentTurn = &core.AgentTurn{Skills: []string{}, Card: true}
		return j
	}
	want := finishAgentPlan(t.Context(), s, turn(), memoryPlan(teaPlan), nil)
	if !strings.Contains(want, "没用上") || !strings.Contains(want, "接下来：") {
		t.Fatal(want)
	}
	for name, answer := range map[string]string{
		"nothing": "{}", "prose": "好的", "another picture": `{"fixes":[{"before":"女主坐在","after":"女主（@图片1）坐在"}]}`,
		"none of ours": `{"fixes":[{"before":"女主坐在","after":"女主（@图片2、@图片8）坐在"}]}`, "a line": `{"fixes":[{"before":"你来啦","after":"@图片2来啦"}]}`,
	} {
		calls := 0
		got := finishAgentPlan(t.Context(), s, turn(), memoryPlan(teaPlan), func(context.Context, string, string) (string, error) { calls++; return answer, nil })
		if got != want || calls != 1 {
			t.Errorf("%s: %d calls\n%s", name, calls, got)
		}
	}
	if got := finishAgentPlan(t.Context(), s, turn(), memoryPlan(teaPlan), func(context.Context, string, string) (string, error) { return "", errors.New("busy") }); got != want {
		t.Error(got)
	}
	stopped := turn()
	if err := StopChat(t.Context(), s, stopped.ID, stopped.UserID); err != nil {
		t.Fatal(err)
	}
	finishAgentPlan(t.Context(), s, stopped, memoryPlan(teaPlan), func(context.Context, string, string) (string, error) {
		t.Error("called after a stop")
		return "{}", nil
	})
}

// What only the user can tell is asked, without a call.
func TestAQuestionToTheUserIsNotAnsweredForThem(t *testing.T) {
	s := story(t)
	got := finishAgentPlan(t.Context(), s, s.turn("做一条喝茶的", "actor"), memoryPlan("女主用@图片2，旁边是@图片1的猫。"+teaPlan), func(_ context.Context, guide, _ string) (string, error) {
		if guide == core.MendGuide {
			t.Error("answered for the user")
		}
		return "{}", nil
	})
	if !strings.Contains(got, "还是两张都用") { // one was sent, two are used
		t.Error(got)
	}
}

// A file that the project does not have is told in words, and one that the user meant instead
// is taken; a recovered turn pays for no call.
func TestAFileThatIsNotThereIsPutRight(t *testing.T) {
	s := story(t)
	for q, x := range map[string][3]string{
		"拍一段喝茶的":          {"桌上是@图片9的茶杯。" + teaPlan, `{"fixes":[{"before":"@图片9的茶杯","after":"白瓷茶杯"}]}`, "桌上是白瓷茶杯。"},
		"拍一段喝茶的，光线参考@视频2": {"光线参考@视频7。" + teaPlan, `{"fixes":[{"before":"@视频7","after":"@视频2"}]}`, "光线参考@视频2。"},
	} {
		got := finishAgentPlan(t.Context(), s, s.turn(q), memoryPlan(x[0]), func(context.Context, string, string) (string, error) { return x[1], nil })
		if !strings.Contains(got, x[2]) {
			t.Errorf("%s:\n%s", q, got)
		}
		if got = markedPlan(t.Context(), s, s.turn(q), memoryPlan(x[0])); strings.Contains(got, "```plan") {
			t.Error(got)
		}
	}
}

// A line typed for a shot reaches the card as it was typed, whatever the reply made of it.
func TestATypedLineReachesTheCard(t *testing.T) {
	s := story(t)
	first := "镜头1：手拿起一颗糖。旁白：“奶香软糯真好吃。”\n镜头2：糖被掰开。旁白：“一颗一颗刚刚好。”"
	s.save(s.turn("做个卖糖的视频，15秒"), memoryPlan(first))
	polished := strings.Replace(first, "奶香软糯真好吃", "外婆的味道，一口下去满是童年", 1)
	got := finishAgentPlan(t.Context(), s, s.turn("0-4秒请给我改为外婆的味道，一口下去满满的都是童年。"), "好的，改为「外婆的味道，一口下去满是童年」。\n"+memoryPlan(polished), nil)
	if strings.Count(got, "外婆的味道，一口下去满满的都是童年") != 2 || strings.Contains(got, "满是童年") || !strings.Contains(got, "一颗一颗刚刚好") {
		t.Fatal(got)
	}
}

// A script given before stays, but for the line that one was typed in the place of.
func TestATypedLineTakesThePlaceOfAGivenOne(t *testing.T) {
	s := story(t)
	script := "做个15秒的视频，口播：\n老板：这颗糖熬了六个小时。\n老板：奶香软糯真的好吃。\n老板：带一袋回家给孩子尝尝。"
	plan := func(line string) string {
		return memoryPlan("镜头1：老板开口说：“这颗糖熬了六个小时。”\n镜头2：老板开口说：“" + line + "”\n镜头3：老板开口说：“带一袋回家给孩子尝尝。”")
	}
	s.save(s.turn(script), plan("奶香软糯真的好吃。"))
	got := finishAgentPlan(t.Context(), s, s.turn("5-10秒改成外婆的味道，一口下去满满的都是童年"), plan("外婆的味道，一口下去满是童年。"), nil)
	if !strings.Contains(got, "外婆的味道，一口下去满满的都是童年") || strings.Contains(got, "奶香软糯") || !strings.Contains(got, "熬了六个小时") || !strings.Contains(got, "带一袋回家") {
		t.Fatal(got)
	}
}
