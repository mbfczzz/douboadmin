package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"strings"
	"testing"
)

// In 创作 the user took the original out and added it again, cut shorter: its
// name went from the prompt with the first. The job is given the name back, in
// either mode; a prompt that has it, and one of the user's own, stay as sent.
func TestAJobGetsTheNameOfAVideoThatWasAddedAgain(t *testing.T) {
	a, _, _ := setup(t)
	ctx := t.Context()
	a.Objects = &countingObjects{}
	put := func(table, id, owner string, data any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: owner, Data: core.Data(data)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"face", "dress"} {
		put("assets", id, "user-a", media.Asset{Key: id + ".jpg", Type: "image/jpeg", Size: 1024, Width: 720, Height: 1280, ImageDigest: id})
	}
	put("assets", "clip", "user-a", media.Asset{Key: "clip.mp4", Type: "video/mp4", Size: 4096, Duration: 5, Width: 720, Height: 1280})
	put("models", "m", "", core.Model{ID: "m", Key: "fixture", Kind: "video", Published: true, Available: true,
		Modes: []string{"omni_ref"}, ReferenceTypes: []string{"video", "image"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}})
	e := core.EditInstructions{Source: "视频1", Notes: []string{"服装用@图片2"}}
	e.AddPerson("黑衣女生", "图片1")
	full, err := e.PersonPrompt(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	own := "参考的那种感觉拍一条，图片里的人喝咖啡"
	for name, c := range map[string]struct {
		prompt, want string
		assets       []string
	}{
		"the video's name is gone":       {strings.ReplaceAll(full, "@视频1", ""), full, []string{"face", "dress", "clip"}},
		"so is the person's":             {strings.Replace(strings.ReplaceAll(full, "@视频1", ""), "@图片1中的人物", "中的人物", 1), full, []string{"face", "dress", "clip"}},
		"nothing is gone":                {full, full, []string{"face", "dress", "clip"}},
		"the user's own words":           {own, own, []string{"face", "clip"}},
		"there is no video it could be":  {strings.ReplaceAll(full, "@视频1", ""), strings.ReplaceAll(full, "@视频1", ""), []string{"face", "dress"}},
		"somebody else's file is no use": {strings.ReplaceAll(full, "@视频1", ""), "", []string{"face", "dress", "theirs"}},
	} {
		in := core.JobInput{Kind: "video", Model: "m", Mode: "omni_ref", Prompt: c.prompt, Duration: 5, Resolution: "720p", Ratio: "9:16", Assets: c.assets}
		err := a.validateJob(ctx, "user-a", &in)
		if c.want == "" {
			if err == nil {
				t.Error(name, "was accepted")
			}
			continue
		}
		if err != nil || !strings.HasSuffix(in.Prompt, c.want) {
			t.Errorf("%s: %v\n%s\nwant\n%s", name, err, in.Prompt, c.want)
		}
	}
	picture := core.JobInput{Kind: "image", Prompt: "参考的镜头顺序、运镜、构图与节奏"}
	if a.nameFiles(ctx, "user-a", &picture); picture.Prompt != "参考的镜头顺序、运镜、构图与节奏" {
		t.Error("only a video has a source")
	}
}
