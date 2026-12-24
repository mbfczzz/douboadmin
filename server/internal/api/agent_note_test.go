package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"strings"
	"testing"
	"time"
)

// The Agent is told the user's points and the project's latest generations,
// each failure in the words 生成详情 shows: an upstream failure as the system
// error, an administrator's reason as written; never upstream text, a
// template's hidden prompt, another project's work or the chat turns.
func TestTheAgentKnowsPointsAndWhyAGenerationFailed(t *testing.T) {
	a, _, _ := setup(t)
	ctx := context.Background()
	if _, err := a.Billing.Adjust(ctx, "user-a", "note-credit", "admin", "test", 1234); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Store.Put(ctx, "templates", core.Record{ID: "tpl-secret", Data: core.Data(core.Template{Title: "头疗·指腹ASMR特写", ImageSlots: []core.TemplateImageSlot{{Label: "顾客人物头像"}}})}, 0); err != nil {
		t.Fatal(err)
	}
	add := func(in core.JobInput, result, failure string) core.Job {
		in.Model, in.Resolution, in.Ratio = "m", "720p", "9:16"
		j, err := a.Store.CreateJob(ctx, core.NewJob("user-a", core.NewID(), in))
		if err != nil {
			t.Fatal(err)
		}
		if j, err = a.Store.Claim(ctx); err != nil {
			t.Fatal(err)
		}
		if result != "" || failure != "" {
			_ = a.Store.Finish(ctx, j, result, failure)
		}
		time.Sleep(5 * time.Millisecond) // created in order: newest first
		return j
	}
	upstream := add(core.JobInput{Kind: "video", Prompt: "海边日落", SessionID: "s1"}, "", "channel 17 quota exhausted sk-live-abc")
	_, _ = a.Store.Put(ctx, "executions", core.Record{ID: upstream.ID, Data: core.Data(provider.Execution{Phase: "failed", ErrorCause: "channel 17 quota exhausted sk-live-abc"})}, 0)
	failed := add(core.JobInput{Kind: "image", Prompt: "门店海报", SessionID: "s1"}, "", "上游错误")
	_, _ = a.Store.Put(ctx, "executions", core.Record{ID: failed.ID, Data: core.Data(provider.Execution{Phase: "admin_failed"})}, 0) // as 主动失败 writes it
	_, _ = a.Store.Put(ctx, core.JobAdminFailures, core.Record{ID: failed.ID, Data: core.Data(core.JobAdminFailure{Reason: "参考图涉及版权，请更换素材后重新提交"})}, 0)
	add(core.JobInput{Kind: "video", Prompt: "秘密配方：严格以图1面部生成", TemplateID: "tpl-secret", ImageSlots: []int{1}, SessionID: "s1"}, "", "")
	add(core.JobInput{Kind: "video", Prompt: "别的项目", SessionID: "s2"}, "", "")
	// Elsewhere (创作 page): a failure is told with its reason; a success, or
	// a failure over a week old, is not.
	elsewhere := add(core.JobInput{Kind: "image", Prompt: "创作页的海报"}, "", "channel 9 timeout")
	_, _ = a.Store.Put(ctx, "executions", core.Record{ID: elsewhere.ID, Data: core.Data(provider.Execution{Phase: "failed", ErrorCode: 5002})}, 0)
	add(core.JobInput{Kind: "video", Prompt: "创作页成功的视频"}, "https://cdn.test/ok.mp4", "")
	old := core.NewJob("user-a", core.NewID(), core.JobInput{Kind: "video", Prompt: "上个月失败的", Model: "m", Resolution: "720p", Ratio: "9:16"})
	old.CreatedAt = time.Now().Add(-30 * 24 * time.Hour)
	if _, err := a.Store.CreateJob(ctx, old); err == nil {
		if c, err := a.Store.Claim(ctx); err == nil {
			_ = a.Store.Finish(ctx, c, "", "上游失败")
		}
	}
	// The project's failed replies: the reason as the user read it.
	pictures := add(core.JobInput{Kind: "chat", Prompt: "看看这几张门店图", SessionID: "s1", Assets: []string{"a1", "a2"}}, "", "图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发")
	_, _ = a.Store.Put(ctx, "executions", core.Record{ID: pictures.ID, Data: core.Data(provider.Execution{Phase: "failed", Error: "图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发", ErrorType: provider.ChatInputError, ErrorCause: "HTTP 400 total image size exceeds 64 MiB"})}, 0)
	broke := add(core.JobInput{Kind: "chat", Prompt: "再来一版", SessionID: "s1"}, "", "对话模型账户余额不足，请联系管理员")
	_, _ = a.Store.Put(ctx, "executions", core.Record{ID: broke.ID, Data: core.Data(provider.Execution{Phase: "failed", Error: "对话模型账户余额不足，请联系管理员", ErrorCause: "HTTP 402 Insufficient Balance"})}, 0)
	turn := add(core.JobInput{Kind: "chat", Prompt: "为什么失败了", SessionID: "s1"}, "", "")

	note := a.AgentNote(ctx, turn)
	for _, want := range []string{"可用积分：12.34 积分", "失败，原因：系统异常，生成失败，请稍后重试", "失败，原因：参考图涉及版权，请更换素材后重新提交",
		"模板「头疗·指腹ASMR特写」", "生成中", "提示词「海边日落」", "不提充值",
		"任务队列里最近失败的其他生成", "这个项目里最近回复失败的消息",
		"用户问「看看这几张门店图」（附 2 个素材） · 回复失败，原因：图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发",
		"用户问「再来一版」 · 回复失败，原因：回复失败，请稍后重试；多次失败可以换一个对话模型", "换成 JPG 或 PNG", "提示词「创作页的海报」 · 失败，原因：内容未通过安全审核 请调整提示词或参考素材后再试。"} {
		if !strings.Contains(note, want) {
			t.Errorf("missing %q in\n%s", want, note)
		}
	}
	for _, never := range []string{"channel 17", "channel 9", "sk-live", "上游错误", "秘密配方", "别的项目", "为什么失败了", "创作页成功的视频", "上个月失败的", "上游失败", "余额不足", "64 MiB", "Insufficient"} {
		if strings.Contains(note, never) {
			t.Errorf("%q told to the Agent:\n%s", never, note)
		}
	}
	if strings.Count(note, "门店海报") != 1 {
		t.Error("a project failure listed twice", note)
	}
	if strings.Index(note, "模板「") > strings.Index(note, "海边日落") {
		t.Error("not newest first", note)
	}
	// Outside a project (AI 写脚本 and other chat): nothing.
	if solo := a.AgentNote(ctx, core.Job{UserID: "user-a", Input: core.JobInput{Kind: "chat"}}); solo != "" {
		t.Fatal(solo)
	}
}

// A video worked over (后期) is told as what was done to it, not as a prompt;
// a cut being planned is told as that.
func TestTheAgentKnowsWhatWasDoneToAVideo(t *testing.T) {
	a, _, _ := setup(t)
	ctx := context.Background()
	add := func(in core.JobInput, result string) core.Job {
		in.Model, in.SessionID = "m", "s1"
		if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", core.NewID(), in)); err != nil {
			t.Fatal(err)
		}
		j, err := a.Store.Claim(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if result != "" {
			_ = a.Store.Finish(ctx, j, result, "")
		}
		time.Sleep(5 * time.Millisecond)
		return j
	}
	post := &core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}, Speed: 1.5}
	add(core.JobInput{Kind: "mix", Prompt: "加字幕，加快到 1.5 倍", Assets: []string{"v"}, Mix: &core.MixInput{Style: core.PostStyle, Post: post}}, "asset:made")
	add(core.JobInput{Kind: "import", Prompt: "三条素材剪成一条", Purpose: core.MixPlanPurpose, Assets: []string{"v"}, Mix: &core.MixInput{Style: core.AutoFilm, Plans: &core.MixPlanRequest{Count: 3}}}, "")
	note := a.AgentNote(ctx, add(core.JobInput{Kind: "chat", Prompt: "刚才那条做好了吗"}, ""))
	for _, want := range []string{"1. AI混剪出方案", "2. 后期处理", " · 变速 1.5 倍，加字幕 · 已完成", "生成中"} {
		if !strings.Contains(note, want) {
			t.Errorf("missing %q in\n%s", want, note)
		}
	}
	if strings.Contains(note, "提示词「加字幕") {
		t.Errorf("what was done is told as a prompt:\n%s", note)
	}
}
