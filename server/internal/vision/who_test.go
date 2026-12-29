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
		got, err := c.WhoIs(t.Context(), "data:image/jpeg;base64,AA", []string{"黑衣女生", "男主"}, []string{"左侧", "右侧", "中间"}, false)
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
	has(false, "全片只找到", "%!")
	answer = `{"faces":[1]}`
	if got, err := c.WhoIs(t.Context(), "data:image/jpeg;base64,AA", []string{"女主"}, []string{"中间"}, true); err != nil || !slices.Equal(got, []int{1}) {
		t.Error(got, err)
	}
	has(true, "全片只找到这一个人的脸", "1 张截图", "一共 1 个数")
	has(false, "[0,1]", "%!")
	if _, err := (&Client{}).WhoIs(t.Context(), "", nil, []string{""}, false); err == nil {
		t.Error("nobody to ask")
	}
}
