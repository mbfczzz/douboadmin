package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

// Both the frame picker and the worker use the displayed (autorotated)
// picture. Never derive the rectangle from a cropped cover or thumbnail.
type SubtitleFrame struct {
	Width, Height int
	HasTrack      bool
	JPEG          []byte
	fills, clears bool // this FFmpeg can fill a box with the picture beside it (repair.go), take only letters out (repair_letters.go)
}

func (t Tools) subtitleInfo(ctx context.Context, src string) (SubtitleFrame, error) {
	data, err := t.probe(ctx, "-show_entries", "stream=codec_type,width,height:stream_side_data=rotation:stream_tags=rotate", "-of", "json", src)
	if err != nil {
		return SubtitleFrame{}, err
	}
	var info struct {
		Streams []struct {
			Kind          string `json:"codec_type"`
			Width, Height int
			Tags          struct{ Rotate string }
			Side          []struct{ Rotation int } `json:"side_data_list"`
		}
	}
	frame := SubtitleFrame{fills: t.CanFill, clears: t.CanClear}
	if err := json.Unmarshal([]byte(data), &info); err != nil {
		return frame, err
	}
	for _, stream := range info.Streams {
		if stream.Kind == "subtitle" {
			frame.HasTrack = true
		}
		if stream.Kind != "video" || frame.Width != 0 {
			continue
		}
		frame.Width, frame.Height = stream.Width, stream.Height
		var rotation int
		_, _ = fmt.Sscan(stream.Tags.Rotate, &rotation)
		for _, side := range stream.Side {
			if side.Rotation != 0 {
				rotation = side.Rotation
			}
		}
		if rotation%180 != 0 {
			frame.Width, frame.Height = frame.Height, frame.Width
		}
	}
	if frame.Width < 32 || frame.Height < 32 {
		return frame, &InputError{Cause: "视频画面尺寸无效"}
	}
	return frame, nil
}

// SubtitlePreview is one picture of a video as RemoveSubtitles would leave
// it (clean: as there).
func (t Tools) SubtitlePreview(ctx context.Context, src, clean, out string, at float64, box *core.SubtitleRemoval) (SubtitleFrame, error) {
	frame, err := t.subtitleInfo(ctx, src)
	if err != nil {
		return frame, err
	}
	filter, shown := "scale='min(720,iw)':'min(900,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2", src
	if box != nil && !box.TrackOnly {
		if clean != "" && t.added(ctx, src, clean, *box, at) {
			shown = clean
		} else { // as this picture has it: the video is not gone through for a preview
			filter = frame.repair(t.drawn(ctx, src, filepath.Dir(out), frame, *box, at), "", "") + "," + filter
		}
	}
	err = t.run(ctx, "-ss", num(at), "-i", shown, "-map", "0:v:0", "-frames:v", "1", "-an", "-sn", "-vf", filter, "-q:v", "5", out)
	if err == nil {
		frame.JPEG, err = os.ReadFile(out)
	}
	return frame, err
}

// RemoveSubtitles takes what is in the job's box out of a video. clean: the
// video it was before subtitles were put on it here ("": not known). Where
// it is they that are in the box, that one's picture is shown while the box
// is on, and nothing is repaired.
func (t Tools) RemoveSubtitles(ctx context.Context, src, clean, out string, in core.JobInput) (float64, error) {
	seconds, err := t.Duration(ctx, src)
	box := in.Mix.RemoveSubtitles
	if err != nil || seconds > float64(in.Duration)+0.1 || box == nil || !box.Valid(seconds) {
		return 0, &InputError{Cause: "视频时长或处理范围无效"}
	}
	frame, err := t.subtitleInfo(ctx, src)
	if err != nil {
		return 0, err
	}
	args := []string{"-i", src, "-map", "0:v:0", "-map", "0:a?", "-sn"}
	if box.TrackOnly {
		if !frame.HasTrack {
			return 0, &InputError{Cause: "未找到独立字幕轨"}
		}
		args = append(args, "-c", "copy")
	} else {
		end := box.End
		if end == 0 {
			end = seconds
		}
		when := "between(t," + num(box.Start) + "," + num(end) + ")"
		w, h := core.MixSize(in.Resolution, "16:9")
		if frame.Height > frame.Width {
			w, h = h, w
		}
		fit := fmt.Sprintf("scale='min(iw,%d)':'min(ih,%d)':force_original_aspect_ratio=decrease:force_divisible_by=2", w, h)
		if clean != "" && t.added(ctx, src, clean, *box, -1) {
			args = []string{"-i", src, "-i", clean, "-filter_complex", fmt.Sprintf("[1:v:0]scale=%d:%d,setsar=1[was];[0:v:0][was]overlay=enable='%s',%s[v]",
				frame.Width&^1, frame.Height&^1, when, fit), "-map", "[v]", "-map", "0:a?", "-sn"}
		} else {
			args = append(args, "-vf", frame.repair(t.drawn(ctx, src, filepath.Dir(out), frame, *box, -1), "", when)+","+fit)
		}
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-threads", threads, "-pix_fmt", "yuv420p", "-c:a", "copy")
	}
	if err := t.run(ctx, append(args, "-movflags", "+faststart", out)...); err != nil {
		return 0, err
	}
	length, err := t.Duration(ctx, out)
	if err == nil && math.Abs(length-seconds) > 0.25 {
		return 0, fmt.Errorf("处理前后时长不一致")
	}
	return length, err
}
