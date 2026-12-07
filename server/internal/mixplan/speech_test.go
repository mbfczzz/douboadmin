package mixplan

import (
	"reflect"
	"testing"
)

// 欢迎光临 (1.0–2.0 s), a pause, 今天特价 (3.0–4.0 s), a new sentence 第二杯半价
// (4.2–5.2 s), each character a quarter or a fifth of a second.
func talking() Clip {
	words := []Word{}
	add := func(text string, start, step float64, line int) {
		for i, r := range []rune(text) {
			words = append(words, Word{Text: string(r), Start: start + float64(i)*step, End: start + float64(i+1)*step, Line: line})
		}
	}
	add("欢迎光临", 1.0, 0.25, 0)
	add("今天特价", 3.0, 0.25, 1)
	add("第二杯半价", 4.2, 0.2, 2)
	return Clip{Path: "talk", Seconds: 8, Words: words}
}

// A cut in the middle of a word moves to its nearer edge (the other when that
// one is taken); one between words stays; a cut never runs into the next
// piece of the same video.
func TestNobodyIsCutOffMidWord(t *testing.T) {
	c := talking()
	pieces := KeepWords([]Piece{{Clip: c, In: 1.1, Out: 3.6}, {Clip: pic, Out: 2}, {Clip: c, In: 6, Out: 7.5}})
	if pieces[0].In != 1.0 || pieces[0].Out != 3.5 {
		t.Fatal("ends moved to the words' edges", pieces[0])
	}
	if pieces[2].In != 6 || pieces[2].Out != 7.5 {
		t.Fatal("ends between words stay", pieces[2])
	}
	crowded := KeepWords([]Piece{{Clip: c, In: 0, Out: 3.15}, {Clip: c, In: 3.2, Out: 5}})
	if crowded[0].Out != 3.0 || crowded[1].In != 3.25 {
		t.Fatal("each moves to its nearer edge without overlapping", crowded)
	}
	// 3.25 is nearer but would run into the next piece (from 3.21): 3.0 then.
	if blocked := KeepWords([]Piece{{Clip: c, In: 0, Out: 3.2}, {Clip: c, In: 3.21, Out: 5}}); blocked[0].Out != 3.0 {
		t.Fatal("never into the next piece", blocked[0])
	}
}

// Subtitles are what is said, on the cut's timeline: a new line at a pause
// or a new sentence; a word only half in the piece, or a scrap of a
// sentence at its edge (第), is left out.
func TestSubtitlesAreWhatIsSaid(t *testing.T) {
	c := talking()
	caps := SpeechCaptions([]Piece{{Clip: pic, Out: 2}, {Clip: c, In: 0.5, Out: 4.4}}, 0)
	want := []Caption{{Text: "欢迎光临", In: 2.5, Out: 3.7}, {Text: "今天特价", In: 4.5, Out: 5.7}}
	if !reflect.DeepEqual(caps, want) {
		t.Fatalf("%+v", caps)
	}
	faded := SpeechCaptions([]Piece{{Clip: pic, Out: 2}, {Clip: c, In: 4, Out: 5.4}}, 0.6)
	if len(faded) != 1 || faded[0].Text != "第二杯半价" || faded[0].In != 1.6 {
		t.Fatalf("after a fade the next piece starts earlier: %+v", faded)
	}
}

// The 配音's subtitles follow it as heard: each sentence from its first
// word to its last (the pause before the second sentence is kept), the
// script's own words shown though the hearing wrote 二 for 2.
func TestVoiceSubtitlesFollowTheVoice(t *testing.T) {
	heard := []Word{}
	add := func(text string, start float64) {
		for i, r := range []rune(text) {
			heard = append(heard, Word{Text: string(r), Start: start + float64(i)*0.2, End: start + float64(i+1)*0.2})
		}
	}
	add("新店开业", 0.3)  // 0.3–1.1
	add("第二杯半价", 2.0) // 2.0–3.0, after a pause
	caps := AlignCaptions(Sentences("新店开业！第2杯半价。"), heard, 10)
	want := []Caption{{Text: "新店开业！", In: 0.3, Out: 1.3}, {Text: "第2杯半价", In: 2.0, Out: 3.2}}
	if !reflect.DeepEqual(caps, want) {
		t.Fatalf("%+v", caps)
	}
	if cut := AlignCaptions(Sentences("新店开业！第2杯半价。"), heard, 2.5); len(cut) != 2 || cut[1].Out != 2.5 {
		t.Fatal("nothing past the cut", cut)
	}
	if AlignCaptions([]string{"有字"}, nil, 10) != nil {
		t.Fatal("nothing heard: none")
	}
}
