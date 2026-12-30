package provider

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
	"testing"
)

// The model of a covered swap is told who the new person is: what the photo's hair
// is like, right behind the row that names them, and beside the photo it gets the
// head alone, where it takes one picture more.
func TestTheNewPersonIsIntroduced(t *testing.T) {
	const look, row = "棕黑色齐耳短发，碎刘海，圆脸", "【约束】脸型、眉眼、鼻唇、肤色、发型、身形全部换成人物图里的样子。"
	full := strings.Replace(swapPrompt, "【约束】画面稳定。", row, 1)
	kept := strings.Replace(full, "发型、", "", 1) + "保留原片发型。"
	roomy, nine := anyModel, anyModel
	nine.ParamsSchema = []byte(`{"ref_limits":{"images":9}}`)
	roomy.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 2}
	one := roomy
	one.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 1}
	few := anyModel // two files in all, and there are two
	few.ParamsSchema = []byte(`{"ref_limits":{"images":9,"total":2}}`)
	tight := roomy
	tight.Settings.MaxPromptChars = len([]rune(full)) + len([]rune(core.CoveredFaces(1, true, false))) + 30
	for name, c := range map[string]struct {
		model        core.Model
		mode, prompt string
		portrait     bool
		told, headed bool
	}{
		"both":                           {roomy, "omni_ref", full, true, true, true},
		"the relay says how many":        {nine, "omni_ref", full, true, true, nine.ParamsSchema != nil},
		"no room for a picture":          {one, "omni_ref", full, true, true, false},
		"no room for another file":       {few, "omni_ref", full, true, true, false},
		"nobody knows how many it takes": {anyModel, "omni_ref", full, true, true, false},
		"a photo that gives none":        {roomy, "omni_ref", full, false, true, false},
		"an edit":                        {roomy, "video_edit", full, true, true, false},
		"the original's hair stays":      {roomy, "omni_ref", kept, true, false, true},
		"told already":                   {roomy, "omni_ref", strings.Replace(full, "样子。", "样子（黑色长直发）。", 1), true, false, true},
		"typed by hand":                  {roomy, "omni_ref", typedSwap, true, true, true},
		"no room in the prompt":          {tight, "omni_ref", full, true, false, false},
		"they forgot 图片2":                {roomy, "omni_ref", full + "\n背景换成图片2的海边。", true, true, false},
	} {
		studio, e := newStudio(t, faceIn(0, 0.9)), &watcher{who: []string{`{"faces":[1]}`}, clear: []string{`{"clear":[]}`}, head: []string{look + "。"}}
		studio.portrait = c.portrait
		j, refs := swapJob(c.mode, c.prompt)
		prompt, out := readied(t, NewSourceVideos(CoverAll, studio, studio, e.client(t)), j, c.model, refs)
		headed := len(out) == 3 && out[2].Type == "image" && strings.HasSuffix(out[2].URL, "/ready/photo-head-v1.jpg")
		if told := strings.Contains(prompt, "从第一帧起，每次出镜都是@图片1里的人："+look+"。"); told != c.told || headed != c.headed || headed != strings.Contains(prompt, "@图片2是@图片1里同一个人的大头照") || !headed && len(out) != 2 {
			t.Errorf("%s: told %v, headed %v\n%s\n%v", name, told, headed, prompt, out)
		}
		if len(refs) != 2 || out[0] != refs[0] || !strings.Contains(out[1].URL, "-covered-") || !strings.HasSuffix(prompt, core.CoveredFaces(1, c.prompt != kept, c.mode == "video_edit")) {
			t.Errorf("%s: %v\n%s", name, out, prompt)
		}
		if lines := strings.Split(prompt, "\n"); (c.told || c.headed) && c.prompt == full && (!strings.HasPrefix(lines[1], "【主体】") || !strings.HasPrefix(lines[2], "【人物图】被替换的人物从第一帧")) {
			t.Errorf("%s: it belongs behind the one that names them:\n%s", name, prompt)
		}
	}
}

// Two people keep their own photos, looks and heads apart. What fails for one is
// left out for that one.
func TestEachNewPersonIsIntroducedByTheirOwnPhoto(t *testing.T) {
	const two = "参考@视频1的镜头顺序复刻成片。\n【主体】将@视频1中的女主主体替换为@图片2中的人物；将男主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【约束】脸型、眉眼、鼻唇、肤色、发型、身形全部换成各自人物图里的样子。"
	studio, e := newStudio(t, faceIn(0, 0.9), faceIn(1, 0.9)), &watcher{who: []string{`{"faces":[1,2]}`}, clear: []string{`{"clear":[]}`}, head: []string{"黑色长卷发，鹅蛋脸", "无"}}
	studio.portrait = true
	m := anyModel
	m.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 9}
	j, _ := swapJob("omni_ref", two)
	j.Input.Assets = []string{"him", "clip", "her"}
	prompt, out := readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, m, []core.Reference{{URL: "https://him", Type: "image"}, {URL: "https://clip", Type: "video"}, {URL: "https://her", Type: "image"}})
	want := "【人物图】女主从第一帧起，每次出镜都是@图片2里的人：黑色长卷发，鹅蛋脸；男主从第一帧起，每次出镜都是@图片1里的人。@图片3是@图片2里同一个人的大头照，@图片4是@图片1里同一个人的大头照，脸型、五官以大头照为准，不是另外的人。"
	if !strings.Contains(prompt, want) || len(out) != 5 || !strings.HasSuffix(out[3].URL, "her-head-v1.jpg") || !strings.HasSuffix(out[4].URL, "him-head-v1.jpg") {
		t.Errorf("%s\n%v", prompt, out)
	}
	if heads := e.asked["head"]; len(heads) != 2 || !strings.Contains(heads[0], "https://her") || !strings.Contains(heads[1], "https://him") {
		t.Error(heads)
	}
}

// The user has the last word: nothing is said against it, and of a photo of several
// nobody guesses who is meant.
func TestTheNewPersonIsWhoTheUserSays(t *testing.T) {
	m := anyModel
	m.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 9}
	for prompt, want := range map[string]string{ // what is said of the look, and how many pictures go
		typedSwap:                       "@图片1里的人：黑色短发，圆脸，戴黑框眼镜。 2",
		typedSwap + "，头发染成红色":           "@图片1里的人：圆脸，戴黑框眼镜。 2",
		typedSwap + "，不戴眼镜，发型不变":        "@图片1里的人：圆脸。 2",
		"把视频1里的女主换成图片1左边的女生":            " 1",
		typedSwap + "，前3秒保持原来的人":        "as it is 1",
		typedSwap + "，脸型改成瓜子脸":          "@图片1里的人：黑色短发，戴黑框眼镜。 2",
		swapPrompt + "\n【修改】前3秒保持原来的人。": "as it is 1",
	} {
		studio, e := newStudio(t, faceIn(0, 0.9)), &watcher{who: []string{`{"faces":[1]}`}, clear: []string{`{"clear":[]}`}, head: []string{"黑色短发，圆脸，戴黑框眼镜"}}
		studio.portrait = true
		j, refs := swapJob("omni_ref", prompt)
		sent, out := readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, m, refs)
		_, look, _ := strings.Cut(sent, "每次出镜都是")
		look, _, _ = strings.Cut(look, "@图片2")
		if look, _, _ = strings.Cut(look, "\n"); !strings.HasPrefix(look, "@") {
			look = ""
		}
		if sent == prompt {
			look = "as it is"
		}
		if got := fmt.Sprint(look, " ", len(out)-1); got != want {
			t.Errorf("%s: %q\n%s", prompt, got, sent)
		}
		if strings.Contains(prompt, "脸型改成") == strings.Contains(sent, "脸型、五官以大头照为准") && len(out) == 3 {
			t.Errorf("the shape of the face is theirs to say: %s", sent)
		}
	}
}

// A job that the relay has no room for comes again every minute, for half an hour
// maybe: the photo is looked at once. One that does not come holds nobody up.
func TestAPhotoIsLookedAtOnceAndNotForLong(t *testing.T) {
	studio, e := newStudio(t, faceIn(0, 0.9)), &watcher{who: []string{`{"faces":[1]}`}, clear: []string{`{"clear":[]}`}, head: []string{"看不清楚", "黑色短发", "棕色长发"}}
	studio.portrait = true
	m := anyModel
	m.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 9}
	s, prompts := NewSourceVideos(CoverReference, studio, studio, e.client(t)), []string{}
	for _, photo := range []string{"photo", "photo", "another", "another"} {
		j, refs := swapJob("omni_ref", swapPrompt+"发型全部换成人物图里的样子。")
		j.Input.Assets[0] = photo
		prompt, _ := readied(t, s, j, m, refs)
		prompts = append(prompts, prompt)
	}
	if prompts[0] != prompts[1] || strings.Contains(prompts[0], "短发") || !strings.Contains(prompts[2], "黑色短发") || prompts[2] != prompts[3] || len(e.asked["head"]) != 2 {
		t.Error(len(e.asked["head"]), prompts)
	}
	if studio.within <= 0 || studio.within > introduceTime {
		t.Error("time for a photo:", studio.within)
	}
}

// Nobody was told in the video, which goes as it is: it helps all the more to say
// who comes, but nothing of faces that are hidden. Of the user's own words that may
// be misread, and where the operator has it off, nothing is said.
func TestTheNewPersonIsIntroducedWithoutACoverToo(t *testing.T) {
	m := anyModel
	m.Settings.RefLimits = map[string]float64{"omniRef.imageCount": 9}
	for name, c := range map[string]struct {
		cover, prompt string
		told          bool
	}{"our own row": {CoverReference, swapPrompt, true}, "typed by hand": {CoverReference, typedSwap, false}, "off": {"off", swapPrompt, false}} {
		studio, e := newStudio(t, faceIn(0, 0.9)), &watcher{who: []string{`{"faces":[0]}`}, head: []string{"圆脸，戴黑框眼镜"}}
		studio.portrait = true
		s := NewSourceVideos(c.cover, studio, studio, e.client(t))
		for range 3 { // the relay has no room for it: what is known by now is not asked again
			j, refs := swapJob("omni_ref", c.prompt)
			prompt, out := readied(t, s, j, m, refs)
			if told := strings.Contains(prompt, "每次出镜都是@图片1里的人：圆脸，戴黑框眼镜。@图片2是"); told != c.told || told != (len(out) == 3) || !told && prompt != c.prompt || strings.Contains(prompt, "【遮挡】") || out[1].URL != "https://clip" {
				t.Errorf("%s: %s %v", name, prompt, out)
			}
		}
		if asked := len(e.asked["who"]); asked > 1 || len(e.asked["head"]) > 1 {
			t.Errorf("%s: asked %d and %d times", name, asked, len(e.asked["head"]))
		}
	}
	studio := newStudio(t, faceIn(0, 0.9)) // a photo that gives no head is looked at but once
	s := NewSourceVideos(CoverReference, studio, studio, nil)
	for range 3 {
		j, refs := swapJob("omni_ref", swapPrompt)
		readied(t, s, j, m, refs)
		studio.kept = map[string]int64{studio.keys[0]: 1000}
	}
	if studio.portraits != 1 {
		t.Error("cut out of the photo", studio.portraits, "times")
	}
}
