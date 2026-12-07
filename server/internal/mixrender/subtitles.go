package mixrender

import (
	"fmt"
	"os"
	"strings"

	"doubo/server/internal/mixplan"
)

// writeASS writes the subtitles: white with a dark outline, centred near
// the bottom, wrapped to the frame.
func writeASS(path, font string, caps []mixplan.Caption, width, height int) error {
	size, margin := height*45/1000, height*12/100
	if width < height { // portrait: the frame is narrow, lines wrap sooner
		size = width * 65 / 1000
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", width, height)
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&b, "Style: Default,%s,%d,&H00FFFFFF,&H00FFFFFF,&H00000000,&H64000000,1,0,0,0,100,100,0,0,1,%d,0,2,%d,%d,%d,1\n\n", font, size, max(2, size/14), width/20, width/20, margin)
	b.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for _, c := range caps {
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", stamp(c.In), stamp(c.Out), assText(c.Text))
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// stamp is an ASS time, h:mm:ss.cc.
func stamp(s float64) string {
	cs := int(s*100 + 0.5)
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

// assText keeps the words as they are: braces would start override tags,
// a backslash an escape.
func assText(s string) string {
	return strings.NewReplacer("{", "（", "}", "）", "\\", "＼", "\n", " ", "\r", "").Replace(s)
}

// filterPath quotes a file name inside a filter graph.
func filterPath(p string) string {
	return strings.NewReplacer(`\`, `\\\\`, `:`, `\\:`, `'`, `\\\'`, `,`, `\,`, `[`, `\[`, `]`, `\]`).Replace(p)
}
