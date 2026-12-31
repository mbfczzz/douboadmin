package mixrender

import (
	"doubo/server/internal/faces"
	"fmt"
	"path/filepath"
	"testing"
)

// named is a video of 12 seconds with the name of a product on a dark plate, there in these
// seconds and at this place, and with captions that have pauses between them or with none.
func named(t *testing.T, tools Tools, x, there string, captions bool) string {
	t.Helper()
	out, font := filepath.Join(t.TempDir(), "in.mp4"), "fontfile='"+fontFile(t)+"':"
	chain := "drawtext=" + font + "text='云南高山普洱':fontsize=24:fontcolor=white:box=1:boxborderw=8:boxcolor=0x1c2a22:x='" + x + "':y=h*0.63:enable='" + there + "'"
	if captions {
		for i, line := range []string{"今天带大家看看新茶", "这一罐是朋友送的", "闻起来特别香", "喜欢的话点个关注", "我们下次再见"} {
			chain += fmt.Sprintf(",drawtext=%stext='%s':fontsize=26:fontcolor=white:borderw=2:x=(w-tw)/2:y=h*0.8:enable='between(t,%.1f,%.1f)'", font, line, 0.3+2.4*float64(i), 2.1+2.4*float64(i))
		}
	}
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=c0=0x203040:c1=0x806040:size=360x640:rate=24:d=12:speed=0.02:seed=5", "-vf", chain, "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", out); err != nil {
		t.Skip("FFmpeg that writes text required: ", err)
	}
	return out
}

// The name of a product that is in view all the time stays where the captions below it go,
// and one that comes back in three shots, or is moved about, is none.
func TestTheSameWordsAgainAreNoCaption(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	areas, err := tools.FindSubtitles(t.Context(), named(t, tools, "(w-tw)/2", "gte(t,0)", true), 78, 86)
	if err != nil || len(areas) != 1 || areas[0].Y < 75 {
		t.Errorf("%+v %v", areas, err)
	}
	for _, clip := range []string{named(t, tools, "(w-tw)/2", "between(t,1,2.6)+between(t,5,6.6)+between(t,9,10.6)", false), named(t, tools, "(w-tw)/2+w*0.15*sin(t)", "gte(t,0)", false)} {
		v, err := tools.SourceVideo(t.Context(), clip)
		if err != nil || tools.Unworded(t.Context(), clip, &v, nil) {
			t.Errorf("the name was taken for captions: %q %v", v.Look, err)
		}
	}
	// and with captions of its own, those go and the name stays
	both := named(t, tools, "(w-tw)/2", "gte(t,0)", true)
	v, err := tools.SourceVideo(t.Context(), both)
	if err != nil || !tools.Unworded(t.Context(), both, &v, nil) {
		t.Fatalf("the captions stay: %v", err)
	}
	out := filepath.Join(t.TempDir(), "out.mp4")
	if err = tools.ReadyCopy(t.Context(), both, out, v, faces.Film{}, false); err != nil {
		t.Fatal(err)
	}
	if was, now := bright(t, tools, both, 1.2, 60, 10), bright(t, tools, out, 1.2, 60, 10); was < 60 || now*10 < was*9 {
		t.Errorf("the name had %d bright points, %d are left", was, now)
	}
	if was, now := bright(t, tools, both, 1.2, 78, 10), bright(t, tools, out, 1.2, 78, 10); was < 60 || now > was/10 {
		t.Errorf("the captions had %d bright points, %d are left", was, now)
	}
}
