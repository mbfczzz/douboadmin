package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
)

// repair is a filter chain, one picture in and one out, that takes what is
// in the box out of it: the box is filled with the picture just above and
// just below it, each laid over it as in a mirror and faded into the other,
// so fur stays fur and a table a table. (delogo draws every column of the box
// out from the pixels on its edge: with a box drawn close round the letters,
// whose edge runs through their outline, that is a row of black and white
// bars.) The box is taken a little larger than it was drawn for the same
// reason; its sides fade into what is beside them.
//
// when: a timeline condition ("" always). id: the chain's own labels, where
// several are in one graph.
func (f SubtitleFrame) repair(box core.SubtitleRemoval, id, when string) string {
	if chain := f.letters(box, id, when); chain != "" {
		return chain
	}
	r := f.room(box)
	left, right, top, foot, w, h, x0, x1 := r.left, r.right, r.top, r.foot, r.right-r.left, r.foot-r.top, r.x0, r.x1
	on := ""
	if when != "" {
		on = ":enable='" + when + "'"
	}
	above, below, least := r.above, r.below, max(8, (r.foot-r.top)/3)
	if !f.fills || w < 16 || h < 8 || above < least && below < least {
		return f.patch(box) + on // most of the picture: nothing beside it to take from; or an FFmpeg without what it takes
	}
	switch { // a side with letters of its own would show them in the box, upside down
	case box.Fill == "above" && above >= least:
		below = 0
	case box.Fill == "below" && below >= least:
		above = 0
	}
	side := func(name string, y, rows int) string {
		chain := fmt.Sprintf("[%s%s]crop=%d:%d:%d:%d,vflip", name, id, w, rows, left, y)
		if rows != h {
			chain += fmt.Sprintf(",scale=%d:%d", w, h)
		}
		return chain
	}
	var b strings.Builder
	switch {
	case above >= least && below >= least:
		fmt.Fprintf(&b, "format=yuv420p,split=3[m%s][u%s][d%s];%s[U%s];%s,split[D%s][G%s];", id, id, id, side("u", top-above, above), id, side("d", foot, below), id, id)
		// The one from below shows more and more towards the foot of the box, evenly (a step, twice as tall, averaged
		// over the box's height): a wall or a sky that grows lighter down the picture goes on growing lighter across it.
		fmt.Fprintf(&b, "[G%s]scale=%d:%d,lutyuv=y=255:u=128:v=128,drawbox=x=0:y=0:w=iw:h=ih/2:color=black:t=fill,avgblur=sizeX=1:sizeY=%d,crop=%d:%d:0:%d[V%s];",
			id, w, 2*h, min(h, 1024), w, h, h/2, id)
		fmt.Fprintf(&b, "[D%s][V%s]alphamerge[A%s];[U%s][A%s]overlay[F%s];", id, id, id, id, id, id)
	case above >= least:
		fmt.Fprintf(&b, "format=yuv420p,split[m%s][u%s];%s[F%s];", id, id, side("u", top-above, above), id)
	default:
		fmt.Fprintf(&b, "format=yuv420p,split[m%s][d%s];%s[F%s];", id, id, side("d", foot, below), id)
	}
	// Its sides fade in over the outer half of the room left beside the box; a side at the picture's own edge has none.
	bands, soft := "", 0
	if room := (x0 - left) / 4; room >= 2 {
		bands, soft = fmt.Sprintf(",drawbox=x=0:y=0:w=%d:h=ih:color=black:t=fill", room), room
	}
	if room := (right - x1) / 4; room >= 2 {
		bands, soft = bands+fmt.Sprintf(",drawbox=x=iw-%d:y=0:w=%d:h=ih:color=black:t=fill", room, room), max(soft, room)
	}
	if soft == 0 {
		fmt.Fprintf(&b, "[m%s][F%s]overlay=%d:%d%s", id, id, left, top, on)
		return b.String()
	}
	fmt.Fprintf(&b, "[F%s]split[P%s][Q%s];[Q%s]lutyuv=y=255:u=128:v=128%s,gblur=sigma=%s:sigmaV=0.5[H%s];", id, id, id, id, bands, num(float64(soft)/2), id)
	fmt.Fprintf(&b, "[P%s][H%s]alphamerge[R%s];[m%s][R%s]overlay=%d:%d%s", id, id, id, id, id, left, top, on)
	return b.String()
}

// patch is delogo over the box: what is left where there is no picture
// beside the box to fill it with.
func (f SubtitleFrame) patch(box core.SubtitleRemoval) string {
	// delogo samples a one-pixel border around the selected rectangle.
	span := func(total, pos, length int) (int, int) {
		from := min(total-6, max(2, total*pos/100))
		to := min(total-2, max(from+4, (total*(pos+length)+99)/100))
		return from, to - from
	}
	x, w := span(f.Width, box.X, box.Width)
	y, h := span(f.Height, box.Y, box.Height)
	return fmt.Sprintf("delogo=x=%d:y=%d:w=%d:h=%d", x, y, w, h)
}

// room is the box in points of the picture: as it was drawn (x0 to x1), as
// it is repaired (left to right, top to foot: a little larger), and how many
// rows above and below that there are to fill it with: all of its height, or
// what there is of it, stretched.
type room struct{ x0, x1, left, right, top, foot, above, below int }

func (f SubtitleFrame) room(box core.SubtitleRemoval) (r room) {
	width, height := f.Width&^1, f.Height&^1
	r.x0, r.x1 = width*box.X/100, min(width, (width*(box.X+box.Width)+99)/100)
	y0, y1 := height*box.Y/100, min(height, (height*(box.Y+box.Height)+99)/100)
	mx, my := max(12, width/50), max((height*12+999)/1000, (y1-y0)*3/10)
	r.left, r.right = max(0, r.x0-mx)&^1, min(width, (r.x1+mx+1)&^1)
	r.top, r.foot = max(0, y0-my)&^1, min(height, (y1+my+1)&^1)
	h := r.foot - r.top
	r.above, r.below = min(h, r.top)&^1, min(h, height-r.foot)&^1
	return r
}

// fillFrom is the side a box is best filled from, as its Fill: the one
// without letters of its own, where the other has them in several looks.
func (l looks) fillFrom(f SubtitleFrame, box core.SubtitleRemoval) string {
	r, width, height := f.room(box), f.Width&^1, f.Height&^1
	lettered := func(from, to int) bool {
		seen := 0
		for i := range l.frames {
			if l.lettered(i, from*l.height/height, (to*l.height+height-1)/height, r.left*l.width/width, r.right*l.width/width) {
				seen++
			}
		}
		return seen >= max(1, min(2, l.frames), l.frames/8)
	}
	above, below := r.above > 0 && lettered(r.top-r.above, r.top), r.below > 0 && lettered(r.foot, r.foot+r.below)
	switch {
	case below && !above && r.above > 0:
		return "above"
	case above && !below && r.below > 0:
		return "below"
	}
	return ""
}
