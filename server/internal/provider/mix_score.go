package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// AI 配乐 and AI 音效: one relay turn of a Sounds model (Seed Audio), with
// its own execution row like the 配音. A later round reuses it, so it is
// made and paid for once.

// scoreFeel is how the music of each 混剪风格 and 剪辑风格 should sound.
var scoreFeel = map[string]string{
	"beat": "节奏明快、鼓点清晰有力", "sell": "轻快有活力", "outfit": "时尚律动、低频干净",
	"food": "轻松愉快、有烟火气", "mood": "电影感、层层推进", mixplan.StoryLook: "温暖自然",
	"clean": "温暖自然", "rhythm": "节奏明快、鼓点清晰有力", "cinematic": "电影感、层层推进",
}

const (
	scoreBrief = 200             // of what the user asked for, in characters
	soundRound = 3 * time.Minute // what a turn may take in the worker's round
)

// soundFailed is what the user can do when a sound could not be made.
var soundFailed = map[string]string{
	"music":     "AI 配乐生成失败，请修改配乐要求或关闭 AI 配乐后再试",
	"translate": "AI 翻译配音失败，请换一段人声清楚的视频，或改用逐句翻译",
	"separate":  "AI 分离声音失败，请换一段视频，或改用普通分离",
	"sound":     "AI 生成声音失败，请修改描述，或改用上传的音频后再试",
	"effects":   "AI 配音效失败，请修改音效要求后再试",
	"reading":   "旁白生成失败，请修改旁白后再试",
}

// cutFeel is how each look's 转场音效 should sound.
var cutFeel = map[string]string{
	"beat": "短促有力的低频冲击声", "rhythm": "短促有力的低频冲击声", "sell": "清脆轻快的弹出声",
	"mood": "低沉柔和的气流掠过声", "cinematic": "低沉柔和的气流掠过声",
}

// makeSounds makes the AI 配乐 and 转场音效 asked for. The music is then set
// as if uploaded. Both are sent before either is waited for.
func (p *Mix) makeSounds(ctx context.Context, j core.Job, row *core.Record, e Execution, film mixplan.Film, brief string) (core.Job, error) {
	if j.Input.Mix.SoundModel == "" {
		return j, nil
	}
	mix := *j.Input.Mix // a copy: the job keeps what the user chose
	seconds, look := float64(j.Input.Duration), mix.Style
	if mix.Style == core.AutoFilm {
		seconds, look = film.Duration(), cmp.Or(film.Look, mixplan.StoryLook)
		mix.CutSounds = mix.CutSounds && len(film.Scenes) > 1 // no cut: neither made nor charged
	}
	var waiting error
	if mix.AIMusic && mix.Music == "" && mix.MusicVolume > 0 {
		ref, err := p.makeSound(ctx, j, "music", dubAsk(scorePrompt(seconds, scoreFeel[look], brief, &mix), core.DubSeconds(seconds)), row, e)
		if err != nil && !errors.Is(err, ErrPending) {
			return j, err
		}
		waiting, mix.Music = err, "asset:"+strings.TrimPrefix(ref, "asset:")
	}
	if mix.CutSounds {
		prompt := "生成一个短视频转场音效：" + cmp.Or(cutFeel[look], "轻快干净的呼声划过") + "。只响一次，约0.5秒，一开始就出声，结尾干脆，不要音乐、人声和环境声。"
		ref, err := p.askSound(ctx, j, "cut", dubAsk(prompt, core.CutSeconds))
		if errors.Is(err, ErrPending) {
			waiting = cmp.Or(waiting, err)
		} else if mix.CutSounds = err == nil; !mix.CutSounds {
			p.note(ctx, row, e, "转场音效没有生成，成片不带转场音效，不收这一项的积分")
		}
		mix.CutSound = ref
	}
	if waiting != nil {
		return j, waiting
	}
	j.Input.Mix = &mix
	return j, nil
}

// layCutSound puts the 转场音效 on the cuts as they ended up. A mix that
// came out as one shot, or whose sound could not be made, has none and does
// not pay for it: a film with its 配音 and 配乐 made is not lost over it.
func (p *Mix) layCutSound(ctx context.Context, j core.Job, pieces []mixplan.Piece, job *mixrender.Job) (err error) {
	mix := j.Input.Mix // makeSounds' copy
	if mix.CutSound == "" {
		return nil
	}
	job.CutAt = mixrender.CutTimes(pieces, mixplan.Overlap(mix.Style, pieces))
	if mix.CutSounds = len(job.CutAt) > 0; mix.CutSounds {
		job.CutSound, err = p.fetch(ctx, j, mix.CutSound, job.Dir, "audio")
	}
	return err
}

func scorePrompt(seconds float64, feel, brief string, mix *core.MixInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "为一条短视频生成约%d秒的背景音乐，只要器乐，不要人声、歌词和旁白。", int(math.Ceil(seconds)))
	if note := strings.TrimSpace(mix.MusicNote); note != "" { // the user's own words come first
		fmt.Fprintf(&b, "音乐要求：%s。", strings.TrimRight(note, "。"))
	} else {
		fmt.Fprintf(&b, "风格：%s。", feel)
	}
	b.WriteString("开头直接进入，节拍稳定清楚，中段推进，结尾自然收住。")
	if mix.Narration {
		b.WriteString("音乐垫在旁白下面，中频留出空间。")
	}
	if brief = clipRunes(strings.TrimSpace(brief), scoreBrief); brief != "" {
		fmt.Fprintf(&b, "\n视频内容，只用来把握音乐气氛，不要读出来：%s", brief)
	}
	return b.String()
}

// soundID is one made sound's turn (part: music, cut or sound). A manual
// batch's versions share theirs, as they do one 配音.
func soundID(j core.Job, part string) string {
	mix := j.Input.Mix
	if mix.Batch == "" || !MixSharesVoice(j.Input) {
		return j.ID + "-" + part
	}
	return "mix-" + part + "-" + core.Digest(strings.Join([]string{j.UserID, mix.Batch, mix.SoundModel, mix.Style, fmt.Sprint(j.Input.Duration), mix.MusicNote, j.Input.Prompt}, "\x00"))[:24]
}

// makeSound is askSound for a sound the job cannot do without.
func (p *Mix) makeSound(ctx context.Context, j core.Job, part string, ask core.JobInput, row *core.Record, e Execution) (string, error) {
	ref, err := p.askSound(ctx, j, part, ask)
	if err == nil || errors.Is(err, ErrPending) || errors.Is(err, ErrUncertain) {
		return ref, err
	}
	return "", p.audioFailed(ctx, soundID(j, part), row, e, soundFailed[strings.TrimRight(part, "-0123456789")], "声音："+err.Error())
}

func (p *Mix) askSound(ctx context.Context, j core.Job, part string, ask core.JobInput) (string, error) {
	if p.Narrate == nil {
		return "", errors.New("声音模型未配置")
	}
	if left(ctx) < soundRound { // cut off midway, it would be paid for and lost: the next round has time
		return "", ErrPending
	}
	id := soundID(j, part)
	ask.Kind, ask.Model = "audio", j.Input.Mix.SoundModelOf(part)
	turn := core.Job{ID: id, UserID: j.UserID, CreatedAt: j.CreatedAt, Status: "running", Input: ask}
	if err := p.Store.Progress(ctx, j, 8, "正在生成声音…"); err != nil && j.Input.Mix.Style == core.AutoFilm {
		return "", ErrPending
	}
	ref, err := p.narrate(ctx, j, turn)
	if errors.Is(err, ErrUncertain) && j.Input.Mix.Batch != "" && p.audioSending(ctx, id) {
		return "", ErrPending // another version of the batch is sending it
	}
	if err == nil && strings.TrimSpace(ref) == "" {
		err = errors.New("未收到生成的声音")
	}
	return ref, err
}
