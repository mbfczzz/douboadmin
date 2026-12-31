package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

var (
	cardSentence  = regexp.MustCompile(`[^。！？!?；;\n]+[？?]?`)
	noAddress     = regexp.MustCompile(`(?:并?不再?|没有|没|未|无需)(?:用|再|会|任何|叫出|喊出|提及)*(?:称呼|称作|称为|喊|叫|使用|说出|提到)(?:任何|对方|他的?|她的?|的|具体)*(?:头衔|职务|职位|称谓|称呼)`)
	directAddress = regexp.MustCompile(`^([\p{Han}]{1,3}(?:总经理|经理|主任|总监|老师|先生|女士|老板|医生|教授|总|董|导))[，,。！!？?、\s]`)
	silentActor   = regexp.MustCompile(`(?:不开口(?:说话)?|没有台词|不说话|一言不发|全程沉默)`)
	spokenRole    = regexp.MustCompile(`经理|老板|店长|店员|[男女]主角?|主角|同学[甲乙丙丁]|同事[甲乙丙丁]|主持人|前台|老师|医生|父亲|母亲`)
)

func (p facePlan) speaksTo(role string) (speaks bool, name string) {
	for _, m := range mouths(p.Prompt) {
		if m.blank || m.words == "" {
			continue
		}
		if role != "" && !strings.Contains(m.by, role) {
			if m.shot < 0 || m.shot >= len(p.Shots) || !strings.Contains(string(p.Shots[m.shot].OnCamera), role) || !strings.Contains(p.Shots[m.shot].Line, m.words) {
				continue
			}
		}
		speaks = true
		if match := directAddress.FindStringSubmatch(strings.TrimSpace(m.words)); match != nil {
			return true, match[1]
		}
	}
	return speaks, ""
}

// A person can listen quietly in one shot and speak in another.
func claimsSilent(clause, role string) bool {
	text := strings.TrimSpace(clause)
	for _, prefix := range []string{"这一版", "这版", "本版", "本次", "片中", "安排", "让"} {
		text = strings.TrimPrefix(text, prefix)
	}
	if !strings.HasPrefix(text, role) {
		return false
	}
	text = strings.TrimPrefix(strings.TrimPrefix(text, role), "全程")
	return text != "" && silentActor.FindString(text) == text
}

// ExplainCard reconciles a factual statement about the final card. Never
// rewrite a quoted example, a question, or the contents of the card itself.
func ExplainCard(reply string) string {
	if !noAddress.MatchString(reply) && !silentActor.MatchString(reply) {
		return reply
	}
	p, _, at := lastFilmPlan(reply)
	if at == nil || p.Prompt == "" || p.Kind == "image" {
		return reply
	}
	clean := func(text string) string {
		return cardSentence.ReplaceAllStringFunc(text, func(row string) string {
			if !noAddress.MatchString(row) && !silentActor.MatchString(row) || containsAny(row, "如果", "可以", "上一版", "之前", "原来", "建议", "想要", "要不要", "吗", "？", "?", "为何", "为什么", "怎么", "以免", "本来", "假如", "改为", "改成") {
				return row
			}
			parts := strings.FieldsFunc(row, func(c rune) bool { return strings.ContainsRune("，,", c) })
			for _, clause := range parts {
				if strings.ContainsAny(clause, quoteMarks) || !noAddress.MatchString(clause) && !silentActor.MatchString(clause) {
					continue
				}
				role := spokenRole.FindString(clause)
				if role == "" {
					continue
				}
				speaks, name := p.speaksTo(role)
				if name != "" && noAddress.MatchString(clause) {
					row = strings.Replace(row, clause, role+"称呼对方为「"+name+"」", 1)
				} else if speaks && claimsSilent(clause, role) {
					row = strings.Replace(row, clause, role+"有台词", 1)
				}
			}
			return row
		})
	}
	return proseOnly(reply[:at[0]], clean) + reply[at[0]:at[1]] + proseOnly(reply[at[1]:], clean)
}

// Plain-text appendices may contain the user's script verbatim.
func proseOnly(s string, change func(string) string) string {
	blocks := strings.Split(s, "```")
	for i := 0; i < len(blocks); i += 2 {
		blocks[i] = change(blocks[i])
	}
	return strings.Join(blocks, "```")
}

var resAsk = regexp.MustCompile(`(?i)(?:^|[^0-9a-z])((?:2|4|8)k|1080p|2160p)(?:$|[^0-9a-z])`)
var notRes = regexp.MustCompile(`(?:不[要用需]?|别用|不需要|原片是|原视频是|不是|取消|不用|不支持|不选|不要用|素材是|来自)$`)

// SayResolution checks explicit video output wishes against the offered
// resolutions. Do not silently move someone up to a dearer model.
func SayResolution(reply, request string, models func() []Model) string {
	if !resAsk.MatchString(request) {
		return reply
	}
	p, _, at := lastFilmPlan(reply)
	if at == nil || p.Prompt == "" || p.Kind == "image" || p.Kind == "图片" {
		return reply
	}
	q := scopeDirections(request)
	want := ""
	for _, clause := range clauses(q) {
		s := Compact(clause)
		m := resAsk.FindStringSubmatchIndex(s)
		if m == nil || notRes.MatchString(s[:m[2]]) || startsWithAny(s[m[3]:], "电视", "屏幕", "显示器", "投影", "相机", "元", "的电视") ||
			containsAny(s, "台词", "标题", "字幕", "文字", "口播", "手机屏", "多少钱", "价格", "支持吗", "分辨率不变") {
			continue
		}
		want = strings.ToUpper(s[m[2]:m[3]])
	}
	if want == "" {
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply
	}
	actual := readText(readRaw(fields["resolution"]), 12)
	known, available := false, false
	var options []string
	for _, model := range models() {
		if len(model.Resolutions) == 0 {
			continue
		}
		known = true
		for _, size := range model.Resolutions {
			available = available || strings.EqualFold(want, size)
			options = append(options, strings.ToUpper(size))
		}
	}
	if available && strings.EqualFold(actual, want) || !known {
		return reply
	}
	head, tail := reply[:at[0]], reply[at[1]:]
	block := reply[at[0]:at[1]]
	if !available && (actual == "" || strings.EqualFold(actual, want)) {
		actual = ""
		for _, s := range []string{"720p", "480p", "1080p", "2K"} {
			if slices.Contains(options, strings.ToUpper(s)) {
				actual = s
				break
			}
		}
		if actual == "" {
			return "当前没有能生成 " + want + " 视频的模型，请换一个清晰度。"
		}
		fields["resolution"] = Data(actual)
		block = reply[at[0]:at[4]] + planText(fields) + reply[at[5]:at[1]]
	}
	if actual == "" {
		actual = usualResolution
	}
	note := "你要求的是 " + want + "，本版方案为 " + actual + "。"
	if !available {
		note = "当前可用的视频模型不支持 " + want + " 输出，本版方案为 " + actual + "。"
		replace := func(s string) string {
			return saidAsMade(s, func(one string) string {
				if strings.ContainsAny(one, quoteMarks) {
					return one
				}
				return strings.ReplaceAll(strings.ReplaceAll(one, want, actual), strings.ToLower(want), actual)
			})
		}
		head, tail = proseOnly(head, replace), proseOnly(tail, replace)
	}
	return strings.TrimSpace(strings.TrimSpace(head)+"\n\n"+note+"实际清晰度和积分以确认页为准。") + "\n\n" + block + tail
}
