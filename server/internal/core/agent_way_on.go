package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A plan that was written and is not shown never leaves the user to find out
// how to go on: what to say next comes with the reason, as buttons.

// waysOn is what to say to each reason; ${1} and ${2} are what the reason names.
// @图片 and @视频 stand for those the user may mean, one button for each, and §
// for whom they want replaced.
var waysOn = []struct {
	reason *regexp.Regexp
	next   string
}{
	{regexp.MustCompile(`接着拍`), "接着拍"},
	{regexp.MustCompile(`复刻模式`), "用普通编辑模式做"},
	{regexp.MustCompile(`哪一段视频|还没有原视频`), "就用@视频"},
	{regexp.MustCompile(`^(图片\d+)给谁用：(.+)还是(.+)？`), "${2}换成@${1}｜${3}换成@${1}"},
	{regexp.MustCompile(`^你这次只发了(图片\d+)`), "只用@${1}，重新出方案｜两张图都用上"},
	{regexp.MustCompile(`^(@图片\d+) 是一张人物照片，方案却把它当成了(.{1,8}?)。`), "${1}就是${2}｜用${1}里的人出镜"},
	{regexp.MustCompile(`^(@图片\d+) 是一张商品图`), "把${1}当商品用｜人物用@图片"},
	{regexp.MustCompile(`^(@图片\d+) 看起来是.{2,4}，方案却把它当成了「(.{1,8}?)」`), "${1}就是${2}｜重新安排${1}的用途"},
	{regexp.MustCompile(`^@(\S+?\d+) 没法当`), "重新安排@${1}的用途｜不用@${1}了"},
	{regexp.MustCompile(`^「(.{1,20}?)」要换成照片里的人，又说了保留原样`), "把${1}换掉，重新出方案｜${1}不换，重新出方案"},
	{regexp.MustCompile(`^你说(?:要换的是|只换)「(.{1,20}?)」`), "只换${1}，重新出方案"},
	{regexp.MustCompile(`^按你说的顺序，「(.{1,12}?)」该用(@图片\d+)`), "${1}换成${2}，重新出方案"},
	{regexp.MustCompile(`^(?:还差)?「(.{1,12}?)」(?:的照片。用哪一张|对上了两张)`), "${1}换成@图片"},
	{regexp.MustCompile(`你说的照片和现在用的|没看清要换的是谁`), "§换成@图片"},
	{regexp.MustCompile(`^(@\S+?\d+)你说是给(.{1,6}?)用的，方案里却当成了(.{1,6}?)。`), "${1}就是${2}，重新出方案｜${1}改用作${3}"},
	{regexp.MustCompile(`(?:^|。)(\S{1,6}?)本来用的是(图片\d+|视频\d+|音频\d+)，这版却用了(图片\d+|视频\d+|音频\d+)`), "${1}用@${2}｜${1}改用@${3}"},
	{regexp.MustCompile(`^你选了((?:图片|视频|音频)\d+)`), "把@${1}用上，重新出方案"},
	{regexp.MustCompile(`只在台词或文字里提到`), spokenAsShown + "｜" + spokenAsWords},
	{regexp.MustCompile(`^你说过不用.*?((?:图片|视频|音频)\d+)`), "去掉它，重新出方案｜还是用@${1}"},
	{regexp.MustCompile(`^上一版的(音频\d+)还没说清用途`), "@${1}继续用作配乐｜不用@${1}了"},
	{regexp.MustCompile(`文字分镜`), "按纯文字分镜重写｜还是用原视频做"},
	{regexp.MustCompile(`太长|字数限制`), "精简一下，重新出方案"},
	{regexp.MustCompile(`^这版换掉了上一版用的图片`), "沿用上一版的图片，重新出方案｜就用新的图片"},
	{regexp.MustCompile(`上一版`), "沿用上一版的素材重新出方案"},
	{regexp.MustCompile(`正脸|人物图|替换的?[角人对]|哪个角色|人物替换|只改脸`), "§换成@图片"},
	{regexp.MustCompile(`^项目里还没有图片`), "不用图片，直接出方案"},
	{regexp.MustCompile(`^项目里没有`), "用现有的素材重新出方案"},
	{regexp.MustCompile(`照着台词重新配音，所以需要台词|^换声音还差台词`), "声音还是用原片的"},
}

const (
	planAnew = "重新出方案"
	// Reasons given in more than one place.
	planTooLong     = "方案太长了，需要精简后重新出一版。"
	missingPortrait = "还差一张要换上去的人的清晰正脸照：可以现在上传，也可以告诉我用项目里的哪一张。"
	sayNumber       = "说一下编号就行，比如「视频2」。"
	noPictureYet    = "项目里还没有图片：要用图片，先把它传上来，我就接着做；不用的话，我按文字直接出方案。"
	noOriginal      = "还没有原视频：先上传要改的那段（MP4），我就接着做。"
)

// WayOn adds to a reason what to say next. pictures and videos are those the
// user may mean by their request, the likeliest first; picks: a button that
// begins with 上传 picks a file (AgentTurn.Card).
func WayOn(reason, request string, pictures, videos []string, picks bool) string {
	if nextLine.MatchString(reason) {
		return reason
	}
	next := planAnew
	for _, way := range waysOn {
		if at := way.reason.FindStringSubmatchIndex(reason); at != nil {
			next = string(way.reason.ExpandString(nil, way.next, reason, at))
			break
		}
	}
	next = strings.ReplaceAll(next, "§", cmp.Or(anyActor.FindString(leadRole.Replace(unquoted(request))), "人物"))
	for _, may := range []struct {
		kind, upload string
		names        []string
	}{{"图片", "上传一张正脸照", pictures}, {"视频", "上传要用的视频", videos}} {
		one := strings.TrimSuffix(next, "@"+may.kind)
		if one == next {
			continue
		}
		var each []string
		if at := strings.LastIndex(one, "｜"); at >= 0 {
			each, one = append(each, one[:at]), one[at+len("｜"):]
		}
		names := slices.DeleteFunc(slices.Clone(may.names), func(name string) bool { return strings.HasPrefix(reason, "@"+name+" ") })
		for _, name := range names[:min(len(names), 2)] {
			each = append(each, one+"@"+name)
		}
		if picks {
			each = append(each, may.upload)
		}
		if next = strings.Join(each, "｜"); next == "" {
			return reason // it asks for a file, which no button of this client can pick
		}
	}
	if picks && (reason == noPictureYet || strings.Contains(reason, "必须带一张参考图")) {
		next = "上传一张参考图｜" + next
	}
	return strings.TrimSpace(reason) + "\n\n接下来：" + next
}

// goAhead says to do as planned, and nothing more.
var goAhead = regexp.MustCompile(`^(?:好的?|行|可以|没问题|那|就|请|帮我|给我|直接|现在|开始|确认|确定|按(?:这个|此|上面的?|这版)|照这个|这样|出(?:一?[个版])?方案|生成|出片|做|来|继续|[吧了呀哈嗯])+$`)

// OnlySets: a message changes nothing of the plan at hand but what its card
// has fields for ("换成480p", "竖屏，不要字幕", "就这样出方案").
func OnlySets(q string) bool {
	lines := clauses(instructions(q))
	return len(lines) > 0 && !slices.ContainsFunc(lines, func(line string) bool {
		return !setsOnly(strings.TrimLeft(line, "只仅先就")) && !goAhead.MatchString(Compact(line)) && subtitlePreference(line) == 0
	})
}

// WithPlan is a reply with another one's plan in the place of its own, ""
// where either has none.
func WithPlan(reply, from string) string {
	at, plans := planFence.FindAllStringSubmatchIndex(reply, -1), planFence.FindAllStringSubmatch(from, -1)
	if len(at) == 0 || len(plans) == 0 {
		return ""
	}
	b, plan := at[len(at)-1], plans[len(plans)-1][2]
	if !json.Valid([]byte(plan)) {
		return ""
	}
	return reply[:b[0]] + "```plan\n" + strings.TrimSpace(plan) + "\n```" + reply[b[1]:]
}

// WithPrefer says in a reply's plan which way of generating it is best: "edit"
// for 编辑模式, "ref" for 参考模式, RecastWay for 复刻模式, whose card opens by the
// plan's own recast field.
func WithPrefer(reply, way string) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	fields := map[string]json.RawMessage{}
	if len(at) == 0 {
		return reply
	}
	b := at[len(at)-1]
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &fields) != nil {
		return reply
	}
	if fields["prefer"] = Data(way); way == RecastWay {
		fields["recast"] = Data(RecastSwap)
	}
	return reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
}
