package core

import (
	"strings"
	"testing"
	"time"
)

// wholeFilm: every part of the outline is made.
func wholeFilm() AgentMemory {
	m := filmMemory()
	for part := 2; part <= len(m.Film.Parts); part++ {
		m.take(part, "video"+string(rune('0'+part)), FilmStart{})
	}
	return m
}

func TestTheNextEpisodeIsNoSecondPart(t *testing.T) {
	whole, half := wholeFilm(), filmMemory()
	for q, want := range map[string]int{"拍第二集": 7, "接着拍第2集": 7, "第二集：林晚去找父亲": 7, "第二集拍晚上的戏，不要旁白": 7, "拍第三集": 7,
		"第二集": 7, "好的，第二集吧": 7, "第二集女主去找父亲": 7, "第二集讲父亲的过去": 7,
		"重拍第二集": 2, "第二集改成晚上": 2, "第二集拍得不好，重拍": 2, "第二段重拍": 2, "拍第7段": 7, "再来一集": 7,
		"第二集太短了": 2, "第二集不够精彩": 2, "第二集结尾有点突然": 2, "第二集拍得不错": 2, "第二集女主太丑了": 2} {
		if got := whole.NextPart(q); got != want {
			t.Errorf("%s: part %d, want %d", q, got, want)
		}
	}
	if got := half.NextPart("拍第二集"); got != 2 {
		t.Error("its parts are called so while there are some to make:", got)
	}
	step := &FilmStep{Part: 7, Before: FilmMade, Frame: "图片2", Seen: true, From: "video6", Lengths: []int{30}}
	note := whole.filmNote(step, filmInput("拍第二集", step), nil)
	if !strings.Contains(note, "大纲里的 6 段都生成好了。用户说的第2集是后面的新剧情，从第 7 段写起") || strings.Contains(note, "祝贺一句") {
		t.Error(note)
	}
	if note = whole.filmNote(step, filmInput("接着拍", step), nil); !strings.Contains(note, "往下续写第 7 段") {
		t.Error(note)
	}
	// Whichever way the outline is written, the 集 is in it from then on.
	fields := map[string]any{"kind": "video", "title": "父亲", "duration": 30, "part": 2, "prompt": "林晚推开父亲家的门。"}
	fields["film"] = map[string]any{"title": "雨夜来电2", "cast": []any{map[string]any{"name": "林晚"}, map[string]any{"name": "父亲", "look": "白发"}},
		"parts": []any{map[string]any{"title": "父亲", "seconds": 30, "story": "推门"}, map[string]any{"title": "对质", "seconds": 30, "story": "争吵"}}}
	reply, in := filmReply(fields), filmInput("拍第二集", step)
	if part := whole.PlannedPart(reply, in); part != 7 {
		t.Fatal(part)
	}
	bound := whole.BindFilm(reply, in, filmHave)
	film, part, _ := planFilm(bound)
	if part != 7 || len(film.Parts) != 8 || film.Parts[0].Story != "雨夜的故事" || film.Parts[6].Title != "第2集 父亲" || film.Parts[7].Title != "第2集 对质" || len(film.Cast) != 3 {
		t.Fatalf("%d %+v", part, film)
	}
	whole.observeFilm(whole.FilmState, MemoryWork{}, Job{ID: "c", Status: "succeeded", CreatedAt: time.Now(), Input: in, Result: bound})
	if whole.Video(6) != "video6" || len(whole.Film.Parts) != 8 {
		t.Fatalf("%+v", whole.FilmState)
	}
	whole.take(7, "video7", FilmStart{})
	for q, want := range map[string]int{"拍第二集": 8, "接着拍": 8, "第二集的结尾改成和解": 8, "拍第三集": 9} {
		if got := whole.NextPart(q); got != want {
			t.Errorf("then %s: part %d, want %d", q, got, want)
		}
	}
}

// Another drama in the same project starts from nothing, whoever plays in it.
func TestASecondDramaIsNotTheFirst(t *testing.T) {
	for _, name := range []string{"女主", "林晚", "陈小雨"} {
		m := wholeFilm()
		m.Film.Cast[1].Name, m.Portraits = "女主", map[string]string{"林晚": "drawn1", "女主": "drawn2"}
		began := time.Now()
		step := &FilmStep{Part: 1, Lengths: []int{30}, Portraits: map[string]string{"林晚": "图片1", "女主": "图片3"}}
		in := filmInput("再做一个60秒的短剧，讲外卖员救人", step)
		reply := filmReply(map[string]any{"kind": "video", "title": "路口", "duration": 30, "part": 1, "prompt": name + "骑车冲过路口。", "film": map[string]any{"title": "外卖英雄",
			"cast": []any{map[string]any{"name": name, "look": "马尾，黄色外套"}}, "parts": []any{map[string]any{"title": "路口", "seconds": 30, "story": "冲过路口"}, map[string]any{"title": "救人", "seconds": 30, "story": "救人"}}}})
		if part := m.PlannedPart(reply, filmInput(in.Prompt, &FilmStep{Part: 7, Before: FilmMade, Lengths: []int{30}})); part != 1 {
			t.Fatal(name, part)
		}
		bound := m.BindFilm(reply, in, filmHave)
		film, _, _ := planFilm(bound)
		if len(film.Parts) != 2 || len(film.Cast) != 1 || (film.Cast[0].Image != "") != (name == "林晚") {
			t.Fatalf("%s: %+v", name, film)
		}
		m.observeFilm(m.FilmState, MemoryWork{}, Job{ID: "c", Status: "succeeded", CreatedAt: began, Input: in, Result: bound})
		if m.made() != 0 || m.NextPart("接着拍") != 1 || (m.Portraits["林晚"] != "") != (name == "林晚") || m.Portraits["女主"] != "" {
			t.Fatalf("%s: %+v", name, m.FilmState)
		}
		// A part of the first one is none of this one's.
		older, newer := Job{ID: "a", CreatedAt: began.Add(-time.Hour), Input: JobInput{Kind: "video", Part: 1}}, Job{ID: "b", CreatedAt: began.Add(time.Hour), Input: JobInput{Kind: "video", Part: 1}}
		if m.Place(&ReelVideo{}, older) != 0 || m.Place(&ReelVideo{}, newer) != 1 {
			t.Error(name, "the first drama's parts are taken for this one's")
		}
	}
	// The same drama rewritten under another name stays the same one.
	m := filmMemory()
	again := &Film{Title: "雨夜追凶", Cast: []FilmRole{{Name: "林晚"}}, Parts: []FilmPart{{Title: "雨夜", Story: "不变"}, {Title: "地铁", Story: "在地铁里追"}}}
	if again.another(m.Film) {
		t.Error("rewritten")
	}
}

// Several parts may be named in one message: the one something is to be done
// to is meant, not one held up as an example or said to be fine as it is.
func TestThePartMeantAmongThoseNamed(t *testing.T) {
	m := filmMemory() // six parts in the outline
	m.take(2, "video2", FilmStart{})
	m.take(3, "video3", FilmStart{})
	for q, want := range map[string]int{
		"不要像第2段那样黑，接着拍":          4,
		"第2段和第3段都不错，继续":          4,
		"像第1段那样的节奏，接着拍下一段":       4,
		"第2段重拍一下，第3段不用动":         2,
		"第2段的结尾和第3段的开头接不上，重拍第2段": 2,
		"参考第3段的风格，重拍第1段":         1,
		"按第2段的色调重拍第3段":           3,
		"把第2段和第3段重拍":             2, // the first of them first
		"接着拍第2段":                 2,
		"第3段重拍":                  3,
		"第2段换成赛博朋克风格":            2,
		"第2段拍得不错":                2, // spoken of, nothing more
		"像第2段那样":                 2,
	} {
		if got := m.NextPart(q); got != want {
			t.Errorf("%s: part %d, want %d", q, got, want)
		}
	}
}

// A new title alone starts no new drama: an outline that says nothing of its
// people has not changed them, and a part left 不变 is the part there was.
func TestARetitledOutlineIsTheSameDrama(t *testing.T) {
	m := filmMemory()
	old := m.Film
	outline := func(title string, cast []FilmRole, stories ...string) *Film {
		f := &Film{Title: title, Cast: cast}
		for i, story := range stories {
			f.Parts = append(f.Parts, FilmPart{Title: "第" + string(rune('1'+i)) + "段", Seconds: 30, Story: story})
		}
		return f
	}
	other := []FilmRole{{Name: "小周", Look: "寸头，白衬衫"}}
	for name, c := range map[string]struct {
		film *Film
		want bool
	}{
		"retitled, its people unsaid, the first part left":    {outline("归途", nil, "不变", "她冲进雨里"), false},
		"retitled, its lead renamed too, the first part left": {outline("归途", other, "（同上）", "她冲进雨里"), false},
		"retitled, its people unsaid, a part word for word":   {outline("归途", nil, old.Parts[0].Story, "新的一段"), false},
		"another title, other people, nothing of it":          {outline("咖啡馆", other, "小周推开咖啡馆的门", "他看见了她"), true},
		"another title, people unsaid, nothing of it":         {outline("咖啡馆", nil, "小周推开咖啡馆的门"), true},
		"the same title": {outline(old.Title, other, "小周推开咖啡馆的门"), false},
	} {
		if got := c.film.another(old); got != c.want {
			t.Errorf("%s: another %v, want %v", name, got, c.want)
		}
	}
}
