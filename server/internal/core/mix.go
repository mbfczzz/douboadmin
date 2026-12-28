package core

import (
	"cmp"
	"doubo/server/internal/mixplan"
	"strings"
)

// AI混剪 cuts the user's own pictures and videos into one video on this
// server (FFmpeg, mixrender); nothing is generated and no third party is
// called. Users reach it only through /api/jobs (kind "mix"); its 配音 is
// made by a relay tts-* model, its AI 配乐 by a relay Seed Audio one. The relay catalog sync never lists, changes
// or hides its row.
const (
	MixKey     = "local:mix"
	MixModelID = "ai-mix"
	// AutoFilm uses Prompt as direction, never as verbatim narration.
	AutoFilm = "auto"
	// MixMaxMaterials: at most this many pictures and videos per mix.
	MixMaxMaterials = 10
	// MixScriptLimit: the 旁白 / 字幕 text, in characters.
	MixScriptLimit = 1000
	// MixMaxVariants: at most this many versions per 批量多版本 submission.
	MixMaxVariants = 10
	// MixMaxPlans: at most this many 看方案 at a time (each is asked of a model).
	MixMaxPlans = 5
	// mixFirst: a batch's videos after this many are its later ones, which
	// have LaterTimes as long to be done.
	mixFirst   = 5
	LaterTimes = 3
)

// Later reports one of the later videos of a batch: it lets everybody else's
// be cut first (provider/mix_line.go).
func (m *MixInput) Later() bool { return m != nil && m.Variant >= mixFirst }

// LaterMinutes is how long such a video has, where any other has minutes
// (0: the usual).
func LaterMinutes(minutes int) int {
	return min(LaterTimes*cmp.Or(minutes, DefaultVideoTimeoutMinutes), MaxVideoTimeoutMinutes)
}

// MixModel reports the fixed AI混剪 row.
func MixModel(key string) bool { return key == MixKey }

// RetiredMix: a mix job of the removed local engine (model "local-mix"),
// never retried, resumed or cut again.
func RetiredMix(in JobInput) bool { return in.Kind == "mix" && in.Model != MixModelID }

// MixPlanPurpose marks an import task that drafts AI混剪 plans to choose
// from (看方案): never a work, so it is kept out of works and statistics.
const MixPlanPurpose = "mixplan"

// PlansMix reports a 看方案 task.
func (in JobInput) PlansMix() bool { return in.Kind == "import" && in.Purpose == MixPlanPurpose }

// MixPlanRequest is how many plans to draft, and each material's place
// (0 自动, 1 开场, 2 展示, 3 细节, 4 反馈, 5 收尾; none: all 自动).
type MixPlanRequest struct {
	Count  int   `json:"count"`
	Groups []int `json:"groups,omitempty"`
}

// MixCaptionStyles: 白字黑边, 黑底白字, 黄色大字.
var MixCaptionStyles = []string{"classic", "box", "bold"}

// MixCaptionPlaces: 底部, 中间, 顶部.
var MixCaptionPlaces = []string{"bottom", "middle", "top"}

// SubtitleTrack overlays a single intact video. The actual text is in
// JobInput.Prompt (one line per interval), covered by the usual text review.
type SubtitleTrack struct {
	Position string       `json:"position"`
	Size     string       `json:"size"`
	Times    [][2]float64 `json:"times,omitempty"` // seconds; nil for manual text distributed over the whole video
}

// SoundTrack edits one video's audio without cutting its picture. Dialogue
// text stays in the job prompt for moderation, one voice per line.
type SoundTrack struct {
	Action   string   `json:"action"`
	Voices   []string `json:"voices,omitempty"`
	Language string   `json:"language,omitempty"`
	Start    float64  `json:"start,omitempty"`
	Stem     string   `json:"stem,omitempty"`
	// Full (effects by a SoundModel): the whole video's sound, as the
	// prompt times it, not one effect.
	Full bool `json:"full,omitempty"`
}

const (
	MaxDialogueLines = 6
	MaxMusicNote     = 100 // characters
)

// MixStyles: 自然剪辑, 快节奏, 电影色调 (mixplan.Styles).
var MixStyles = []string{"clean", "rhythm", "cinematic"}

// MixInput is a mix job's choices besides the shared fields (Prompt is the
// 旁白 / 字幕 text, Assets the pictures and videos in order, Duration the
// target length, Voice the 配音 voice).
type MixInput struct {
	Style string `json:"style"`
	// Look is the kind of mix an automatic film is to be (mixplan.Looks);
	// "": chosen from the materials.
	Look string `json:"look,omitempty"`
	// KeepOriginalAudio keeps the videos' own sound (under any 配音 / music).
	KeepOriginalAudio bool `json:"keepOriginalAudio"`
	// Narration reads Prompt aloud with TTSModel (a relay tts-* model).
	Narration bool   `json:"narration"`
	TTSModel  string `json:"ttsModel,omitempty"`
	// Captions shows Prompt as subtitles.
	Captions bool `json:"captions"`
	// Transcribe (语音转文字) subtitles what is said in the videos instead,
	// and keeps cuts between words; it needs their own sound kept and no 配音.
	Transcribe bool `json:"transcribe,omitempty"`
	// Trim (去停顿和口癖, with Transcribe) cuts the talking videos down to
	// what is said, in order: no pauses, no lone fillers.
	Trim bool `json:"trim,omitempty"`
	// CaptionStyle is how the subtitles look: MixCaptionStyles ("": classic).
	CaptionStyle    string           `json:"captionStyle,omitempty"`
	Subtitles       *SubtitleTrack   `json:"subtitles,omitempty"`
	RemoveSubtitles *SubtitleRemoval `json:"removeSubtitles,omitempty"`
	Sound           *SoundTrack      `json:"sound,omitempty"`
	Post            *PostEdit        `json:"post,omitempty"` // 后期 (Style PostStyle, post.go)
	// Arrange (按文案配画面) shows each sentence of Prompt over the shot that
	// fits it best (the videos watched), instead of the user's order.
	Arrange bool `json:"arrange,omitempty"`
	// Music is the user's own audio file ("asset:<id>"), looped under the cut.
	Music       string  `json:"music,omitempty"`
	MusicVolume float64 `json:"musicVolume"` // 0–1
	// SoundModel is the relay model (Model.Sounds) that makes what the user
	// asked for below, or a sound edit's effect or music. Each costs its price.
	SoundModel string `json:"soundModel,omitempty"`
	// VoicesModel translates or takes apart the voices in a 后期 where
	// SoundModel cannot. Set by the server.
	VoicesModel string `json:"voicesModel,omitempty"`
	// AIMusic makes the music instead of an uploaded file, as MusicNote says.
	AIMusic   bool   `json:"aiMusic,omitempty"`
	MusicNote string `json:"musicNote,omitempty"`
	// CutSounds makes one short sound, laid on the cuts (转场音效).
	CutSounds bool   `json:"cutSounds,omitempty"`
	CutSound  string `json:"-"` // that sound's file, while the worker renders
	// Batch groups the versions of one 批量多版本 submission (several jobs,
	// one 配音 between them); Variant is this one's place in it, from 0:
	// each starts from another material.
	Batch   string `json:"batch,omitempty"`
	Variant int    `json:"variant,omitempty"`
	// Optional on new clients only. Old job JSON and request hashes stay unchanged.
	Board  *mixplan.Board `json:"board,omitempty"`
	Unique bool           `json:"unique,omitempty"`
	// Vary (手动混剪) is what each video of a batch has left to chance.
	Vary *mixplan.Vary `json:"vary,omitempty"`
	// Pool (手动混剪 of a 素材库) is the slices the video is drawn from.
	Pool *mixplan.Pool `json:"pool,omitempty"`
	// CaptionPlace is where the subtitles are: "" (the bottom), middle or top.
	CaptionPlace string `json:"captionPlace,omitempty"`
	// Plans is set only on a 看方案 task, by its own endpoint.
	Plans *MixPlanRequest `json:"plans,omitempty"`
}

// CutStyle is how a 手动混剪 is cut: its style, with the pieces as long as asked.
func (m *MixInput) CutStyle() mixplan.Style {
	if m.Pool != nil {
		return mixplan.Styles[m.Style].Of(m.Pool.Piece)
	}
	return m.Vary.Styled(mixplan.Styles[m.Style])
}

// MusicAsset is the music file's asset id, "" for none.
func (m *MixInput) MusicAsset() string {
	if m == nil {
		return ""
	}
	id, _ := strings.CutPrefix(m.Music, "asset:")
	return id
}

// MixSize is the cut's frame: 720p / 1080p on the short side, in the ratio.
func MixSize(resolution, ratio string) (width, height int) {
	short := 720
	if resolution == "1080p" {
		short = 1080
	}
	switch ratio {
	case "16:9":
		return short * 16 / 9, short
	case "1:1":
		return short, short
	}
	return short, short * 16 / 9 // 9:16
}
