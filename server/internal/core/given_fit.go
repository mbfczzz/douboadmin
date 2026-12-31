package core

// fit has a prompt say the user's lines: all of them, in their words, and
// nothing else in their voices.
type fit struct {
	prompt, request string // by its letters
	units           []unit
	at              []mouth
	pieces          []piece
	home            []int   // the mouth of each unit
	added           [][]int // to each mouth, the units that nobody says yet
	listed          []int   // those told in a row of their own
	lead            string  // who says the lines that name nobody
	exact           bool    // not a word of them may change
	all             bool    // nor do those who say them say others
	loose           bool    // a film told whole may be told anew, but no line in half
}

// piece is a sentence that somebody of a prompt says: which of the user's, and
// what they say instead. dropped is one the user never gave.
type piece struct {
	mouth, unit    int
	words, instead string
	dropped        bool
}

// A line of nobody's, and one told in a row beside the shots.
const nobody, elsewhere = -1, -2

// letter is one of the words said: whose sentence it is of, which letter of the
// user's lines, if any, and whether a clause begins or ends with it.
type letter struct {
	r           rune
	piece, mine int
	opens, ends bool
}

// lettersBy is the words of a line letter by letter, for piece or unit i.
func lettersBy(words string, i int) (out []letter) {
	opens := true
	for _, r := range words {
		if !isWord(r) {
			if opens = true; len(out) > 0 {
				out[len(out)-1].ends = true
			}
			continue
		}
		out, opens = append(out, letter{r, i, nobody, opens, false}), false
	}
	if len(out) > 0 {
		out[len(out)-1].ends = true
	}
	return out
}

// fitLines is the prompt with the user's lines put right, the same if they are.
func fitLines(prompt, request string, given Given) string {
	units := sentencesOf(given.Lines)
	if len(units) == 0 {
		return prompt
	}
	prompt = withoutTags(prompt, units)
	f := &fit{prompt: prompt, request: bareText(quotedOff.ReplaceAllString(plainText(request), "") + given.seen), units: units, at: mouths(prompt), exact: given.Exact, all: given.All}
	f.loose = given.Within && !given.Exact && f.sayEnough()
	f.match()
	f.place()
	return f.rewrite()
}

// sayEnough: about as much is said as the user gave.
func (f *fit) sayEnough() bool {
	said, given := 0, 0
	for _, m := range f.at {
		said += lettersIn(m.words)
	}
	for _, u := range f.units {
		given += lettersIn(u.Words)
	}
	return said*10 >= given*6
}

// match finds who says what: word for word first, then with a word changed.
func (f *fit) match() {
	var said, given []letter
	for i, m := range f.at {
		for _, words := range aSentence.FindAllString(m.words, -1) {
			said = append(said, lettersBy(words, len(f.pieces))...)
			f.pieces = append(f.pieces, piece{mouth: i, unit: nobody, words: words})
		}
	}
	for i, u := range f.units {
		given = append(given, lettersBy(u.Words, i)...)
	}
	f.wordForWord(said, given)
	f.answers(said, given)
	sameRuns(said, given)
	f.settle(said, given)
}
