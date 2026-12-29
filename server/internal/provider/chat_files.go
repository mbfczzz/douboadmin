package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// materialWords: how a project names its materials of each type (图片3, 音频1).
var materialWords = map[string]string{"image": "图片", "video": "视频", "audio": "音频"}

type projectFiles struct {
	counts         map[string]int
	names          map[string]string
	seconds, audio []float64
	shapes         []float64 // of each video: its width by its height, 0 where that was not read
	pictureKeys    []string
	frames         map[string]core.FilmStart // 图片N cut from a video -> that video, and the second of it
	tails          []string                  // those the Agent cut for a next part to start from
	voices         map[string]string         // 音频N the Agent cut from a video -> that video
}

// original is a video of the project as a plan changes it, by its name.
func (f projectFiles) original(name string) core.Original {
	n, _ := strconv.Atoi(strings.TrimPrefix(name, materialWords["video"]))
	if n < 1 || n > len(f.seconds) {
		return core.Original{}
	}
	return core.Original{Name: name, Seconds: f.seconds[n-1], Frame: f.shapes[n-1]}
}

func (f projectFiles) voiceNames() []string { return slices.Sorted(maps.Keys(f.voices)) }

// Missing files must never make a later ID take over an earlier number.
func (f projectFiles) complete(session core.AgentSession, in core.JobInput) bool {
	if len(f.names) != len(session.Assets) {
		return false
	}
	for _, id := range in.Assets {
		if f.names[id] == "" {
			return false
		}
	}
	return true
}

func (f projectFiles) id(name string) string {
	for id, n := range f.names {
		if n == name {
			return id
		}
	}
	return ""
}

func projectMaterials(ctx context.Context, s store.Store, j core.Job, session core.AgentSession) projectFiles {
	f := projectFiles{counts: map[string]int{}, names: map[string]string{}, seconds: []float64{}, audio: []float64{}, frames: map[string]core.FilmStart{}, voices: map[string]string{}}
	for _, id := range session.Assets {
		if a, err := s.Get(ctx, "assets", id); err == nil && a.Owner == j.UserID {
			var v media.Asset
			_ = json.Unmarshal(a.Data, &v)
			typ := strings.Split(v.Type, "/")[0]
			f.counts[typ]++
			switch typ {
			case "image":
				f.pictureKeys = append(f.pictureKeys, v.PictureKey(id))
			case "video":
				f.seconds = append(f.seconds, v.Duration)
				f.shapes = append(f.shapes, float64(v.Width)/float64(max(v.Height, 1)))
			case "audio":
				f.audio = append(f.audio, v.Duration)
			}
			if word := materialWords[typ]; word != "" {
				f.names[id] = word + strconv.Itoa(f.counts[typ])
			}
			if v.FrameOf == "" {
				continue
			} else if typ == "audio" {
				f.voices[f.names[id]] = v.FrameOf
				continue
			}
			f.frames[f.names[id]] = core.FilmStart{From: v.FrameOf, At: v.FrameAt}
			switch id {
			case core.TailID(v.FrameOf): // whatever second that was
				f.frames[f.names[id]] = core.FilmStart{From: v.FrameOf}
				f.tails = append(f.tails, f.names[id])
			case core.FrameID(v.FrameOf, v.FrameAt):
				f.tails = append(f.tails, f.names[id])
			}
		}
	}
	return f
}
