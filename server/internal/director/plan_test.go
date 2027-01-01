package director

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func storyPlan() Plan {
	return Plan{Kind: "video", Title: "旧钥匙", Duration: 15, Ratio: "9:16", Resolution: "720p", Asks: []string{"15 秒"},
		Cast:  []Role{{Name: "母亲", Files: []string{"图片1"}}, {Name: "儿子", Files: []string{"图片2"}}},
		Light: "窗光从左侧落下。", Color: "母亲的灰毛衣压住暖色。",
		Shots: []Shot{
			{Seconds: 5, Picture: "母亲把钥匙放在桌上。", Camera: "固定机位", Lines: []Line{{Who: "母亲", Text: "就留下这把钥匙。"}}},
			{Seconds: 6, Picture: "儿子拿起钥匙。", Camera: "跟着手推近，停在钥匙上", Lines: []Line{{Who: "儿子", Text: "开的是哪扇门？"}}},
			{Seconds: 4, Picture: "门缝里透出光。", Camera: "固定机位"},
		}}
}

func storyFacts(said ...string) Facts {
	return Facts{Said: said, Files: map[string]File{"图片1": {Kind: "image"}, "图片2": {Kind: "image"}, "图片3": {Kind: "image"}, "视频1": {Kind: "video", Seconds: 10, Frame: 16.0 / 9}},
		Ways:   map[string][]string{"视频1": {"recast", "ref", "edit"}},
		Makers: []Maker{{Name: "短", Seconds: []int{5, 10, 15}, Sizes: []string{"720p"}, Ratios: []string{"9:16", "16:9"}, Takes: []string{"image", "video"}, Longest: 15}, {Name: "长", Seconds: []int{30, 60}, Sizes: []string{"720p", "1080p"}, Takes: []string{"image"}}}}
}

func edit(t *testing.T, arguments string) Edit {
	t.Helper()
	var c Changed
	if missed, err := Read(EditPlan, arguments, &c); err != nil || len(missed) > 0 {
		t.Fatal(missed, err)
	}
	return c.Edit
}

// What an edit does not name stays as it was: that is what "只改这一处" means.
func TestAnEditChangesOnlyWhatItNames(t *testing.T) {
	was := storyPlan()
	got, problems := edit(t, `{"shots":[{"no":2,"lines":[{"who":"儿子","text":"这是哪扇门的？"}]}],"reply":"好"}`).Apply(was)
	if len(problems) > 0 || got.Shots[1].Lines[0].Text != "这是哪扇门的？" {
		t.Fatal(got, problems)
	}
	got.Shots[1].Lines = was.Shots[1].Lines
	if !reflect.DeepEqual(got, was) {
		t.Fatalf("something else changed:\n%+v\n%+v", got, was)
	}
	if !reflect.DeepEqual(was, storyPlan()) {
		t.Fatal("the plan at hand was written to")
	}
}

// A length for all lets go of the times that the user set before; those of one
// shot hold while another's words change.
func TestTimesThatWereAskedForHold(t *testing.T) {
	p := storyPlan()
	p.FixedTimes = true
	got, _ := edit(t, `{"set":{"duration":30}}`).Apply(p)
	if got = got.Timed(p); got.FixedTimes || lasts(got.Shots) != 30 {
		t.Fatal(got.FixedTimes, seconds(got.Shots))
	}
	was, _ := edit(t, `{"shots":[{"no":1,"seconds":7}],"set":{"duration":15}}`).Apply(storyPlan())
	was = was.Timed(storyPlan())
	got, _ = edit(t, `{"shots":[{"no":3,"lines":[{"who":"旁白","text":"门后面是他小时候住过的院子，树还在。"}]}]}`).Apply(was)
	if got = got.Timed(was); got.Shots[0].Seconds != 7 || lasts(got.Shots) != 15 || got.Shots[2].Seconds < 4 {
		t.Fatal(seconds(was.Shots), seconds(got.Shots))
	}
	var kept Plan // as the next turn has it
	if err := json.Unmarshal(raw(was), &kept); err != nil {
		t.Fatal(err)
	}
	longer, _ := edit(t, `{"set":{"duration":30}}`).Apply(kept) // what was to linger still does
	if longer = longer.Timed(was); longer.Shots[0].Seconds != 14 || !longer.Shots[0].Kept || lasts(longer.Shots) != 30 {
		t.Fatal(seconds(longer.Shots))
	}
	was.Shots[1].Seconds, was.Shots[2].Seconds = 2.5, 5.5 // times that are not as they would be fitted
	got, _ = edit(t, `{"set":{"title":"钥匙"}}`).Apply(was)
	if got = got.Timed(was); got.Shots[1].Seconds != 2.5 {
		t.Fatal("a title moved a cut", seconds(got.Shots))
	}
}

// "一个镜头从头走到尾": shots that fill the film by themselves are all that it
// has; one that is only changed leaves the others.
func TestShotsThatFillTheFilmAreAllOfIt(t *testing.T) {
	// A second shot as long as the film was is no list of its own.
	for _, arguments := range []string{`{"shots":[{"no":2,"seconds":15,"picture":"儿子拿起钥匙。"}]}`, `{"set":{"shots":[{"no":1,"seconds":7,"picture":"母亲把钥匙放在桌上。"},{"no":3,"seconds":8,"picture":"门缝里透出光。"}]}}`, `{"shots":[{"no":1,"seconds":15,"picture":"母亲把钥匙放在桌上。"}]}`} {
		if got, _ := edit(t, arguments).Apply(storyPlan()); len(got.Shots) != 3 {
			t.Error(arguments, len(got.Shots))
		}
	}
	whole := `{"no":1,"seconds":15,"picture":"她从门口一直走到窗边，镜头不切。"}`
	for arguments, want := range map[string]int{
		`{"set":{"shots":[` + whole + `]}}`:                                             1,
		`{"set":{"shots":[` + whole + `],"duration":15}}`:                               1,
		`{"shots":[` + whole + `]}`:                                                     1,
		`{"set":{"shots":[{"no":1,"seconds":5,"picture":"母亲把钥匙推过来。"}]}}`:                3,
		`{"set":{"shots":[{"no":2,"picture":"钥匙掉在地上。"}]}}`:                              3,
		`{"set":{"shots":[{"seconds":7,"picture":"雨。"},{"seconds":8,"picture":"门。"}]}}`: 2,
	} {
		if got, problems := edit(t, arguments).Apply(storyPlan()); len(got.Shots) != want || len(problems) > 0 || got.Duration != 15 {
			t.Error(arguments, len(got.Shots), got.Duration, problems)
		}
	}
	again := edit(t, `{"set":{"shots":[`+whole+`]}}`).Then(edit(t, `{"set":{"shots":[`+whole+`]}}`))
	if got, _ := again.Apply(storyPlan()); len(got.Shots) != 1 || got.Duration != 15 {
		t.Error("said twice", len(got.Shots), got.Duration)
	}
	// A picture that becomes a film has none to change: these are its shots.
	still := Plan{Kind: "image", Picture: "三杯奶茶。", Ratio: "9:16", Resolution: "2K"}
	got, problems := edit(t, `{"set":{"kind":"video","duration":10},"shots":[{"no":1,"seconds":4,"picture":"杯子入画。"},{"no":2,"seconds":6,"picture":"杯子转一圈。","camera":"固定机位"}]}`).Apply(still)
	if got = got.Tidy(); len(problems) > 0 || len(got.Shots) != 2 || got.Shots[1].Picture != "杯子转一圈。" || got.Resolution != "720p" || got.Duration != 10 {
		t.Error(got, problems)
	}
}

// What is put right in a later answer takes the place of what was said first,
// and leaves the rest of it.
func TestALaterEditPutsAnEarlierOneRight(t *testing.T) {
	first := edit(t, `{"set":{"ratio":"16:9"},"shots":[{"no":1,"picture":"雨。"},{"no":2,"do":"remove"},{"no":3,"do":"insert_after","picture":"空走廊。"}]}`)
	got, problems := first.Then(edit(t, `{"shots":[{"no":1,"camera":"推近"},{"no":2,"picture":"钥匙。"},{"no":3,"do":"insert_after","picture":"长走廊。"}]}`)).Apply(storyPlan())
	pictures := []string{}
	for _, s := range got.Shots {
		pictures = append(pictures, s.Picture)
	}
	if strings.Join(pictures, "|") != "雨。|钥匙。|门缝里透出光。|长走廊。" || got.Shots[0].Camera != "推近" || got.Ratio != "16:9" || len(problems) > 0 {
		t.Fatal(pictures, got.Ratio, problems)
	}
}

func TestPeopleAreCalledByTheirNames(t *testing.T) {
	for who, want := range map[string]string{
		"视频1里的中年男士": "中年男士", "视频1中年男士": "中年男士", "视频1中的中国女孩": "中国女孩", "视频1里中学生": "中学生", "视频里的女生": "女生", "画面中口播的女生": "口播的女生", "原片里的男主": "男主",
		"长发女主播": "长发女主播", "视频博主": "视频博主", "@视频1里穿红背心的男教练": "穿红背心的男教练", "内向男孩": "内向男孩", "视频1": "视频1", "视频1长发女主播": "长发女主播",
	} {
		if got := calledIn(who); got != want {
			t.Errorf("%s: %s", who, got)
		}
	}
}

func TestShotsAreNamedByTheNumbersTheModelSaw(t *testing.T) {
	got, problems := edit(t, `{"shots":[{"no":1,"do":"remove"},{"no":2,"do":"insert_after","seconds":2,"picture":"空走廊。"},{"no":3,"seconds":5},{"no":0,"do":"insert_after","picture":"雨声。"}]}`).Apply(storyPlan())
	pictures := []string{}
	for _, s := range got.Shots {
		pictures = append(pictures, s.Picture)
	}
	if want := "雨声。|儿子拿起钥匙。|空走廊。|门缝里透出光。"; len(problems) > 0 || strings.Join(pictures, "|") != want || got.Shots[1].Kept || !got.Shots[2].Kept || !got.Shots[3].Kept {
		t.Fatal(pictures, problems)
	}
	if _, problems = edit(t, `{"shots":[{"no":7,"picture":"…"},{"no":1,"do":"twist"}],"set":{"colour":"红"}}`).Apply(storyPlan()); len(problems) != 3 {
		t.Fatal(problems)
	}
}

// "第三镜再长2秒": the film gets longer by that, unless its length is said too.
func TestALongerShotMakesALongerFilm(t *testing.T) {
	for arguments, want := range map[string]int{
		`{"shots":[{"no":3,"seconds":6}]}`:                                    17,
		`{"shots":[{"no":3,"seconds":6}],"set":{"duration":15}}`:              15,
		`{"shots":[{"no":3,"do":"remove"}]}`:                                  11,
		`{"shots":[{"no":1,"picture":"母亲把钥匙推过来。"}]}`:                          15,
		`{"shots":[{"no":3,"do":"insert_after","seconds":3,"picture":"雨。"}]}`: 18,
	} {
		if got, problems := edit(t, arguments).Apply(storyPlan()); got.Duration != want || len(problems) > 0 {
			t.Error(arguments, got.Duration, problems)
		}
	}
}

// Shots beside a change of an original can be taken back as the model is told
// to, and seconds that nobody asked for: the film is no shorter for it.
func TestWhatIsTakenBackIsGone(t *testing.T) {
	swap := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}}, Shots: []Shot{{Seconds: 5, Picture: "她坐在桌前介绍口红。"}}}
	for _, arguments := range []string{`{"set":{"shots":null}}`, `{"shots":null}`, `{"shots":[]}`, `{"set":{"shots":[]}}`} {
		if got, problems := edit(t, arguments).Apply(swap); len(got.Shots)+len(problems) > 0 {
			t.Error(arguments, got.Shots, problems)
		}
		if got, _ := edit(t, arguments).Apply(storyPlan()); len(got.Shots) != 3 {
			t.Error(arguments, "took the shots of a film")
		}
	}
	first := edit(t, `{"shots":[{"no":2,"seconds":3,"lines":[{"who":"儿子","text":"开的是哪扇门？是小时候住过的那个院子，还是后来搬去的楼房？"}]}]}`)
	for _, back := range []string{`{"shots":[{"no":2,"seconds":0}]}`, `{"shots":[{"no":2,"seconds":0,"lines":[{"who":"儿子","text":"开的是哪扇门？是小时候住过的那个院子，还是后来搬去的楼房？"}]}]}`} {
		got, _ := first.Then(edit(t, back)).Apply(storyPlan())
		if got = got.Tidy().Timed(storyPlan()); got.Duration != 15 || got.Shots[1].Seconds < 6 || lasts(got.Shots) != 15 {
			t.Error(back, got.Duration, seconds(got.Shots))
		}
	}
	got, problems := edit(t, `{"set":{"kind":"image","picture":"梅花树下的头像。"},"shots":[{"no":1,"do":"remove"},{"no":2,"do":"remove"},{"no":3,"do":"remove"}]}`).Apply(storyPlan())
	if len(problems) > 0 || got.Tidy().Kind != "image" {
		t.Error(problems)
	}
}

// The card keeps the plan, and reading it back gives the same one.
func TestTheCardKeepsThePlan(t *testing.T) {
	p := storyPlan()
	card, notes, err := storyFacts().Card(p)
	if err != nil || len(notes) > 0 {
		t.Fatal(err, notes)
	}
	var back struct{ Draft Plan }
	if err = json.Unmarshal([]byte(card), &back); err != nil || !reflect.DeepEqual(back.Draft, p) {
		t.Fatalf("%v\n%+v", err, back.Draft)
	}
	if shown := p.Shown(); !strings.Contains(shown, `"no":2,"seconds":6`) || strings.Count(shown, `"shots"`) != 1 || !strings.Contains(shown, `"lines":[{"nth":2,"who":"儿子"`) || strings.Count(shown, `"lines"`) != 2 {
		t.Fatal(shown)
	}
}

func TestFilesAreMarkedWhereTheyAreNamed(t *testing.T) {
	for text, want := range map[string]string{"换成图片1的口红": "换成@图片1的口红", "换成 @图 2 里的人，图3 是背景": "换成 @图片2 里的人，@图片3 是背景", "做图片2张": "做图片2张", "没有编号": "没有编号", "@视频1": "@视频1"} {
		if got := tagged(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestLabelsAndSizesAreReadAsModelsWriteThem(t *testing.T) {
	if got := strings.Join(names([]string{"图片1、2、3", "图5-7", "视频1 和 2", "@图片 9"}), " "); got != "图片1 图片2 图片3 图片5 图片6 图片7 视频1 视频2 图片9" {
		t.Error(got)
	}
	if got := strings.Join(sentAlong("参考@图 1 和图片2，图片3张，视频1的人物，@图片4 张开双臂"), " "); got != "图片1 图片2 视频1 图片4" {
		t.Error("the app sends others:", got)
	}
	for in, want := range map[string]string{"16:9 横屏": "16:9", "竖屏": "9:16", "9：16": "9:16", "2.35:1": "2.35:1", "": ""} {
		if got := ratioOf(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	for in, want := range map[string]string{"1080p 高清": "1080p", "4K UHD": "4K", "720": "720p", "": "720p", "高清": "高清"} {
		if got := resolutionOf(in, "video"); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	p := Plan{Kind: "视频", Title: "《夜里的便利店和一把一直没有还的红伞》", Ratio: "竖屏", Resolution: "1080P", Cast: []Role{{Name: "店员", Files: []string{"@图 1、图片２", "@视频1"}}},
		Original: &Original{Video: "@视频 1", Use: "change", Swaps: []Swap{{Who: "视频1里的长发女主播", To: "@图片3"}}}, Shots: []Shot{{Lines: []Line{{Text: "“回来啦”"}, {Text: " "}}}}}.Tidy()
	if !reflect.DeepEqual(p.Cast[0].Files, []string{"图片1", "图片2", "视频1"}) || p.Original.Video != "视频1" || p.Original.Swaps[0].To != "图片3" || p.Original.Swaps[0].Who != "长发女主播" {
		t.Fatalf("%+v %+v", p.Cast, p.Original)
	}
	p2 := Plan{Cast: []Role{{Name: "男主"}, {Name: "女主"}}, Shots: []Shot{{Lines: []Line{{Who: "男主", Text: "男主：那我坐一会儿。女主：你随意。男主：时间：三点。"}, {Who: "女主", Text: "价格：十块。", How: "笑"}}}}}.Tidy()
	if want := []Line{{Who: "男主", Text: "那我坐一会儿。"}, {Who: "女主", Text: "你随意。"}, {Who: "男主", Text: "时间：三点。"}, {Who: "女主", Text: "价格：十块。", How: "笑"}}; !reflect.DeepEqual(p2.Shots[0].Lines, want) {
		t.Fatalf("%+v", p2.Shots[0].Lines)
	}
	if p.Kind != "video" || p.Resolution != "1080p" || len([]rune(p.Title)) != 16 || len(p.Shots[0].Lines) != 1 || p.Shots[0].Lines[0].Text != "回来啦" {
		t.Fatalf("%+v", p)
	}
	still := Plan{Kind: "image", Resolution: "4k", Duration: 10, Camera: "推近", Shots: []Shot{{}}}.Tidy()
	if still.Resolution != "4K" || still.Duration != 0 || still.Shots != nil || still.Camera != "" {
		t.Fatalf("a picture has no time: %+v", still)
	}
}
