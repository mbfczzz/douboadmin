package mixplan

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Word is one word said in a video (语音转文字), in the video's seconds, and
// the sentence it belongs to.
type Word struct {
	Text       string
	Start, End float64
	Line       int
}

const (
	wordReach = 0.4 // a cut moves at most this far to fall between words
	lineGap   = 0.5 // a pause this long starts a new subtitle line
	lineRunes = 14  // a subtitle line holds at most this many characters
)

// KeepWords moves a video piece's ends out of the middle of a word (to the
// word's nearer edge, if within wordReach): nobody is cut off mid-word. A
// piece never leaves its file, never runs into another piece of the same
// video, and stays at least half a second long.
func KeepWords(pieces []Piece) []Piece {
	out := append([]Piece{}, pieces...)
	for k := range out {
		p := &out[k]
		if p.Clip.Image || p.Clip.Seconds <= 0 || len(p.Clip.Words) == 0 {
			continue
		}
		lo, hi := 0.0, p.Clip.Seconds // the room it has, between its neighbours from the same video
		for i, q := range out {
			if i == k || q.Clip.Path != p.Clip.Path {
				continue
			}
			if q.Out <= p.In {
				lo = math.Max(lo, q.Out)
			} else if q.In >= p.Out {
				hi = math.Min(hi, q.In)
			}
		}
		for _, in := range edges(p.Clip.Words, p.In) {
			if in >= lo && p.Out-in >= 0.5 {
				p.In = Round(in)
				break
			}
		}
		for _, end := range edges(p.Clip.Words, p.Out) {
			if end <= hi && end-p.In >= 0.5 {
				p.Out = Round(end)
				break
			}
		}
	}
	return out
}

// edges are the edges (within wordReach) of the word t falls in, nearer
// first: where a cut at t may move. None when t is between words.
func edges(words []Word, t float64) []float64 {
	for _, w := range words {
		if t > w.Start && t < w.End {
			out := []float64{}
			for _, e := range []float64{w.Start, w.End} {
				if math.Abs(e-t) <= wordReach {
					out = append(out, e)
				}
			}
			if len(out) == 2 && math.Abs(out[1]-t) < math.Abs(out[0]-t) {
				out[0], out[1] = out[1], out[0]
			}
			return out
		}
	}
	return nil
}

// SpeechCaptions are subtitles of what is said in the cut: the words heard
// in each video piece, on the cut's timeline, a new line at a sentence's
// end, a pause or a full line.
func SpeechCaptions(pieces []Piece, fade float64) []Caption {
	out, at := []Caption{}, 0.0
	for _, p := range pieces {
		var line []Word
		flush := func() {
			if len(line) == 0 || runes(line) < 2 || line[len(line)-1].End-line[0].Start < 0.4 {
				line = nil // a scrap of a sentence cut off at the piece's edge
				return
			}
			texts := []string{}
			for _, w := range line {
				texts = append(texts, w.Text)
			}
			end := math.Min(line[len(line)-1].End+0.2, p.Out) // held a moment, never past the piece
			out = append(out, Caption{Text: strings.Join(texts, ""), In: Round(at + line[0].Start - p.In), Out: Round(at + end - p.In)})
			line = nil
		}
		for _, w := range p.Clip.Words {
			if w.Start < p.In || w.End > p.Out {
				continue // only words heard whole in the piece
			}
			if n := len(line); n > 0 && (w.Line != line[n-1].Line || w.Start-line[n-1].End >= lineGap || runes(line)+utf8.RuneCountInString(w.Text) > lineRunes) {
				flush()
			}
			line = append(line, w)
		}
		flush()
		at += p.Seconds() - fade
	}
	return out
}

func runes(words []Word) (n int) {
	for _, w := range words {
		n += utf8.RuneCountInString(w.Text)
	}
	return n
}

// AlignCaptions times the script's sentences by the 配音 as heard (its words
// and their times, from 0): each sentence shows from its first word to its
// last, as read, the script's own words kept (the hearing may mishear a
// name, or write 二 for 2). A sentence is matched to the heard words by its
// place among the script's characters. None when nothing was heard.
func AlignCaptions(sentences []string, words []Word, limit float64) []Caption {
	if len(words) == 0 {
		return nil
	}
	heard := []Word{} // one entry per character heard
	for _, w := range words {
		rs := []rune(w.Text)
		for i, r := range rs {
			if spoken(r) {
				step := (w.End - w.Start) / float64(len(rs))
				heard = append(heard, Word{Text: string(r), Start: w.Start + float64(i)*step, End: w.Start + float64(i+1)*step})
			}
		}
	}
	total := 0
	for _, s := range sentences {
		total += chars(s)
	}
	if len(heard) == 0 || total == 0 {
		return nil
	}
	out, at := []Caption{}, 0
	for _, s := range sentences {
		n := chars(s)
		if n == 0 {
			continue
		}
		first, last := at*len(heard)/total, (at+n)*len(heard)/total-1
		at += n
		if last < first {
			last = first
		}
		in, end := heard[first].Start, math.Min(heard[min(last, len(heard)-1)].End+0.2, limit)
		if in >= limit {
			break
		}
		out = append(out, Caption{Text: s, In: Round(in), Out: Round(end)})
	}
	// Each line until the next starts, at most: never two at once.
	for i := 0; i+1 < len(out); i++ {
		out[i].Out = math.Min(out[i].Out, out[i+1].In)
	}
	return out
}

func spoken(r rune) bool { return !unicode.IsPunct(r) && !unicode.IsSpace(r) && !unicode.IsSymbol(r) }

func chars(s string) (n int) {
	for _, r := range s {
		if spoken(r) {
			n++
		}
	}
	return n
}
