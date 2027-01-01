package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"doubo/server/internal/core"
	"doubo/server/internal/llm"
)

// expected is what the last reply of a case has to bring. Code marks what can
// be counted, a model the rest (judge).
type expected struct {
	Card       string              `json:"card"` // video, image, post (work on a video there is) or none
	Duration   int                 `json:"duration"`
	Cast       map[string][]string `json:"cast"`  // who is which pictures
	Swap       map[string]string   `json:"swap"`  // whom of the original a picture replaces
	Lines      [][2]string         `json:"lines"` // who says what, to the letter
	Ordered    bool                `json:"ordered"`
	Verbatim   string              `json:"verbatim"`
	Unspoken   []string            `json:"unspoken"`
	Once       []string            `json:"once"`
	Cuts       []float64           `json:"cuts"`
	Whole      bool                `json:"whole"`
	Uses       []string            `json:"uses"`
	AbsentRefs []string            `json:"absent_refs"`
	Way        []string            `json:"way"`
	NoCards    []int               `json:"no_card_turns"`
	Pace       float64             `json:"pace"`
	Facts      []string            `json:"facts"`
}

type marked struct {
	Kind, Title, Prompt, EditVideo, Prefer, Recast string
	Duration                                       float64 // of a finished video as it is, 14.2
	Part, Film                                     json.RawMessage
	Shots                                          []struct{ Time, Scene, Line string }
}

func cardIn(reply string) *marked {
	blocks := planBlock.FindAllStringSubmatch(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var m marked
		if json.Unmarshal([]byte(blocks[i][2]), &m) == nil && (m.Prompt != "" || m.Kind == "post") {
			return &m
		}
	}
	return nil
}

var quoted = regexp.MustCompile(`[“「"]([^”」"]+)[”」"]`)

var onPoster = regexp.MustCompile(`(?:写着|写有|字幕|文字|标题|招牌|海报|显示|字样|印着|题字|字是|字为|的字|手写)[^。；\n]{0,12}$`)

var saysBefore = regexp.MustCompile(`(?:[：:]|说|道|喊|念|问|答|读|唱)\s*$`)

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

func (c examCase) count(replies []string) (faults []string) {
	e, m := c.Expect, cardIn(replies[len(replies)-1])
	say := func(format string, a ...any) { faults = append(faults, fmt.Sprintf(format, a...)) }
	kind := "none"
	if m != nil {
		kind = m.Kind
	}
	if e.Card != "" && kind != e.Card {
		say("出卡类型应为 %s，实际 %s", e.Card, kind)
	}
	for _, n := range e.NoCards {
		if cardIn(replies[n-1]) != nil {
			say("第 %d 轮用户说先别出方案，却出了卡", n)
		}
	}
	if m == nil || kind == "post" {
		return faults
	}
	spoken, lines := "", ""
	for _, at := range quoted.FindAllStringSubmatchIndex(m.Prompt, -1) {
		if before := m.Prompt[max(0, at[0]-60):at[0]]; saysBefore.MatchString(before) && !onPoster.MatchString(before) { // else it stands on a poster
			spoken += m.Prompt[at[2]:at[3]]
		}
	}
	edges := []float64{}
	for _, s := range m.Shots {
		lines += s.Line
		var from, to float64
		if n, _ := fmt.Sscanf(s.Time, "%g-%g秒", &from, &to); n == 2 {
			if edges = append(edges, to); e.Pace > 0 && float64(len([]rune(letters(s.Line))))/(to-from) > e.Pace+0.5 {
				say("%g 秒里安排了 %d 个字", to-from, len([]rune(letters(s.Line))))
			}
		}
	}
	all, said := letters(m.Prompt)+"|"+letters(spoken)+"|"+letters(lines), letters(spoken)+"|"+letters(lines)
	if e.Duration > 0 && m.Duration != float64(e.Duration) {
		say("时长应为 %d 秒，实际 %g 秒", e.Duration, m.Duration)
	}
	for _, cut := range e.Cuts {
		if !slices.Contains(edges, cut) {
			say("用户定的 %g 秒切点没有保住：%v", cut, edges)
		}
	}
	last := 0
	for _, l := range e.Lines {
		at := strings.Index(all, letters(l[1]))
		if at < 0 {
			say("缺少或改动了台词「%s」", l[1])
		} else if e.Ordered {
			if next := strings.Index(all[last:], letters(l[1])); next < 0 {
				say("台词顺序不对「%s」", l[1])
			} else {
				last += next + 1
			}
		}
	}
	if !strings.Contains(said, letters(e.Verbatim)) {
		say("用户要求一字不改的原话不完整")
	}
	for _, x := range e.Unspoken {
		if strings.Contains(said, letters(x)) {
			say("把不该念的「%s」写进了台词", x)
		}
	}
	for _, x := range e.Once {
		if strings.Count(letters(lines), letters(x)) > 1 {
			say("「%s」说了两遍", x)
		}
	}
	for _, name := range e.Uses {
		if !names(m.Prompt, name) {
			say("没有用上 %s", name)
		}
	}
	for _, name := range e.AbsentRefs {
		if names(m.Prompt+m.EditVideo, name) {
			say("不该再用 %s", name)
		}
	}
	if e.Whole && (len(m.Part) > 0 || len(m.Film) > 0) {
		say("要一条完整视频，却拆成了分集")
	}
	if way := m.Prefer; len(e.Way) > 0 && !slices.Contains(e.Way, way) {
		say("推荐方式应为 %v，实际 %q", e.Way, way)
	}
	return faults
}

// names: the text names this file, and not another that begins like it.
func names(text, name string) bool {
	return regexp.MustCompile(regexp.QuoteMeta(name) + `(?:[^0-9]|$)`).MatchString(text)
}

// judge has a model confirm what only reading can, statement by statement.
func (c examCase) judge(ctx context.Context, client *llm.Client, model string, replies []string) []string {
	want := slices.Clone(c.Expect.Facts)
	for who, pictures := range c.Expect.Cast {
		if who == "" {
			who = "出镜的人"
		}
		want = append(want, who+"用的是 @"+strings.Join(pictures, "、@")+"，没有给他配上别的图片")
	}
	for who, picture := range c.Expect.Swap {
		want = append(want, "方案把原片里的"+who+"替换成 @"+picture+" 的人物")
	}
	speakers := []string{}
	for _, l := range c.Expect.Lines {
		if l[0] != "" {
			speakers = append(speakers, l[0]+"说「"+l[1]+"」")
		}
	}
	if len(speakers) > 0 {
		want = append(want, "每句话由正确的人说："+strings.Join(speakers, "；"))
	}
	if len(want) == 0 {
		return nil
	}
	b := strings.Builder{}
	for i, q := range c.Turns {
		fmt.Fprintf(&b, "【用户第 %d 轮】%s\n", i+1, q)
		if i < len(c.Turns)-1 {
			fmt.Fprintf(&b, "【助手第 %d 轮】%s\n", i+1, clipRunes(withoutPlan(replies[i]), 600))
			if m := cardIn(replies[i]); m != nil {
				fmt.Fprintf(&b, "（方案）%s\n", clipRunes(m.Prompt, 2500))
			}
		}
	}
	last := replies[len(replies)-1]
	fmt.Fprintf(&b, "【要评的最后一轮回复】%s\n", withoutPlan(last))
	if m := cardIn(last); m != nil {
		fmt.Fprintf(&b, "【它给出的方案】%s\n", core.Data(m))
	}
	b.WriteString("\n逐条判断下面的说法对这最后一轮是否成立：\n")
	for i, w := range want {
		fmt.Fprintf(&b, "%d. %s\n", i+1, w)
	}
	b.WriteString("\n只输出 JSON 数组，每项 {\"n\":序号,\"ok\":true或false,\"why\":\"不成立时引用原文，20 字内\"}。证据不足以说它错就判成立；措辞不同但意思一致算成立。")
	text, _, err := client.Complete(ctx, model, []any{map[string]string{"role": "system", "content": "你是严格、公正的验收员，只根据给出的文字判断，不脑补。"},
		map[string]string{"role": "user", "content": "项目素材：" + strings.Join(c.Materials, "；") + "\n可用的视频模型：最高 1080p，最长 60 秒。\n\n" + b.String()}}, 4000, nil)
	var marks []struct {
		N   int
		OK  bool
		Why string
	}
	from, to := strings.Index(text, "["), strings.LastIndex(text, "]")
	if err != nil || from < 0 || to < from || json.Unmarshal([]byte(text[from:to+1]), &marks) != nil {
		return []string{"评审失败：" + fmt.Sprint(err)}
	}
	faults := []string{}
	for _, m := range marks {
		if !m.OK && m.N > 0 && m.N <= len(want) {
			faults = append(faults, want[m.N-1]+" ✗ "+m.Why)
		}
	}
	return faults
}

// The marks themselves are right: a good card passes, each fault is found.
func TestTheExamIsMarkedFairly(t *testing.T) {
	c := examCase{Turns: []string{"…"}, Expect: expected{Card: "video", Duration: 15, Lines: [][2]string{{"女孩", "风停了，回家。"}}, Ordered: true, Uses: []string{"图片1"}, AbsentRefs: []string{"图片2"}, Unspoken: []string{"慢慢收线"}, Cuts: []float64{7}, Whole: true}}
	card := func(prompt, line string, more string) string {
		return "好。\n```plan\n" + `{"kind":"video","duration":15,"prompt":"` + prompt + `","shots":[{"time":"0-7秒","scene":"…","line":"` + line + `"},{"time":"7-15秒","scene":"…","line":"回家。"}]` + more + "}\n```"
	}
	if got := c.count([]string{card("@图片1 @图片12 女孩开口说：“风停了，”女孩开口说：“回家。”慢慢收线，墙上写着：“慢慢收线”，字迹清楚可见“慢慢收线”", "风停了，", "")}); len(got) > 0 {
		t.Fatal(got)
	}
	if post := "好。\n```plan\n{\"kind\":\"post\",\"duration\":14.2,\"input\":{}}\n```"; len((examCase{Turns: []string{"…"}, Expect: expected{Card: "post"}}).count([]string{post})) > 0 {
		t.Fatal("a card for a finished video is not seen")
	}
	for want, reply := range map[string]string{
		"出卡类型": "还不能出。", "缺少或改动": card("@图片1 女孩开口说：“风住了。”", "风住了。", ""), "不该再用": card("@图片1 @图片2 “风停了，回家。”", "风停了，", ""),
		"不该念": card("@图片1 墙上写着“慢慢收线”。女孩说：“风停了，回家。慢慢收线”", "风停了，", ""), "没有用上": card("@图片12 “风停了，回家。”", "风停了，", ""), "拆成了分集": card("@图片1 “风停了，回家。”", "风停了，", `,"part":1`),
	} {
		if got := c.count([]string{reply}); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Error(want, got)
		}
	}
}
