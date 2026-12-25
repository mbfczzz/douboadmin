package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"strings"
)

// letters is repair for a box whose letters are known to be lines of a
// subtitle (box.Letters): only they are taken out, and the picture between
// and round them is not touched. "" when this FFmpeg cannot, or the box is
// no such one.
//
// Picture by picture the letters are found by their strokes: bright, and
// thinner than anything else of the picture is likely to be (what is left
// of the light when all that is as thin as a stroke has been taken away is
// the rest of the picture; the difference is the strokes). Round each stroke
// its dark edge goes with it. What is taken out is filled with the picture
// right round it, the nearer the more of it: first from close by, then,
// where a place is too far inside for that, from further off, and at last
// with the place itself, blurred. No letter is left to be read, and a bowl
// under the words is still that bowl.
func (f SubtitleFrame) letters(box core.SubtitleRemoval, id, when string) string {
	width, height := f.Width&^1, f.Height&^1
	if !f.clears || box.Letters <= 0 || width < 64 || height < 64 {
		return ""
	}
	// The strokes are looked for where a line is 16 to 32 points tall, and a stroke two to four wide.
	line, grain := max(10, height*box.Letters/1000), 1
	for grain < 8 && line >= 32*grain {
		grain *= 2
	}
	edge := max(2, (line*2+5*12+24*grain-1)/(24*grain)) // the dark edge (a twelfth of the line) and the soft rim the encoder leaves round it (two points and a half)
	// What fills them is made at a half and an eighth of the size, of a piece of the picture that divides so: the
	// box, a letter's width beside it, above and below it only as far as an edge goes (a mark under the subtitles
	// is no part of them), and round that as far as what fills them is taken from.
	step, beside, beyond, reach := max(2, grain), line, edge*grain, edge*grain*8
	left, right := width*box.X/100-beside, width*(box.X+box.Width)/100+beside
	top, foot := height*box.Y/100-beyond, height*(box.Y+box.Height)/100+beyond
	cx, cw := eighths(left, right, reach, width)
	cy, ch := eighths(top, foot, reach, height)
	// The letters are looked for in whole steps of the size they are looked for at, from the piece's own corner.
	mx, my := cx+max(0, left-cx)/step*step, cy+max(0, top-cy)/step*step
	mw, mh := (min(cx+cw, right)-mx)/step*step, (min(cy+ch, foot)-my)/step*step
	if mw < 16 || mh < 8 {
		return ""
	}
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, strings.ReplaceAll(format, "]", id+"]"), a...) } // every label the chain's own
	small := ""
	if grain > 1 {
		small = fmt.Sprintf(",scale=%d:%d:flags=area", mw/grain, mh/grain)
	}
	if box.Shape != "" { // known, and the same in every picture
		p("format=yuv420p,split[m][c];[c]crop=%d:%d:%d:%d,split[c2][c3];", cw, ch, cx, cy)
		p("movie='%s',format=gray,scale=%d:%d:flags=bilinear,crop=%d:%d:%d:%d,lut=y='gte(val,100)*255',split[k1][k2];", box.Shape, width, height, cw, ch, cx, cy)
		return filled(&b, p, when, [4]int{cx, cy, cw, ch}, edge, grain, "gblur=sigma=1")
	}
	p("format=yuv420p,split[m][c];[c]crop=%d:%d:%d:%d,split=3[c1][c2][c3];", cw, ch, cx, cy)
	p("[c1]crop=%d:%d:%d:%d,extractplanes=y%s,split[g1][g2];", mw, mh, mx-cx, my-cy, small)
	p("[g2]erosion,erosion,erosion,dilation,dilation,dilation[o];")
	stroke := fmt.Sprintf("255*gte(A-B,%d)", strokeLight)
	if box.Edged {
		stroke += fmt.Sprintf("*lte(B,%d)", edgeDark) // …and what is round it is its dark edge, not a table or a leaf
	}
	// (What pad calls black is 16 in some pictures and 0 in others: neither is a letter.)
	p("[g1][o]blend=all_expr='%s'%s,pad=%d:%d:%d:%d:black,lut=y='gte(val,128)*255',split[k1][k2];",
		stroke, strings.Repeat(",dilation", edge), cw/grain, ch/grain, (mx-cx)/grain, (my-cy)/grain)
	soft := "gblur=sigma=1"
	if grain > 1 {
		soft = fmt.Sprintf("scale=%d:%d:flags=bilinear", cw, ch)
	}
	return filled(&b, p, when, [4]int{cx, cy, cw, ch}, edge, grain, soft)
}

// filled ends the chain: the letters (k1, k2) are filled from the piece of
// the picture they are in (c2, c3; its place and size), and it is laid back.
func filled(b *strings.Builder, p func(string, ...any), when string, piece [4]int, edge, grain int, soft string) string {
	cx, cy, cw, ch := piece[0], piece[1], piece[2], piece[3]
	// …of the picture without them: at the half from close by, at the eighth from further off.
	half, eighth := fmt.Sprintf("scale=%d:%d:flags=bilinear", cw/2, ch/2), fmt.Sprintf("scale=%d:%d:flags=area", cw/8, ch/8)
	blur := num(max(1.2, float64(edge*grain)*0.4)) // as wide as the edge at the half, four times that at the eighth
	p("[k1]%s,lut=y='eq(val,0)*255'[v];[c2]%s,format=yuv444p[h];", half, half)
	// (Divided at sixteen bits, each time: at eight, what is far inside comes out in dots.)
	deep := "format=yuva444p16le"
	p("[h][v]alphamerge,%s,premultiply=inplace=1,split[p1][p2];", deep)
	p("[p1]gblur=sigma=%s,unpremultiply=inplace=1,format=yuva444p,lutyuv=a='clip(val*8,0,255)'[f1];", blur)
	p("[p2]%s,%s,gblur=sigma=%s,%s,%s,unpremultiply=inplace=1,format=yuva444p,lutyuv=a='clip(val*32,0,255)'[f2];", eighth, deep, blur, half, deep)
	p("[c3]%s,gblur=sigma=%s,%s,format=yuv444p[f3];", eighth, blur, half)
	p("[f3][f2]overlay=format=yuv444[f4];[f4][f1]overlay=format=yuv444,scale=%d:%d:flags=bilinear[f];", cw, ch)
	p("[k2]%s[s];[f][s]alphamerge[x];[m][x]overlay=%d:%d", soft, cx, cy)
	if when != "" {
		b.WriteString(":enable='" + when + "'")
	}
	return b.String()
}

// eighths is a stretch of a side of the picture, so many points long, that
// is a whole number of eighths: from..to with as much as reach beyond both
// ends as there is, begun at an even point.
func eighths(from, to, reach, length int) (start, size int) {
	start = max(0, from-reach) &^ 1
	if size = min((min(length, to+reach)-start+7)&^7, length&^7); start+size > length {
		start = (length - size) &^ 1
	}
	return start, size
}

// strokeLight is how much lighter than what is round it a stroke is, of 255;
// edgeDark how dark a dark edge round it is, at most, where it is found (a
// thin one is half the table beside it there).
const strokeLight, edgeDark = 72, 100
