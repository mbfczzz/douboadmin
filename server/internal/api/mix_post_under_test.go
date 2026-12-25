package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"doubo/server/internal/speech"
	"doubo/server/internal/vision"
	"encoding/json"
	"slices"
	"testing"
)

// worded is a finished 后期 of user-a's in project p1, and its video among
// their files: "clip" with what edit puts on it, and these sounds made.
func worded(t *testing.T, a *Server, key string, edit func(*core.JobInput), sounds map[string]string) string {
	t.Helper()
	ctx := t.Context()
	in := postInput(edit)
	in.SessionID = "p1"
	if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", key, in)); err != nil {
		t.Fatal(err)
	}
	j, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for part, asset := range sounds {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: asset, Owner: "user-a", Data: core.Data(map[string]any{"key": "u/" + asset, "type": "audio/mpeg"})}, 0)
		if _, err := a.Store.Put(ctx, "executions", core.Record{ID: j.ID + "-" + part, Data: core.Data(provider.Execution{Phase: "succeeded", Result: "asset:" + asset})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	video := core.ResultID(j.ID)
	if _, err := a.Store.Put(ctx, "assets", core.Record{ID: video, Owner: "user-a", Data: core.Data(map[string]any{"key": "u/" + video + ".mp4", "type": "video/mp4", "duration": 12.5})}, 0); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Finish(ctx, j, "asset:"+video, ""); err != nil {
		t.Fatal(err)
	}
	return video
}

// One tap on a video that has subtitles put on here: another frame, another
// colour or "take them off" is that 后期 done again from its own video, the
// subtitles set in the new frame or left out, its sounds used again for
// nothing. What cannot be done so is done on the video as it came out.
func TestOneTapOnAWordedVideoIsDoneUnderItsWords(t *testing.T) {
	a, user := mixFixture(t, true)
	putSound(t, a, 3)
	a.Speech, a.MixTools.CanErase = &speech.Client{Key: "k"}, true
	a.Vision = &vision.Client{BaseURL: "http://eye.test", Key: "k", Model: "eye"}
	for _, project := range []string{"p1", "p2"} {
		if _, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: project, Owner: "user-a", Data: core.Data(core.AgentSession{Title: "雨夜"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	lines := &core.PostSubtitles{Lines: []core.PostLine{{Text: "你回来了", At: 1, To: 3}}, Size: "large"}
	subtitled := worded(t, a, "sub-1", func(in *core.JobInput) { in.Mix.Post.Subtitles, in.Mix.CaptionStyle = lines, "box" }, nil)
	read := worded(t, a, "sub-2", func(in *core.JobInput) {
		in.Mix.Post.Subtitles, in.Mix.Post.Narration, in.Mix.TTSModel, in.Voice = lines, "很久以前", "tts", "沉稳男声"
	}, map[string]string{"tts": "old-voice"})
	plain := worded(t, a, "plain-1", func(in *core.JobInput) { in.Mix.Post.Speed = 1.5 }, nil)
	orphan := worded(t, a, "sub-3", func(in *core.JobInput) { in.Assets, in.Mix.Post.Subtitles = []string{"deleted-since"}, lines }, nil)
	tap := func(video, session string, edit func(*core.JobInput)) (core.JobInput, int64) {
		t.Helper()
		in := postInput(edit)
		in.Assets, in.SessionID = []string{video}, session
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		if _ = json.Unmarshal(w.Body.Bytes(), &q); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		zero := q.Units
		in.ExpectedCostUnits = &zero
		w = call(a, "POST", "/api/jobs", user, core.NewID(), in)
		var j core.Job
		if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
		return j.Input, q.Units
	}
	wide := func(in *core.JobInput) { in.Ratio, in.Mix.Post.Crop = "16:9", true }
	for name, c := range map[string]struct {
		video, session string
		edit           func(*core.JobInput)
		under          bool // done again from "clip"
		prompt         string
	}{
		"another frame":               {subtitled, "p1", wide, true, "改成 16:9，加字幕"},
		"another colour":              {subtitled, "p1", func(in *core.JobInput) { in.Mix.Post.Look = []string{"vivid"} }, true, "加字幕，画面更鲜艳"},
		"outside its project":         {subtitled, "", wide, true, "改成 16:9，加字幕"},
		"its 旁白 used again":           {read, "p1", wide, true, "改成 16:9，旁白，加字幕"},
		"…outside any project too":    {read, "", wide, true, "改成 16:9，旁白，加字幕"},
		"…not in another project":     {read, "p2", wide, false, "改成 16:9"},
		"its subtitles taken off":     {read, "p1", func(in *core.JobInput) { in.Mix.Post.Erase = true }, true, "旁白"},
		"…with nothing else on it":    {subtitled, "p1", func(in *core.JobInput) { in.Mix.Post.Erase = true }, false, "去字幕"},
		"faster":                      {subtitled, "p1", func(in *core.JobInput) { in.Mix.Post.Speed = 1.5 }, false, "变速 1.5 倍"},
		"its sound taken off":         {subtitled, "p1", func(in *core.JobInput) { in.Mix.Post.Voice = "mute" }, false, "去掉原声"},
		"a video with no words on":    {plain, "p1", wide, false, "改成 16:9"},
		"the video before is gone":    {orphan, "p1", wide, false, "改成 16:9"},
		"the user's own":              {"clip", "p1", wide, false, "改成 16:9"},
		"a frame and a title at once": {subtitled, "p1", func(in *core.JobInput) { wide(in); in.Mix.Post.Title = "雨夜" }, false, "改成 16:9，加片名"},
	} {
		in, units := tap(c.video, c.session, c.edit)
		p := in.Post()
		if on := map[bool]string{true: "clip", false: c.video}[c.under]; !slices.Equal(in.Assets, []string{on}) || in.Prompt != c.prompt || units != 0 {
			t.Errorf("%s: on %v as %q for %d points", name, in.Assets, in.Prompt, units)
			continue
		}
		switch name {
		case "another frame", "outside its project":
			if in.Ratio != "16:9" || !p.Crop || p.Subtitles == nil || len(p.Subtitles.Lines) != 1 || p.Subtitles.Size != "large" || in.Mix.CaptionStyle != "box" {
				t.Errorf("%s: %+v %+v", name, in, p)
			}
		case "another colour":
			if !slices.Equal(p.Look, []string{"vivid"}) || p.Subtitles == nil || in.Ratio != "" {
				t.Errorf("%s: %+v", name, p)
			}
		case "its 旁白 used again":
			if p.Made["reading"] != "asset:old-voice" || in.Mix.TTSModel != "" || p.Narration != "很久以前" || in.Voice != "沉稳男声" {
				t.Errorf("%s: %+v %+v", name, in.Mix, p)
			}
		case "its subtitles taken off":
			if p.Subtitles != nil || p.Erase || p.Made["reading"] != "asset:old-voice" {
				t.Errorf("%s: %+v", name, p)
			}
		}
	}
}
