package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// One clip of a 后期 job: its stretch of the picture made the common frame,
// with its own sound, the sound made instead of it, and what is laid over.

// postShape is the first clip's frame (or the ratio asked for, with its short
// side) at the rate all clips have, else 30. long: what comes out is long
// (longPost), and is kept to longShort.
func (t Tools) postShape(ctx context.Context, p Post, long bool) (postShape, error) {
	first, err := t.subtitleInfo(ctx, p.Clips[0].Path)
	if err != nil {
		return postShape{}, err
	}
	s, most := postShape{}, postShort
	if long {
		most = longShort
	}
	s.width, s.height = fitShort(first.Width, first.Height, most)
	if p.Ratio != "" {
		s.width, s.height = ratioFrame(p.Ratio, min(s.width, s.height))
	}
	for i, c := range p.Clips {
		rate, fps := t.frameRate(ctx, c.Path)
		if i > 0 && math.Abs(fps-s.fps) > 0.01 {
			rate, fps = "30", 30
			s.rate, s.fps = rate, fps
			break
		}
		s.rate, s.fps = rate, fps
	}
	return s, nil
}

// frameRate is a video's own rate; one that is no usual one plays at 30.
func (t Tools) frameRate(ctx context.Context, path string) (string, float64) {
	text, err := t.probe(ctx, "-select_streams", "v:0", "-show_entries", "stream=avg_frame_rate", "-of", "csv=p=0", path)
	over, under, _ := strings.Cut(strings.TrimSuffix(text, ","), "/")
	n, _ := strconv.ParseFloat(over, 64)
	d, _ := strconv.ParseFloat(under, 64)
	if err == nil && d > 0 {
		for _, usual := range []struct {
			rate string
			fps  float64
		}{{"24", 24}, {"25", 25}, {"30", 30}, {"24000/1001", 24000. / 1001}, {"30000/1001", 30000. / 1001}} {
			if math.Abs(n/d-usual.fps) < 0.01 {
				return usual.rate, usual.fps
			}
		}
	}
	return "30", 30
}

// fitShort keeps a frame's shape with even sides, the short one no longer
// than most.
func fitShort(width, height, most int) (int, int) {
	if short := min(width, height); short > most {
		width, height = width*most/short, height*most/short
	}
	return max(2, width/2*2), max(2, height/2*2)
}

func ratioFrame(ratio string, short int) (int, int) {
	var w, h int
	if _, err := fmt.Sscanf(ratio, "%d:%d", &w, &h); err != nil || w <= 0 || h <= 0 {
		return short, short
	}
	if w > h {
		return short * w / h / 2 * 2, short
	}
	return short, short * h / w / 2 * 2
}

// clipSound is a clip's inputs, the video first, and the graph up to its
// sound (still to be followed by one more filter).
func (t Tools) clipSound(ctx context.Context, c PostClip, loud core.PostLevels, seconds float64) (args []string, graph string) {
	files := -1
	cut := func(path string) string {
		args = append(args, "-ss", num(c.From), "-t", num(seconds), "-i", path)
		files++
		return fmt.Sprintf("[%d:a:0]%s", files, stereo)
	}
	own := cut(c.Path)
	fill := ",apad,atrim=duration=" + num(seconds)
	base, heard := "anullsrc=r=44100:cl=stereo,atrim=duration="+num(seconds), false
	switch {
	case c.Mute:
	case c.Sound != "":
		base, heard = cut(c.Sound)+level(loud.Own)+fill, true
	case t.HasAudio(ctx, c.Path):
		base, heard = own+level(loud.Own)+fill, true
	}
	if c.Effects == "" {
		return args, base + ","
	}
	added := cut(c.Effects) + level(loud.Effects) + fill
	if !heard {
		return args, added + ","
	}
	// What is made stays under loud speech, and the speech as loud as it was.
	return args, base + ",asplit[own][key];" + added + "[made];[made][key]sidechaincompress=threshold=0.05:ratio=4:attack=15:release=250[low];[own][low]amix=inputs=2:duration=first:normalize=0,"
}

const limiter = ",alimiter=limit=0.96:level=false:latency=1"

// level makes a sound that much louder, held below where it would break.
func level(times float64) string {
	switch {
	case times <= 0 || times == 1:
		return ""
	case times < 1:
		return ",volume=" + num(times)
	}
	return ",volume=" + num(times) + limiter
}

func (t Tools) postClip(ctx context.Context, p Post, i int, s postShape, out string) (float64, error) {
	c := p.Clips[i]
	seconds := c.To - c.From
	frame, err := t.subtitleInfo(ctx, c.Path)
	if err != nil {
		return 0, err
	}
	frames := max(1, int(math.Round(seconds/p.Speed*s.fps)))
	length := float64(frames) / s.fps
	picture := eraseFilter(frame, c) + "setpts=(PTS-STARTPTS)/" + num(p.Speed) + ",fps=" + s.rate + "," + s.fit(frame, p.Crop)
	picture += ",setsar=1,tpad=stop_mode=clone:stop_duration=1"
	args, sound := t.clipSound(ctx, c, p.Levels, seconds)
	if p.Speed != 1 {
		sound += "atempo=" + num(p.Speed) + ","
	}
	sound += "apad,atrim=duration=" + num(length)
	if p.Fade && i > 0 {
		picture += ",fade=t=in:st=0:d=" + num(postFade)
		sound += ",afade=t=in:st=0:d=" + num(postFade)
	}
	if p.Fade && i < len(p.Clips)-1 {
		picture += ",fade=t=out:st=" + num(max(0, length-postFade)) + ":d=" + num(postFade)
		sound += ",afade=t=out:st=" + num(max(0, length-postFade)) + ":d=" + num(postFade)
	}
	quality := "18"
	if len(p.Captions) > 0 || p.Title != "" || p.Logo != nil || len(p.Look) > 0 {
		quality = "16" // encoded once more with these on it
	}
	args = append(args, "-filter_complex", "[0:v:0]"+picture+",format=yuv420p[v];"+sound+"[a]", "-map", "[v]", "-map", "[a]",
		"-frames:v", strconv.Itoa(frames), "-c:v", "libx264", "-preset", "veryfast", "-crf", quality, "-bf", "0", "-threads", threads,
		"-c:a", "pcm_s16le", out)
	return length, t.run(ctx, args...)
}

// fit makes a picture the common frame: one of nearly its shape fills it,
// another is cropped to it or set over a blurred copy of itself.
func (s postShape) fit(f SubtitleFrame, crop bool) string {
	fill := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", s.width, s.height, s.width, s.height)
	shape := float64(f.Width) / float64(f.Height) * float64(s.height) / float64(s.width)
	if crop || math.Abs(math.Log(shape)) < 0.04 {
		return fill
	}
	w, h := max(2, s.width/4/2*2), max(2, s.height/4/2*2)
	blur := min(6, max(1, min(w, h)/8)) // no wider than a small frame's colour planes take
	return fmt.Sprintf("split[front][back];[back]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,boxblur=%d:2,scale=%d:%d,eq=brightness=-0.08[wide];"+
		"[front]scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2[whole];[wide][whole]overlay=(W-w)/2:(H-h)/2",
		w, h, w, h, blur, s.width, s.height, s.width, s.height)
}

// eraseFilter repairs the areas while they show, in the clip's own time.
func eraseFilter(frame SubtitleFrame, c PostClip) string {
	var b strings.Builder
	for _, area := range slices.Clone(c.Erase) {
		if area.End > 0 && area.End <= c.From || area.Start >= c.To {
			continue
		}
		b.WriteString(frame.repair(area))
		if area.End > 0 || area.Start > c.From {
			end := area.End
			if end == 0 {
				end = c.To
			}
			fmt.Fprintf(&b, ":enable='between(t,%s,%s)'", num(max(0, area.Start-c.From)), num(end-c.From))
		}
		b.WriteString(",")
	}
	return b.String()
}
