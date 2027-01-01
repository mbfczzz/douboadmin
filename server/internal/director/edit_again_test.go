package director

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// drawn are the pictures of a plan in order, with what is said in each.
func drawn(p Plan) string {
	out := []string{p.Title}
	for _, s := range p.Shots {
		one := s.Picture
		for _, l := range s.Lines {
			one += "“" + l.Text + "”"
		}
		out = append(out, one)
	}
	return strings.Join(out, "|")
}

// Any changes to any film, handed over with a slip and put right in part or as
// a whole, come to the same as the changes without the slip.
func TestASlipPutRightIsAsIfItHadNotBeen(t *testing.T) {
	r, n := rand.New(rand.NewPCG(11, 4)), 0
	things := strings.Fields("风筝 白鹭 草坡 线轴 江面 木桥 孩子 渔船 芦苇 夕阳 石阶 雨伞 炊烟 水牛 稻田")
	picture := func() *string {
		n++
		s := fmt.Sprintf("%s在%s旁边，第%d次%s。", things[r.IntN(15)], things[r.IntN(15)], n, strings.Repeat(things[r.IntN(15)], 2))
		return &s
	}
	for range 4000 {
		p := Plan{Kind: "video", Title: "旧", Duration: 15}
		for range 2 + r.IntN(5) {
			p.Shots = append(p.Shots, Shot{Seconds: 3, Picture: *picture()})
		}
		var meant, slipped, right Edit
		meant.Set, slipped.Set = map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if r.IntN(2) == 0 {
			meant.Set["title"], slipped.Set["title"] = raw("新"), raw("新")
		}
		used := map[int]bool{}
		for range 1 + r.IntN(4) {
			one := ShotEdit{No: 1 + r.IntN(len(p.Shots)), Picture: picture()}
			switch kind := r.IntN(3); {
			case kind == 0:
				one.Do, one.Lines = "insert_after", &[]Line{{Who: "孩子", Text: *picture()}}
				one.No = r.IntN(len(p.Shots) + 1)
			case used[one.No]:
				continue
			case kind == 1:
				one.Do, one.Picture = "remove", nil
			}
			if one.Do != "insert_after" {
				used[one.No] = true
			}
			bad := one
			if r.IntN(2) == 0 {
				switch {
				case one.Do == "insert_after" && r.IntN(2) == 0:
					bad.Picture = nil
				case one.Do == "insert_after":
					bad.Lines = &[]Line{{Who: "孩子", Text: strings.Replace((*one.Lines)[0].Text, "旁边", "边上", 1)}}
				case one.Do == "remove":
					bad.Do = "delete_it"
				default:
					bad.No = 40 + one.No
				}
				right.Shots = append(right.Shots, one)
			}
			meant.Shots, slipped.Shots = append(meant.Shots, one), append(slipped.Shots, bad)
		}
		want, problems := meant.Apply(p)
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		for name, then := range map[string]Edit{"in part": right, "as a whole": meant} {
			if got, problems := slipped.Fits(p).Then(then).Apply(p); drawn(got) != drawn(want) || len(problems) > 0 {
				// Two put in behind one shot may change places; nothing may be lost.
				a, b := strings.Split(drawn(got), "|"), strings.Split(drawn(want), "|")
				if slices.Sort(a); len(problems) > 0 || !slices.Equal(a, slices.Sorted(slices.Values(b))) {
					t.Fatalf("%s: %v\n%s\n%s\nfirst %s\nthen %s", name, problems, drawn(got), drawn(want), raw(slipped), raw(then))
				}
			}
		}
	}
}

// What an original has is changed by each of several calls, and put right by a
// later one; taken for something else, it keeps only which video it is.
func TestPartsOfAnOriginalComeTogether(t *testing.T) {
	was := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "女主播", To: "图片1"}}}}
	apply := func(e Edit) Original {
		p, problems := e.Apply(was)
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		return *p.Original
	}
	sea := edit(t, `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"女主播","to":"图片1"}],"changes":["背景换成海边"]}}}`)
	man := edit(t, `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"女主播","to":"图片1"},{"who":"男嘉宾","to":"图片2"}]}}}`)
	for _, e := range []Edit{sea.And(man), man.And(sea)} {
		if o := apply(e); len(o.Swaps) != 2 || len(o.Changes) != 1 {
			t.Errorf("%+v", o)
		}
	}
	if o := apply(sea.Then(edit(t, `{"set":{"original":{"changes":["背景换成海边日落"]}}}`))); len(o.Swaps) != 1 || len(o.Changes) != 1 || o.Changes[0] != "背景换成海边日落" {
		t.Errorf("%+v", o)
	}
	if o := apply(edit(t, `{"set":{"original":{"use":"reference","for":"光线"}}}`)); o.Video != "视频1" || len(o.Swaps) != 0 || o.For != "光线" {
		t.Errorf("%+v", o)
	}
}

// A work that becomes one of another kind leaves behind what that has no use for.
func TestAnotherKindOfWorkStartsClean(t *testing.T) {
	film := storyPlan()
	film.Captions, film.FixedTotal = "none", true
	film.Cast = append(film.Cast, Role{Name: "口播", Files: []string{"音频1"}})
	film.Original = &Original{Video: "视频1", Use: "reference"}
	p, problems := edit(t, `{"set":{"kind":"image","picture":"母亲站在门口。"}}`).Apply(film)
	if p = p.Tidy(); len(problems) > 0 || p.Original != nil || len(p.Cast) != 2 || p.Resolution != "2K" || p.FixedTotal {
		t.Fatalf("%v %+v", problems, p)
	}
	film.Original = nil
	p, _ = edit(t, `{"set":{"original":{"video":"视频1","use":"change","swaps":[{"who":"女生","to":"图片1"}]}}}`).Apply(film)
	if p = p.Tidy(); p.Captions != "" || p.FixedTotal || p.Cast != nil || p.Duration != 0 {
		t.Fatalf("%+v", p)
	}
	still := Plan{Kind: "image", Picture: "画面上方大字「第二杯半价」。", Ratio: "9:16", Resolution: "2K"}
	if _, problems = edit(t, `{"set":{"duration":30}}`).Apply(still); len(problems) != 1 || !strings.Contains(problems[0].Text, "这份方案是一张图片，没有 duration") {
		t.Fatal(problems)
	}
	p, _ = edit(t, `{"set":{"kind":"video","duration":10,"captions":"none"},"shots":[{"no":1,"seconds":10,"picture":"杯子转一圈。"}]}`).Apply(still)
	if p = p.Tidy(); p.Picture != "" || p.laid() != "" || len(p.Shots) != 1 {
		t.Fatalf("%+v", p)
	}
}

// Whatever an edit sets, in a film, a changed video or a picture, every field
// that it does not name is the same afterwards.
func TestNoOtherFieldEverChanges(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 21))
	film := storyPlan()
	film.FixedTotal, film.Captions, film.Scene, film.Style, film.Camera, film.Sound, film.Rules, film.Work = true, "only", "旧公寓", "实拍", "手持", "雨声", []string{"不露脸"}, 3
	film.Shots[1].Kept = true
	changed := Plan{Asks: []string{"换人"}, Kind: "video", Title: "换人", Duration: 15, FixedTotal: true, Ratio: "9:16", Resolution: "1080p", Captions: "none", Work: 4,
		Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "女主播", To: "图片1", Keep: []string{"hair"}, Wears: "红裙子"}}, Changes: []string{"背景换成海边"}, Stays: []string{"招牌"}, Mute: true, Way: "ref"}}
	still := Plan{Asks: []string{"海报"}, Kind: "image", Title: "海报", Ratio: "3:4", Resolution: "4K", Picture: "一碗面。", Cast: film.Cast, Rules: []string{"只写这几个字"}, Light: "窗光", Work: 5}
	values := map[string]any{"asks": []string{"新的"}, "title": "新题", "ratio": "16:9", "resolution": "1080p", "rules": []string{"新规矩"}, "captions": "speech", "scene": "海边", "style": "胶片", "light": "逆光", "color": "冷蓝", "camera": "固定", "sound": "海浪",
		"fixed_total": false, "duration": 15, "cast": []Role{{Name: "新人"}}}
	names := slices.Sorted(maps.Keys(values))
	for range 3000 {
		was := []Plan{film, changed, still}[r.IntN(3)]
		e := Edit{Set: map[string]json.RawMessage{}}
		for range 1 + r.IntN(3) {
			name := names[r.IntN(len(names))]
			if was.Kind == "image" && slices.Contains([]string{"duration", "fixed_total", "camera", "sound"}, name) {
				continue
			}
			e.Set[name] = raw(values[name])
		}
		got, problems := e.Apply(was)
		var before, after map[string]json.RawMessage
		_ = json.Unmarshal(raw(was), &before)
		_ = json.Unmarshal(raw(got), &after)
		for name := range before {
			if e.Set[name] == nil && string(before[name]) != string(after[name]) {
				t.Fatalf("%s: %s became %s by %s", name, before[name], after[name], raw(e))
			}
		}
		if len(problems) > 0 {
			t.Fatal(problems)
		}
	}
}
