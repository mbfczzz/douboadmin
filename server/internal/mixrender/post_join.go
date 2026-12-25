package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The clips of a 后期 job, each made alike (post_clip.go), put together: one
// after another, or one becoming the next (xfade); and one played backwards.

// piece is a clip as it was made: its file, how long it is, and which of the
// film's clips it is a piece of.
type piece struct {
	file    string
	seconds float64
	part    int
}

// joints are core's overlapping joints as xfade names them.
var joints = map[string]string{core.PostDissolve: "fade", core.PostSlide: "slideleft", core.PostWipe: "wipeleft"}

const backChunk = 48 // frames turned around at once: all of them are held in memory

func encoded(quality string) []string {
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", quality, "-bf", "0", "-threads", threads, "-c:a", "pcm_s16le"}
}

// listed writes the files for the concat demuxer, each with its length.
func listed(dir, name string, pieces []piece) (string, float64, error) {
	var list strings.Builder
	total := 0.0
	for _, p := range pieces {
		total += p.seconds
		fmt.Fprintf(&list, "file '%s'\nduration %s\n", strings.ReplaceAll(p.file, "'", `'\''`), strconv.FormatFloat(p.seconds, 'f', 6, 64))
	}
	path := filepath.Join(dir, name)
	return path, total, os.WriteFile(path, []byte(list.String()), 0o600)
}

// joined is the input the whole film is read from, and how long it is. With
// an overlapping joint the pieces of each clip are first made one file, and
// those then run into each other, PostOverlap of the two shared.
func (t Tools) joined(ctx context.Context, p Post, s postShape, made []piece) ([]string, float64, error) {
	parts := [][]piece{}
	for i, m := range made {
		if i == 0 || m.part != made[i-1].part {
			parts = append(parts, nil)
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], m)
	}
	how := joints[p.Joint]
	if how == "" || len(parts) < 2 {
		list, total, err := listed(p.Dir, "clips.txt", made)
		return []string{"-f", "concat", "-safe", "0", "-i", list}, total, err
	}
	args, graph := []string{}, []string{}
	running, picture, sound := 0.0, "", ""
	for i, part := range parts {
		file, seconds := part[0].file, part[0].seconds
		if len(part) > 1 {
			list, total, err := listed(p.Dir, fmt.Sprintf("part%03d.txt", i), part)
			if err != nil {
				return nil, 0, err
			}
			file, seconds = filepath.Join(p.Dir, fmt.Sprintf("part%03d.mov", i)), total
			if err := t.run(ctx, "-f", "concat", "-safe", "0", "-i", list, "-c", "copy", file); err != nil {
				return nil, 0, err
			}
		}
		args = append(args, "-i", file)
		graph = append(graph, fmt.Sprintf("[%d:v:0]settb=AVTB,fps=%s,setpts=PTS-STARTPTS[v%d]", i, s.rate, i), fmt.Sprintf("[%d:a:0]%s[a%d]", i, stereo, i))
		if i == 0 {
			running, picture, sound = seconds, "[v0]", "[a0]"
			continue
		}
		graph = append(graph,
			fmt.Sprintf("%s[v%d]xfade=transition=%s:duration=%s:offset=%s[x%d]", picture, i, how, num(core.PostOverlap), num(max(0, running-core.PostOverlap)), i),
			fmt.Sprintf("%s[a%d]acrossfade=d=%s:c1=tri:c2=tri[y%d]", sound, i, num(core.PostOverlap), i))
		running, picture, sound = running+seconds-core.PostOverlap, fmt.Sprintf("[x%d]", i), fmt.Sprintf("[y%d]", i)
	}
	out := filepath.Join(p.Dir, "joined.mov")
	frames := max(1, int(math.Round(running*s.fps)))
	args = append(args, "-filter_complex", strings.Join(graph, ";"), "-map", picture, "-map", sound, "-frames:v", strconv.Itoa(frames))
	if err := t.run(ctx, append(append(args, encoded("16")...), out)...); err != nil {
		return nil, 0, err
	}
	return []string{"-i", out}, float64(frames) / s.fps, nil
}

// backwards is a clip played from its last frame to its first, its sound
// with it. A few frames are turned around at a time (a filter that does it
// holds them all), from the end, and the pieces put together again.
func (t Tools) backwards(ctx context.Context, m piece, s postShape, dir string, n int) (string, error) {
	frames := max(1, int(math.Round(m.seconds*s.fps)))
	chunks := []piece{}
	for end := frames; end > 0; end -= backChunk {
		start := max(0, end-backChunk)
		file := filepath.Join(dir, fmt.Sprintf("back%03d-%04d.mov", n, len(chunks)))
		long := float64(end-start) / s.fps
		// From a quarter of a frame before its first: the frame itself is in, the one before it is not.
		args := []string{"-ss", num(max(0, (float64(start)-0.25)/s.fps)), "-t", num(long + 0.5/s.fps), "-i", m.file,
			"-filter_complex", "[0:v:0]reverse,setpts=PTS-STARTPTS,format=yuv420p[v];[0:a:0]atrim=duration=" + num(long) + ",areverse,asetpts=PTS-STARTPTS,apad,atrim=duration=" + num(long) + "[a]",
			"-map", "[v]", "-map", "[a]", "-frames:v", strconv.Itoa(end - start)}
		if err := t.run(ctx, append(append(args, encoded("16")...), file)...); err != nil {
			return "", err
		}
		chunks = append(chunks, piece{file: file, seconds: long})
	}
	if len(chunks) == 1 {
		return chunks[0].file, nil
	}
	list, _, err := listed(dir, fmt.Sprintf("back%03d.txt", n), chunks)
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, fmt.Sprintf("back%03d.mov", n))
	return out, t.run(ctx, "-f", "concat", "-safe", "0", "-i", list, "-c", "copy", out)
}
