package core

import (
	"fmt"
	"strings"
	"testing"
)

func movedReel(t *testing.T, change func(p *PostEdit)) *Reel {
	r := doneReel(t, func(in *JobInput) {
		p := in.Mix.Post
		p.Joint, p.Subtitles, p.Title = "", nil, ""
		change(p)
	})
	r.Tools = moveTools
	return r
}

// Mirrored or turned, a video with words laid on it here is made again so:
// over it as it came out, they would read backwards or lie on their side.
func TestAMirrorIsDoneUnderTheWords(t *testing.T) {
	whole := []PostClip{{}}
	base := postInput(PostEdit{Clips: whole, Subtitles: &PostSubtitles{}}, "asset:own")
	tap := func(p PostEdit) JobInput { p.Clips = whole; return postInput(p, "asset:worded") }
	for _, p := range []PostEdit{{Flip: true}, {Turn: 90}} {
		got, ok := tap(p).Under(base, nil)
		if q := got.Post(); !ok || got.Assets[0] != "own" || q.Subtitles == nil || q.Flip != p.Flip || q.Turn != p.Turn {
			t.Errorf("%v %+v", ok, got.Post())
		}
	}
	framed, mirrored := base, postInput(PostEdit{Clips: whole, Flip: true, Title: "雨夜"}, "asset:own")
	framed.Ratio = "16:9"
	for name, c := range map[string][2]JobInput{
		"turned after its new frame": {tap(PostEdit{Turn: 90}), framed}, "mirrored back": {tap(PostEdit{Flip: true}), mirrored},
		"and backwards": {tap(PostEdit{Flip: true, Reverse: true}), base}, "hiss": {tap(PostEdit{Clean: true}), base},
	} {
		if _, ok := c[0].Under(c[1], nil); ok {
			t.Error(name)
		}
	}
	// The same when the Agent writes it of the video itself.
	r := movedReel(t, func(p *PostEdit) { p.Subtitles = &PostSubtitles{} })
	if out, in, _ := boundPost(t, r, `{"kind":"post","clips":[{"video":"成片5"}],"flip":true}`); in.Post() == nil || !in.Post().Flip || in.Post().Subtitles == nil || len(in.Assets) != 2 {
		t.Error(out)
	}
}

// 剪掉前 5 秒 of one played backwards is its last five; of one whose clips
// share their joints, by its own clock.
func TestACutOfAMovedVideoIsWhereItIsSeen(t *testing.T) {
	r := movedReel(t, func(p *PostEdit) { p.Clips, p.Reverse = []PostClip{{Asset: 0, To: 10}, {Asset: 1, To: 10}}, true })
	out, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"from":5}]}`)
	if p := in.Post(); p == nil || !p.Reverse || fmt.Sprint(p.Clips) != "[{0 0 10} {1 0 5}]" {
		t.Error(out)
	}
	r = movedReel(t, func(p *PostEdit) { p.Clips, p.Joint = []PostClip{{Asset: 0, To: 10}, {Asset: 1, To: 10}}, PostSlide })
	out, in, _ = boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"from":0,"to":15}]}`)
	if p := in.Post(); p == nil || fmt.Sprint(p.Clips) != "[{0 0 10} {1 0 5.4}]" {
		t.Error(out)
	}
}

// With its pauses out, its seconds are its own: it is cut as it came out.
func TestAVideoWithoutPausesIsCutAsItCameOut(t *testing.T) {
	r := movedReel(t, func(p *PostEdit) { p.Tight = true })
	out, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"from":2,"to":6}]}`)
	if p := in.Post(); p == nil || p.Tight || len(in.Assets) != 1 || r.of(in.Assets[0]).Name != "成片5" || p.Clips[0].From != 2 || p.Clips[0].To != 6 {
		t.Error(out)
	}
	if out, _, fields := boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"from":2,"to":6}],"music":{"volume":10}}`); fields != nil || !strings.Contains(out, "请先只说要剪哪一段") {
		t.Error(out)
	}
	if out, in, _ = boundPost(t, r, `{"kind":"post","base":"成片5","look":"调亮"}`); in.Post() == nil || !in.Post().Tight {
		t.Error("the rest stays as it was", out)
	}
	// Words at its seconds are no reason to refuse: they go with their picture.
	r = movedReel(t, func(p *PostEdit) { p.Texts = []PostText{{Text: "上新", At: 1, To: 3}} })
	if out, in, _ = boundPost(t, r, `{"kind":"post","base":"成片5","tight":true}`); in.Post() == nil || !in.Post().Tight || len(in.Post().Texts) != 0 || r.of(in.Assets[0]).Name != "成片5" {
		t.Error(out)
	}
}

// Words shown for a while stay on their picture when it is cut or sped up.
func TestTextsFollowTheirPicture(t *testing.T) {
	texts := []PostText{{Text: "上新", At: 1, To: 3, Position: "bottom"}, {Text: "五折", At: 12, To: 15}}
	for plan, want := range map[string]string{
		`"clips":[{"from":0,"to":8}]`: "[{上新 1 3 bottom }]", `"clips":[{"from":10}]`: "[{五折 2 5  }]",
		`"speed":2`: "[{上新 0.5 1.5 bottom } {五折 6 7.5  }]", `"look":"调亮"`: "[{上新 1 3 bottom } {五折 12 15  }]",
	} {
		r := movedReel(t, func(p *PostEdit) { p.Texts = append([]PostText{}, texts...) })
		out, in, fields := boundPost(t, r, `{"kind":"post","base":"成片5",`+plan+`}`)
		if in.Post() == nil || fmt.Sprint(in.Post().Texts) != want || fmt.Sprint(readPost(fields).texts) != want {
			t.Error(plan, out)
		}
	}
	r := movedReel(t, func(p *PostEdit) { p.Texts = append([]PostText{}, texts...) })
	if out, in, fields := boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"from":4,"to":9}]}`); in.Post() == nil || len(in.Post().Texts) != 0 || fields["texts"] != nil {
		t.Error(out)
	}
}
