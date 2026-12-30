package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

const typedSwap = "把视频1里的女主换成图片1的人，动作和镜头不变"

// A swap that a user typed by hand, without our 【主体】 row, counts as well.
// Words can be misread: only a face that a model takes for theirs is hidden.
func TestASwapInTheUsersOwnWordsIsHiddenOnceAModelSeesWhom(t *testing.T) {
	const theirs, nobodys = `{"faces":[1]}`, `{"faces":[0]}`
	for name, c := range map[string]struct {
		cover, mode, prompt, answer string // answer "": there is no model
		want, asks                  bool
	}{
		"theirs":                      {CoverReference, "omni_ref", typedSwap, theirs, true, true},
		"somebody else's":             {CoverReference, "omni_ref", typedSwap, nobodys, false, true},
		"no answer":                   {CoverReference, "omni_ref", typedSwap, "看不出来", false, true}, // our row's is hidden unasked
		"nobody to ask":               {CoverReference, "omni_ref", typedSwap, "", false, false},
		"off":                         {"off", "omni_ref", typedSwap, theirs, false, false},
		"an edit, on for reference":   {CoverReference, "video_edit", typedSwap, theirs, false, false},
		"an edit, on for both":        {CoverAll, "video_edit", typedSwap, theirs, true, true},
		"the only video, not named":   {CoverAll, "video_edit", "人物换成@图片1", theirs, true, true},
		"clothes":                     {CoverAll, "omni_ref", "把视频1女主的衣服换成图片1的衣服", theirs, false, false},
		"a product":                   {CoverAll, "omni_ref", "把视频1里的杯子换成图片1的杯子，人物不变", theirs, false, false},
		"the face is to stay":         {CoverAll, "omni_ref", typedSwap + "，脸不要换", theirs, false, false},
		"a photo that there is not":   {CoverAll, "omni_ref", "把视频1里的女主换成图片2的人", theirs, false, false},
		"no swap":                     {CoverAll, "omni_ref", "参考视频1的运镜，图片1的人在海边散步", theirs, false, false},
		"our row, and nobody to tell": {CoverReference, "omni_ref", swapPrompt, "看不出来", true, true},
	} {
		studio, asked := newStudio(t, faceIn(0, 0.9)), new(string)
		var client *vision.Client
		if c.answer != "" {
			client, asked = eyes(t, c.answer)
		}
		j, refs := swapJob(c.mode, c.prompt)
		prompt, out := readied(t, NewSourceVideos(c.cover, studio, studio, client), j, anyModel, refs)
		if hidden := strings.Contains(out[1].URL, "/ready/clip-covered-"); hidden != c.want || (len(studio.hidden) == 1) != c.want || out[0].URL != "https://photo" {
			t.Errorf("%s: hidden %v, %v", name, hidden, out)
		}
		if want := c.prompt + "\n" + core.CoveredFaces(1, !strings.Contains(c.prompt, "【主体】"), c.mode == "video_edit"); c.want && prompt != want || !c.want && prompt != c.prompt {
			t.Errorf("%s: %q", name, prompt)
		}
		if (*asked != "") != c.asks || studio.fetched != c.asks {
			t.Errorf("%s: a model was asked: %v, the video fetched: %v", name, *asked != "", studio.fetched)
		}
	}
}

// Of several people only the one who is meant, as the user calls them; and of
// two videos the one they are in.
func TestTheOneTheUserMeansIsHiddenAmongOthers(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9), faceIn(0, 0.9), faceIn(1, 0.9))
	client, asked := eyes(t, `{"faces":[0,1,0]}`)
	j, refs := swapJob("omni_ref", "参考视频1的运镜，视频2里左边的女生换成图片1，右边的男生不变")
	j.Input.Assets, refs = []string{"scene", "photo", "clip"}, []core.Reference{{URL: "https://scene", Type: "video"}, refs[0], refs[1]}
	prompt, out := readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
	if len(studio.hidden) != 1 || &studio.hidden[0].Faces[0] != &studio.found[1].Faces[0] || !strings.Contains(*asked, "要找的人物：1=左边的女生。") {
		t.Error(len(studio.hidden), *asked)
	}
	if !strings.HasSuffix(prompt, core.CoveredFaces(2, true, false)) || out[0].URL != "https://scene" || !strings.Contains(out[2].URL, "/ready/clip-covered-") {
		t.Error(prompt, out)
	}
	// Our own row says it better than whatever else is written beside it.
	client, asked = eyes(t, `{"faces":[0,1,0]}`)
	k, both := swapJob("omni_ref", swapPrompt+"\n把视频1里的男主换成图片1的人")
	readied(t, NewSourceVideos(CoverReference, studio, studio, client), k, anyModel, both)
	if !strings.Contains(*asked, "要找的人物：1=黑衣女生。") {
		t.Error(*asked)
	}
	// Not said of which video: nobody is hidden in the wrong one.
	for _, prompt := range []string{"把女主换成图片1的人", "参考视频1和视频2，把女主换成图片1的人"} {
		studio, client := newStudio(t, faceIn(0, 0.9)), (*vision.Client)(nil)
		client, asked = eyes(t, `{"faces":[1]}`)
		j.Input.Prompt = prompt
		if got, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs); got != prompt || *asked != "" {
			t.Error(got, *asked)
		}
	}
}

// Two jobs that say the same of the same video share one copy, whoever wrote
// the prompt; other names get their own.
func TestACopyServesWhoeverWroteTheSwap(t *testing.T) {
	keys := map[string]string{}
	for name, prompt := range map[string]string{
		"typed": typedSwap, "our row": strings.Replace(swapPrompt, "黑衣女生", "女主", 1), "another": "把视频1里的男主换成图片1的人",
	} {
		studio := newStudio(t, []faces.Track{faceIn(0, 0.9)}...)
		client, _ := eyes(t, `{"faces":[1]}`)
		j, refs := swapJob("omni_ref", prompt)
		readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
		if len(studio.keys) != 1 {
			t.Fatal(name, studio.keys)
		}
		keys[name] = studio.keys[0]
	}
	if keys["typed"] != keys["our row"] || keys["typed"] == keys["another"] {
		t.Error(keys)
	}
}
