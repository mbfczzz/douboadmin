package director

import (
	"math"
	"slices"
)

// How many syllables a second are said at ease and how many at most, and the
// seconds of a breath after a line.
const (
	atEase  = 4.0
	hurried = 5.5
	breath  = 0.4
)

// said is how many syllables a shot has to say.
func (s Shot) said() (n int) {
	for _, l := range s.Lines {
		n += spoken(l.Text)
	}
	return n
}

// needs is how long a shot takes at the least for what is said in it.
func (s Shot) needs() float64 { return max(1, float64(s.said())/atEase+breath*float64(len(s.Lines))) }

// Timed is the plan with its shots fitted to its length, where the user did not
// say from when to when each runs. An edit that leaves alone what they have to
// say and how long they are leaves their seconds too.
func (p Plan) Timed(before Plan) Plan {
	if p.Kind != "video" || p.FixedTimes || p.Duration < 1 || p.Duration == before.Duration && slices.EqualFunc(p.Shots, before.Shots, func(a, b Shot) bool {
		return a.Seconds == b.Seconds && a.needs() == b.needs()
	}) {
		return p
	}
	p.Shots = Fit(p.Shots, p.Duration)
	return p
}

// ease is how many seconds all that is said in a plan takes at ease, and
// unhurried that there are about as many.
func (p Plan) ease() int {
	words, lines := 0, p.Lines()
	for _, l := range lines {
		words += spoken(l.Text)
	}
	return int(math.Ceil(float64(words)/atEase + breath*float64(len(lines))))
}

func (p Plan) unhurried() bool { return float64(p.ease()) <= float64(p.Duration)*1.12+1 }

// holds: the shot has seconds that were asked for.
func (s Shot) holds() bool { return (s.Kept || s.now) && s.Seconds > 0 }

// fast is the same for somebody in a hurry.
func (s Shot) fast() float64 {
	return max(1, float64(s.said())/hurried+breath/2*float64(len(s.Lines)))
}

// Fit has the shots run for total seconds in all. It does the sums that a
// language model is poor at and decides nothing else: the shots keep their
// order and their share, one that cannot say its lines in time gets some from
// those with time to spare. One whose seconds were asked for gives last of all,
// when the others talk as fast as can be.
func Fit(shots []Shot, total int) []Shot {
	if len(shots) == 0 || total < 1 {
		return shots
	}
	if math.Abs(lasts(shots)-float64(total)) < 0.01 && !slices.ContainsFunc(shots, func(s Shot) bool {
		return s.Seconds < s.needs()-0.5 && !(s.holds() && s.Seconds >= s.fast()-0.5)
	}) {
		return shots // as the model has it
	}
	want, free, others := make([]float64, len(shots)), float64(total), 0.0
	for i, s := range shots {
		if want[i] = s.Seconds; want[i] <= 0 {
			want[i] = s.needs()
		}
		if s.holds() {
			want[i] = max(want[i], s.fast())
			free -= want[i]
		} else {
			others += want[i]
		}
	}
	// What each has at best, and what it goes down to, one step after the other:
	// what is more than it takes, a breath and the pauses, and what was asked for
	// some time ago before what was asked for just now.
	steps := make([][]float64, 5)
	for i, s := range shots {
		share, fast := want[i], s.fast()
		of := [5]float64{share, share, share, share, share}
		switch {
		case s.holds():
			if s.said() == 0 { // a look, a dish: it was to linger, and words can be said faster yet
				fast = max(1, share*0.75)
			}
			if of[4] = min(share, fast); s.held {
				of[4] = share
			} else if !s.now {
				of[3] = of[4]
			}
		case s.said() == 0:
			share *= max(0, free) / others
			least := min(2, max(1, share)) // what somebody does in it takes that long
			of = [5]float64{max(1, share), max(least, share*0.6), max(least, share*0.4), max(least, share*0.4), max(1, share*0.4)}
		default:
			share *= max(0, free) / others
			of = [5]float64{max(share, s.needs()), max(share*0.6, s.needs()), fast, fast, fast}
		}
		for k := range steps {
			steps[k] = append(steps[k], of[k])
		}
	}
	return rounded(shots, between(steps, float64(total)), total)
}

// between has each have so much that all have total: they go down step by step
// until they do, all of them together; where the last is still too much, each
// gets by what it takes.
func between(steps [][]float64, total float64) []float64 {
	sum := func(list []float64) (all float64) {
		for _, one := range list {
			all += one
		}
		return all
	}
	out := slices.Clone(steps[0])
	for _, lower := range steps[1:] {
		over, room := sum(out)-total, sum(out)-sum(lower)
		if over <= 0 {
			break
		}
		for i := range out {
			if room > 0 {
				out[i] -= (out[i] - lower[i]) * min(1, over/room)
			}
		}
	}
	if all := sum(out); all > 0 {
		for i := range out {
			out[i] *= total / all
		}
	}
	return out
}

// rounded has every shot end on a whole second (on a half where there are more
// shots than seconds, or one was asked for), the last at total. One that gets
// what was asked for has just that, and the next ones make up for it.
func rounded(shots []Shot, want []float64, total int) []Shot {
	asked := func(i int) bool { return shots[i].holds() && math.Abs(want[i]-shots[i].Seconds) < 0.01 }
	out, step := slices.Clone(shots), 1.0
	for i, s := range want {
		if s < 0.75 || (s < 2.6 || asked(i)) && math.Abs(s-math.Round(s)) > 0.4 {
			step = 0.5
		}
	}
	if float64(len(shots))*step > float64(total) {
		step = float64(total) / float64(len(shots))
	}
	end, at := 0.0, 0.0
	for i := range out {
		end += want[i]
		left := float64(len(out)-1-i) * step
		next := math.Round(end/step) * step
		if asked(i) {
			next = at + want[i]
		}
		next = min(max(next, at+step), float64(total)-left)
		if next = math.Round(next*100) / 100; i == len(out)-1 {
			next = float64(total)
		}
		out[i].Seconds, at = math.Round((next-at)*100)/100, next
	}
	return out
}

// lasts is how long the shots run in all.
func lasts(shots []Shot) (sum float64) {
	for _, s := range shots {
		sum += s.Seconds
	}
	return sum
}

// runs is the plan with the length that the film will have.
func (p Plan) runs(f Facts) Plan {
	if p.Original != nil && p.Duration == 0 {
		p.Duration = int(math.Ceil(f.Files[p.Original.Video].Seconds - 0.05))
	}
	return p
}
