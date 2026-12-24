package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Which work a message means: one of several made at once, the one that was
// tapped, and never one of this project's when the user sent a file of that
// kind along.
func TestTheWorkMeantIsTheOneUsed(t *testing.T) {
	f := newMade(t)
	f.project("set")
	set := f.work("set", "image", 3)
	j := f.send("first", "set", "sees", "让它动起来")
	if !slices.Equal(j.Input.Assets, set[:1]) || !strings.Contains(j.Input.AgentTurn.Made, "一次出了 3 张，这是第 1 张") {
		t.Fatal("of three made at once, the first:", j.Input.Assets, j.Input.AgentTurn.Made)
	}
	j = f.send("second", "set", "sees", "把第二张做成视频")
	if !slices.Equal(j.Input.Assets, set[1:2]) || !strings.Contains(j.Input.AgentTurn.Made, "这是第 2 张") || !slices.Equal(f.files("set"), set[:2]) {
		t.Fatal("the second, as said:", j.Input.Assets, j.Input.AgentTurn.Made, f.files("set"))
	}
	if j = f.send("ninth", "set", "sees", "把第九张做成视频"); !slices.Equal(j.Input.Assets, set[2:]) || !strings.Contains(j.Input.AgentTurn.Made, "这是第 3 张") {
		t.Fatal("past the last, the last, and said so:", j.Input.Assets, j.Input.AgentTurn.Made)
	}

	// The user's own picture came with the message: "it" is that one. Only a work spoken of as made here joins it.
	f.project("own", "girl")
	made := f.work("own", "image", 1)
	with := func(ids ...string) func(*core.JobInput) { return func(in *core.JobInput) { in.Assets = ids } }
	if j = f.send("own", "own", "sees", "让它动起来", with("girl")); !slices.Equal(j.Input.Assets, []string{"girl"}) || j.Input.AgentTurn.Made != "" {
		t.Fatal("the user's own picture is the one meant:", j.Input.Assets, j.Input.AgentTurn.Made)
	}
	if j = f.send("both", "own", "sees", "把刚才生成的图和这张一起做成视频", with("girl")); !slices.Equal(j.Input.Assets, []string{"girl", made[0]}) {
		t.Fatal("the one made here, said as such, joins it:", j.Input.Assets)
	}

	// Two videos made; the one whose card was tapped is the one meant, not the newest.
	f.project("film", "girl")
	older, newest := f.work("film", "video", 1)[0], f.work("film", "video", 1)[0]
	swap := "把这条视频里的女主换成@图片1"
	if j = f.send("newest", "film", "sees", swap); !slices.Equal(j.Input.Assets, []string{newest}) {
		t.Fatal("untapped, the newest:", j.Input.Assets)
	}
	if j = f.send("tapped", "film", "sees", swap, func(in *core.JobInput) { in.About = older }); !slices.Equal(j.Input.Assets, []string{older}) {
		t.Fatal("the one tapped:", j.Input.Assets)
	}
	// A video of the user's own sent with the message is the one to change.
	f.put("assets", "mine", media.Asset{Type: "video/mp4", Key: "mine.mp4", Duration: 8, Size: 1024})
	f.project("sent", "girl", "mine")
	f.work("sent", "video", 1)
	if j = f.send("sent", "sent", "sees", "把这条视频里的女主换成@图片1", with("mine")); !slices.Equal(j.Input.Assets, []string{"mine"}) || j.Input.AgentTurn.Made != "" {
		t.Fatal("the user's own video is the one meant:", j.Input.Assets, j.Input.AgentTurn.Made)
	}

	// A project that holds all it may takes no more: nothing is promised that was not added.
	full := make([]string, core.MaxAgentAssets)
	for i := range full {
		full[i] = "file-" + strconv.Itoa(i)
	}
	f.project("full", full...)
	f.work("full", "image", 1)
	if j = f.send("full", "full", "sees", "让它动起来"); len(j.Input.Assets) != 0 || j.Input.AgentTurn.Made != "" || len(f.files("full")) != core.MaxAgentAssets {
		t.Fatal("a full project:", j.Input.Assets, j.Input.AgentTurn.Made, len(f.files("full")))
	}
}
