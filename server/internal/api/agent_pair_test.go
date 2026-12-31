package api

import (
	"slices"
	"strings"
	"testing"
)

func TestChangingSceneWithTheSameTwoPeopleUsesTheCompletedVideo(t *testing.T) {
	f := newMade(t)
	f.project("here", "girl")
	f.project("elsewhere")
	want := f.work("here", "video", 1)[0]
	f.work("elsewhere", "video", 1)
	j := f.send("pair", "here", "sees", "改一下上面的视频，人物还是这两个人，坐在树下轮流说话")
	if !slices.Equal(f.files("here"), []string{"girl", want}) || len(j.Input.Assets) != 0 ||
		j.Input.AgentTurn == nil || !strings.Contains(j.Input.AgentTurn.Made, "@视频1") {
		t.Fatal(f.files("here"), j.Input)
	}
}
