package mixplan

import "testing"

// The cover is the middle of the best-scored piece; nothing scored above
// the ordinary: the first frame.
func TestTheCoverIsTheBestMoment(t *testing.T) {
	v := Clip{Path: "v", Seconds: 30, Shots: []Shot{{Start: 0, End: 10, Score: 4}, {Start: 10, End: 30, Score: 9}}}
	pic := Clip{Path: "p", Image: true, Shots: []Shot{{Score: 7}}}
	pieces := []Piece{{Clip: v, In: 2, Out: 6}, {Clip: pic, Out: 3}, {Clip: v, In: 12, Out: 16}}
	if at := CoverAt(pieces, 0.5); at != 8 { // it starts at 6 (4 + 3, two fades of 0.5 less); half of its 4 s
		t.Fatal(at)
	}
	plain := Clip{Path: "v", Seconds: 30}
	if at := CoverAt([]Piece{{Clip: plain, In: 2, Out: 6}}, 0); at != 0 {
		t.Fatal(at)
	}
}
