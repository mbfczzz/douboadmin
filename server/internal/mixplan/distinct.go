package mixplan

import (
	"math"
	"strings"
	"unicode"
)

// Distinct says why a generated version is too close to an earlier one,
// beyond CompareBoards' same-picture rule: the same opening (first three
// seconds from the same part of the same material), the same order of
// materials, or narration that only differs in punctuation or a few words.
// Punctuation, voice or caption colour never make a new version.
func Distinct(previous []Board, candidate Board, withScript bool) string {
	for _, other := range previous {
		switch {
		case sameOpening(other, candidate):
			return "开场相同"
		case sameOrder(other, candidate):
			return "镜头顺序相同"
		case withScript && textSimilarity(freeScript(other), freeScript(candidate)) >= 0.7:
			return "文案相近"
		}
	}
	return ""
}

// sameOpening: both open (first scene not locked) on the same material from
// overlapping source time (a picture always overlaps itself).
func sameOpening(a, b Board) bool {
	x, okA := firstFree(a)
	y, okB := firstFree(b)
	return okA && okB && x.Asset == y.Asset && x.Start < y.Start+y.Seconds && y.Start < x.Start+x.Seconds
}

func firstFree(b Board) (BoardScene, bool) {
	for _, s := range b.Scenes {
		if !s.Locked {
			return s, true
		}
	}
	return BoardScene{}, false
}

// sameOrder: four or more freely chosen cuts from three or more materials
// in the same sequence (one or two materials always repeat their order).
func sameOrder(a, b Board) bool {
	if len(a.Scenes) != len(b.Scenes) || len(a.Scenes) < 4 {
		return false
	}
	free, assets := 0, map[int]bool{}
	for i := range a.Scenes {
		if a.Scenes[i].Locked || b.Scenes[i].Locked { // a fixed opening or ending is meant to repeat
			continue
		}
		if a.Scenes[i].Asset != b.Scenes[i].Asset {
			return false
		}
		free++
		assets[a.Scenes[i].Asset] = true
	}
	return free >= 4 && len(assets) >= 3
}

// freeScript is the narration of the scenes the planner chose freely.
func freeScript(b Board) string {
	var s strings.Builder
	for _, scene := range b.Scenes {
		if !scene.Locked {
			s.WriteString(scene.Text)
		}
	}
	return s.String()
}

// textSimilarity is the overlap of character pairs, ignoring punctuation
// and spaces (Dice coefficient).
func textSimilarity(a, b string) float64 {
	pa, pb := pairs(a), pairs(b)
	if len(pa) == 0 || len(pb) == 0 {
		return 0
	}
	shared := 0
	for k, n := range pa {
		shared += min(n, pb[k])
	}
	total := 0
	for _, n := range pa {
		total += n
	}
	for _, n := range pb {
		total += n
	}
	return math.Round(2*float64(shared)/float64(total)*1000) / 1000
}

func pairs(s string) map[string]int {
	r := []rune(plainText(s))
	out := map[string]int{}
	for i := 0; i+1 < len(r); i++ {
		out[string(r[i:i+2])]++
	}
	return out
}

func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, s)
}
