package provider

import (
	"doubo/server/internal/core"
	"slices"
	"testing"
)

func TestCreatePageVideoEditRequest(t *testing.T) {
	in := core.JobInput{Kind: "video", Mode: core.VideoEdit, Feature: core.VideoEdit,
		Duration: 12, Resolution: "480p", Prompt: "编辑@视频1，将女生替换为@图片1中的人物"}
	video := core.Reference{Type: "video", URL: "source.mp4"}
	image := core.Reference{Type: "image", URL: "person.jpg"}
	refs := []core.Reference{video, image}
	path, body, err := Request(in, "happywan-edit", refs)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/openapi/v1/generations" || body["mode"] != "video_edit" || body["prompt"] != in.Prompt ||
		body["resolution"] != "480p" || body["duration"] != nil || body["ratio"] != nil ||
		!slices.Equal(body["video_urls"].([]string), []string{video.URL}) ||
		!slices.Equal(body["image_urls"].([]string), []string{image.URL}) {
		t.Fatal(path, body)
	}
	if _, _, err := Request(in, "seedance-2.5-flash", refs[:1]); err != nil {
		t.Fatal("reference images are optional", err)
	}
	for _, bad := range [][]core.Reference{nil, {image}, {image, video}, {video, video}, {video, {Type: "audio"}}} {
		if _, _, err := Request(in, "happywan-edit", bad); err == nil {
			t.Errorf("accepted invalid references: %v", bad)
		}
	}
	for _, bad := range []core.JobInput{
		{Feature: core.VideoEdit, SessionID: "project"},
		{Feature: core.VideoEdit, SourceID: "remake"},
		{Feature: core.VideoEdit, TemplateID: "template"},
		{Feature: "remake"},
	} {
		bad.Kind, bad.Mode = in.Kind, in.Mode
		if _, _, err := Request(bad, "happywan-edit", refs); err == nil {
			t.Errorf("accepted conflicting edit origin: %+v", bad)
		}
	}
	in.Feature, in.SourceID = "remake", "original"
	if _, _, err := Request(in, "happywan-edit", refs); err != nil {
		t.Fatal("remake", err)
	}
}

// An Agent project's video edit uses the relay editing switch, like 一键复刻's.
func TestAgentEditUsesConfiguredRoutes(t *testing.T) {
	in := core.JobInput{Kind: "video", Mode: core.VideoEdit, SessionID: "project", Duration: 10, Resolution: "720p", Prompt: "编辑@视频1"}
	refs := []core.Reference{{URL: "https://cdn.test/source.mp4", Type: "video"}, {URL: "https://cdn.test/girl.jpg", Type: "image"}}
	_, body, err := Request(in, "sd", refs)
	if err != nil || body["native_edit_only"] != nil || body["mode"] != core.VideoEdit || body["duration"] != nil {
		t.Fatal(err, body)
	}
	in.SessionID = ""
	if _, _, err := Request(in, "sd", refs); err == nil {
		t.Fatal("an edit with no source")
	}
}

// On a 原片复刻 card the edit goes with its recast_mode, and with a prompt
// that names the source by no number: the relay refuses @视频1 there.
func TestARecastEditIsSentWithItsModeAndAPromptWithoutTheSourcesNumber(t *testing.T) {
	in := core.JobInput{Kind: "video", Mode: core.VideoEdit, Feature: core.VideoEdit, Duration: 12, Resolution: "720p",
		Prompt: "编辑@视频1。将@视频1中的女主主体替换为@图片1中的人物。", RecastMode: core.RecastSwap}
	refs := []core.Reference{{Type: "video", URL: "source.mp4"}, {Type: "image", URL: "person.jpg"}}
	_, body, err := Request(in, "video-recast", refs)
	if err != nil || body["mode"] != "video_edit" || body["recast_mode"] != "object_swap" || body["prompt"] != "编辑原片。将原片中的女主主体替换为@图片1中的人物。" ||
		body["duration"] != nil || body["ratio"] != nil || !slices.Equal(body["image_urls"].([]string), []string{"person.jpg"}) {
		t.Fatal(body, err)
	}
	in.RecastMode = ""
	if _, body, _ = Request(in, "happywan-edit", refs); body["recast_mode"] != nil || body["prompt"] != in.Prompt {
		t.Error("any other edit is sent as it was:", body)
	}
}
