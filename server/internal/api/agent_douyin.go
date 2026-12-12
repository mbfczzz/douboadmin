package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// douyinNote: with 账号拆解 (douyin) pinned and a Douyin link in the message, the
// account's profile and latest works, read for the Agent to analyse (it is
// told to ask for a link, never to make numbers up, when there is none).
func (a *Server) douyinNote(ctx context.Context, j core.Job) string {
	row, err := a.Store.Get(ctx, "agent_sessions", j.Input.SessionID)
	var s core.AgentSession
	if err != nil || json.Unmarshal(row.Data, &s) != nil {
		return ""
	}
	pinned := core.AgentPinned(s.ForTurn(j.Input))
	if !slices.Contains(pinned, "douyin") {
		return ""
	}
	if _, _, err := hotvideo.ParseLink(j.Input.Prompt); err != nil || !aboutAccount(pinned, j.Input.Prompt) {
		return ""
	}
	head := "【抖音账号数据（系统读取，用户看不到这段，不要提它的来源）】\n"
	if !a.Hot.Ready() {
		return head + "抖音数据功能暂未开放：告诉用户暂时无法读取账号，不要编造数据。"
	}
	account, err := a.Hot.Client.Account(ctx, j.Input.Prompt)
	if err != nil {
		why := "读取失败，请用户稍后再试"
		var user hotvideo.UserError
		if errors.As(err, &user) {
			why = string(user)
		}
		return head + "没有读到这个账号：" + why + "。照这个原因告诉用户怎么办，不要编造数据。"
	}
	return head + accountText(account)
}

// aboutAccount: with a skill that reads a pasted video too (一键复刻, 抖音链接
// 助手), a work's link is that video's unless the account is asked about.
func aboutAccount(pinned []string, prompt string) bool {
	video := slices.ContainsFunc(pinned, func(id string) bool { s, _ := core.AgentSkillByID(id); return s.Link })
	return !video || strings.Contains(prompt, "/user/") || accountWords.MatchString(prompt)
}

var accountWords = regexp.MustCompile(`账号|主页|博主|作者|粉丝`)

func accountText(acc hotvideo.Account) string {
	lines := []string{fmt.Sprintf("账号：%s；粉丝 %s；获赞 %s；关注 %s；作品 %s", acc.Nickname, count(acc.Followers), count(acc.Likes), count(acc.Following), count(acc.Works))}
	if v := strings.TrimSpace(acc.Verify); v != "" {
		lines = append(lines, "认证："+v)
	}
	if sig := strings.TrimSpace(acc.Signature); sig != "" {
		lines = append(lines, "简介："+clip(strings.ReplaceAll(sig, "\n", " "), 120))
	}
	if len(acc.Videos) == 0 {
		return strings.Join(append(lines, "最近作品没有读到（可能设置了隐私）：只按资料分析，并说明这一点。"), "\n")
	}
	likes := []int64{}
	lines = append(lines, fmt.Sprintf("最近 %d 条作品（新的在前）：", len(acc.Videos)))
	for i, v := range acc.Videos {
		if v.Likes != nil {
			likes = append(likes, *v.Likes)
		}
		kind := fmt.Sprintf("%.0f 秒", v.Duration)
		if v.ImagePost {
			kind = "图文"
		}
		lines = append(lines, fmt.Sprintf("%d. %s · %s · 赞 %s · 评论 %s · %s", i+1, v.PublishedAt.In(jobFilterZone).Format("01-02 15:04"), kind, count(v.Likes), count(v.Comments), clip(strings.ReplaceAll(v.Text, "\n", " "), 60)))
	}
	if len(likes) > 0 {
		sort.Slice(likes, func(i, k int) bool { return likes[i] < likes[k] })
		total := int64(0)
		for _, n := range likes {
			total += n
		}
		lines = append(lines, fmt.Sprintf("点赞：平均 %s，中位 %s，最高 %s。", count(ptr(total/int64(len(likes)))), count(ptr(likes[len(likes)/2])), count(ptr(likes[len(likes)-1]))))
	}
	return strings.Join(lines, "\n")
}

func ptr(n int64) *int64 { return &n }

// count: 1.2万 / 3456; 未知 when Douyin hides it.
func count(n *int64) string {
	switch {
	case n == nil:
		return "未知"
	case *n >= 10000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(*n)/10000), ".0") + "万"
	}
	return fmt.Sprintf("%d", *n)
}
