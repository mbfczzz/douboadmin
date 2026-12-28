package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"strings"
)

// plan makes the cut and its subtitles (on job): with 按文案配画面 each
// sentence over its shot, timed by the 配音 (as heard, else by length);
// with 去停顿和口癖 the talking videos cut to what is said; otherwise the
// materials in order (a batch's version starting elsewhere), the cuts onto
// the music's beats and never mid-word.
func (p *Mix) plan(ctx context.Context, j core.Job, job *mixrender.Job, clips []mixplan.Clip, picks []mixplan.Pick, words bool, read []mixplan.Word) []mixplan.Piece {
	mix, target := j.Input.Mix, float64(j.Input.Duration)
	style, seed := mix.CutStyle(), mixSeed(j.ID)
	if mix.Batch != "" { // 批量多版本: each version from its own part of every video
		style.Lane = mix.Variant + 1
	}
	pieces, length, arranged := []mixplan.Piece(nil), 0.0, false
	if len(picks) > 0 {
		pieces, length, arranged = mixplan.Arrange(clips, picks, p.lines(ctx, j, job.Narration, read, target, true), target, style, seed)
	}
	if !arranged && mix.Trim && words { // 去停顿和口癖: no beats, no other order
		pieces, length = mixplan.Trim(clips, target, style, seed)
		pieces, arranged = mixplan.KeepWords(pieces), true // (Trim's own edges are in silence)
	}
	if mix.Pool != nil { // 素材库: slices of it, a batch's versions one after another
		draw := seed
		if mix.Batch != "" {
			draw = mixSeed(mix.Batch)
		}
		pieces, arranged = mixplan.PoolCut(clips, *mix.Pool, target, style.Fade, draw, mix.Variant), true
	}
	if !arranged {
		if n := mix.Variant % len(clips); n > 0 { // 批量多版本: each version starts from another material
			clips = append(clips[n:], clips[:n]...)
		}
		pieces, length = mixplan.Cut(clips, target, style, seed)
		pieces = mix.Vary.Ordered(pieces, seed)
		if job.Music != "" { // 卡点: the cuts onto the music's beats
			pieces = mixplan.Snap(pieces, p.beats(ctx, job.Music, length), style.Fade)
		}
		if words { // nobody cut off mid-word (before the beat)
			pieces = mixplan.KeepWords(pieces)
		}
	}
	length = mixplan.Length(pieces, style.Fade)
	if mix.Transcribe { // 语音转文字: what is said, where it is said
		job.Captions = mixplan.SpeechCaptions(pieces, style.Fade)
	}
	if mix.Captions && len(job.Captions) == 0 {
		job.Captions = p.lines(ctx, j, job.Narration, read, length, false)
	}
	if style.Exact { // however many there are
		pieces = mixplan.Laid(pieces, style.Fade)
	}
	job.Tint = mix.Vary.Tint(seed)
	return mix.Vary.Dressed(pieces, style.Fade, seed)
}

// lines are the script's sentences and when they show: while the 配音
// reads them (as heard, else by each sentence's length), else over the
// whole of until. every: one for each sentence (按文案配画面 shows them
// all), by length when the 配音 as heard runs past until.
func (p *Mix) lines(ctx context.Context, j core.Job, narration string, read []mixplan.Word, until float64, every bool) []mixplan.Caption {
	if strings.TrimSpace(j.Input.Prompt) == "" {
		return nil
	}
	span := until
	if narration != "" {
		if d, err := p.Renderer.Duration(ctx, narration); err == nil {
			span = min(d, until)
		}
	}
	sentences := mixplan.Sentences(j.Input.Prompt)
	if caps := mixplan.AlignCaptions(sentences, read, span); len(caps) > 0 && (!every || len(caps) == len(sentences)) {
		return caps
	}
	return mixplan.Captions(sentences, 0, span)
}
