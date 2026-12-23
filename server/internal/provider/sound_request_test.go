package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"strings"
	"testing"
)

// The relay refuses a field that does not belong to the mode.
func TestSoundRequestsMatchTheRelay(t *testing.T) {
	video := media.MixAsset{ID: "v", Seconds: 11.3, Size: 1 << 20}
	seen := []core.Reference{{Type: "video", URL: "https://oss/v.mp4"}}
	job := func(track core.SoundTrack) core.Job {
		return core.Job{Input: core.JobInput{Prompt: "开门", Mix: &core.MixInput{SoundModel: "seed", Sound: &track}}}
	}
	short := video
	short.Seconds = 3
	for name, tc := range map[string]struct {
		track core.SoundTrack
		video media.MixAsset
		want  string // body's keys, besides model
		part  string
	}{
		"music":     {core.SoundTrack{Action: "music"}, video, "max_duration_seconds,mode=omni_dubbing,prompt", "约12秒"},
		"effect":    {core.SoundTrack{Action: "effects", Start: 2}, video, "max_duration_seconds,mode=omni_dubbing,prompt", "开门"},
		"whole":     {core.SoundTrack{Action: "effects", Full: true}, video, "mode=omni_dubbing,prompt,video_file_1", "看 @video_file_1"},
		"short":     {core.SoundTrack{Action: "effects", Full: true}, short, "max_duration_seconds,mode=omni_dubbing,prompt", "约3秒"},
		"translate": {core.SoundTrack{Action: "translate", Language: "西班牙语"}, video, "mode=video_translation,target_language=es-ES,video_file_1", ""},
		"vocal":     {core.SoundTrack{Action: "separate", Stem: "vocal"}, video, "mode=audio_separation,prompt,video_file_1", "只留人物"},
		"backing":   {core.SoundTrack{Action: "separate", Stem: "backing"}, video, "mode=audio_separation,prompt,video_file_1", "去掉人物"},
	} {
		ask := soundAsk(job(tc.track), tc.video)
		ask.Kind = "audio"
		refs := seen
		if len(ask.Assets) == 0 {
			refs = nil
		}
		path, body, err := Request(ask, "seed-audio-1.5", refs)
		if err != nil || path != "/v1/audio/generations" || body["model"] != "seed-audio-1.5" {
			t.Fatal(name, path, body, err)
		}
		raw, _ := json.Marshal(body)
		keys := []string{}
		for _, key := range []string{"max_duration_seconds", "mode", "prompt", "target_language", "video_file_1"} {
			switch v, ok := body[key]; {
			case ok && (key == "mode" || key == "target_language"):
				keys = append(keys, key+"="+v.(string))
			case ok:
				keys = append(keys, key)
			}
		}
		prompt, _ := body["prompt"].(string)
		if strings.Join(keys, ",") != tc.want || len(body) != len(keys)+1 || !strings.Contains(prompt, tc.part) {
			t.Errorf("%s: %s", name, raw)
		}
	}
	// 配音 by a tts- model is sent as before.
	path, body, _ := Request(core.JobInput{Kind: "audio", Prompt: "你好", Voice: "女声"}, "tts-1", nil)
	if path != "/v1/audio/speech" || body["input"] != "你好" || body["voice"] != "女声" || len(body) != 3 {
		t.Fatal(path, body)
	}
}

func TestATranslatedVideoIsReadFirst(t *testing.T) {
	res, err := Parse([]byte(`{"id":"task_1","status":"succeeded","data":[{"url":"https://cdn/film.mp4"},{"url":"https://cdn/voice.mp3"}]}`), "audio")
	if err != nil || res.Result != "https://cdn/film.mp4" {
		t.Fatal(res, err)
	}
}
