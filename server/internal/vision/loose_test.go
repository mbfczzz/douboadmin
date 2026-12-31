package vision

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const whole = `{"subjects":[{"name":"长发女生","kind":"person","look":"白裙","when":"0-8秒"}],"summary":"店里卖面","hook":"端起碗","structure":"开场","sellingPoints":["现做"],"style":"手持","music":"轻快","shots":[{"start":0,"end":3,"scene":"面馆","action":"【长发女生】端碗","camera":"近景","speech":"欢迎光临","caption":"招牌面"},{"start":3,"end":8,"scene":"门口","action":"招手","camera":"固定","speech":"下次再来","caption":""}]}`

// The video was watched: an answer whose JSON is broken still tells of it.
func TestABrokenAnswerIsStillRead(t *testing.T) {
	for what, answer := range map[string]string{
		"whole":                whole,
		"words around it":      "好的，结果如下：\n```json\n" + whole + "\n```\n以上{仅供参考}。",
		"straight quotes":      strings.Replace(whole, "欢迎光临", `她说"欢迎光临"，然后笑`, 1),
		"quotes at the end":    strings.Replace(whole, "招牌面", `招牌"招牌面"`, 1),
		"a line break":         strings.Replace(whole, "端起碗", "端起\n碗", 1),
		"a comma too many":     strings.Replace(whole, `"caption":""}]`, `"caption":"",},]`, 1),
		"a comma missing":      strings.Replace(whole, `},{"start":3`, `} {"start":3`, 1),
		"times as words":       strings.NewReplacer(`"start":3`, `"start":"00:03"`, `"end":8`, `"end":"8秒"`).Replace(whole),
		"times without quotes": strings.Replace(whole, `"end":8`, `"end":8秒`, 1),
		"a word for a list":    strings.Replace(whole, `["现做"]`, `"现做"`, 1),
		"a list for a word":    strings.Replace(whole, `"speech":"欢迎光临"`, `"speech":["欢迎光临"]`, 1),
		"nothing":              strings.Replace(whole, `"music":"轻快"`, `"music":null`, 1),
		"cut off":              strings.TrimSuffix(whole, `","caption":""}]}`),
		"not closed":           strings.TrimSuffix(whole, "]}"),
		"one bracket too many": whole + "}",
	} {
		b, err := Parse(answer)
		if err != nil || len(b.Shots) != 2 || b.Shots[1].Start != 3 || !strings.Contains(b.Shots[0].Speech, "欢迎光临") || !strings.Contains(b.Shots[1].Speech, "下次再来") ||
			what != "cut off" && b.Shots[1].End != 8 || b.SellingPoints[0] != "现做" || b.Subjects[0].Name != "长发女生" {
			t.Errorf("%s: %+v %v", what, b, err)
		}
	}
	var words *Unreadable
	if _, err := Parse("抱歉，看不了这条视频"); !errors.As(err, &words) || words.Answer != "抱歉，看不了这条视频" {
		t.Error(err)
	}
	// None of it is lost, or brings anything down, wherever it is cut or hurt.
	r := []rune(whole)
	for i := range r {
		_, _ = Parse(string(r[:i]))
		if b, err := Parse(string(r[:i]) + string(r[i+1:])); err == nil && !json.Valid([]byte(mustJSON(b))) {
			t.Fatal(i)
		}
	}
}

func mustJSON(v any) string { data, _ := json.Marshal(v); return string(data) }

func TestABrokenReadingIsStillRead(t *testing.T) {
	r, err := parseReading(`{"people":[],"shots":[{"start":0,"end":"00:04","what":"她说"走吧"，转身","speech":""},],"end":{"state":"站着"},"join":{"at":4,"clear":true}`, 4)
	if err != nil || len(r.Shots) != 1 || r.Shots[0].End != 4 || r.End.State != "站着" || !r.Join.Clear {
		t.Errorf("%+v %v", r, err)
	}
}

// The log tells where an answer broke, not only how it begins and ends.
func TestTheLogTellsWhereAnAnswerBroke(t *testing.T) {
	text := "好的：{\"summary\":\"一条狗\",\"shots\":[{\"scene\":\"广场\" \"action\":\"跳舞\"}]}"
	if got := brokenAt(text); !strings.Contains(got, "\"广场\" \"action\"") {
		t.Error(got)
	}
	if got := brokenAt(`{"summary":"一条狗"}`); got != "" {
		t.Error(got)
	}
}
