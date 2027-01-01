package provider

import (
	"context"
	"errors"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// "把第二个视频那个小伙换成我，我就第一个视频里那个": a picture of them is cut
// from that video, joins the project and is who the original is given.
func TestSomebodyOfAnotherVideoTakesAPlace(t *testing.T) {
	const ask = "把视频2那个小伙换成我，我就视频1里那个"
	swap := func(to string) string {
		return `make_plan {"asks":["换成视频1里的人"],"kind":"video","title":"换人","original":{"video":"视频2","use":"change","swaps":[{"who":"白西装小伙","to":"` + to + `"}]},"not_spoken":[],"reply":"把小伙换成你了。"}`
	}
	say := func(d *directedProject) string {
		j := d.ask(ask)
		j.Input.Model, j.Input.AgentTurn = "chat", &core.AgentTurn{Card: true, Film: true, Director: true, Editors: []string{"Seedance"}, EditVideos: []string{"视频2"}, Post: &core.PostTools{}}
		answer, err := d.chat.Generate(t.Context(), j)
		if err != nil {
			t.Fatal(err)
		}
		d.save(j, answer)
		return answer
	}
	d := directedOf(t, swap("视频1第3秒"), "好。")
	first := ""
	for id, name := range d.labels() {
		if name == "视频1" {
			first = id
		}
	}
	got := say(d)
	picture := d.labels()[core.FrameID(first, 3)]
	if picture == "" || !strings.Contains(got, "从视频1第 3 秒截下来的画面，已经放进项目（"+picture+"）") || !strings.Contains(core.PlanPrompt(got), "主体替换为@"+picture+"中的人物") || strings.Contains(core.PlanPrompt(got), "@视频1") {
		t.Fatal(picture, got)
	}
	// The next turn knows it as any other picture of theirs.
	if d.say("像吗"); !strings.Contains(lastAsked(d.model), "- "+picture+"：人物照，从视频1第 3 秒截的画面") {
		t.Fatal(lastAsked(d.model))
	}
	// It cannot be had: the user is asked for a picture, and told why.
	cut := FrameOf
	FrameOf = func(context.Context, string, string, float64) (string, error) { return "", errors.New("no picture") }
	defer func() { FrameOf = cut }()
	d = directedOf(t, swap("视频1"), "视频1里没截到你的画面，发一张正脸照给我就能换。")
	FrameOf = func(context.Context, string, string, float64) (string, error) { return "", errors.New("no picture") }
	if got = say(d); hasPlan(got) || !strings.Contains(got, "发一张正脸照") || !strings.Contains(lastAsked(d.model), "从视频1里截不出") {
		t.Fatal(got)
	}
}
