package provider

import (
	"doubo/server/internal/faces"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// eyes answers the question who is who with this list, and keeps what it saw.
func eyes(t *testing.T, answer string) (*vision.Client, *string) {
	asked := new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		*asked = string(data)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	t.Cleanup(srv.Close)
	return &vision.Client{BaseURL: srv.URL, Key: "k", Model: "m"}, asked
}

// Where several faces show, a model says whose are the ones to hide. What it
// cannot tell stays: hiding somebody else would change who is to be kept.
func TestSeveralFacesAreToldApart(t *testing.T) {
	several := []faces.Track{faceIn(0, 80), faceIn(1, 80), faceIn(2, 9)}
	for name, c := range map[string]struct {
		answer string
		want   []int // shots
	}{
		"two shots of one": {`{"faces":[1,1,0]}`, []int{0, 1}}, "in words": {"好的：```json\n{\"faces\":[\"0\",\"1\",\"0\"]}\n```", []int{1}},
		"none": {`{"faces":[0,0,0]}`, nil}, "one too few": {`{"faces":[1,1]}`, nil}, "no list": {"看不出来", nil}, "nobody on the list": {`{"faces":[2,7,-1]}`, nil},
	} {
		studio := newStudio(t, several...)
		client, asked := eyes(t, c.answer)
		j, refs := swapJob("omni_ref", swapPrompt)
		prompt, out := readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
		got := []int{}
		for _, track := range studio.hidden {
			got = append(got, track.Shot)
		}
		if fmt.Sprint(got) != fmt.Sprint(append([]int{}, c.want...)) || (prompt != swapPrompt) != (len(c.want) > 0) || (out[1].URL != "https://clip") != (len(c.want) > 0) {
			t.Errorf("%s: hidden in shots %v, %v", name, got, out[1])
		}
		if !strings.Contains(*asked, "1=黑衣女生") || !strings.Contains(*asked, "3 张截图") {
			t.Error(name, "asked:", *asked)
		}
	}
	// So it does for an only face that is small: there is room beside it for somebody who was not found.
	small := faceIn(0, 80)
	small.Faces[0].Size = 0.15
	for _, found := range [][]faces.Track{several, {small}} {
		j, refs := swapJob("omni_ref", swapPrompt)
		studio := newStudio(t, found...)
		if prompt, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, nil), j, anyModel, refs); prompt != swapPrompt {
			t.Error("with nobody to ask, nobody is hidden")
		}
		other, asked := eyes(t, `{"faces":`+strings.ReplaceAll(fmt.Sprint(make([]int, len(found))), " ", ",")+`}`)
		if prompt, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, other), j, anyModel, refs); prompt != swapPrompt || *asked == "" {
			t.Error("somebody else was hidden, or nobody was asked:", *asked)
		}
	}
	studio := newStudio(t, small)
	client, _ := eyes(t, `{"faces":[1]}`)
	j, refs := swapJob("omni_ref", swapPrompt)
	if prompt, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs); prompt == swapPrompt || len(studio.hidden) != 1 {
		t.Error("it is the one who is replaced:", len(studio.hidden))
	}
}

// A sheet has room for twelve faces. Whom the model means is among those it was
// shown, not among all that were found.
func TestTheOneIsFoundAgainAmongManyFaces(t *testing.T) {
	many := make([]faces.Track, 14)
	for i := range many {
		many[i] = faceIn(i, 80)
	}
	many[0].Faces, many[3].Faces = many[0].Faces[:5], many[3].Faces[:5] // seen the shortest: not shown
	studio := newStudio(t, many...)
	client, asked := eyes(t, `{"faces":[0,0,1,0,0,0,0,0,0,0,0,1]}`)
	j, refs := swapJob("omni_ref", swapPrompt)
	readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
	if len(studio.hidden) != 2 || studio.hidden[0].Shot != 4 || studio.hidden[1].Shot != 13 || !strings.Contains(*asked, "截图3=镜头5，") {
		t.Error(len(studio.hidden), *asked)
	}
}

// The only face, large as a speaker's, may still be of somebody who is to stay:
// a model is asked. It is hidden unasked where none can say.
func TestAnOnlyFaceIsHiddenUnlessItIsSomebodyElses(t *testing.T) {
	for name, c := range map[string]struct {
		answer string // "": there is no model
		want   bool
	}{
		"theirs": {`{"faces":[1]}`, true}, "somebody else's": {`{"faces":[0]}`, false}, "no answer": {"看不出来", true}, "nobody to ask": {"", true},
	} {
		studio := newStudio(t, faceIn(0, 80))
		client, asked := eyes(t, c.answer)
		if c.answer == "" {
			client = nil
		}
		j, refs := swapJob("omni_ref", swapPrompt)
		prompt, _ := readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
		if (prompt != swapPrompt) != c.want || (len(studio.hidden) == 1) != c.want {
			t.Error(name, len(studio.hidden))
		}
		if c.answer != "" && (!strings.Contains(*asked, "全片只找到这一个人的脸") || !strings.Contains(*asked, "截图1=镜头1，画面中间，脸宽占画面40%。")) {
			t.Error(name, *asked)
		}
	}
}

// A cutting does not show who stands on the left: the model is told where each was.
func TestTheModelIsToldWhereEachFaceWas(t *testing.T) {
	left, right, alone := faceIn(0, 80), faceIn(0, 80), faceIn(2, 80)
	for i := range left.Faces { // they stand still, and the one behind comes ten pictures later
		left.Faces[i], right.Faces[i] = faces.Face{X: 0.25, Y: 0.6, Size: 0.2, Score: 80}, faces.Face{X: 0.7, Y: 0.5, Size: 0.12, Score: 80}
	}
	right.From = 10
	studio := newStudio(t, right, left, alone)
	client, asked := eyes(t, `{"faces":[0,1,1]}`)
	j, refs := swapJob("omni_ref", strings.Replace(swapPrompt, "黑衣女生", "左边的女生", 1))
	readied(t, NewSourceVideos(CoverReference, studio, studio, client), j, anyModel, refs)
	if len(studio.hidden) != 2 || studio.hidden[0].Faces[0].X != 0.25 || studio.hidden[1].Shot != 2 {
		t.Errorf("%+v", studio.hidden)
	}
	var said struct {
		Messages []struct{ Content []struct{ Text string } }
	}
	if err := json.Unmarshal([]byte(*asked), &said); err != nil {
		t.Fatal(err, *asked)
	}
	question := said.Messages[0].Content[1].Text
	for _, part := range []string{
		"要找的人物：1=左边的女生。",
		"截图1=镜头1，画面右侧，同时出镜的2张脸里从左数第2张，脸宽占画面12%；",
		"截图2=镜头1，画面左侧，同时出镜的2张脸里从左数第1张，脸宽占画面20%；",
		"截图3=镜头3，画面中间，脸宽占画面40%。",
	} {
		if !strings.Contains(question, part) {
			t.Errorf("not told %q in\n%s", part, question)
		}
	}
	if strings.Contains(question, "全片只找到") {
		t.Error("there are several")
	}
}
