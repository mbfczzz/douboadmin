package provider

import (
	"doubo/server/internal/core"
	"testing"
)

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
