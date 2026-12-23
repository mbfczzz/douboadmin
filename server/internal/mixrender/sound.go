package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"math"
	"os/exec"
	"strings"
)

const stereo = "aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,asetpts=PTS-STARTPTS"

// EditSound copies the complete video stream. Only audio is encoded.
func (t Tools) EditSound(ctx context.Context, source string, inputs []string, out string, in core.JobInput) (float64, error) {
	seconds, err := t.Duration(ctx, source)
	if err != nil || seconds > float64(in.Duration)+0.1 {
		return 0, &InputError{Cause: "原片时长无效"}
	}
	mix := in.Mix
	action := mix.Sound.Action
	args := []string{"-i", source}
	for _, path := range inputs {
		if action == "music" {
			args = append(args, "-stream_loop", "-1")
		}
		args = append(args, "-i", path)
	}
	var graph string
	made := mix.SoundModel != ""
	if made && (len(inputs) != 1 || !t.HasAudio(ctx, inputs[0])) {
		return 0, &InputError{Cause: "生成的内容没有声音，请重试"}
	}
	switch action {
	case "redub", "translate", "cast":
		if made { // already timed to the picture: any change of speed would shift it
			graph = "[1:a:0]" + stereo + "[sound]"
			break
		}
		graph, err = t.dialogue(ctx, inputs, seconds)
	case "effects", "music":
		if len(inputs) != 1 || !t.HasAudio(ctx, inputs[0]) {
			return 0, &InputError{Cause: "请添加有声音的音频"}
		}
		graph = soundtrack(mix, seconds, mix.KeepOriginalAudio && t.HasAudio(ctx, source))
	case "separate":
		if made { // the part kept, as the sound model made it
			graph = "[1:a:0]" + stereo + "[sound]"
			break
		}
		channels, probeErr := t.probe(ctx, "-select_streams", "a:0", "-show_entries", "stream=channels", "-of", "csv=p=0", source)
		if probeErr != nil || channels != "2" {
			return 0, &InputError{Cause: "分离需要双声道立体声视频"}
		}
		graph = "[0:a:0]" + stereo + "," + centerFilter(mix.Sound.Stem == "vocal") + "[sound]"
	default:
		return 0, &InputError{Cause: "声音编辑方式无效"}
	}
	if err != nil {
		return 0, err
	}
	graph += ";[sound]apad,atrim=duration=" + num(seconds) + ",alimiter=limit=0.96:level=false:latency=1[final]"
	args = append(args, "-filter_complex", graph, "-map", "0:v:0", "-map", "[final]", "-t", num(seconds),
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", out)
	if err = t.run(ctx, args...); err != nil {
		return 0, err
	}
	if action == "separate" && !t.Audible(ctx, out) {
		if made {
			return 0, &InputError{Cause: "没有分离出有效声音，请换一段视频"}
		}
		return 0, &InputError{Cause: "没有分离出有效声音，请换一段立体声视频"}
	}
	return t.Duration(ctx, out)
}

func (t Tools) dialogue(ctx context.Context, inputs []string, seconds float64) (string, error) {
	if len(inputs) == 0 {
		return "", &InputError{Cause: "没有台词"}
	}
	var filters, labels []string
	total := 0.0
	for i, path := range inputs {
		length, err := t.Duration(ctx, path)
		if err != nil {
			return "", err
		}
		total += length
		label := fmt.Sprintf("[line%d]", i)
		filters = append(filters, fmt.Sprintf("[%d:a:0]%s%s", i+1, stereo, label))
		labels = append(labels, label)
	}
	rate := math.Max(1, total/seconds)
	if rate > 1.6 {
		return "", &InputError{Cause: "台词超出原片时长，请精简后再试"}
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=0:a=1,atempo=%s[sound]", strings.Join(labels, ""), len(inputs), num(rate)))
	return strings.Join(filters, ";"), nil
}

func soundtrack(mix *core.MixInput, seconds float64, original bool) string {
	delay := int(math.Round(mix.Sound.Start * 1000))
	source := "[1:a:0]" + stereo
	if mix.SoundModel != "" && mix.Sound.Action == "effects" && !mix.Sound.Full {
		source += leadIn // heard at the time chosen, not after the model's own pause
	}
	added := fmt.Sprintf("%s,adelay=%d|%d,asetpts=N/SR/TB,atrim=duration=%s,volume=%s", source, delay, delay, num(seconds), num(mix.MusicVolume))
	music := mix.Sound.Action == "music"
	if music {
		fade := math.Min(0.5, (seconds-mix.Sound.Start)/2)
		added += fmt.Sprintf(",afade=t=in:st=%s:d=%s,afade=t=out:st=%s:d=%s", num(mix.Sound.Start), num(fade), num(seconds-fade), num(fade))
	}
	if !original {
		return added + "[sound]"
	}
	base := "[0:a:0]" + stereo + ",apad,atrim=duration=" + num(seconds)
	if music {
		// Duck the added bed under loud speech while keeping the source at unity.
		return base + "[base];[base]asplit[original][key];" + added + "[bed];[bed][key]sidechaincompress=threshold=0.04:ratio=5:attack=15:release=300[added];[original][added]amix=inputs=2:duration=first:normalize=0[sound]"
	}
	return base + "[original];" + added + "[added];[original][added]amix=inputs=2:duration=first:normalize=0[sound]"
}

// Estimate centre energy per frequency bin from the stereo sum and
// difference. A centre-panned instrument can still bleed into the voice.
func centerFilter(vocal bool) string {
	const mask = "max(0,1-sqrt(((real(b,0)-real(b,1))^2+(imag(b,0)-imag(b,1))^2)/((real(b,0)+real(b,1))^2+(imag(b,0)+imag(b,1))^2+1e-12)))"
	part := func(component, channel string) string {
		mid := "(" + component + "(b,0)+" + component + "(b,1))*0.5*" + mask
		if vocal {
			return mid
		}
		return channel + "-" + mid
	}
	return "afftfilt=win_size=2048:overlap=0.75:real='" + part("real", "re") + "':imag='" + part("imag", "im") + "'"
}

// Audible: the file has sound, and it is not silence.
func (t Tools) Audible(ctx context.Context, path string) bool {
	// At 8 kHz the entire check is under 2 MiB for a minute of stereo.
	data, err := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-v", "error", "-i", path, "-vn", "-ar", "8000", "-f", "s16le", "-").Output()
	if err != nil {
		return false
	}
	for i := 1; i < len(data); i += 2 {
		sample := int16(data[i-1]) | int16(data[i])<<8
		if sample > 32 || sample < -32 {
			return true
		}
	}
	return false
}
