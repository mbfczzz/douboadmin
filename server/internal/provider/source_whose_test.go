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

// watcher stands for the vision model: what it says to each question, the next
// answer each time and the last one from then on, and what it was asked.
type watcher struct {
	who, clear, head, words []string
	asked                   map[string][]string
	last                    *string // asked who is who
}

func (e *watcher) client(t *testing.T) *vision.Client {
	e.asked = map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body, question, answers := string(data), "head", e.head
		if strings.Contains(body, "要找的人物") {
			if question, answers = "who", e.who; e.last != nil {
				*e.last = body
			}
		} else if strings.Contains(body, "已经打码") {
			question, answers = "clear", e.clear
		} else if strings.Contains(body, "跟着说话或歌声出现") {
			question, answers = "words", e.words
		}
		e.asked[question] = append(e.asked[question], body)
		answer := ""
		if n := len(answers); n > 0 {
			answer = answers[min(n, len(e.asked[question]))-1]
		}
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	t.Cleanup(srv.Close)
	return &vision.Client{BaseURL: srv.URL, Key: "k", Model: "m"}
}

// eyes answers the question who is who with this list, and keeps what it saw.
func eyes(t *testing.T, answer string) (*vision.Client, *string) {
	e := &watcher{who: []string{answer}, clear: []string{`{"clear":[]}`}, head: []string{"无"}, last: new(string)}
	return e.client(t), e.last
}

// Where several faces show, a model says whose are the ones to hide. What it
// cannot tell stays: hiding somebody else would change who is to be kept.
func TestSeveralFacesAreToldApart(t *testing.T) {
	several := []faces.Track{faceIn(0, 0.9), faceIn(1, 0.9), faceIn(2, 0.72)}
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
	small := faceIn(0, 0.9)
	small.Faces[0].Wide, small.Faces[0].High = 0.15, 0.2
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

// A sheet has room for twelve faces: the others come on the next one, behind those
// whose owner is known by then, to compare with. Whom the model means is among
// those it was shown, not among all that were found.
func TestTheOneIsFoundAgainAmongManyFaces(t *testing.T) {
	many := make([]faces.Track, 14)
	for i := range many {
		many[i] = faceIn(i, 0.9)
	}
	many[0].Faces, many[3].Faces = many[0].Faces[:5], many[3].Faces[:5] // seen the shortest: on the second sheet
	for name, c := range map[string]struct {
		second string
		want   string
	}{
		"one of the last is theirs": {`{"faces":[1,1,0]}`, "[0 4 13]"},
		"none of them":              {`{"faces":[1,0,0]}`, "[4 13]"},
		"no answer to the second":   {"看不出来", "[4 13]"},
	} {
		studio, e := newStudio(t, many...), &watcher{who: []string{`{"faces":[0,0,1,0,0,0,0,0,0,0,0,1]}`, c.second}}
		j, refs := swapJob("omni_ref", swapPrompt)
		readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, anyModel, refs)
		if got := inShots(studio.hidden); got != c.want {
			t.Errorf("%s: hidden in shots %s", name, got)
		}
		if first, second := e.asked["who"][0], e.asked["who"][1]; !strings.Contains(first, "都在这段视频里露过脸") || strings.Contains(second, "都在这段视频里露过脸") || !strings.Contains(first, "截图3=镜头5，") || strings.Contains(first, "供对照") || !strings.Contains(second, "截图1=已认出是1，供对照；截图2=镜头1，") || !strings.Contains(second, "截图3=镜头4，") {
			t.Error(name, first, second)
		}
	}
}

func inShots(tracks []faces.Track) string {
	shots := []int{}
	for _, track := range tracks {
		shots = append(shots, track.Shot)
	}
	return fmt.Sprint(shots)
}

// A question that fails is asked once more: the face would stay for want of it.
func TestAQuestionThatFailsIsAskedOnceMore(t *testing.T) {
	for name, c := range map[string]struct {
		answers []string
		asks    int
		want    string
	}{
		"then it is told": {[]string{"看不出来", `{"faces":[1,0]}`}, 2, "[0]"}, "never": {[]string{"看不出来"}, 2, "[]"}, "at once": {[]string{`{"faces":[0,1]}`}, 1, "[1]"},
	} {
		studio, e := newStudio(t, faceIn(0, 0.9), faceIn(1, 0.9)), &watcher{who: c.answers}
		j, refs := swapJob("omni_ref", swapPrompt)
		readied(t, NewSourceVideos(CoverReference, studio, studio, e.client(t)), j, anyModel, refs)
		if got := inShots(studio.hidden); got != c.want || len(e.asked["who"]) != c.asks {
			t.Errorf("%s: %s, asked %d times", name, got, len(e.asked["who"]))
		}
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
		studio := newStudio(t, faceIn(0, 0.9))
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
	left, right, alone := faceIn(0, 0.9), faceIn(0, 0.9), faceIn(2, 0.9)
	for i := range left.Faces { // they stand still, and the one behind comes ten pictures later
		left.Faces[i], right.Faces[i] = faces.Face{X: 0.25, Y: 0.6, Wide: 0.2, High: 0.25, Score: 0.9}, faces.Face{X: 0.7, Y: 0.5, Wide: 0.12, High: 0.15, Score: 0.9}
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
