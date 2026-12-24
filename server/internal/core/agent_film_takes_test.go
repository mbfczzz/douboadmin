package core

import "testing"

// A part cut to end earlier is gone on from there, however often it was
// worked over before and after that.
func TestAPartEndsWhereItsVersionsWereCut(t *testing.T) {
	work := func(video string, seconds float64, change func(*PostEdit)) JobInput {
		p := PostEdit{Clips: []PostClip{{To: seconds}}}
		if change != nil {
			change(&p)
		}
		return postInput(p, "asset:"+video)
	}
	for name, tc := range map[string]struct {
		done  []JobInput
		end   float64
		moved bool
	}{
		"cut":                   {[]JobInput{work("v", 12, nil)}, 12, false},
		"cleaned, then cut":     {[]JobInput{work("v", 0, func(p *PostEdit) { p.Erase = true }), work("p0", 8, nil)}, 8, false},
		"cut twice, then sound": {[]JobInput{work("v", 12, nil), work("p0", 9, nil), work("p1", 0, func(p *PostEdit) { p.Effects = "雨声" })}, 9, false},
		"its head cut off":      {[]JobInput{work("v", 0, nil), work("p0", 10, func(p *PostEdit) { p.Clips[0].From = 2 }), work("p1", 5, nil)}, 10, true},
		"faster, then cut":      {[]JobInput{work("v", 0, func(p *PostEdit) { p.Speed = 2 }), work("p0", 6, nil)}, 0, true},
		"from the video again":  {[]JobInput{work("v", 0, func(p *PostEdit) { p.Speed = 2 }), work("v", 11, nil)}, 11, false},
	} {
		s := FilmState{Film: &Film{Parts: []FilmPart{{Title: "雨夜"}, {Title: "追赶"}}}}
		s.take(1, "v", FilmStart{})
		s.take(2, "w", FilmStart{From: "v", At: 7})
		last := ""
		for i, in := range tc.done {
			last = "p" + string(rune('0'+i))
			s.workedOver(in, last)
		}
		if take := s.Take(1); take.Post != last || take.End != tc.end || take.Moved != tc.moved || take.Video != "v" {
			t.Errorf("%s: %+v", name, take)
		}
		// Second 7 of the video is not second 7 of one that plays otherwise.
		for i := range s.Takes {
			if s.Takes[i].Part == 1 {
				s.Takes[i].Post = ResultID("job")
			}
		}
		var v ReelVideo
		s.Place(&v, Job{ID: "job", Input: tc.done[len(tc.done)-1]})
		if (v.Until == 7) == tc.moved || v.Part != 1 {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
