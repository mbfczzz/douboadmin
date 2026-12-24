package vision

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

const seenVideo = "```json\n" + `{"people":[{"name":"女主","look":"长发，米色风衣"}],
"shots":[{"start":0,"end":"6.5秒","what":"女主跑过雨夜的街道","speech":""},{"start":6.5,"end":15,"what":"女主停在咖啡馆门口","speech":"女主：我到了"}],
"end":{"state":"女主站在画面右侧，手握门把，侧脸朝左","scene":"雨夜街边，暖黄灯光","camera":"中景平视","open":"正要推门"},
"join":{"at":13.2,"clear":false,"why":"最后一秒镜头甩动模糊"},"sound":"雨声、脚步声","caption":{"top":80,"foot":"87%"},"issues":["第4秒：手指变形"]}` + "\n```"

func TestAReadingTellsTheWholeVideoAndWhereToGoOn(t *testing.T) {
	r, err := parseReading(seenVideo, 15)
	if err != nil || len(r.Shots) != 2 || r.Shots[0].End != 6.5 || r.Join.At != 13.2 || r.Join.Clear || !r.Captioned() || r.Caption.Foot != 87 {
		t.Fatalf("%+v %v", r, err)
	}
	text := r.Text()
	for _, want := range []string{"女主（长发，米色风衣）", "6.5–15秒 女主停在咖啡馆门口（女主：我到了）", "烧录的字幕", "手指变形", "手握门把", "还没完成：正要推门"} {
		if !strings.Contains(text, want) {
			t.Error("missing", want, "in", text)
		}
	}
	var kept Reading // as it is kept and read again
	data, _ := json.Marshal(r)
	if json.Unmarshal(data, &kept) != nil || kept.Join != r.Join || kept.Text() != text {
		t.Error(string(data))
	}
}

func TestAReadingKeepsToWhatCanBe(t *testing.T) {
	for body, want := range map[string]JoinPoint{
		`{"at":15,"clear":true}`:              {Clear: true},
		`{"at":14.8,"clear":false,"why":"x"}`: {Clear: true}, // its end, told as a number
		`{"at":0,"clear":false}`:              {},
		`{"at":99,"clear":false}`:             {Clear: true},
	} {
		r, err := parseReading(`{"shots":[{"start":0,"end":15,"what":"走路"}],"join":`+body+`,"caption":{"top":90,"foot":20}}`, 15)
		if err != nil || r.Join != want || r.Captioned() {
			t.Errorf("%s: %+v %v", body, r, err)
		}
	}
	for told, want := range map[string]Strip{
		`{"top":78,"foot":86}`:     {78, 86},
		`{"top":780,"foot":860}`:   {78, 86}, // in thousandths
		`{"top":0.78,"foot":0.86}`: {78, 86}, // as a share
		`{"top":0,"foot":0}`:       {},
		`{"top":0,"foot":1}`:       {},
		`{"top":10,"foot":860}`:    {},
		`{"top":780,"foot":8600}`:  {},
	} {
		r, err := parseReading(`{"shots":[{"start":"00:01.5","end":"01:02","what":"走路"}],"caption":`+told+`}`, 90)
		if err != nil || math.Abs(float64(r.Caption.Top-want.Top)+float64(r.Caption.Foot-want.Foot)) > 1e-6 || r.Shots[0].Start != 1.5 || r.Shots[0].End != 62 {
			t.Errorf("%s: %+v %v", told, r, err)
		}
	}
	for _, bad := range []string{"看不清", `{"shots":[]}`, `{"shots":[{"start":1}]}`} {
		if _, err := parseReading(bad, 15); err == nil {
			t.Error("accepted", bad)
		}
	}
}
