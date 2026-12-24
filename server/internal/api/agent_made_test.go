package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"slices"
	"testing"
)

// A picture or a video made in the project is used by a message that speaks
// of it, with nothing saved or uploaded again.
func TestWorksOfAProjectAreItsMaterial(t *testing.T) {
	f := newMade(t)
	a, one, files, project, send, work := f.a, f.token, f.files, f.project, f.send, func(project, kind string) string { return f.work(project, kind, 1)[0] }

	project("still")
	first, picture := work("still", "image"), work("still", "image")
	j := send("still", "still", "sees", "让它动起来")
	if !slices.Equal(j.Input.Assets, []string{picture}) || !slices.Equal(files("still"), []string{picture}) || j.Input.AgentTurn.Made == "" {
		t.Fatal("the picture just made", j.Input.Assets, files("still"), j.Input.AgentTurn.Made)
	}
	if again := send("still", "still", "sees", "让它动起来"); again.ID != j.ID {
		t.Fatal("a message sent again is the same one")
	}
	tapped := send("tapped", "still", "sees", "把刚才这张图做成视频", func(in *core.JobInput) { in.About = first })
	if !slices.Equal(tapped.Input.Assets, []string{first}) || !slices.Equal(files("still"), []string{picture, first}) {
		t.Fatal("the one that was tapped", tapped.Input.Assets, files("still"))
	}
	if j = send("words", "still", "reads", "刚才的图做成视频"); len(j.Input.Assets) != 0 || j.Input.AgentTurn.Made == "" {
		t.Fatal("a chat model that sees no pictures is told its name", j.Input.Assets, j.Input.AgentTurn.Made)
	}
	if j = send("other", "still", "sees", "你好"); len(j.Input.Assets) != 0 || j.Input.AgentTurn.Made != "" {
		t.Fatal("nothing is spoken of", j.Input)
	}

	project("film", "girl")
	video := work("film", "video")
	j = send("swap", "film", "sees", "把刚才那条视频里的女主换成@图片1")
	if !slices.Equal(j.Input.Assets, []string{video}) || !slices.Equal(files("film"), []string{"girl", video}) {
		t.Fatal("the video just made", j.Input.Assets, files("film"))
	}
	if j = send("post", "film", "sees", "给刚才的视频加字幕"); len(j.Input.Assets) != 0 {
		t.Fatal("后期 takes it as it is", j.Input.Assets)
	}
	if w := call(a, "POST", "/api/jobs", one, "made-test-old", core.JobInput{Kind: "chat", Model: "sees", Prompt: "刚才的图做成视频", Assets: []string{}, SessionID: "still"}); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := len(files("still")); n != 2 {
		t.Fatal("an older mini-program does not know of it", n)
	}
}

// A file that 内容安全 refused may not be used, but it keeps its number in
// the project: the ones after it are not called by a number that is another's.
func TestAMaterialKeepsItsNumberAfterOneThatWasRefused(t *testing.T) {
	a, _, _ := setup(t)
	ctx := t.Context()
	assets := []string{"p1", "p2", "v1", "p3"}
	for id, v := range map[string]media.Asset{"p1": {Type: "image/jpeg"}, "p2": {Type: "image/jpeg", SecCheck: "risky"}, "v1": {Type: "video/mp4"}, "p3": {Type: "image/png"}} {
		if _, err := a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(v)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{"p1": "图片1", "p3": "图片3", "v1": "视频1"} {
		kind := a.assetKind(ctx, "user-a", id)
		if got := a.materialName(ctx, "user-a", assets, id, kind); got != want {
			t.Errorf("%s is %s, want %s", id, got, want)
		}
	}
	if a.assetKind(ctx, "user-a", "p2") != "" || a.assetKind(ctx, "user-b", "p1") != "" || a.assetKind(ctx, "user-a", "") != "" {
		t.Error("a refused file, another user's or none is no material")
	}
}
