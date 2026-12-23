package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"errors"
	"fmt"
	"strings"
)

// planError is a reason no plan can be made at all, as the user reads it.
type planError string

func (e planError) Error() string { return string(e) }

// errNoPlan: the model answered, but nothing in its drafts could be used.
var errNoPlan = errors.New("AI 没有排出可用的方案，请再试一次，或换几个素材")

// previewDraft is one version of a storyboard being drafted.
type previewDraft struct {
	direction string
	roles     []int
	best      mixplan.Film // the best draft so far, without its bad cuts
	covers    bool         // best uses as many materials as asked
}

// consider takes a draft that is right as it is (""), or says what is wrong
// with it, keeping what can be used in case the next one is no better.
func (d *previewDraft) consider(p *Mix, mix *core.MixInput, reply string, clips []mixplan.Clip, voices []string, required, limit int, look string) (mixplan.Film, string) {
	draft, ok := decodeFilm(reply, true)
	if !ok {
		return mixplan.Film{}, "上次输出不是有效的 JSON"
	}
	roles, issue := draft.Roles, ""
	f := mixplan.Sequence(clips, draft.Cuts, float64(limit))
	if len(f.Scenes) == 0 || len(f.Scenes) != len(draft.Cuts) {
		_, wrong := mixplan.Repair(clips, draft.Cuts, float64(limit))
		issue = "上次方案有镜头不能用：" + cmp.Or(wrong, "镜头编号、时间范围、文案长度或重复片段不合要求")
		var kept []int
		f, kept = mixplan.Salvage(clips, draft.Cuts, float64(limit))
		roles = make([]int, len(kept))
		for i, k := range kept {
			if k < len(draft.Roles) {
				roles[i] = draft.Roles[k]
			}
		}
	}
	missing := coverageIssue(f, required)
	issue = strings.Join(nonEmpty(issue, missing), "；")
	if len(voices) > 0 && draft.Voice != 0 {
		if draft.Voice < 0 || draft.Voice > len(voices) {
			draft.Voice = 1
		}
		f.Voice = voices[draft.Voice-1]
	}
	if mix.Music == "" && mix.MusicVolume > 0 && p.soundtrack(draft.Mood) != "" {
		f.Mood = draft.Mood
	}
	f.Look = cmp.Or(look, lookOf(draft.Style))
	covers := missing == ""
	if issue == "" || len(f.Scenes) > 0 && (covers && !d.covers || covers == d.covers && f.Duration() > d.best.Duration()) {
		d.best, d.roles, d.covers = f, roles, covers
	}
	return f, issue
}

var planGroups = []string{"自动", "开场", "展示", "细节", "反馈", "收尾"}

// groupNotes tells the model where the user wants each material.
func groupNotes(groups []int) string {
	var notes strings.Builder
	for i, g := range groups {
		if g > 0 && g < len(planGroups) {
			fmt.Fprintf(&notes, "素材%d用于%s。", i+1, planGroups[g])
		}
	}
	if notes.Len() == 0 {
		return ""
	}
	return "\n按开场、展示、细节、反馈、收尾的顺序组织，组内可替换。" + notes.String()
}

// noPlans says why not one version came out, and what to do about it.
func noPlans(ctx context.Context, reasons map[string]bool) error {
	switch {
	case ctx.Err() != nil:
		return planError("素材较多，这次没来得及看完，请稍后再点一次看方案")
	case reasons["锁定冲突"]:
		return planError("锁定的镜头放不进新方案，请先解锁几个镜头再试")
	case reasons["没有变化"]:
		return planError("新方案和现在的一样，请写明想改哪里再试")
	case reasons["AI 未回应"] && !reasons["方案无效"]:
		return planError("AI 暂时没有回应，请稍后再试")
	}
	return planError(errNoPlan.Error())
}
