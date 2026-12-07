package mixrender

import (
	"fmt"
	"os"
	"strings"

	"doubo/server/internal/mixplan"
)

// writeASS writes the subtitles, centred near the bottom, wrapped to the
// frame, in their style: white with a dark outline (classic, the default),
// white on a dark box (box), or large yellow with a thick outline (bold).
func writeASS(path, font, style string, caps []mixplan.Caption, width, height int) error {
	size, margin := height*45/1000, height*12/100
	if width < height { // portrait: the frame is narrow, lines wrap sooner
		size = width * 65 / 1000
	}
	primary, edge, border, outline := "&H00FFFFFF", "&H00000000", 1, max(2, size/14)
	switch style {
	case "box":
		edge, border, outline = "&H80000000", 3, max(4, size/5)
	case "bold":
		size = size * 5 / 4
		primary, outline = "&H0000D8FF", max(3, size/9)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", width, height)
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&b, "Style: Default,%s,%d,%s,%s,%s,&H64000000,1,0,0,0,100,100,0,0,%d,%d,0,2,%d,%d,%d,1\n\n", font, size, primary, primary, edge, border, outline, width/20, width/20, margin)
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
