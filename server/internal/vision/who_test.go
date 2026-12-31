package vision

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestWhoIsReadsAPlaceForEachCutting(t *testing.T) {
	answer, asked := "", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		asked = string(data)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Key: "k", Model: "m"}
	for said, want := range map[string][]int{
		`{"faces":[1,0,2]}`: {1, 0, 2}, "```json\n{\"faces\": [\"2\", 0, 3]}\n```": {2, 0, 0}, `{"faces":[1.5,-1,1]}`: {0, 0, 1},
		`{"faces":[1,0]}`: nil, `{"faces":["女主",0,0]}`: nil, `1、3 号是女主`: nil, ``: nil,
	} {
		answer = said
		got, err := c.WhoIs(t.Context(), "data:image/jpeg;base64,AA", []string{"黑衣女生", "男主"}, []string{"左侧", "右侧", "中间"}, false, true)
		if !slices.Equal(got, want) || (err == nil) != (want != nil) {
			t.Errorf("%s: %v %v", said, got, err)
		}
	}
	has := func(want bool, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if strings.Contains(asked, part) != want {
				t.Errorf("%q, %v expected, in %s", part, want, asked)
			}
		}
	}
	has(true, "1=黑衣女生；2=男主。", "截图1=左侧；截图2=右侧；截图3=中间。", "3 张截图", "一共 3 个数", "data:image/jpeg;base64,AA")
	has(true, "都在这段视频里露过脸")
	has(false, "全片只找到", "%!")
	answer = `{"faces":[1]}`
	if got, err := c.WhoIs(t.Context(), "data:image/jpeg;base64,AA", []string{"女主"}, []string{"中间"}, true, true); err != nil || !slices.Equal(got, []int{1}) {
		t.Error(got, err)
	}
	has(true, "全片只找到这一个人的脸", "1 张截图", "一共 1 个数")
	has(false, "[0,1]", "%!", "都在这段视频里露过脸")
	if _, err := (&Client{}).WhoIs(t.Context(), "", nil, []string{""}, false, false); err == nil {
		t.Error("nobody to ask")
	}
}

// It says in which moments one of them can still be told, and where: what makes no
// sense there is dropped.
func TestUncoveredReadsWhereSomebodyStillShows(t *testing.T) {
	answer, asked := "", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		asked = string(data)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Key: "k", Model: "m"}
	for said, want := range map[string]string{
		`{"clear":[]}`: "[]", `好的 {"clear":[{"n":3,"who":2,"x":0.5,"y":0.25}]}`: "[{0 2 0.5 0.25}]", `{"clear":[{"n":"14","who":"1","x":"0","y":1}]}`: "[{11 1 0 1}]",
		`{"clear":[{"n":2,"who":1,"x":0.5,"y":0.5},{"n":15,"who":1,"x":0.5,"y":0.5},{"n":4,"who":3,"x":0.5,"y":0.5},{"n":4,"who":1,"x":320,"y":0.5},{"n":4,"who":1}]}`: "[]",
		`都遮好了`: "error", ``: "error",
	} {
		answer = said
		spots, err := c.Uncovered(t.Context(), "data:image/jpeg;base64,AA", []string{"黑衣女生", "男主"}, 12)
		got := fmt.Sprint(append([]Spot{}, spots...))
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("%s: %s", said, got)
		}
	}
	for _, part := range []string{"第 1 到第 2 格是原片里的人物本人，用来对照：1=黑衣女生；2=男主。", "第 3 到第 14 格是这段视频", "逐格检查第 3 到第 14 格", "data:image/jpeg;base64,AA"} {
		if !strings.Contains(asked, part) {
			t.Errorf("%q expected in %s", part, asked)
		}
	}
	if strings.Contains(asked, "%!") {
		t.Error(asked)
	}
	if _, err := (&Client{}).Uncovered(t.Context(), "", []string{"女主"}, 1); err == nil {
		t.Error("nobody to ask")
	}
	answer = "棕黑色短发，微笑。"
	if look, err := c.Head(t.Context(), "https://photo"); err != nil || look != "棕黑色短发" || !strings.Contains(asked, "https://photo") || !strings.Contains(asked, "只看这张照片里最主要的那个人的头部") {
		t.Error(look, err, asked)
	}
}

func TestCaptionedReadsWhetherTheLinesAreCaptions(t *testing.T) {
	answer, asked := "", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		asked = string(data)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Key: "k", Model: "m"}
	for said, want := range map[string]string{
		`{"captions":true}`: "true", "好的：```json\n{\"captions\": false}\n```": "false", `{"captions":"yes"}`: "error", `{}`: "error", `有字幕`: "error", ``: "error",
	} {
		answer = said
		are, err := c.Captioned(t.Context(), "data:image/jpeg;base64,AA", 4, 78, 86)
		got := fmt.Sprint(are)
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("%s: %s", said, got)
		}
	}
	for _, part := range []string{"4 张截图", "从上往下 78% 到 86% 的位置", "data:image/jpeg;base64,AA"} {
		if !strings.Contains(asked, part) || strings.Contains(asked, "%!") {
			t.Errorf("%q expected in %s", part, asked)
		}
	}
	if _, err := (&Client{}).Captioned(t.Context(), "", 1, 0, 10); err == nil {
		t.Error("nobody to ask")
	}
}
