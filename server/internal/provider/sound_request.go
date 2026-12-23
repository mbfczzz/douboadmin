package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"fmt"
	"math"
)

// The relay's sound model (Seed Audio), POST /v1/audio/generations. Its
// fields differ by mode and it refuses any other.

const soundTail = 3 // seconds of cap over the length asked, so an ending is not cut

const soundVideo = "@video_file_1" // how a prompt names the video sent

// soundRequest is one turn as the relay takes it.
func soundRequest(in core.JobInput, key string, videos []string) (string, map[string]any, error) {
	body := map[string]any{"model": key, "mode": in.Mode}
	if len(videos) > 0 {
		body["video_file_1"] = videos[0]
	}
	switch in.Mode {
	case core.SoundDub:
		body["prompt"] = in.Prompt
		if len(videos) == 0 && in.Duration > 0 {
			body["max_duration_seconds"] = min(in.Duration, 360)
		}
	case core.SoundTranslate:
		if in.Mix != nil && in.Mix.Sound != nil {
			body["target_language"] = core.SoundLanguageCode(in.Mix.Sound.Language)
		}
		if len(videos) != 1 || body["target_language"] == nil || body["target_language"] == "" {
			return "", nil, fmt.Errorf("视频翻译需要原视频和目标语言")
		}
	case core.SoundSeparate:
		body["prompt"] = in.Prompt
		if len(videos) != 1 {
			return "", nil, fmt.Errorf("声音分离需要原视频")
		}
	default:
		return "", nil, fmt.Errorf("声音生成方式不受支持")
	}
	return "/v1/audio/generations", body, nil
}

// dubAsk is a sound made from words alone, for seconds of it. The cap bounds
// what the supplier may make and bill; it does not set the length.
func dubAsk(prompt string, seconds float64) core.JobInput {
	return core.JobInput{Mode: core.SoundDub, Prompt: prompt, Duration: int(math.Ceil(seconds)), Assets: []string{}}
}

// soundPart names a sound edit's turn, and so its failure message.
func soundPart(track *core.SoundTrack) string {
	if mode := track.SoundMode(); mode == core.SoundDub {
		return "sound"
	}
	return track.Action
}

// soundAsk is what a sound edit asks of its sound model.
func soundAsk(j core.Job, video media.MixAsset) core.JobInput {
	track := j.Input.Mix.Sound
	watched := core.JobInput{Mode: track.SoundMode(), Assets: []string{video.ID}}
	left := video.Seconds - track.Start
	switch {
	case track.Action == "translate":
		watched.Mix = &core.MixInput{Sound: &core.SoundTrack{Language: track.Language}}
	case track.Action == "separate":
		watched.Prompt = "只输出一条音轨，时长和原片一致：只留人物说话和演唱的人声，去掉音乐、音效和环境声。"
		if track.Stem == "backing" {
			watched.Prompt = "只输出一条音轨，时长和原片一致：去掉人物说话和演唱的人声，留下背景音乐、音效和环境声。"
		}
	case track.Full && core.SoundVideo(video.Seconds, video.Size):
		watched.Prompt = fmt.Sprintf("看 %s 的画面，为它生成一整条新音轨，约%d秒，从头配到尾。动作声对准画面里动作发生的时刻，环境声自然连贯。不要带上视频原来的声音。只有引号里的话才读出来，没有引号就不要人声。没有要求时不要背景音乐。\n要求：%s",
			soundVideo, int(math.Ceil(video.Seconds)), j.Input.Prompt)
	case track.Full:
		return dubAsk(fmt.Sprintf("为一条约%d秒的视频生成一整条音轨，从第0秒开始，总长不变。按下面写的时间点出声，动作声对准时间，环境声自然连贯。没有写到的声音不要加。只有引号里的话才读出来，没有引号就不要人声。\n%s", int(math.Ceil(left)), j.Input.Prompt), left+soundTail)
	case track.Action == "effects":
		return dubAsk("生成一个音效，不超过10秒，一开始就出声，干净清晰，不要背景音乐、人声和旁白。音效："+j.Input.Prompt, core.EffectSeconds)
	default:
		return dubAsk(fmt.Sprintf("生成约%d秒的背景音乐，只要器乐，不要人声、歌词和旁白，结尾自然收住。音乐：%s", int(math.Ceil(left)), j.Input.Prompt), left+soundTail)
	}
	return watched
}
