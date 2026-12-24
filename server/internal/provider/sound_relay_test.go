package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// soundRelay answers as the relay's documentation says: it takes only the
// fields of each mode, accepts a task (202), then reports its files.
type soundRelay struct {
	posts  []string // mode, or "speech"
	broken bool     // tasks fail
	length string   // of the result, when the relay says it
}

func (s *soundRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	send := func(code int, body string) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
	if r.Method == "GET" {
		if s.broken {
			send(200, `{"id":"task_1","status":"failed","error":{"code":5001,"type":"task_failed","message":"x"}}`)
			return
		}
		send(200, `{"id":"task_1","status":"succeeded","data":[{"url":"https://cdn.test/made.mp4"},{"url":"https://cdn.test/voice.mp3"}]`+s.length+`}`)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	mode, _ := body["mode"].(string)
	allowed := map[string][]string{
		"":                  {"input", "voice"},
		"omni_dubbing":      {"prompt", "video_file_1", "max_duration_seconds"},
		"video_translation": {"video_file_1", "target_language"},
		"audio_separation":  {"prompt", "video_file_1"},
	}[mode]
	video := body["video_file_1"] != nil
	ok := allowed != nil && (mode == "") == (r.URL.Path == "/v1/audio/speech") &&
		(mode == "" || r.URL.Path == "/v1/audio/generations") && !(video && body["max_duration_seconds"] != nil)
	for _, need := range allowed {
		ok = ok && (body[need] != nil || mode == "omni_dubbing" && need != "prompt")
	}
	for key := range body {
		ok = ok && (key == "model" || key == "mode" || slices.Contains(allowed, key))
	}
	if !ok {
		send(400, fmt.Sprintf(`{"error":{"code":5003,"type":"invalid_input","message":"%s %s"}}`, r.URL.Path, mode))
		return
	}
	if mode == "" {
		mode = "speech"
	}
	s.posts = append(s.posts, mode)
	send(202, `{"id":"task_1","status":"processing"}`)
}

// From submission to the wallet, through the real relay client: each sound
// is sent once, held at the most it may last, settled on the seconds it did,
// and given back when it fails.
func TestSoundsThroughTheRelayAndTheWallet(t *testing.T) {
	sound := func(track core.SoundTrack) core.JobInput {
		return core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"}, Prompt: "开门声",
			Mix: &core.MixInput{Style: "sound", SoundModel: "seed", MusicVolume: 0.5, Sound: &track}}
	}
	dub := core.SoundDub
	voiced := sound(core.SoundTrack{Action: "redub", Voices: []string{"女声"}})
	voiced.Mix.SoundModel, voiced.Mix.TTSModel = "", "tts"
	film := core.JobInput{Kind: "mix", Model: core.MixModelID, Prompt: "春天来了。", Assets: []string{"v", "p"}, Ratio: "9:16", Resolution: "720p", Duration: 30, Voice: "女声",
		Mix: &core.MixInput{Style: "clean", Narration: true, TTSModel: "tts", SoundModel: "seed", AIMusic: true, CutSounds: true, MusicVolume: 0.3}}
	post := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Voice: "vocal", Effects: "雨声", Narration: "你好"}, 20, "v")
	post.Mix.AIMusic = true
	read := postJob(core.PostEdit{Clips: []core.PostClip{{To: 9}}, Translate: "英语", Narration: "你好"}, 9, "v")
	read.Mix.TTSModel, read.Voice = "tts", "女声"
	plain := film
	plain.Mix = &core.MixInput{Style: "clean", KeepOriginalAudio: true}
	for name, tc := range map[string]struct {
		in    core.JobInput
		posts []string
		cost  int64 // held, and charged when the relay gives no length
		used  int64 // charged for 7.9 seconds
	}{
		"music":     {sound(core.SoundTrack{Action: "music"}), []string{dub}, 120, 40},
		"effect":    {sound(core.SoundTrack{Action: "effects", Start: 2}), []string{dub}, 50, 40},
		"whole":     {sound(core.SoundTrack{Action: "effects", Full: true}), []string{dub}, 480, 190},
		"translate": {sound(core.SoundTrack{Action: "translate", Language: "英语"}), []string{core.SoundTranslate}, 400, 160},
		"separate":  {sound(core.SoundTrack{Action: "separate", Stem: "vocal"}), []string{core.SoundSeparate}, 40, 20},
		"redub":     {voiced, []string{"speech"}, 200, 200},
		"mix":       {film, []string{"speech", dub, dub}, 400, 270},
		"plain mix": {plain, nil, 0, 0},
		"post":      {post, []string{core.SoundSeparate, dub, dub, dub}, 760, 290},
		"post read": {read, []string{core.SoundTranslate, "speech"}, 600, 360},
		"post cut":  {postJob(core.PostEdit{Clips: []core.PostClip{{From: 5}}, Speed: 2, Title: "春"}, 8, "v"), nil, 0, 0},
	} {
		for _, length := range []string{"", `,"audio_seconds":7.9`, "broken"} {
			broken := length == "broken"
			if broken && tc.cost == 0 {
				continue
			}
			s := store.NewMemory()
			for id, points := range map[string]float64{"tts": 2, "seed": 9} {
				key := map[string]string{"tts": "tts-1", "seed": "seed-audio-1.5"}[id]
				m := core.Model{ID: id, Key: key, Kind: "audio", Points: points, Published: true, Available: true}
				if _, err := s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0); err != nil {
					t.Fatal(err)
				}
			}
			video := media.Asset{Type: "video/mp4", Duration: 20, Size: 1 << 20}
			if _, err := s.Put(t.Context(), "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(video)}, 0); err != nil {
				t.Fatal(err)
			}
			hold, err := MixVoiceUnits(t.Context(), s, tc.in)
			if err != nil || hold != tc.cost {
				t.Fatal(name, hold, err)
			}
			j := claimPricedMix(t, s, tc.in, hold)
			up := &soundRelay{broken: broken, length: length}
			srv := httptest.NewServer(up)
			files := &fakeMixMedia{}
			ai := &Relay{Client: relay.New(srv.URL, "key"), Store: s,
				Assets: func(_ context.Context, turn core.Job) (refs []core.Reference, _ error) {
					for _, id := range turn.Input.Assets {
						refs = append(refs, core.Reference{Type: "video", URL: "https://oss.test/" + id})
					}
					return refs, nil
				},
				SaveResult: func(_ context.Context, turn core.Job, url string) (string, error) {
					if url != "https://cdn.test/made.mp4" {
						t.Error(name, url)
					}
					return "asset:bgm", nil
				}}
			p := &Mix{Store: s, Renderer: &postTestRenderer{}, Media: files, Narrate: ai.Generate}
			var result string
			for range 12 { // the worker's rounds
				if result, err = p.Generate(t.Context(), j); !errors.Is(err, ErrPending) && !errors.Is(err, ErrRetryLater) {
					break
				}
			}
			srv.Close()
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			if broken == (err == nil) || strings.Contains(failure, "不受支持") {
				t.Fatal(name, broken, err)
			}
			if err = s.Finish(t.Context(), j, result, failure); err != nil {
				t.Fatal(name, err)
			}
			row, _ := s.Get(t.Context(), "wallets", "u")
			var wallet core.Wallet
			_ = json.Unmarshal(row.Data, &wallet)
			want := int64(100000) - tc.cost
			if length != "" {
				want = 100000 - tc.used
			}
			if broken {
				want = 100000
			} else if slices.Sort(up.posts); !slices.Equal(up.posts, sorted(tc.posts)) {
				t.Error(name, "sent", up.posts)
			}
			if wallet.Available != want || wallet.Held != 0 {
				t.Errorf("%s %s: available %d held %d, want %d", name, length, wallet.Available, wallet.Held, want)
			}
		}
	}
}

func sorted(v []string) []string {
	v = slices.Clone(v)
	slices.Sort(v)
	return v
}
