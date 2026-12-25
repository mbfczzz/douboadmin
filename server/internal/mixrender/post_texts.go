package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"os"
	"strings"
)

// 画面文字: words a 后期 job shows on the picture for a while (a selling
// point, a price, what to do next), each at its place, in its size, coming
// and going softly. White with a dark edge, as the title is.

// writeTexts writes them as one ASS file, a style for each.
func (t Tools) writeTexts(path string, texts []core.PostText, s postShape) error {
	short := min(s.width, s.height)
	var styles, events strings.Builder
	for i, x := range texts {
		size := short * map[string]int{"small": 45, "large": 82}[x.Size] / 1000
		if size == 0 {
			size = short * 60 / 1000
		}
		// Above the foot of the picture, where subtitles are; below its top, where an app's own marks are.
		align, margin := 8, s.height*10/100
		switch x.Position {
		case "middle":
			align, margin = 5, 0
		case "bottom":
			align, margin = 2, s.height*22/100
		}
		side := s.width * 6 / 100
		fmt.Fprintf(&styles, "Style: T%d,%s,%d,&H00FFFFFF,&H00FFFFFF,&H50000000,&H64000000,1,0,0,0,100,100,%d,0,1,%d,0,%d,%d,%d,%d,1\n",
			i, t.Font, t.fontSize(size), size/12, max(2, size/13), align, side, side, margin)
		fmt.Fprintf(&events, "Dialogue: 0,%s,%s,T%d,,0,0,0,,{\\fad(200,200)}%s\n", stamp(x.At), stamp(x.To), i, assText(x.Text))
	}
	body := fmt.Sprintf("[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n"+
		"[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n"+
		"%s\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n%s", s.width, s.height, styles.String(), events.String())
	return os.WriteFile(path, []byte(body), 0o600)
}
