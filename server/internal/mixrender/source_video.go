package mixrender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"strings"

	"doubo/server/internal/faces"
)

// The source video of a job is made ready on this server before a model gets
// it (provider/source_video.go): faces hidden, its pictures at an even rate.

// SourceVideo is what a video says of its picture.
type SourceVideo struct {
	Width, Height int     // as it is shown, any turn of it applied, both even
	Rate          float64 // pictures a second, on average
	Seconds       float64 // how long they go on
	colours       []string
	stretched     bool   // its points are no squares
	Look          string // how one out of shape is fitted, "" for no change (source_fit.go)
}

// SourceVideo reads it from the file.
func (t Tools) SourceVideo(ctx context.Context, path string) (v SourceVideo, err error) {
	frame, err := t.subtitleInfo(ctx, path)
	if err != nil {
		return v, err
	}
	v.Width, v.Height = frame.Width/2*2, frame.Height/2*2
	data, err := t.probe(ctx, "-select_streams", "v:0", "-show_entries", "stream=avg_frame_rate,sample_aspect_ratio,duration,color_space,color_primaries,color_transfer:format=duration", "-of", "json", path)
	if err != nil {
		return v, err
	}
	var said struct {
		Streams []struct {
			Rate      string `json:"avg_frame_rate"`
			Points    string `json:"sample_aspect_ratio"`
			Duration  string
			Space     string `json:"color_space"`
			Primaries string `json:"color_primaries"`
			Transfer  string `json:"color_transfer"`
		}
		Format struct{ Duration string }
	}
	if json.Unmarshal([]byte(data), &said) != nil || len(said.Streams) == 0 {
		return v, &InputError{Cause: "读不出画面"}
	}
	s := said.Streams[0]
	if v.Seconds, _ = strconv.ParseFloat(s.Duration, 64); v.Seconds <= 0 {
		v.Seconds, _ = strconv.ParseFloat(said.Format.Duration, 64)
	}
	if v.Rate = ratio(s.Rate, "/"); v.Rate <= 0 || v.Seconds <= 0 {
		return v, &InputError{Cause: "读不出帧率或时长"}
	}
	// (577:576 and the like come from rounding a size, nobody sees them.)
	points := ratio(s.Points, ":")
	v.stretched = points > 0 && math.Abs(points-1) > 0.02
	switch s.Transfer { // FFmpeg calls them otherwise where it is told than where it tells
	case "bt470m":
		s.Transfer = "gamma22"
	case "bt470bg":
		s.Transfer = "gamma28"
	}
	for option, value := range map[string]string{"-colorspace": s.Space, "-color_primaries": s.Primaries, "-color_trc": s.Transfer} {
		if value != "" && value != "unknown" && value != "reserved" && value != "gbr" {
			v.colours = append(v.colours, option, value)
		}
	}
	t.fit(ctx, path, &v)
	return v, nil
}

// ratio is a over b of "a/b", 0 where it says nothing.
func ratio(text, over string) float64 {
	a, b, _ := strings.Cut(text, over)
	n, _ := strconv.ParseFloat(a, 64)
	if d, _ := strconv.ParseFloat(b, 64); d > 0 {
		return n / d
	}
	return 0
}

// Even: there are as many pictures in each second as in the next, a whole
// number of them.
func (v SourceVideo) Even() bool { return v.Rate == math.Trunc(v.Rate) }

// even is that number for a copy, one that every model takes.
func (v SourceVideo) even() int { return int(min(60, max(24, math.Round(v.Rate)))) }

// pictures is how many a copy has: never longer than the source, whose length
// may be all that its model takes.
func (v SourceVideo) pictures() string {
	return strconv.Itoa(max(1, int(v.Seconds*float64(v.even())+0.01)))
}

// sourcePictures is the command that hands over a source's pictures, raw.
func (t Tools) sourcePictures(ctx context.Context, path string, v SourceVideo, width, height int, format string) *exec.Cmd {
	return exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-v", "error", "-threads", threads, "-i", path, "-map", "0:v:0", "-an", "-sn",
		"-vf", fmt.Sprintf("fps=%d:start_time=0,%sscale=%d:%d,format=%s", v.even(), v.shown(), width, height, format), "-frames:v", v.pictures(), "-f", "rawvideo", "-")
}

// eachPicture calls do with every picture that a command hands over.
func eachPicture(cmd *exec.Cmd, size int, do func([]byte) error) (int, error) {
	from, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	var said bytes.Buffer
	cmd.Stderr = &said
	if err = cmd.Start(); err != nil {
		return 0, err
	}
	n, picture := 0, make([]byte, size)
	for {
		if _, end := io.ReadFull(from, picture); end != nil {
			break
		}
		if err = do(picture); err != nil {
			_ = cmd.Process.Kill()
			break
		}
		n++
	}
	if ended := cmd.Wait(); err == nil && ended != nil {
		err = ffmpegError(ended, &said)
	}
	if err == nil && n == 0 {
		err = &InputError{Cause: "读不出画面"}
	}
	return n, err
}

// ffmpegError is why FFmpeg ended, in its own words.
func ffmpegError(ended error, said *bytes.Buffer) error {
	return errors.New(strings.TrimSpace("ffmpeg " + ended.Error() + " " + tail(said.String(), 400)))
}

// lookSide is the short side of the pictures in which faces are looked for: one
// of a thirtieth of it is still found, and one that fills it is too.
const lookSide = 288

// Faces are those that show in a source video, each followed through its shot,
// picture by picture as a ReadyCopy has them.
func (t Tools) Faces(ctx context.Context, path string, v SourceVideo) (film faces.Film, err error) {
	if v.stretched { // raw pictures do not say so: the copy would come out squeezed
		return film, &InputError{Cause: "画面的像素不是正方形"}
	}
	width, height := fitShort(v.Width, v.Height, lookSide)
	scan := faces.NewScan(width, height, float64(v.even()))
	if _, err = eachPicture(t.sourcePictures(ctx, path, v, width, height, "gbrp"), 3*width*height, func(picture []byte) error {
		scan.Add(picture)
		return ctx.Err()
	}); err != nil {
		return film, err
	}
	return scan.Film(), nil
}

// ReadyCopy writes a source video as its model is to have it: at an even rate,
// and without its sound when silent. The faces of hide are hidden, and what comes
// before its film gives way to the first picture of that.
func (t Tools) ReadyCopy(ctx context.Context, path, out string, v SourceVideo, hide faces.Film, silent bool) error {
	encode := append([]string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p", "-threads", threads}, v.colours...)
	encode = append(encode, "-movflags", "+faststart", "-f", "mp4", out)
	sound := func(input string) []string {
		if silent {
			return []string{"-an"}
		}
		return []string{"-map", input + ":a:0?", "-c:a", "copy"}
	}
	if len(hide.Tracks) == 0 {
		args := append([]string{"-i", path, "-map", "0:v:0", "-vf", fmt.Sprintf("fps=%d:start_time=0,%sscale=%d:%d,format=yuv420p", v.even(), v.shown(), v.Width, v.Height), "-frames:v", v.pictures()}, sound("0")...)
		return t.run(ctx, append(args, encode...)...)
	}
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", fmt.Sprintf("%dx%d", v.Width, v.Height), "-r", strconv.Itoa(v.even()), "-i", "pipe:0",
		"-i", path, "-map", "0:v:0"}, sound("1")...)
	write := exec.CommandContext(ctx, t.FFmpeg, append(args, encode...)...)
	var said bytes.Buffer
	write.Stderr = &said
	to, err := write.StdinPipe()
	if err != nil {
		return err
	}
	if err = write.Start(); err != nil {
		return err
	}
	at := 0
	_, err = eachPicture(t.sourcePictures(ctx, path, v, v.Width, v.Height, "yuv420p"), v.Width*v.Height*3/2, func(picture []byte) (end error) {
		times := 1
		if at == hide.Opening {
			times += at
		}
		if at >= hide.Opening {
			faces.Cover(picture, v.Width, v.Height, faces.At(hide.Tracks, at))
			for ; times > 0 && end == nil; times-- {
				_, end = to.Write(picture)
			}
		}
		at++
		return end
	})
	_ = to.Close()
	if ended := write.Wait(); ended != nil {
		err = ffmpegError(ended, &said)
	}
	return err
}
