package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// What a 后期 job lays over the whole picture, once it is joined: its
// colours, the subtitles, the title and a logo.

// postLooks are core's colours as FFmpeg makes them, all within YUV: no
// turn to RGB and back shifts the others.
var postLooks = map[string]string{
	"bright": "eq=gamma=1.28:saturation=1.05",
	"dark":   "eq=gamma=0.78",
	"vivid":  "eq=contrast=1.05:saturation=1.32",
	"soft":   "eq=contrast=0.92:saturation=0.9:gamma=1.06",
	"warm":   "eq=gamma_r=1.1:gamma_b=0.87",
	"cool":   "eq=gamma_r=0.9:gamma_b=1.13",
	"mono":   "eq=saturation=0:contrast=1.05",
	"film":   "eq=contrast=1.1:saturation=0.82:gamma=0.95:gamma_r=1.04:gamma_b=0.95",
}

// postPicture is the graph from the joined picture to [v], none when nothing
// is laid over it (it is then copied); the logo's picture is input logo.
func (t Tools) postPicture(p Post, s postShape, logo int, total float64) ([]string, error) {
	filters := []string{fmt.Sprintf("[0:v:0]scale=%d:%d", s.width, s.height), "setsar=1"}
	dark := fades(p.Fades, total, "fade") // after all that is laid on it: the words go dark with the picture
	for _, look := range p.Look {
		filters = append(filters, postLooks[look])
	}
	words, err := t.postWords(p, s)
	if err != nil {
		return nil, err
	}
	filters = append(filters, words...)
	if !p.pictured() {
		if len(filters) == 2 && dark == "" {
			return nil, nil
		}
		return []string{strings.Join(filters, ",") + dark + ",format=yuv420p[v]"}, nil
	}
	size, pad := logoSize(p.Logo, s)
	x, y := fmt.Sprintf("W-w-%d", pad), fmt.Sprint(pad)
	if strings.HasSuffix(p.Logo.Position, "left") {
		x = fmt.Sprint(pad)
	}
	if strings.HasPrefix(p.Logo.Position, "bottom") {
		y = fmt.Sprintf("H-h-%d", pad)
	}
	return []string{strings.Join(filters, ",") + "[base]",
		fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,format=rgba[logo]", logo, size*3/2, size),
		fmt.Sprintf("[base][logo]overlay=%s:%s:repeatlast=1%s,format=yuv420p[v]", x, y, dark)}, nil
}

const fadeEnds = 0.5 // seconds a film takes to come out of black, and to go into it

// fades are the filters (fade for a picture, afade for a sound) that bring a
// film this long in from black and out to it: ",fade=…" or "".
func fades(which string, total float64, filter string) (chain string) {
	long := math.Min(fadeEnds, total/3)
	if which == "in" || which == "both" {
		chain += fmt.Sprintf(",%s=t=in:st=0:d=%s", filter, num(long))
	}
	if which == "out" || which == "both" {
		chain += fmt.Sprintf(",%s=t=out:st=%s:d=%s", filter, num(max(0, total-long)), num(long))
	}
	return chain
}

func (p Post) pictured() bool { return p.Logo != nil && p.Logo.Image != "" }

// logoSize is a logo's height at most (it may be half as wide again), and how
// far it stays from the edges.
func logoSize(l *core.PostLogo, s postShape) (size, pad int) {
	short := min(s.width, s.height)
	percent := 15
	switch l.Size {
	case "small":
		percent = 10
	case "large":
		percent = 22
	}
	return short * percent / 100, short / 25
}

// postWords are the filters that burn in the subtitles, the title and a logo
// that is only words.
func (t Tools) postWords(p Post, s postShape) (filters []string, err error) {
	burn := func(name string, write func(path string) error) {
		path := filepath.Join(p.Dir, name)
		if err == nil {
			err = write(path)
		}
		f := "subtitles=filename=" + filterPath(path)
		if t.FontsDir != "" {
			f += ":fontsdir=" + filterPath(t.FontsDir)
		}
		filters = append(filters, f)
	}
	if len(p.Captions) > 0 {
		burn("captions.ass", func(path string) error {
			return t.writeASS(path, p.CaptionStyle, false, p.Captions, s.width, s.height, p.Track)
		})
	}
	if p.Title != "" {
		burn("title.ass", func(path string) error { return t.writeTitle(path, p.Title, s.width, s.height) })
	}
	if len(p.Texts) > 0 {
		burn("texts.ass", func(path string) error { return t.writeTexts(path, p.Texts, s) })
	}
	if p.Logo != nil && p.Logo.Text != "" {
		burn("logo.ass", func(path string) error { return t.writeLogo(path, p.Logo, s) })
	}
	return filters, err
}

// writeTitle writes a title over the first seconds, large and alone.
func (t Tools) writeTitle(path, title string, width, height int) error {
	text := assText(title)
	size := min(width*70/100/max(4, len([]rune(text))), min(width, height)*10/100)
	style := fmt.Sprintf("%s,%d,&H00FFFFFF,&H00FFFFFF,&H50000000,&H64000000,1,0,0,0,100,100,%d,0,1,%d,0,5,20,20,20,1", t.Font, t.fontSize(size), size/9, max(2, size/13))
	return writeLine(path, style, "0:00:00.20,0:00:02.60", fmt.Sprintf("{\\an5\\pos(%d,%d)\\fad(350,450)}%s", width/2, height*42/100, text), width, height)
}

// writeLogo keeps a few words in a corner from beginning to end.
func (t Tools) writeLogo(path string, l *core.PostLogo, s postShape) error {
	size, pad := logoSize(l, s)
	size = size * 3 / 10
	corner := map[string]int{"top-left": 7, "bottom-left": 1, "bottom-right": 3}[l.Position]
	if corner == 0 {
		corner = 9
	}
	style := fmt.Sprintf("%s,%d,&H18FFFFFF,&H18FFFFFF,&H60000000,&H64000000,1,0,0,0,100,100,1,0,1,%d,0,%d,%d,%d,%d,1", t.Font, t.fontSize(size), max(1, size/15), corner, pad, pad, pad)
	return writeLine(path, style, "0:00:00.00,9:59:59.00", assText(l.Text), s.width, s.height)
}

// writeLine is an ASS file of one line in one style (its fields after Name).
func writeLine(path, style, when, text string, width, height int) error {
	body := fmt.Sprintf("[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n"+
		"[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n"+
		"Style: One,%s\n\n"+
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"+
		"Dialogue: 0,%s,One,,0,0,0,,%s\n", width, height, style, when, text)
	return os.WriteFile(path, []byte(body), 0o600)
}
