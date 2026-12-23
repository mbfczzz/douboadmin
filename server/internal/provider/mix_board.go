package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// BoardFilm is used both before a hold and by the worker. Only the job's own
// assets can supply frames. Never accept a path from an editable plan.
func (p *Mix) BoardFilm(ctx context.Context, user string, in core.JobInput) (mixplan.Film, error) {
	var empty mixplan.Film
	b := in.Mix.Board
	if b == nil || b.Mood != "" && !slices.Contains(filmMoods, b.Mood) {
		return empty, errors.New("分镜或音乐无效")
	}
	clips, err := p.MixClips(ctx, user, in)
	if err != nil {
		return empty, err
	}
	f, err := b.Film(clips, in.Duration)
	if err != nil {
		return empty, err
	}
	if in.Mix.Narration {
		f.Voice = in.Voice
	}
	if in.Mix.Music != "" || in.Mix.MusicVolume <= 0 {
		f.Mood = ""
	}
	return f, nil
}

// Repeated IDs in a manual edit are intentional material positions.
// Editable boards use one index per source to enforce non-overlapping cuts.
func (p *Mix) MixClips(ctx context.Context, user string, in core.JobInput) ([]mixplan.Clip, error) {
	clips := make([]mixplan.Clip, len(in.Assets))
	seen := map[string]bool{}
	for i, id := range in.Assets {
		a, err := p.Media.MixAsset(ctx, user, id, "image", "video")
		if err != nil || in.Mix.Style == core.AutoFilm && seen[id] {
			return nil, errors.New("素材无效或重复，请重新选择")
		}
		seen[id] = true
		clips[i] = mixplan.Clip{Path: id, Image: a.Image, Seconds: a.Seconds}
	}
	return clips, nil
}

var duplicateCut = errors.New("同批已有相同画面组合，请补充素材或更换镜头")

func (p *Mix) prepareCut(ctx context.Context, j core.Job, row *core.Record, e Execution, pieces []mixplan.Piece, assets []media.MixAsset, job *mixrender.Job) error {
	m := j.Input.Mix
	if m.Unique && m.Batch != "" {
		normalized := slices.Clone(pieces)
		for i := range normalized {
			k, err := strconv.Atoi(normalized[i].Clip.Path)
			if err != nil || k < 0 || k >= len(assets) {
				return p.fail(ctx, row, e, 5003, "分镜素材无效", "")
			}
			normalized[i].Clip.Path = assets[k].ID
		}
		err := p.claimCut(ctx, j, mixplan.Signature(normalized))
		if errors.Is(err, duplicateCut) {
			return p.fail(ctx, row, e, 5003, err.Error(), "")
		}
		if err != nil {
			return ErrPending
		}
	}
	if m.Board != nil && m.Board.Logo != "" {
		// Segment downloads are removed before the final join. The same
		// picture may be both a scene and the overlay, so keep it separate.
		dir, err := os.MkdirTemp(job.Dir, "logo-")
		if err != nil {
			return ErrRetryLater
		}
		path, err := p.fetch(ctx, j, m.Board.Logo, dir, "image")
		if err != nil {
			return p.fail(ctx, row, e, 5103, "品牌标志已不可用，请重新选择", "")
		}
		job.Logo = path
	}
	return nil
}

// Lock a single cut, not the user's complete history. A recovered attempt
// may reclaim its own cut. A different owner or batch can never interfere.
func (p *Mix) claimCut(ctx context.Context, j core.Job, signature string) error {
	id := core.Digest(strings.Join([]string{j.UserID, j.Input.Mix.Batch, signature}, "\x00"))
	data := core.Data(map[string]string{"jobId": j.ID})
	return p.Store.Atomic(ctx, func(tx store.Transaction) error {
		if err := tx.ProgressJob(j, 0); err != nil {
			return err
		}
		r, err := tx.Lock("mix_batch_cuts", core.Record{ID: id, Owner: j.UserID, Data: data})
		if err != nil {
			return err
		}
		var claim struct {
			JobID string `json:"jobId"`
		}
		if err = json.Unmarshal(r.Data, &claim); err != nil {
			return err
		}
		if claim.JobID == j.ID {
			return nil
		}
		previous, err := tx.Job(claim.JobID)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
		if previous.Status != "failed" {
			return duplicateCut
		}
		r.Data = data
		_, err = tx.Put("mix_batch_cuts", r, r.Version)
		return err
	})
}

type BoardOption struct {
	Board mixplan.Board `json:"board"`
	Voice string        `json:"voice"`
	Name  string        `json:"name"`
	// Frames: each scene's own picture (a video's frame inside the cut, ""
	// for a picture), shown on the storyboard only and never sent back.
	Frames []string `json:"frames,omitempty"`
}

var angles = []struct{ name, direction string }{
	{"亮点先行", "先给结果或最强卖点，接证据和选择理由，快切收尾"},
	{"场景种草", "从真实使用场景的需求切入，展示动作和细节，避免虚构使用体验"},
	{"氛围短片", "按色调和情绪编排，以有呼吸感的长镜和短句收尾，弱化营销"},
	{"细节对比", "交叉剪辑两种细节或前后变化，用特写解释差异"},
	{"故事开场", "先抛问题，再按起因、变化和结果讲完整故事"},
}

type previewDraft struct {
	direction string
	roles     []int
}

// A single analysis pass feeds all versions. No TTS, render or job on preview.
// short says why fewer versions than asked came back (too close to one).
func (p *Mix) Preview(ctx context.Context, j core.Job, count int, groups []int) (out []BoardOption, short string, err error) {
	if count < 1 || count > len(angles) || j.Input.Mix == nil || p.Ask == nil {
		return nil, "", errors.New("请检查分镜参数")
	}
	previous := j.Input.Mix.Board
	clips, err := p.MixClips(ctx, j.UserID, j.Input)
	if err != nil {
		return nil, "", err
	}
	shots := p.describe(ctx, j)
	base := ""
	var plans []mixplan.Board
	reasons := map[string]bool{}
	if previous != nil {
		ref, _ := json.Marshal(previous.Scenes)
		base += "\n请按修改要求调整以下旧分镜。asset 为素材编号。保留 locked=true 的位置、文案和时间，不要重复使用同一片段。\n" + string(ref)
	}
	var used []string
	for i := 0; i < count && ctx.Err() == nil; i++ {
		draft := previewDraft{}
		draft.direction = fmt.Sprintf("%s\n这个版本采用%s，开场、镜头组合和旁白与之前版本明显不同。已用过：%s", base, angles[i].name+"："+angles[i].direction, strings.Join(used, "；"))
		if previous != nil && count == 1 {
			draft.direction = base + "\n仅修改用户指定的部分，保留其余镜头和旁白。未指定时尝试新的剪辑顺序和文案。"
		}
		f, err := p.compose(ctx, j, shots, &draft)
		roles := draft.roles
		if err != nil {
			reasons["方案无效"] = true
			continue
		}
		b := mixplan.FromFilm(f)
		for k, scene := range b.Scenes {
			role := 0
			if k < len(roles) && roles[k] >= 1 && roles[k] <= 5 {
				role = roles[k]
			}
			if scene.Asset <= len(groups) && groups[scene.Asset-1] != 0 {
				role = groups[scene.Asset-1]
			}
			b.Scenes[k].Role = role
		}
		if previous != nil && !b.KeepLocks(*previous) {
			continue
		}
		if previous != nil && slices.EqualFunc(previous.Scenes, b.Scenes, func(a, b mixplan.BoardScene) bool {
			return a.Asset == b.Asset && a.Start == b.Start && a.Seconds == b.Seconds && a.Text == b.Text
		}) {
			continue
		}
		film, err := b.Film(clips, j.Input.Duration)
		if err != nil {
			reasons["方案无效"] = true
			continue
		}
		withScript := j.Input.Mix.Narration || j.Input.Mix.Captions
		if err = mixplan.CompareBoards(plans, b, withScript); err != nil {
			reasons[map[bool]string{true: "文案相近", false: "画面重复"}[strings.Contains(err.Error(), "文案")]] = true
			continue
		}
		if why := mixplan.Distinct(plans, b, withScript); why != "" {
			reasons[why] = true
			continue
		}
		plans = append(plans, b)
		out = append(out, BoardOption{Board: b, Voice: f.Voice, Name: angles[i].name})
		used = append(used, fmt.Sprintf("素材%d开场，%s", b.Scenes[0].Asset, clipRunes(film.Script(), 90)))
	}
	if len(out) == 0 {
		return nil, "", errors.New("暂无可用的新分镜，请减少锁定镜头、补充素材或调整创作要求")
	}
	if len(out) < count && len(reasons) > 0 {
		var why []string
		for _, r := range []string{"画面重复", "开场相同", "镜头顺序相同", "文案相近", "方案无效"} {
			if reasons[r] {
				why = append(why, r)
			}
		}
		short = fmt.Sprintf("只生成%d版：其余%s", len(out), strings.Join(why, "、"))
	}
	return out, short, nil
}
