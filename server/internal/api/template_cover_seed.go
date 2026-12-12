package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 批量生成封面: one image job per template still on a placeholder cover (an
// imported pack's /api/ui-art/tpl-… picture), with the image model the
// administrator picks, owned by the administrator (not billed, as 生成默认服装).
// The job is kept in template_cover_jobs; collectTemplateCovers attaches the
// picture as the template's cover when it is in. Pressing again redoes the
// failed ones; a cover changed meanwhile is left alone.

type templateCoverJob struct {
	JobID string `json:"jobId"`
	Model string `json:"model"`
	Error string `json:"error"`
}

func placeholderCover(t core.Template) bool {
	return t.CoverAssetID == "" && strings.Contains(t.Cover, "/api/ui-art/tpl-")
}

func (a *Server) templateCoverStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a.collectTemplateCovers(ctx)
	templates, jobs, err := a.coverTargets(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	out := map[string]int{"placeholders": len(templates), "generating": 0, "failed": 0}
	for _, row := range templates {
		switch c := jobs[row.ID]; {
		case c.JobID != "":
			out["generating"]++
		case c.Error != "":
			out["failed"]++
		}
	}
	reply(w, 200, out)
}

func (a *Server) seedTemplateCovers(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Model string `json:"model"`
	}
	if !decode(w, r, &v) {
		return
	}
	ctx, admin := r.Context(), identity(r).ID
	m, err := a.model(ctx, v.Model)
	if err != nil || m.Kind != "image" || !m.Usable() {
		fail(w, 400, "请选择已上架的图片模型")
		return
	}
	in := core.JobInput{Kind: "image", Purpose: core.TemplateCoverPurpose, Model: m.ID, Prompt: "封面", Ratio: pick(m.Ratios, "3:4", "2:3", "9:16", "1:1"),
		Resolution: pick(m.Resolutions, "2K", "2k", "1K", "1k"), Quality: pick(m.Qualities, "high", "medium")}
	if len(m.Resolutions) == 0 {
		in.Resolution = ""
	}
	if len(m.Qualities) == 0 {
		in.Quality = ""
	}
	if err := a.validateJob(ctx, admin, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a.collectTemplateCovers(ctx)
	templates, jobs, err := a.coverTargets(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	started := 0
	for _, row := range templates {
		if jobs[row.ID].JobID != "" {
			continue // still drawing
		}
		var t core.Template
		_ = json.Unmarshal(row.Data, &t)
		job := in
		job.Prompt = coverPrompt(t)
		j, err := a.Store.CreateJob(ctx, core.NewJob(admin, "template-cover:"+row.ID+":"+core.NewID(), job))
		if err == nil {
			err = a.putCoverJob(ctx, row.ID, templateCoverJob{JobID: j.ID, Model: m.ID})
		}
		if err != nil {
			dbError(w, err)
			return
		}
		started++
	}
	reply(w, 200, map[string]int{"started": started, "total": len(templates)})
}

// coverTargets: the templates on a placeholder cover, and their cover jobs.
func (a *Server) coverTargets(ctx context.Context) ([]core.Record, map[string]templateCoverJob, error) {
	rows, err := store.AllRecords(ctx, a.Store, "templates", "")
	if err != nil {
		return nil, nil, err
	}
	out := []core.Record{}
	for _, row := range rows {
		var t core.Template
		if json.Unmarshal(row.Data, &t) == nil && !t.Deleted && placeholderCover(t) {
			out = append(out, row)
		}
	}
	jobs := map[string]templateCoverJob{}
	records, err := store.AllRecords(ctx, a.Store, "template_cover_jobs", "")
	if err != nil {
		return nil, nil, err
	}
	for _, row := range records {
		var c templateCoverJob
		if json.Unmarshal(row.Data, &c) == nil {
			jobs[row.ID] = c
		}
	}
	return out, jobs, nil
}

func (a *Server) putCoverJob(ctx context.Context, id string, c templateCoverJob) error {
	version := int64(0)
	if row, err := a.Store.Get(ctx, "template_cover_jobs", id); err == nil {
		version = row.Version
	} else if !errors.Is(err, core.ErrNotFound) {
		return err
	}
	_, err := a.Store.Put(ctx, "template_cover_jobs", core.Record{ID: id, Data: core.Data(c)}, version)
	return err
}

// collectTemplateCovers attaches finished pictures (best effort; the admin
// template list and the cover dialog call it).
func (a *Server) collectTemplateCovers(ctx context.Context) {
	records, err := store.AllRecords(ctx, a.Store, "template_cover_jobs", "")
	if err != nil {
		return
	}
	for _, rec := range records {
		var c templateCoverJob
		if json.Unmarshal(rec.Data, &c) != nil || c.JobID == "" {
			continue
		}
		j, err := a.Store.Job(ctx, c.JobID)
		if err == nil && j.Status != "succeeded" && j.Status != "failed" {
			continue // still drawing
		}
		done := templateCoverJob{Model: c.Model}
		switch {
		case err != nil:
			done.Error = "生成任务不存在"
		case j.Status == "failed":
			done.Error = first(j.Error, "生成失败")
		default:
			if err := a.attachTemplateCover(ctx, rec.ID, j); err != nil {
				if errors.Is(err, core.ErrConflict) {
					continue // the template changed meanwhile: tried again next time
				}
				done.Error = err.Error()
			}
		}
		if err := a.putCoverJob(ctx, rec.ID, done); err != nil && !errors.Is(err, core.ErrConflict) {
			slog.Warn("template cover", "template", rec.ID, "error", err)
		}
	}
}

func (a *Server) attachTemplateCover(ctx context.Context, id string, j core.Job) error {
	refs, err := core.ResultRefs(j.Result)
	if err != nil || len(refs) == 0 || !strings.HasPrefix(refs[0], "asset:") {
		return errors.New("生成结果不可用")
	}
	asset := strings.TrimPrefix(refs[0], "asset:")
	if _, err := a.Store.Get(ctx, "assets", asset); err != nil {
		return errors.New("生成结果不可用")
	}
	row, err := a.Store.Get(ctx, "templates", id)
	if err != nil {
		return errors.New("模板不存在")
	}
	var t core.Template
	if json.Unmarshal(row.Data, &t) != nil || t.Deleted || !placeholderCover(t) {
		return nil // deleted or given another cover meanwhile: left alone
	}
	t.CoverAssetID, t.Cover = asset, ""
	_, err = a.Store.Put(ctx, "templates", core.Record{ID: id, Data: core.Data(t)}, row.Version)
	return err
}

var (
	coverRole   = regexp.MustCompile(`\{\{image:\d+\}\}\s*[=＝]\s*`)
	coverToken  = regexp.MustCompile(`\{\{image:(\d+)\}\}`)
	coverClause = regexp.MustCompile(`[^；。]+[；。]?`)
)

// coverPrompt: the template's own scene and roles as one still picture, no
// text and no recognisable face (nobody's photo is given here).
func coverPrompt(t core.Template) string {
	section := func(names ...string) string {
		for _, line := range strings.Split(t.Prompt, "\n") {
			for _, name := range names {
				if text, ok := strings.CutPrefix(line, "【"+name+"】"); ok {
					return text
				}
			}
		}
		return ""
	}
	parts := []string{"为短视频模板「" + t.Title + "」生成一张竖版封面图，像这条视频里最好看的一帧。只选能让人看懂主题的一个动作瞬间，主体与背景有明暗分离，关键细节放在中上部，避开底部和右侧遮挡区，缩成小图仍能辨认轮廓。"}
	if s := section("场景与光线"); s != "" {
		parts = append(parts, "画面："+coverText(s))
	} else if s := unreferenced(section("环境")) + unreferenced(section("光线")); s != "" {
		parts = append(parts, "画面："+coverText(s))
	} else if t.Description != "" {
		parts = append(parts, "画面："+t.Description)
	}
	if s := section("角色", "角色与服装"); s != "" {
		parts = append(parts, "人物："+coverText(s))
	}
	parts = append(parts, "要求：写实商业摄影质感，主体清晰、构图干净、光线柔和有层次、色调高级统一；不出现任何文字、字幕、水印、Logo、二维码或招牌字；不出现清晰可辨认的正脸（用侧脸、背影或手部特写）；不出现医疗器械、针剂和侵入式操作。")
	return strings.Join(parts, "\n")
}

// coverText names the pictures a template is given by what they show, as no
// picture is given here, and keeps the text short.
func coverText(text string) string {
	text = coverRole.ReplaceAllString(text, "")
	text = coverToken.ReplaceAllStringFunc(text, func(token string) string {
		n := coverToken.FindStringSubmatch(token)[1]
		return map[string]string{"1": "顾客", "2": "门店或产品", "3": "店内细节"}[n]
	})
	if utf8.RuneCountInString(text) > 260 {
		text = string([]rune(text)[:260])
	}
	return text
}

// unreferenced drops the clauses about following a given picture (「严格按
// {{image:2}} 还原空间」): only what the scene itself looks like is left.
func unreferenced(text string) string {
	out := ""
	for _, clause := range coverClause.FindAllString(text, -1) {
		if !coverToken.MatchString(clause) {
			out += clause
		}
	}
	return out
}
