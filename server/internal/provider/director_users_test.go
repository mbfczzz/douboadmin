package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/llm"
)

// Simulated users find what nobody has met yet. A model that does not know how
// any of this works plays ordinary people (testdata/agent_users.json, or new
// ones with AGENT_USERS=new), the Agent answers them as it would, and a model in
// the user's place says of every message whether it was done. What was not is
// printed, to be read and sorted into causes. It costs money, as the exam does:
//
//	AGENT_EXAM_KEY=… go test ./internal/provider -run TestAgentUsers -v -timeout 90m
//
// AGENT_EXAM_URL, _MODEL, _THINK, _READ, _JUDGE, _ONLY and _OLD are those of the
// exam; AGENT_USERS_SAVE is a file for the new users. The share that is not done
// differs by some points from run to run: one that matters holds over several.

func TestAgentUsers(t *testing.T) {
	key := os.Getenv("AGENT_EXAM_KEY")
	if key == "" {
		t.Skip("AGENT_EXAM_KEY is not set")
	}
	FrameOf = examFrame
	t.Cleanup(func() { FrameOf = nil })
	client := &llm.Client{BaseURL: examSetting("URL", "https://api.deepseek.com"), Key: key}
	model := examSetting("MODEL", "deepseek-flash")
	judge, only := examSetting("JUDGE", model), strings.Fields(strings.ReplaceAll(os.Getenv("AGENT_EXAM_ONLY"), ",", " "))
	var users []examCase
	if os.Getenv("AGENT_USERS") == "new" {
		users = invented(t, client, judge)
	} else if raw, err := os.ReadFile("testdata/agent_users.json"); err != nil || json.Unmarshal(raw, &users) != nil {
		t.Fatal(err)
	}
	users = slices.DeleteFunc(users, func(c examCase) bool { return len(only) > 0 && !slices.Contains(only, c.ID) })
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots, marks := make(chan struct{}, 6), map[int]int{}
	for _, c := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			replies, err := c.sit(t, client, model)
			report := []string{}
			if err != nil {
				report = append(report, err.Error())
			}
			for i := range replies {
				bad, why := c.satisfied(t.Context(), client, judge, replies, i)
				mu.Lock()
				marks[bad]++
				mu.Unlock()
				if bad != 0 {
					report = append(report, fmt.Sprintf("%s 第 %d 句「%s」：%s", map[int]string{1: "小毛病", 2: "没办好"}[bad], i+1, clipRunes(c.Turns[i], 60), why))
				}
			}
			if len(report) > 0 {
				t.Logf("%s\n  - %s", c.ID, strings.Join(report, "\n  - "))
			}
		}()
	}
	wg.Wait()
	t.Logf("%d 句：办好 %d，小毛病 %d，没办好 %d，没评出来 %d", marks[0]+marks[1]+marks[2]+marks[-1], marks[0], marks[1], marks[2], marks[-1])
}

// satisfied is how the user would take the reply to their message i: 0 it is
// done, 1 with a small fault, 2 they have to say it again; -1 nobody could tell.
func (c examCase) satisfied(ctx context.Context, client *llm.Client, model string, replies []string, i int) (int, string) {
	card := func(reply string) string {
		if m := cardIn(reply); m != nil {
			return string(core.Data(m))
		}
		return "没有方案卡"
	}
	b, before := strings.Builder{}, "还没有"
	fmt.Fprintf(&b, "这是一个帮普通人做视频的聊天助手。素材：%s\n", strings.Join(c.Materials, "；"))
	for k, q := range c.Turns[:i+1] {
		if fmt.Fprintf(&b, "用户第 %d 句：%s\n", k+1, q); k < i && cardIn(replies[k]) != nil {
			before = card(replies[k])
		}
	}
	fmt.Fprintf(&b, "【这一轮之前的方案】%s\n【助手这一轮的回复】%s\n【这一轮给的方案】%s\n\n只判断最后一句（用户第 %d 句）有没有办好。", clipRunes(before, 5000), clipRunes(withoutPlan(replies[i]), 1500), clipRunes(card(replies[i]), 6000), i+1)
	b.WriteString(`算没办好的情况：要求漏做或做反；问题没回答；用户给的台词被改、漏、换人说；没让动的台词、时长、画幅、人物被动了；回复说的和方案不一致；方案里自相矛盾到会影响成片。不算的情况：措辞风格、你个人觉得可以更好的地方；分镜秒数因为总时长变化而调整；助手说明了做不到的原因。一条视频最长 60 秒。没有照片、只能按描述画人，是正常的。
分三档：2=用户会不满意、要再说一遍或白花钱；1=小毛病，成片基本不受影响；0=办好了。
只输出 JSON：{"bad":0或1或2,"why":"不是 0 时用 30 字以内说明，引用原文"}`)
	text, _, err := client.Complete(ctx, model, []any{map[string]string{"role": "system", "content": "你是严格、公正的验收员，站在用户的立场，只根据给出的文字判断。"}, map[string]string{"role": "user", "content": b.String()}}, 4000, nil)
	var mark struct {
		Bad *int
		Why string
	}
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if err != nil || from < 0 || to < from || json.Unmarshal([]byte(text[from:to+1]), &mark) != nil || mark.Bad == nil {
		return -1, "评审失败"
	}
	return *mark.Bad, mark.Why
}

// invented are eight new people on each of four themes.
func invented(t *testing.T, client *llm.Client, model string) (all []examCase) {
	for n, theme := range []string{
		"改别人的视频或自己的视频：项目里有 1–2 段视频（4–40 秒，写明里面有谁、在哪、说了什么话、有没有字幕）和 1–3 张照片。要把里面的人换成照片里的人、换衣服、换背景、去字幕、换台词、两个人都换、换完不满意再来一次、改成横屏、参考它另拍一条、中途又改主意。",
		"贴剧本拍短剧：一上来贴一段自己写的剧本（200–900 字，格式五花八门），有 0–4 张人物照。之后改台词、改结尾、换人、要加一场、要删一句、要分成几集或不许分集、时长改来改去、指出漏了哪句。",
		"小店老板和带货的：吃的、衣服、家电、农产品、美容、健身、房产、二手车等，有 0–4 张商品图或店面图。口语、错别字、语音输入没标点。要口播、要方言、要字幕、要写价格或不许写价格、要海报和封面、要标题话题、要一次几条、先问再做、嫌太假太土太长。",
		"自己玩和家里人：宠物、孩子、生日、婚礼、老人、旅行、节日祝福、搞笑、古风、动漫、怀旧、唱歌跳舞。有 0–4 张照片或一段音频。有人给了几秒到几秒的安排，有人要求一镜到底、没有人、不露脸、某人不说话，有人反复改主意。",
	} {
		text, _, err := client.Complete(t.Context(), model, []any{map[string]string{"role": "system", "content": "你是观察力很强的编剧，熟悉各种普通人怎么打字说话。"}, map[string]string{"role": "user", "content": `你要扮演 8 个不同的普通中国用户，他们在微信小程序里跟一个「帮我做 AI 视频/图片」的智能体聊天。写出每个人从头到尾会发的消息。共同主题：` + theme + `
- 每个人 3–6 条；后面的消息是看到方案之后的反应，只写不依赖方案具体内容的：改台词、改时长、换人、指出漏了自己给过的东西、追问、反悔、同时要好几件事。
- 像真人：口语、错别字、没标点、情绪、省略、前后矛盾。年龄、职业、地区、脾气都不一样。剧本和台词写完整。内容健康，不用真实名人、品牌和影视作品。
- 素材格式固定：「图片1|人物照|看得见的样子」（第二段只能是 人物照、商品图、场景图、其他），「视频1|秒数|画面里有谁、在做什么、说了什么话、有没有字幕」，「音频1|秒数」。没有就空数组。
只输出 JSON 数组：[{"materials":["图片1|人物照|…"],"turns":["第一条","第二条"]}]`}}, 16000, nil)
		var some []examCase
		from, to := strings.Index(text, "["), strings.LastIndex(text, "]")
		if err != nil || from < 0 || to < from || json.Unmarshal([]byte(text[from:to+1]), &some) != nil {
			t.Logf("第 %d 批用户没编出来：%v", n+1, err)
			continue
		}
		for i := range some {
			some[i].ID = "new" + strconv.Itoa(n+1) + "-" + strconv.Itoa(i+1)
		}
		all = append(all, some...)
	}
	if path := os.Getenv("AGENT_USERS_SAVE"); path != "" {
		if err := os.WriteFile(path, core.Data(all), 0o644); err != nil {
			t.Error(err)
		}
	}
	return all
}
