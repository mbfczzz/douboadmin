package mixrender

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
)

// Job is one cut to render, every file local.
type Job struct {
	CutDuration    float64         // cap accumulated frame and AAC padding at the planned end
	Pieces         []mixplan.Piece // for Render; the worker segments them itself
	Width, Height  int
	Style          string
	Director       bool              // direct auto film, not a manually confirmed board
	PullBack       bool              // alternate motion on stills
	Look           string            // of an automatic film (mixplan.Looks)
	Seams          []Seam            // how its segments meet; none: joined by Style
	picture        string            // their pictures as one list (parts)
	KeepOriginal   bool              // the videos' own sound (quieter under a 配音)
	Narration      string            // 配音 file, from the start
	NarrationSpeed float64           // a slightly long read must finish before the last frame
	Music          string            // looped under the whole cut
	MusicVolume    float64           // 0–1
	CutSound       string            // 转场音效, laid on each of CutAt (cut_sound.go)
	CutAt          []float64         // seconds
	Captions       []mixplan.Caption // subtitle lines and their times
	CaptionStyle   string            // classic (""), box or bold (subtitles.go)
	CaptionPlace   string            // bottom (""), middle or top
	Tint           string            // one colour over it all (mixplan.Filters)
	Logo           string            // local image fetched from the owner's approved assets
	Dir            string            // scratch files go here
}

const (
	fps     = 30
	threads = "2" // per FFmpeg run: one mix never takes the whole server
)

// Render writes the cut to out and returns its length: every piece made a
// segment, then joined. (The worker calls Segment and Join itself, fetching
// one material at a time.)
func (t Tools) Render(ctx context.Context, j Job, out string) (float64, error) {
	if len(j.Pieces) == 0 {
		return 0, fmt.Errorf("没有可用的素材片段")
	}
	if j.Style == "auto" && j.CutDuration == 0 { // as the worker does for a film
		j.CutDuration = mixplan.Round(mixplan.Length(j.Pieces, 0))
	}
	if (j.Look != "" || mixplan.OnFrames(j.Pieces)) && len(j.Seams) == 0 {
		j.Seams = Seams(j.Pieces)
	}
	segs, lengths := make([]string, len(j.Pieces)), make([]float64, len(j.Pieces))
	for i, p := range j.Pieces {
		segs[i] = filepath.Join(j.Dir, fmt.Sprintf("seg%03d.mp4", i))
		d, err := t.Segment(ctx, p, j, segs[i])
		if err != nil {
			return 0, err
		}
		lengths[i] = d
	}
	return t.Join(ctx, j, segs, lengths, out)
}

// Segment makes one piece a uniform segment at out and returns its length.
func (t Tools) Segment(ctx context.Context, p mixplan.Piece, j Job, out string) (float64, error) {
	j.Director = j.Director && t.CanZoom
	p.Punch = p.Punch && t.CanZoom
	if err := t.run(ctx, segmentArgs(p, j, t.HasAudio(ctx, p.Clip.Path), out)...); err != nil {
		return 0, err
	}
	return t.Duration(ctx, out)
}

// Join makes the cut from the segments (lengths as measured) and returns
// its length.
func (t Tools) Join(ctx context.Context, j Job, segs []string, lengths []float64, out string) (float64, error) {
	if len(segs) == 0 || len(segs) != len(lengths) {
		return 0, fmt.Errorf("没有可用的素材片段")
	}
	if len(j.Seams) == len(segs) {
		lengths = make([]float64, len(segs))
		for i, s := range j.Seams {
			lengths[i] = s.Seconds
		}
		var err error
		if j.picture, err = t.parts(ctx, j, segs); err != nil {
			return 0, err
		}
	}
	fade, total := j.overlap(), 0.0
	for _, d := range lengths {
		total += d
	}
	if n := len(lengths); n > 1 {
		total -= fade * float64(n-1)
	}
	if j.CutDuration > 0 {
		total = min(total, j.CutDuration)
	}
	subs := ""
	if len(j.Captions) > 0 {
		subs = filepath.Join(j.Dir, "subtitles.ass")
		if err := t.writeASS(subs, j.CaptionStyle, j.Director, j.Captions, j.Width, j.Height, &core.SubtitleTrack{Position: j.CaptionPlace}); err != nil {
			return 0, err
		}
	}
	if err := t.run(ctx, finalArgs(j, segs, lengths, total, subs, t.FontsDir, out)...); err != nil {
		return 0, err
	}
	got, err := t.Duration(ctx, out)
	// The container may report a few AAC frames of padding past the -t
	// limit: the cut shows exactly total seconds and is billed on them.
	if err == nil && got > total && got-total < 0.1 {
		got = total
	}
	return got, err
}

// segmentArgs makes one piece a uniform segment: the frame filled (cropped,
// never stretched or barred), 30 fps, stereo 44.1 kHz sound (its own, or
// silence for a picture, a muted video or one without sound).
func segmentArgs(p mixplan.Piece, j Job, hasAudio bool, out string) []string {
	d := num(p.Seconds() + p.Tail)
	args := []string{}
	if p.Clip.Image && j.Director {
		args = append(args, "-i", p.Clip.Path)
	} else if p.Clip.Image {
		args = append(args, "-loop", "1", "-framerate", strconv.Itoa(fps), "-t", d, "-i", p.Clip.Path)
	} else {
		if p.Clip.Seconds > 0 || p.In > 0 {
			args = append(args, "-ss", num(p.In), "-t", num(p.Seconds()+spare(p)))
		}
		args = append(args, "-i", p.Clip.Path)
	}
	args = append(args, "-f", "lavfi", "-t", d, "-i", "anullsrc=r=44100:cl=stereo")
	extra := ""
	if p.Tail > 0 { // hold the last frame where the shot has no more
		extra = ",tpad=stop_mode=clone:stop_duration=" + num(p.Tail)
	}
	if p.Frames > 0 {
		extra += ",tpad=stop_mode=clone:stop_duration=0.2"
	}
	if p.Punch {
		extra += punchFilter(j)
	}
	extra = variedFilter(p, j) + extra
	video := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,%s,setsar=1,fps=%d%s,format=yuv420p[v]", j.Width, j.Height, cropFilter(p, j.Width, j.Height), fps, extra)
	if p.Clip.Image && j.Director {
		video = photoFilter(p, j)
	}
	audio := "1:a"
	if j.KeepOriginal && hasAudio && !p.Clip.Image {
		audio = "0:a:0"
	}
	if p.Frames > 0 { // exactly these, for parts
		video = strings.TrimSuffix(video, "format=yuv420p[v]") + plainColour + "[v]"
		d = num(p.Seconds() + p.Tail + 0.1)
	}
	args = append(args, "-filter_complex", video, "-map", "[v]", "-map", audio, "-t", d)
	if p.Frames > 0 {
		args = append(args, "-frames:v", strconv.Itoa(p.Frames))
	}
	return append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-threads", threads,
		"-c:a", "aac", "-ar", "44100", "-ac", "2", "-b:a", "128k", out)
}

// finalArgs joins the segments (cut, or cross-faded for 电影色调), grades
// 电影色调, burns the subtitles in and mixes the sound: the segments' own
// (quieter under a 配音), the 配音 and the looped music, all to the cut's
// length.
func finalArgs(j Job, segs []string, lengths []float64, total float64, subs, fontsDir, out string) []string {
	args, graph := []string{}, []string{}
	n := len(segs)
	if j.picture != "" { // one input more: the pictures, then each one's sound
		args = append(args, "-f", "concat", "-safe", "0", "-i", j.picture)
	}
	for _, s := range segs {
		if j.picture != "" {
			args = append(args, "-vn")
		}
		args = append(args, "-i", s)
	}
	fade := j.overlap()
	switch {
	case j.picture != "":
		graph = append(append(graph, fmt.Sprintf("[0:v]setpts=N/(%d*TB),fps=%d[vc]", fps, fps)), seamSound(j.Seams, 1)...)
		n++
	case n == 1:
		graph = append(graph, "[0:v]null[vc]", "[0:a]anull[ac]")
	case fade > 0:
		v, a, offset := "[0:v]", "[0:a]", 0.0
		for i := 1; i < n; i++ {
			offset += lengths[i-1] - fade
			nv, na := fmt.Sprintf("[v%d]", i), fmt.Sprintf("[a%d]", i)
			if i == n-1 {
				nv, na = "[vc]", "[ac]"
			}
			graph = append(graph, fmt.Sprintf("%s[%d:v]xfade=transition=fade:duration=%s:offset=%s%s", v, i, num(fade), num(offset), nv),
				fmt.Sprintf("%s[%d:a]acrossfade=d=%s%s", a, i, num(fade), na))
			v, a = nv, na
		}
	default:
		inputs := ""
		for i := range segs {
			inputs += fmt.Sprintf("[%d:v][%d:a]", i, i)
		}
		graph = append(graph, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[vc][ac]", inputs, n))
	}
	look := colours(j)
	if j.Director && total >= 2 {
		look = append(look, "fade=t=out:st="+num(total-0.16)+":d=0.16")
	}
	if subs != "" {
		sub := "subtitles=filename=" + filterPath(subs)
		if fontsDir != "" { // the font's own file: no fontconfig needed
			sub += ":fontsdir=" + filterPath(fontsDir)
		}
		look = append(look, sub)
	}
	if len(look) == 0 {
		look = []string{"null"}
	}
	mix, next := []string{"[ac]"}, n
	if j.Logo == "" {
		graph = append(graph, "[vc]"+strings.Join(look, ",")+"[vout]")
	} else {
		args = append(args, "-i", j.Logo)
		size, pad := min(j.Width, j.Height)/6, min(j.Width, j.Height)/28
		graph = append(graph, "[vc]"+strings.Join(look, ",")+"[base]",
			fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,format=rgba[logo]", next, size, size),
			fmt.Sprintf("[base][logo]overlay=main_w-overlay_w-%d:%d:repeatlast=1[vout]", pad, pad))
		next++
	}
	if j.CutSound != "" && len(j.CutAt) > 0 {
		args = append(args, "-i", j.CutSound)
		graph, mix, next = append(graph, cutSounds(j, next)...), append(mix, "[cuts]"), next+1
	}
	// A film ducks its music under the 配音 (smoothly back up after each line)
	// and limits the final mix so loud parts never clip.
	film := j.Style == "auto" && j.Narration != "" && j.Music != ""
	if j.Narration != "" {
		args = append(args, "-i", j.Narration)
		tempo := ""
		if j.NarrationSpeed > 1 {
			tempo = "atempo=" + num(j.NarrationSpeed) + ","
		}
		label := "[nar]"
		if film {
			label = "[narall]"
		}
		graph = append(graph, fmt.Sprintf("[%d:a]aresample=44100,%satrim=0:%s,asetpts=PTS-STARTPTS%s", next, tempo, num(total), label))
		if film {
			graph = append(graph, "[narall]asplit=2[nar][key]", "[key]apad[keyp]")
		}
		mix, next = append(mix, "[nar]"), next+1
		if j.KeepOriginal {
			graph = append(graph, "[ac]volume=0.35[acq]")
			mix[0] = "[acq]"
		}
	}
	if j.musicLed() {
		graph = append(graph, "[ac]volume=0.3[acq]")
		mix[0], j.MusicVolume = "[acq]", j.MusicVolume*3
	}
	if j.Music != "" {
		args = append(args, "-stream_loop", "-1", "-i", j.Music)
		fadeOut := math.Min(2, total/4)
		label := "[mus]"
		if film {
			label = "[musraw]"
		}
		graph = append(graph, fmt.Sprintf("[%d:a]aresample=44100,atrim=0:%s,asetpts=PTS-STARTPTS,volume=%s,afade=t=out:st=%s:d=%s%s",
			next, num(total), num(math.Max(0, math.Min(1, j.MusicVolume))), num(math.Max(0, total-fadeOut)), num(fadeOut), label))
		if film {
			graph = append(graph, "[musraw][keyp]sidechaincompress=threshold=0.03:ratio=6:attack=30:release=450[mus]")
		}
		mix = append(mix, "[mus]")
	}
	if len(mix) == 1 {
		graph = append(graph, mix[0]+"anull[aout]")
	} else {
		limit := ""
		if j.Style == "auto" || j.CutSound != "" {
			limit = ",alimiter=limit=0.95:level=false"
		}
		graph = append(graph, fmt.Sprintf("%samix=inputs=%d:duration=first:normalize=0%s[aout]", strings.Join(mix, ""), len(mix), limit))
	}
	return append(args, "-filter_complex", strings.Join(graph, ";"), "-map", "[vout]", "-map", "[aout]", "-t", num(total),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-threads", threads, "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", out)
}
