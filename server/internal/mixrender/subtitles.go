package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeASS writes the subtitles, centred near the bottom by default, wrapped to the
// frame, in their style: white with a dark outline (classic, the default),
// white on a dark panel (box), or large yellow with a thick outline (bold).
func (t Tools) writeASS(path, style string, lively bool, caps []mixplan.Caption, width, height int, track *core.SubtitleTrack) error {
	size, margin := captionSize(width, height, style), height*12/100
	align := 2
	if track != nil {
		switch track.Position {
		case "top":
			align = 8
		case "middle":
			align = 5
		}
		switch track.Size {
		case "small":
			size = size * 4 / 5
		case "large":
			size = size * 6 / 5
		}
	}
	mark := "&H0000D8FF" // the words that stand out
	primary, back, border, outline, pad := "&H00FFFFFF", "&H64000000", 1, max(2, size/12), 0
	switch style {
	case "box": // 4: one panel behind all its lines, as wide as its shadow is deep
		back, border, outline, pad = "&H80000000", 4, 0, max(4, size/5)
	case "bold":
		primary, mark, outline = mark, "&H00FFFFFF", max(3, size/9)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", width, height)
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&b, "Style: Default,%s,%d,%s,%s,&H00000000,%s,1,0,0,0,100,100,0,0,%d,%d,%d,%d,%d,%d,%d,1\n\n", t.Font, t.fontSize(size), primary, primary, back, border, outline, pad, align, width/20, width/20, margin)
	b.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	effect := ""
	if lively {
		effect = `{\fad(85,65)\fscx96\fscy96\t(0,130,\fscx100\fscy100)}`
	}
	fit := perLine(width, size)
	for _, c := range caps {
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", stamp(c.In), stamp(c.Out), effect+standOut(wrapCaption(assText(c.Text), fit), assText(c.Key), mark))
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// OverlaySubtitles keeps the full source timeline and framing. A normal mix
// crops and rearranges segments, so this path only scales down and overlays.
func (t Tools) OverlaySubtitles(ctx context.Context, source, out string, in core.JobInput, lines []mixplan.Caption) (float64, error) {
	dir := filepath.Dir(out)
	w, h, err := t.Frame(ctx, source, 0, false, filepath.Join(dir, "source.jpg"))
	if err != nil {
		return 0, err
	}
	width, height := core.MixSize(in.Resolution, "16:9")
	if w < h {
		width, height = height, width
	}
	if w*height > h*width {
		height = max(2, width*h/w)
	} else {
		width = max(2, height*w/h)
	}
	ass := filepath.Join(dir, "captions.ass")
	if err := t.writeASS(ass, in.Mix.CaptionStyle, false, lines, width, height, in.Mix.Subtitles); err != nil {
		return 0, err
	}
	filter := fmt.Sprintf("scale='min(iw,%d)':'min(ih,%d)':force_original_aspect_ratio=decrease:force_divisible_by=2,subtitles=filename=%s", width, height, filterPath(ass))
	if t.FontsDir != "" {
		filter += ":fontsdir=" + filterPath(t.FontsDir)
	}
	if err := t.run(ctx, "-i", source, "-map", "0:v:0", "-map", "0:a:0?", "-vf", filter,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "19", "-threads", threads, "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", out); err != nil {
		return 0, err
	}
	return t.Duration(ctx, out)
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

// standOut colours the key words of a line and makes them a little larger.
// Words broken over two lines stay as the rest.
func standOut(line, key, colour string) string {
	if key == "" || !strings.Contains(line, key) {
		return line
	}
	return strings.Replace(line, key, `{\1c`+colour+`&\b1\fscx112\fscy112}`+key+`{\r}`, 1)
}
