package mixrender

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
)

// Post is one 后期 job (core/post.go) with every file local: the clips made
// alike, joined, then their sound and words laid over in one pass. A video
// whose picture is not touched keeps its own, not encoded again.
type Post struct {
	Clips         []PostClip
	Ratio         string // "": the first clip's frame
	Whole         bool   // see core.PostEdit, as Joint and the moves (core/post_moves.go)
	Joint         string
	Reverse, Flip bool
	Turn          int
	Fades         string
	Texts         []core.PostText
	Paused        float64 // seconds of pauses its clips were cut by (去停顿): told to who asked, not used here
	Speed         float64
	Music         string // looped under it all
	MusicVolume   float64
	Narration     string // read from the start
	NarrationRate float64
	Captions      []mixplan.Caption
	CaptionStyle  string
	Track         *core.SubtitleTrack
	Title         string
	Levels        core.PostLevels
	Look          []string       // core's, one after another
	Logo          *core.PostLogo // Image: its file
	Dir           string
}

// PostClip is a stretch of one video; Sound and Effects are as long as the
// whole video, not the stretch.
type PostClip struct {
	Path string
	// Piece: it goes on from the one before it with no joint, a piece of the
	// same clip (去停顿 cuts one into several). The sound of a piece, and of
	// what a piece follows, is eased in and out, so no such cut clicks.
	Piece bool
	Clean bool // the hiss under its own sound taken down
	// Picture is the video this one was before subtitles were put on it
	// here, second for second: that one's picture is shown, not this one's.
	Picture  string
	From, To float64 // seconds; To 0: its end
	Erase    []core.SubtitleRemoval
	Sound    string // heard instead of its own
	Mute     bool
	Effects  string // laid over its sound
}

const (
	postFade  = 0.35 // seconds, out and in again
	postShort = 1080 // the short side at most
	// A long film is encoded at 720: at 1080 its two passes take three times
	// its length on two threads, and the round would end before it is done.
	longPost, longShort = 120, 720
)

// postShape is the frame everything is made to.
type postShape struct {
	width, height int
	rate          string // frames a second, as FFmpeg writes it
	fps           float64
}

func (t Tools) Post(ctx context.Context, p Post, out string) (float64, error) {
	if len(p.Clips) == 0 {
		return 0, &InputError{Cause: "没有视频"}
	}
	if p.Speed <= 0 {
		p.Speed = 1
	}
	for _, sound := range p.sounds() { // each is read as a sound: one without any would stop FFmpeg with no reason a user could act on
		if !t.HasAudio(ctx, sound) {
			return 0, &InputError{Cause: "配上去的声音文件里没有声音"}
		}
	}
	for i := range p.Clips {
		c := &p.Clips[i]
		seconds, err := t.Duration(ctx, c.Path)
		if err != nil {
			return 0, err
		}
		if c.To <= 0 || c.To > seconds {
			c.To = seconds
		}
		if c.To-c.From < 0.1 {
			return 0, &InputError{Cause: "剪辑时间无效"}
		}
		if len(p.Clips) == 1 && p.Ratio == "" && p.Speed == 1 && len(c.Erase) == 0 && c.From == 0 && c.To > seconds-0.05 && !p.Reverse && !p.Flip && p.Turn == 0 {
			return t.soundOver(ctx, p, *c, out)
		}
	}
	length := 0.0
	for _, c := range p.Clips {
		length += (c.To - c.From) / p.Speed
	}
	shape, err := t.postShape(ctx, p, length > longPost)
	if err != nil {
		return 0, err
	}
	made, part := make([]piece, len(p.Clips)), 0
	for i := range p.Clips {
		if i > 0 && !p.Clips[i].Piece {
			part++
		}
		made[i] = piece{file: filepath.Join(p.Dir, fmt.Sprintf("clip%03d.mov", i)), part: part}
		if made[i].seconds, err = t.postClip(ctx, p, i, shape, made[i].file); err != nil {
			return 0, err
		}
		if p.Reverse {
			if made[i].file, err = t.backwards(ctx, made[i], shape, p.Dir, i); err != nil {
				return 0, err
			}
		}
	}
	if p.Reverse { // the last of it plays first
		slices.Reverse(made)
	}
	inputs, total, err := t.joined(ctx, p, shape, made)
	if err != nil {
		return 0, err
	}
	return t.finish(ctx, p, shape, inputs, 0, total, out)
}

// shown is the file a clip's picture is taken from.
func (c PostClip) shown() string { return cmp.Or(c.Picture, c.Path) }

// sounds are the files laid in as sound: made for a clip, music, a reading.
func (p Post) sounds() (files []string) {
	for _, c := range p.Clips {
		files = append(files, c.Sound, c.Effects)
	}
	files = append(files, p.Narration)
	if p.MusicVolume > 0 {
		files = append(files, p.Music)
	}
	return slices.DeleteFunc(files, func(f string) bool { return f == "" })
}

// soundOver leaves the picture of a single video as it is.
func (t Tools) soundOver(ctx context.Context, p Post, c PostClip, out string) (float64, error) {
	frame, err := t.subtitleInfo(ctx, c.shown())
	if err != nil {
		return 0, err
	}
	total := c.To
	sound := filepath.Join(p.Dir, "sound.mov")
	args, graph := t.clipSound(ctx, c, p.Levels, total)
	args = append(args, "-filter_complex", graph+"anull[a]", "-map", "[a]", "-t", num(total), "-c:a", "pcm_s16le", sound)
	if err := t.run(ctx, args...); err != nil {
		return 0, err
	}
	most := postShort
	if total > longPost { // only where something is laid over its picture: else that is copied as it is
		most = longShort
	}
	width, height := fitShort(frame.Width, frame.Height, most)
	return t.finish(ctx, p, postShape{width: width, height: height}, []string{"-i", c.shown(), "-i", sound}, 1, total, out)
}

// finish lays the music, the reading and what goes over the picture on what
// is joined: the picture of the first input, the sound of the last.
func (t Tools) finish(ctx context.Context, p Post, shape postShape, inputs []string, last int, total float64, out string) (float64, error) {
	args, next := inputs, last+1
	graph := []string{fmt.Sprintf("[%d:a:0]%s[talk0]", last, stereo)}
	talk := "[talk0]"
	if p.Narration != "" {
		args = append(args, "-i", p.Narration)
		tempo := level(p.Levels.Narration)
		if p.NarrationRate > 1 {
			tempo += ",atempo=" + num(p.NarrationRate)
		}
		graph = append(graph, fmt.Sprintf("[%d:a:0]%s%s,apad,atrim=duration=%s,asplit[read][key]", next, stereo, tempo, num(total)),
			talk+"[key]sidechaincompress=threshold=0.03:ratio=8:attack=20:release=350[under]",
			"[under][read]amix=inputs=2:duration=first:normalize=0[talk1]")
		talk, next = "[talk1]", next+1
	}
	if p.Music != "" && p.MusicVolume > 0 {
		args = append(args, "-stream_loop", "-1", "-i", p.Music)
		fade := math.Min(1.5, total/4)
		graph = append(graph, talk+"asplit[said][voice]",
			fmt.Sprintf("[%d:a:0]%s,atrim=duration=%s,volume=%s,afade=t=in:st=0:d=0.4,afade=t=out:st=%s:d=%s[bed]", next, stereo, num(total), num(min(1, p.MusicVolume)), num(total-fade), num(fade)),
			"[bed][voice]sidechaincompress=threshold=0.04:ratio=5:attack=15:release=300[low]",
			"[said][low]amix=inputs=2:duration=first:normalize=0[talk2]")
		talk, next = "[talk2]", next+1
	}
	graph = append(graph, talk+"apad,atrim=duration="+num(total)+fades(p.Fades, total, "afade")+limiter+"[a]")
	over, err := t.postPicture(p, shape, next, total)
	if err != nil {
		return 0, err
	}
	picture := []string{"-map", "0:v:0", "-c:v", "copy"}
	if len(over) > 0 {
		picture = []string{"-map", "[v]", "-c:v", "libx264", "-preset", "veryfast", "-crf", "19", "-threads", threads}
	}
	if graph = append(graph, over...); p.pictured() {
		args = append(args, "-i", p.Logo.Image)
	}
	args = append(append(args, "-filter_complex", strings.Join(graph, ";")), picture...)
	args = append(args, "-map", "[a]", "-sn", "-t", num(total), "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", out)
	if err := t.run(ctx, args...); err != nil {
		return 0, err
	}
	got, err := t.Duration(ctx, out)
	if err == nil && got > total && got-total < 0.1 { // a few AAC frames of padding
		got = total
	}
	return got, err
}
