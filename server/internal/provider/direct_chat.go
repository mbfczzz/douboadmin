package provider

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// DirectChat runs chat jobs whose model key is "deepseek:…" or "ark:…" at the
// provider itself (not the relay), and records the tokens used so settlement
// charges by usage when the model is priced per token.
type DirectChat struct {
	Clients map[string]*llm.Client // by provider: "deepseek", "ark"
	Store   store.Store
	Assets  AssetResolver
	Vision  *vision.Client // watches videos the user names (chat_video.go)
}

// Handles reports whether the job's chat model is called directly.
func (p *DirectChat) Handles(ctx context.Context, j core.Job) bool {
	direct, _ := p.route(ctx, j)
	return direct
}

// On recovery the recorded model owns the turn. A temporary read failure
// must not hand a direct answer to the relay and bypass token accounting.
func (p *DirectChat) route(ctx context.Context, j core.Job) (bool, error) {
	if p == nil || j.Input.Kind != "chat" {
		return false, nil
	}
	if row, err := p.Store.Get(ctx, "executions", j.ID); err == nil {
		var saved struct{ ModelKey string }
		if json.Unmarshal(row.Data, &saved) == nil && saved.ModelKey != "" {
			_, _, direct := core.DirectChat(saved.ModelKey)
			return direct, nil
		}
	} else if !errors.Is(err, core.ErrNotFound) {
		return false, err
	}
	m, err := p.model(ctx, j.Input.Model)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	_, _, ok := core.DirectChat(m.Key)
	var syntax *json.SyntaxError
	var invalid *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &invalid) {
		return false, nil // let the existing invalid-model path report it
	}
	return ok, err
}

func (p *DirectChat) model(ctx context.Context, id string) (core.Model, error) {
	var m core.Model
	row, err := p.Store.Get(ctx, "models", id)
	if err == nil {
		err = json.Unmarshal(row.Data, &m)
	}
	return m, err
}

func (p *DirectChat) Generate(ctx context.Context, j core.Job) (string, error) {
	row, err := p.Store.Get(ctx, "executions", j.ID)
	if err == nil {
		return p.resumeChat(ctx, j, row)
	}
	if !errors.Is(err, core.ErrNotFound) {
		return "", ErrPending
	}
	m, err := p.model(ctx, j.Input.Model)
	if err != nil || !m.Effective().Usable() {
		return "", fmt.Errorf("对话模型已停用，请重新选择")
	}
	provider, key, _ := core.DirectChat(m.Key)
	client := p.Clients[provider]
	if !client.Ready() {
		return "", fmt.Errorf("对话模型尚未配置，请联系管理员")
	}
	if stopAsked(ctx, p.Store, j.ID) {
		return "", errors.New("已停止回复")
	}
	// Win the durable right to run this turn before any paid operation
	// (history summarization or video understanding). A crash after this point
	// makes the next worker fail the interrupted turn instead of paying again.
	e := Execution{Phase: "preparing", ModelKey: m.Key, StartedAt: time.Now().UTC()}
	row = core.Record{ID: j.ID}
	if err = p.checkpoint(ctx, &row, e); err != nil {
		return "", ErrPending
	}
	fail := func(err error) (string, error) {
		if ctx.Err() != nil {
			err = chatNotice("回复超时，请重新发送")
		}
		e.Phase, e.Error, e.Partial = "failed", err.Error(), ""
		var provider *llm.Error
		if errors.As(err, &provider) {
			e.ErrorCause = provider.Cause // the provider's words, for the operator
			if provider.User {
				e.ErrorType = ChatInputError // the user's to fix: shown as written
			} else if provider.Notice {
				e.ErrorType = ChatNoticeError // the platform's, said safely: shown as written
			}
		}
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = p.checkpoint(done, &row, e)
		return "", err
	}
	// A long project's earlier turns are summarized first; that call is part
	// of this turn's usage.
	var spent llm.Usage
	summarize := func(ctx context.Context, text string) (string, error) {
		started := time.Now()
		out, u, err := client.Complete(ctx, key, summaryMessages(text), billing.SummaryOutput, nil)
		logDirectCall(j, key, "summary", started, u, err)
		spent.Input, spent.Cached, spent.Output = spent.Input+u.Input, spent.Cached+u.Cached, spent.Output+u.Output
		return out, err
	}
	if answer, done, err := p.directed(ctx, j, m, client, key, &row, &e, &spent); done || errors.Is(err, ErrPending) {
		return answer, err
	} else if err != nil {
		return fail(err)
	}
	j = projectTurn(ctx, p.Store, j, slices.Contains(m.ReferenceTypes, "image"))
	messages, err := p.messages(ctx, j, m, summarize)
	if err != nil {
		return fail(err)
	}
	e.Phase = "submitting"
	if err = p.checkpoint(ctx, &row, e); err != nil {
		return fail(err) // e.g. the turn's time ran out while preparing
	}
	if stopAsked(ctx, p.Store, j.ID) { // stopped while the summary or a video was being read
		return fail(chatNotice("已停止回复"))
	}
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	Turns.start(j.ID, call, cancel)
	defer Turns.finish(j.ID)
	go watchStop(call, p.Store, j.ID, cancel)
	written := ""
	started := time.Now()
	onText := p.partial(ctx, j.ID, hasRecordings(messages), &row, &e, &written)
	text, usage, err := client.Complete(call, key, messages, m.Settings.OutputTokens(), onText)
	if err == nil && usage.Truncated { // a long plan: carried on in further calls
		text, usage, err = continueReply(call, client, key, messages, m.Settings.OutputTokens(), m.Settings.ReplyRounds(), text, usage, onText)
	}
	logDirectCall(j, key, "reply", started, usage, err)
	if errors.Is(err, errTurnTaken) {
		return "", ErrPending
	}
	if err != nil && ctx.Err() == nil && stopAsked(ctx, p.Store, j.ID) {
		// Stopped by the user: keep what was written, charge for it.
		if strings.TrimSpace(written) == "" {
			return fail(chatNotice("已停止回复"))
		}
		text, usage, err = cutShort(strings.TrimSpace(written), "（已停止回复）"), llm.Usage{Input: estimateTokens(messages), Output: len([]rune(written))}, nil
	}
	if err != nil {
		return fail(err)
	}
	if usage.Truncated { // cut at the reply cap: say so (a cut plan shows as 方案没有完整输出)
		text = cutShort(text, truncatedNote(text))
	}
	if usage.Input+usage.Output == 0 { // provider omitted usage: count characters instead
		usage = llm.Usage{Input: estimateTokens(messages), Output: len([]rune(text))}
	}
	usage.Input, usage.Cached, usage.Output = usage.Input+spent.Input, usage.Cached+spent.Cached, usage.Output+spent.Output
	e.Partial = ""
	e.InputTokens, e.OutputTokens, e.CachedTokens = usage.Input, usage.Output, usage.Cached
	usagePending := m.Settings.TokenPriced()
	// Review is a separate, platform-paid text call, never a continuation
	// of the charged reply. Keep the same provider and model on direct turns.
	var review reviewCall
	if !usage.Truncated && call.Err() == nil {
		review = func(check context.Context, system, user string) (string, error) {
			// Record the original usage before making the turn recoverable.
			// Settlement still happens only at job completion.
			if usagePending {
				if err := p.recordUsage(check, j.ID, m.Settings, usage, billing.Peak(e.StartedAt)); err != nil {
					return "", err
				}
				usagePending = false
			}
			// Only a turn about to make a second call needs this checkpoint.
			e.Phase, e.Result = "output", text
			// Keep already streamed prose visible to a reconnecting client.
			// The draft plan stays in the private recovery payload.
			e.Partial, _, _ = strings.Cut(written, "```")
			if j.Input.SessionID != "" {
				e.Partial = honestAudio(e.Partial)
			}
			if err := p.checkpoint(check, &row, e); err != nil {
				return "", err
			}
			if call.Err() != nil || !reviewAllowed(check, p.Store, j.ID) {
				return "", context.Canceled
			}
			text, _, err := askText(check, client, key, system, user, min(m.Settings.OutputTokens(), 1600))
			return text, err
		}
	}
	result := finishAgentPlan(ctx, p.Store, j, text, review)
	e.Phase, e.Result, e.Partial = "succeeded", result, ""
	if err = p.checkpoint(ctx, &row, e); err != nil {
		return "", ErrPending
	}
	if usagePending {
		if err = p.recordUsage(ctx, j.ID, m.Settings, usage, billing.Peak(e.StartedAt)); err != nil {
			return "", ErrPending // retried from the "succeeded" checkpoint
		}
	}
	return result, nil
}

func logDirectCall(j core.Job, model, stage string, started time.Time, usage llm.Usage, err error) {
	attrs := []any{"task", j.ID, "user", j.UserID, "model", model, "stage", stage,
		"duration_ms", time.Since(started).Milliseconds(), "input_tokens", usage.Input,
		"cached_tokens", usage.Cached, "output_tokens", usage.Output}
	if err != nil {
		attrs = append(attrs, "error", err.Error())
		slog.Warn("direct chat model call", attrs...)
		return
	}
	slog.Info("direct chat model call", attrs...)
}

func (p *DirectChat) messages(ctx context.Context, j core.Job, m core.Model, summarize Summarizer) ([]any, error) {
	content := any(j.Input.Prompt)
	if shown := filmShown(j); len(shown.Input.Assets) > 0 {
		sent := shown.Input.Assets
		refs, err := p.Assets(ctx, shown)
		if err != nil {
			return nil, materialError(err)
		}
		text, pictures, names, sounds := j.Input.Prompt, []any{}, []string{}, []string{}
		for i, r := range refs {
			switch {
			case r.Type == "video" && i < len(sent): // watched once, cached and told as text
				if s := filmStep(j); s != nil && s.From == sent[i] && s.Watched != "" {
					continue // seen whole for the part that goes on from it, and told there: not watched a second time
				}
				note := p.videoNote(ctx, j, sent[i], r.URL)
				if note == "" {
					return nil, chatNotice("视频没能读取，请稍后再试，或换一个小一点的视频")
				}
				text += "\n\n" + note
			case r.Type == "audio" && i < len(sent): // named only: the Agent does not hear it
				sounds = append(sounds, materialLabel(ctx, p, j, sent[i]))
			case r.Type != "image":
			case !slices.Contains(m.ReferenceTypes, "image"): // e.g. deepseek-v4-pro
				return nil, &llm.Error{Message: m.Name + " 不能识别图片，请换用能看图的模型", User: true}
			default:
				pictures = append(pictures, map[string]any{"type": "image_url", "image_url": map[string]string{"url": r.URL}})
				if i < len(sent) {
					names = append(names, materialLabel(ctx, p, j, sent[i]))
				}
			}
		}
		// The model sees the pictures but not their project names; plans must
		// say @图片3 for the third picture, not count from this message.
		if len(names) == len(pictures) && len(names) > 0 {
			text += "\n\n（这条消息附带的素材依次是：" + strings.Join(names, "、") + "）" + notSentNow(j, func(id string) string { return materialLabel(ctx, p, j, id) })
		}
		if len(sounds) > 0 {
			text += "\n\n（这条消息附带的音频：" + strings.Join(sounds, "、") + "；你听不到内容，方案里按名字引用）"
		}
		content = text
		if len(pictures) > 0 {
			content = append([]any{map[string]string{"type": "text", "text": text}}, pictures...)
		}
	}
	// What was seen of a video sent before. Beside pictures sent now, only
	// where its lines are needed: "把视频里的女主换成这张照片，改成男声".
	switch c := content.(type) {
	case string:
		content = c + p.earlierVideo(ctx, j)
	case []any:
		if text, ok := c[0].(map[string]string); ok && core.VoiceWish(j.Input.Prompt) != "" {
			text["text"] += p.earlierVideo(ctx, j)
		}
	}
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": content}}}
	if err := chatHistory(ctx, p.Store, j, body, summarize); err != nil {
		return nil, chatNotice("对话暂时中断，请重新发送") // shown to the user as the turn's failure
	}
	withPictureNotes(body, p.pictureNotes(ctx, j)) // what each project picture is
	return body["messages"].([]any), nil
}
