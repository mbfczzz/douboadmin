package faces

import (
	"cmp"
	"image"
	"image/color"
	"image/draw"
	"slices"
)

// A sheet shows a model the people of a video, one cutting each, to be told who
// is who.
const (
	CutWidth, CutHeight = 240, 320
	sheetColumns        = 4
	SheetMost           = 12
)

// Cutting is the part of the picture round a face by which its owner is known,
// hair and clothes too, in shares of the picture's width: where it begins, and
// how wide it is. It is as high as CutHeight is to CutWidth.
func (f Face) Cutting() (left, top, wide float64) {
	wide = 3 * f.Size
	return f.X - wide/2, f.Y - 1.3*f.Size, wide
}

// Shown are the tracks that a sheet has room for, by their places in the list:
// those that fill most of the video, in the order they come in it.
func Shown(tracks []Track) []int {
	all := make([]int, len(tracks))
	for i := range all {
		all[i] = i
	}
	fills := func(i int) float64 {
		t := tracks[i]
		return float64(len(t.Faces)) * t.Faces[t.Best].Size
	}
	slices.SortStableFunc(all, func(a, b int) int { return cmp.Compare(fills(b), fills(a)) })
	all = all[:min(len(all), SheetMost)]
	slices.Sort(all)
	return all
}

// Place is where one of these faces is while most others show with it, which its
// cutting does not tell: the how-manieth from the left, and of how many.
func Place(tracks []Track, which int) (at Face, nth, of int) {
	for i, f := range tracks[which].Faces {
		left, all := 1, 0
		for _, g := range At(tracks, tracks[which].From+i) {
			if all++; g.X < f.X {
				left++
			}
		}
		if all > of {
			at, nth, of = f, left, all
		}
	}
	return at, nth, of
}

// digits are drawn three points wide and five high, a row in three bits.
var digits = [10]uint16{0x7B6F, 0x2C97, 0x73E7, 0x73CF, 0x5BC9, 0x79CF, 0x79EF, 0x7249, 0x7BEF, 0x7BCF}

// Cut is one cutting, with where in it the face is.
type Cut struct {
	Picture image.Image
	Face    image.Rectangle
}

// Sheet puts the cuttings together, each with its number and a frame round the
// face that is meant: others may show beside it.
func Sheet(cuttings []Cut) image.Image {
	const gap, dot, line = 6, 7, 3
	mark := image.NewUniform(color.RGBA{255, 230, 0, 255})
	columns := min(sheetColumns, len(cuttings))
	rows := (len(cuttings) + sheetColumns - 1) / sheetColumns
	sheet := image.NewRGBA(image.Rect(0, 0, columns*(CutWidth+gap)+gap, rows*(CutHeight+gap)+gap))
	draw.Draw(sheet, sheet.Bounds(), image.White, image.Point{}, draw.Src)
	for i, cut := range cuttings {
		x, y := gap+i%sheetColumns*(CutWidth+gap), gap+i/sheetColumns*(CutHeight+gap)
		tile := image.Rect(x, y, x+CutWidth, y+CutHeight)
		draw.Draw(sheet, tile, cut.Picture, cut.Picture.Bounds().Min, draw.Src)
		f := cut.Face.Add(tile.Min)
		for _, side := range []image.Rectangle{{f.Min, image.Pt(f.Max.X, f.Min.Y+line)}, {image.Pt(f.Min.X, f.Max.Y-line), f.Max}, {f.Min, image.Pt(f.Min.X+line, f.Max.Y)}, {image.Pt(f.Max.X-line, f.Min.Y), f.Max}} {
			draw.Draw(sheet, side.Intersect(tile), mark, image.Point{}, draw.Src)
		}
		number := []int{i + 1}
		if i >= 9 {
			number = []int{(i + 1) / 10, (i + 1) % 10}
		}
		draw.Draw(sheet, image.Rect(x, y, x+(4*len(number)+1)*dot, y+7*dot), image.Black, image.Point{}, draw.Src)
		for k, digit := range number {
			for bit := range 15 {
				if digits[digit]>>(14-bit)&1 == 1 {
					px, py := x+(1+4*k+bit%3)*dot, y+(1+bit/3)*dot
					draw.Draw(sheet, image.Rect(px, py, px+dot, py+dot), mark, image.Point{}, draw.Src)
				}
			}
		}
	}
	return sheet
}
