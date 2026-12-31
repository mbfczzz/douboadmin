package provider

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
	"testing"
)

// A message that says which of the pictures it means is shown that one, not the
// last that was sent, and the model is not told that the last is meant.
func TestThePictureTheUserNamesIsShownAgain(t *testing.T) {
	s := story(t)
	s.save(s.turn("这是老板", "oldpic"), "好的")
	s.save(s.turn("这是员工", "actor"), "好的")
	for q, want := range map[string]string{
		"人物就用我发的图1": "[oldpic]", "用我给你的图片1做，不要用别的": "[oldpic]", "第一张照片里的那个人是我": "[oldpic]",
		"你看我发的图二": "[actor]", "用我发的图一图二": "[oldpic actor]", "我刚发的图你没看吧": "[actor]", "照片里的人没戴帽子": "[actor]",
		"用我发的图7": "[actor]", // there is none: the last, and the model says so
		"不要用刚发的图，用我最早发的那张照片": "[oldpic]", "用我最开始发的那张照片": "[oldpic]", "照片里的老板换个衣服": "[actor]",
	} {
		j := s.turn(q)
		j.Input.AgentTurn = &core.AgentTurn{}
		turn := projectTurn(t.Context(), s, j, true)
		if got := fmt.Sprint(turn.Input.AgentTurn.Again); got != want {
			t.Errorf("%s: %s, not %s", q, got, want)
		}
		note := notSentNow(turn, func(id string) string { return id })
		if strings.Contains(note, "说的就是它") != (q == "我刚发的图你没看吧") || !strings.Contains(note, "已重新附上") { // there are two: he says which
			t.Errorf("%s: %s", q, note)
		}
	}
	// 第二张 after two at once: the second of these as well as the project's.
	s.save(s.turn("用这两张", "actor", "oldpic"), "好的")
	j := s.turn("第二张照片里她没戴帽子")
	j.Input.AgentTurn = &core.AgentTurn{}
	if got := fmt.Sprint(projectTurn(t.Context(), s, j, true).Input.AgentTurn.Again); got != "[actor oldpic]" {
		t.Error(got)
	}
}

// Where all pictures came with one message, it is these that a word on "the picture" is of.
func TestTheOnlyPicturesAreMeant(t *testing.T) {
	s := story(t)
	s.session.Assets = []string{"source", "actor"}
	if _, err := s.Put(t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(s.session)}, 1); err != nil {
		t.Fatal(err)
	}
	s.save(s.turn("这是我", "actor"), "好的")
	j := s.turn("我刚发的图你没看吧")
	j.Input.AgentTurn = &core.AgentTurn{}
	if note := notSentNow(projectTurn(t.Context(), s, j, true), func(id string) string { return id }); !strings.Contains(note, "actor是用户前面发的图，他这次说的就是它，已重新附上") {
		t.Error(note)
	}
}
