package provider

import (
	"doubo/server/internal/faces"
	"fmt"
	"strings"
	"testing"
)

// The video is looked over as its model is to get it. A face that still shows the
// one who is replaced was taken for somebody else's, or not hidden well enough.
func TestTheCoveredVideoIsLookedOver(t *testing.T) {
	const cell = `{"clear":[{"n":%N,"who":1,"x":0.5,"y":0.34}]}` // where faceIn has them: 0.6 of the width down
	at := func(moment string) string { return strings.Replace(cell, "%N", moment, 1) }
	// The first picture is the one to know them by, two are of the first shot and four of the second.
	for name, c := range map[string]struct {
		who, clear []string
		want       string
		asks       int
		larger     bool
	}{
		"nothing to find":              {[]string{`{"faces":[1,0,0]}`}, []string{`{"clear":[]}`}, "[0]", 1, false},
		"it was theirs after all":      {[]string{`{"faces":[1,0,0]}`, `{"faces":[1,1]}`}, []string{at("5")}, "[0 1]", 2, false},
		"no, it is somebody else's":    {[]string{`{"faces":[1,0,0]}`, `{"faces":[1,0]}`}, []string{at("5")}, "[0]", 2, false},
		"told twice, asked once":       {[]string{`{"faces":[1,0,0]}`, `{"faces":[1,1]}`}, []string{`{"clear":[{"n":5,"who":1,"x":0.5,"y":0.34},{"n":6,"who":1,"x":0.5,"y":0.34}]}`}, "[0 1]", 2, false},
		"hidden, and still to be told": {[]string{`{"faces":[1,0,0]}`}, []string{at("2")}, "[0]", 1, true},
		"in each moment of its shot":   {[]string{`{"faces":[1,0,0]}`}, []string{`{"clear":[{"n":2,"who":1,"x":0.5,"y":0.34},{"n":3,"who":1,"x":0.5,"y":0.34},{"n":3,"who":1,"x":0.5,"y":0.35}]}`}, "[0]", 1, true},
		"where nobody was found":       {[]string{`{"faces":[1,0,0]}`}, []string{`{"clear":[{"n":5,"who":1,"x":0.05,"y":0.95}]}`}, "[0]", 1, false},
		"of no such moment":            {[]string{`{"faces":[1,0,0]}`}, []string{`{"clear":[{"n":1,"who":1,"x":0.5,"y":0.34},{"n":14,"who":1,"x":0.5,"y":0.34},{"n":5,"who":2,"x":0.5,"y":0.34}]}`}, "[0]", 1, false},
		"no answer":                    {[]string{`{"faces":[1,0,0]}`}, []string{"都遮好了"}, "[0]", 1, false},
	} {
		studio, e := newStudio(t, faceIn(0, 0.9), faceIn(1, 0.9), faceIn(2, 0.9)), &watcher{who: c.who, clear: c.clear}
		studio.opening = 2
		j, refs := swapJob("omni_ref", swapPrompt)
		prompt, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, anyModel, refs)
		if got := inShots(studio.hidden); got != c.want || len(e.asked["who"]) != c.asks || len(e.asked["clear"]) != 1 || prompt == swapPrompt {
			t.Errorf("%s: hidden in shots %s, asked %d and %d times", name, got, len(e.asked["who"]), len(e.asked["clear"]))
		}
		if inShots(studio.shown) != "[0]" || inShots(studio.known) != "[0]" || studio.left != 2 {
			t.Errorf("%s: looked over with %s hidden, to be known by %s; %d pictures left out", name, inShots(studio.shown), inShots(studio.known), studio.left)
		}
		want := 0.4
		if c.larger { // but once, or those beside it would be hidden too
			want = faceIn(0, 0.9).Larger().Faces[0].Wide
		}
		if wide := studio.hidden[0].Faces[0].Wide; wide != want {
			t.Errorf("%s: %.2f wide", name, wide)
		}
		// Whose it is is asked with the face as it was told of, beside the one who is known.
		if c.asks == 2 && fmt.Sprint(studio.cuttings) != "[0 41]" {
			t.Errorf("%s: shown as in pictures %v", name, studio.cuttings)
		}
		if said := e.asked["clear"][0]; !strings.Contains(said, "第 1 到第 1 格是原片里的人物本人，用来对照：1=黑衣女生。") || !strings.Contains(said, "第 2 到第 13 格") {
			t.Error(name, said)
		}
	}
}

// The check is one more look, no condition: the faces are hidden without it.
func TestAVideoThatCannotBeLookedOverIsCoveredAllTheSame(t *testing.T) {
	studio, e := newStudio(t, faceIn(0, 0.9), faceIn(1, 0.9)), &watcher{who: []string{`{"faces":[0,1]}`}}
	studio.fails = "stills"
	j, refs := swapJob("omni_ref", swapPrompt)
	readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, anyModel, refs)
	if got := inShots(studio.hidden); got != "[1]" || len(e.asked["clear"]) != 0 {
		t.Error(got, e.asked["clear"])
	}
	// Where nobody can be asked, a single face is hidden without a look.
	studio = newStudio(t, faceIn(0, 0.9))
	if readied(t, NewSourceVideos(CoverReference, studio, studio, nil), j, anyModel, refs); inShots(studio.hidden) != "[0]" || studio.known != nil {
		t.Error(inShots(studio.hidden), studio.known)
	}
}

func TestTheNearestFaceIsMeant(t *testing.T) {
	near, far := faceIn(0, 0.9), faceIn(0, 0.9)
	for i := range far.Faces {
		near.Faces[i].X, near.Faces[i].Wide, near.Faces[i].High = 0.3, 0.2, 0.25
		far.Faces[i].X, far.Faces[i].Wide, far.Faces[i].High = 0.8, 0.2, 0.25
	}
	tracks := []faces.Track{far, near}
	for _, c := range []struct {
		picture int
		x, y    float64
		want    int
	}{{0, 0.35, 0.6, 1}, {0, 0.75, 0.65, 0}, {0, 0.5, 0.6, 1}, {0, 0.5, 1.5, -1}, {40, 0.3, 0.6, -1}} {
		if got := nearest(tracks, c.picture, c.x, c.y); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}
