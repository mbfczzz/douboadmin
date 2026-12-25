package core

import (
	"slices"
	"testing"
)

// What one tap asks of a video that has words laid on it here is done under
// the words: from the video before them, with them set again or left out.
// Only what keeps its time and its sound is done so; a video without words,
// and anything more that is asked, is worked on as it came out.
func TestAChangeIsDoneUnderTheWordsLaidOnAVideo(t *testing.T) {
	lines := &PostSubtitles{Lines: []PostLine{{Text: "你回来了", At: 1, To: 3}}, Position: "top"}
	base := postInput(PostEdit{Clips: []PostClip{{To: 9}}, Subtitles: lines, Narration: "那一夜", Look: []string{"warm"}, Made: map[string]string{"music": "asset:m"}}, "asset:own")
	base.Voice, base.Mix.CaptionStyle, base.Mix.AIMusic = "沉稳男声", "box", true
	tap := func(edit PostEdit, ratio string) JobInput {
		in := postInput(edit, "asset:worded")
		in.Ratio, in.SessionID, in.Mix.MusicVolume = ratio, "p1", 0.3
		return in
	}
	whole := []PostClip{{}}
	got, ok := tap(PostEdit{Clips: whole, Crop: true, Look: []string{"vivid"}}, "16:9").Under(base, map[string]string{"reading": "asset:r"})
	p := got.Post()
	if !ok || !slices.Equal(got.Assets, []string{"own"}) || got.Ratio != "16:9" || !p.Crop || got.SessionID != "p1" || got.Voice != "沉稳男声" || got.Mix.CaptionStyle != "box" || !got.Mix.AIMusic ||
		p.Clips[0] != (PostClip{To: 9}) || p.Subtitles == nil || p.Subtitles.Lines[0].Text != "你回来了" || p.Narration != "那一夜" || !slices.Equal(p.Look, []string{"warm", "vivid"}) ||
		p.Made["music"] != "asset:m" || p.Made["reading"] != "asset:r" {
		t.Fatalf("%v %+v %+v", ok, got, p)
	}
	if base.Post().Subtitles != lines || len(base.Post().Look) != 1 || len(base.Post().Made) != 1 || base.Ratio != "" {
		t.Error("the job that made it is as it was", base.Post())
	}
	// Its subtitles taken off: it is made again without them. Subtitles the video before had of its own are looked for where it has none.
	if got, ok = tap(PostEdit{Clips: whole, Erase: true}, "").Under(base, nil); !ok || got.Post().Subtitles != nil || got.Post().Erase || got.Post().Narration != "那一夜" {
		t.Errorf("%v %+v", ok, got.Post())
	}
	titled := postInput(PostEdit{Clips: whole, Title: "雨夜"}, "asset:own")
	titled.Ratio = "1:1"
	if got, ok = tap(PostEdit{Clips: whole, Erase: true}, "").Under(titled, nil); !ok || !got.Post().Erase || got.Post().Title != "雨夜" || got.Ratio != "1:1" || got.Post().Crop {
		t.Errorf("%v %+v", ok, got)
	}
	// A page of 配字幕 made it: its lines, each at its time.
	page := JobInput{Kind: "mix", Assets: []string{"asset:own"}, Prompt: "你回来了\n雨太大了", Mix: &MixInput{Style: "subtitles", CaptionStyle: "bold", Subtitles: &SubtitleTrack{Position: "middle", Size: "large", Times: [][2]float64{{1, 3}, {4, 6.5}}}}}
	if got, ok = tap(PostEdit{Clips: whole, Crop: true}, "16:9").Under(page, nil); !ok || got.Mix.CaptionStyle != "bold" || got.Post().Subtitles.Position != "middle" ||
		!slices.Equal(got.Post().Subtitles.Lines, []PostLine{{Text: "你回来了", At: 1, To: 3}, {Text: "雨太大了", At: 4, To: 6.5}}) || !slices.Equal(got.PostSteps(), []string{"改成 16:9", "加字幕"}) {
		t.Errorf("%v %+v %+v", ok, got.Mix, got.Post().Subtitles)
	}
	subtitled := postInput(PostEdit{Clips: whole, Subtitles: lines}, "asset:own")
	for name, c := range map[string]struct {
		in   JobInput
		base JobInput
	}{
		"nothing left to do":      {tap(PostEdit{Clips: whole, Erase: true}, ""), subtitled},
		"no words on it":          {tap(PostEdit{Clips: whole, Crop: true}, "16:9"), postInput(PostEdit{Clips: whole, Speed: 2}, "asset:own")},
		"made by no 后期":           {tap(PostEdit{Clips: whole, Crop: true}, "16:9"), JobInput{Kind: "video", Assets: []string{}}},
		"a page's, without times": {tap(PostEdit{Clips: whole, Crop: true}, "16:9"), JobInput{Kind: "mix", Assets: []string{"asset:own"}, Prompt: "你回来了", Mix: &MixInput{Style: "subtitles", Subtitles: &SubtitleTrack{}}}},
		"faster":                  {tap(PostEdit{Clips: whole, Speed: 1.5}, ""), subtitled},
		"a part of it":            {tap(PostEdit{Clips: []PostClip{{From: 2}}, Crop: true}, "16:9"), subtitled},
		"with a title":            {tap(PostEdit{Clips: whole, Title: "雨夜"}, "16:9"), subtitled},
		"with other subtitles":    {tap(PostEdit{Clips: whole, Subtitles: &PostSubtitles{}}, "16:9"), subtitled},
		"with a sound":            {tap(PostEdit{Clips: whole, Effects: "雨声"}, "16:9"), subtitled},
		"with nothing asked":      {tap(PostEdit{Clips: whole}, ""), subtitled},
		"two videos": {func() JobInput {
			in := tap(PostEdit{Clips: []PostClip{{}, {Asset: 1}}}, "16:9")
			in.Assets = append(in.Assets, "asset:b")
			return in
		}(), subtitled},
	} {
		if got, ok := c.in.Under(c.base, nil); ok || !slices.Equal(got.Assets, c.in.Assets) || got.Post() != c.in.Post() {
			t.Errorf("%s: done under the words: %+v", name, got)
		}
	}
}
