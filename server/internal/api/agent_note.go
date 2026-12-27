package api

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AgentNote is what the Agent is told, each turn, about the user's own
// account, as the user sees it: the points they can spend and this project's
// latest generations, a failure in the very words 生成详情 shows (presentJob as
// the user: never upstream text, codes or channels). Nothing on payment: iOS
// has no recharge, so the Agent speaks of points only.
func (a *Server) AgentNote(ctx context.Context, j core.Job) string {
	if j.Input.SessionID == "" || j.Input.Kind != "chat" {
		return "" // an Agent project's turn only (AI 写脚本 and other chat get nothing)
	}
	lines := []string{}
	if _, settings, err := a.platform(ctx); err == nil && settings.BillingEnabled && a.Billing != nil {
		if w, err := a.Billing.Wallet(ctx, j.UserID); err == nil {
			lines = append(lines, "用户当前可用积分："+pointsText(w.Available)+" 积分。")
		}
	}
	lines = append(lines, a.projectGenerations(ctx, j)...)
	lines = append(lines, a.otherFailures(ctx, j)...)
	lines = append(lines, a.failedTurns(ctx, j)...)
	douyin := a.douyinNote(ctx, j) // 账号拆解: the account a pasted link points to
	if douyin != "" {
		douyin += "\n\n"
	}
	if len(lines) == 0 {
		return strings.TrimSpace(douyin)
	}
	return douyin + "【账户与生成记录（系统提供，用户看不到这段，不要提它的来源）】\n" + strings.Join(lines, "\n") +
		"\n只在用户问到积分、生成进度、生成结果或失败原因，或积分明显不够生成时才用：失败原因按上面的原文转述，再给出能做的调整（换模型、改提示词或素材、缩短时长、降低清晰度）；" +
		"不要猜测其他原因或编造技术细节。用户问你上一条为什么报错或没回复时，按「回复失败」的原因解释：图片问题就建议换成 JPG 或 PNG、减少张数或换小一点的图，内容审核就换个说法或换张图，内容太长就精简或新建项目，繁忙、中断或超时就重新发送，多次失败可以换一个对话模型。积分只说数字和省积分的办法，不提充值、购买、付款或优惠；生成实际所需积分以「确认生成」时显示的为准。"
}

// projectGenerations: the newest five generations in the project, newest first.
func (a *Server) projectGenerations(ctx context.Context, j core.Job) []string {
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, ExcludeChat: true, Page: 1, Size: 5})
	if err != nil {
		return nil
	}
	return a.generationLines(ctx, j.UserID, "这个项目最近的生成（新的在前）：", page.Items)
}

// otherFailures: the user's latest failures elsewhere this week (创作, 模板,
// 一键复刻…), as 任务队列 shows them: asked why one failed, the Agent knows.
func (a *Server) otherFailures(ctx context.Context, j core.Job) []string {
	q := core.JobQuery{User: j.UserID, Status: "failed", ExcludeChat: true, CreatedFrom: time.Now().Add(-7 * 24 * time.Hour), Page: 1, Size: 10}
	page, err := a.Store.JobPage(ctx, q)
	if err != nil {
		return nil
	}
	others := []core.Job{}
	for _, g := range page.Items {
		if g.Input.SessionID != j.Input.SessionID && len(others) < 3 {
			others = append(others, g)
		}
	}
	return a.generationLines(ctx, j.UserID, "任务队列里最近失败的其他生成（不在这个项目里，新的在前）：", others)
}

// failedTurns: this project's replies that failed in the last day, the
// reason as the user read it under their message, so the Agent can say why
// (pictures it could not read, content, a busy model) and what to change.
func (a *Server) failedTurns(ctx context.Context, j core.Job) []string {
	q := core.JobQuery{User: j.UserID, Session: j.Input.SessionID, Kind: "chat", Status: "failed", CreatedFrom: time.Now().Add(-24 * time.Hour), Page: 1, Size: 4}
	page, err := a.Store.JobPage(ctx, q)
	if err != nil {
		return nil
	}
	user := context.WithValue(ctx, identityKey, Identity{ID: j.UserID, Role: "user"})
	out := []string{}
	for _, t := range page.Items {
		if t.ID == j.ID || len(out) == 3 {
			continue
		}
		asked := t.Input.Prompt
		a.presentJob(user, &t)
		files := ""
		if n := len(t.Input.Assets); n > 0 {
			files = fmt.Sprintf("（附 %d 个素材）", n)
		}
		out = append(out, fmt.Sprintf("%d. %s · 用户问「%s」%s · 回复失败，原因：%s", len(out)+1, t.CreatedAt.In(jobFilterZone).Format("01-02 15:04"), excerpt(asked), files, t.Error))
	}
	if len(out) == 0 {
		return nil
	}
	return append([]string{"这个项目里最近回复失败的消息（新的在前）："}, out...)
}

// generationLines: each generation as its owner sees it in 任务队列.
func (a *Server) generationLines(ctx context.Context, owner, title string, jobs []core.Job) []string {
	if len(jobs) == 0 {
		return nil
	}
	user := context.WithValue(ctx, identityKey, Identity{ID: owner, Role: "user"})
	out := []string{title}
	for i, g := range jobs {
		a.hideTemplateRecipe(user, &g) // a template's hidden prompt stays hidden
		kind := map[string]string{"image": "图片", "video": "视频", "mix": "AI混剪", "import": "一键复刻读取视频"}[g.Input.Kind]
		if g.Input.PlansMix() {
			kind = "AI混剪出方案"
		} else if g.Input.Reworked() {
			kind = "后期处理"
		}
		if kind == "" {
			kind = "生成"
		}
		state := map[string]string{"queued": "排队中", "running": "生成中", "succeeded": "已完成"}[g.Status]
		if g.Status == "failed" {
			a.presentJob(user, &g)
			state = "失败，原因：" + g.Error
			if g.ErrorAction != "" {
				state += " " + g.ErrorAction
			}
			if g.BillingState == "released" {
				state += "（积分已退回）"
			}
		} else if m, err := a.model(ctx, g.Input.Model); err == nil {
			g.ModelName = m.Name
		}
		if g.Input.Uploaded() {
			g.ModelName = "用户上传"
		}
		what := "提示词「" + excerpt(core.WithoutShotTimes(g.Input.Prompt)) + "」"
		if g.Input.Reworked() {
			what = excerpt(strings.Join(g.Input.PostSteps(), "，"))
		}
		if g.TemplateTitle != "" {
			what = "模板「" + g.TemplateTitle + "」"
		}
		out = append(out, fmt.Sprintf("%d. %s%s · %s · %s · %s", i+1, kind, modelPart(g.ModelName), g.CreatedAt.In(jobFilterZone).Format("01-02 15:04"), what, state))
	}
	return out
}

func excerpt(text string) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return string(r)
}

func modelPart(name string) string {
	if name == "" {
		return ""
	}
	return "（" + name + "）"
}

// pointsText: units as the points users read ("12480", "1234.5").
func pointsText(units int64) string {
	return strconv.FormatFloat(float64(units)/float64(core.PointScale), 'f', -1, 64)
}
