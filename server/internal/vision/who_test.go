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
		got, err := c.WhoIs(t.Context(), "data:image/jpeg;base64,AA", []string{"黑衣女生", "男主"}, 3)
		if !slices.Equal(got, want) || (err == nil) != (want != nil) {
			t.Errorf("%s: %v %v", said, got, err)
		}
	}
	if !strings.Contains(asked, "1=黑衣女生；2=男主") || !strings.Contains(asked, "一共 3 个数") || !strings.Contains(asked, "data:image/jpeg;base64,AA") {
		t.Error(asked)
	}
	if _, err := (&Client{}).WhoIs(t.Context(), "", nil, 1); err == nil {
		t.Error("nobody to ask")
	}
}
