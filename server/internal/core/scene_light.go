package core

import (
	"regexp"
	"strings"
)

// Only a light and its own modifiers can be carried into a shot. A
// subject standing on the right need not be lit from the right.
const (
	lightSide = `(?:[左右](?:前|后|上|下)?(?:方|边|侧)?|正面|正后方|侧后方)`
	lightTone = `(?:冷白|暖白|淡蓝|金黄|橙黄|冷|暖)(?:色调?|调)?`
	lightType = `(?:窗光|天光|日光|月光|烛光|逆光|侧逆光|侧光|顶光|顺光|自然光|柔光|硬光|主光|灯光|光)`
)

var (
	namedKey    = regexp.MustCompile(`(?:` + lightSide + `的?)?(?:` + lightTone + `的?)?(?:柔和的?|硬朗的?)?` + lightType + `(?:(?:从|由|来自)` + lightSide + `)?`)
	ambientKey  = regexp.MustCompile(`台灯|床头灯|壁灯|路灯|霓虹灯|车灯|炉火|烛火|篝火|灯笼`)
	timeOfLight = regexp.MustCompile(`清晨|日出|夕阳|黄昏`)
	nonKey      = regexp.MustCompile(`(?:不要|不能|别|不加|不用|不许|避免|禁止|去掉|取消|没有|不打|拒绝|背景|远处|补光|轮廓|反射|环境色|辅光)(?:任何|再|用|打|有|加|一点|一束|的|是|从|改成|来自)*$`)
	monoImage   = regexp.MustCompile(`黑白片|黑白摄影|黑白画面|黑白影像|纯黑白|黑白电影|黑白色调|黑白风格`)
)

func nightScene(q string) bool {
	return containsAny(q, "夜景", "夜晚", "夜幕", "夜色", "夜市", "夜里", "夜间", "夜空", "深夜", "雨夜", "夜雨", "晚上", "入夜", "星空") ||
		containsAny(q, "霓虹", "烟花", "灯会") && !containsAny(q, "白天", "正午", "清晨", "下午", "白昼")
}

func (d photography) monochrome() bool {
	if !localLook(d.brief) && rejectsMono.MatchString(d.brief) {
		return false
	}
	for _, s := range []string{d.brief, d.scene} {
		if at := monoImage.FindStringIndex(s); at != nil {
			return !nonKey.MatchString(s[:at[0]])
		}
	}
	return false
}

func oppositeKey(want, got string) bool {
	if want == "" || got == "" {
		return false
	}
	for _, pair := range [][2]string{{"左", "右"}, {"冷", "暖"}, {"柔", "硬"}, {"顺光", "逆光"}} {
		a, b := pair[0], pair[1]
		if strings.Contains(want, a) && strings.Contains(got, b) || strings.Contains(want, b) && strings.Contains(got, a) {
			return true
		}
	}
	return false
}

// A local direction or a mixed lighting scheme belongs to its shot.
// Never promote it to the key for the whole film.
func keyOf(s string) string {
	if !strings.Contains(s, "光") {
		return ""
	}
	var key string
	for _, part := range memoryClause.Split(s, -1) {
		if localView.MatchString(part) && !lockEvery.MatchString(part) {
			continue
		}
		for _, hit := range namedKey.FindAllStringIndex(part, -1) {
			lit := part[hit[0]:hit[1]]
			if lit == "光" || lit == "主光" || lit == "灯光" || nonKey.MatchString(part[:hit[0]]) ||
				startsWithAny(part[hit[1]:], "作为补光", "作辅光", "做补光", "补光", "泽", "滑", "标", "感") {
				continue
			}
			if key != "" && lit != key {
				return ""
			}
			key = lit
		}
	}
	return key
}

func (d photography) keyLight() string {
	if d.kind == "illustration" || d.kind == "silhouette" {
		return ""
	}
	if lit := keyOf(d.brief); lit != "" {
		if containsAny(lit, "从", "由", "来自") {
			return lit + "入画，"
		}
		if containsAny(lit, "侧光", "侧逆光", "逆光", "阳光", "日光") {
			if when := timeOfLight.FindString(absentFromFrame.ReplaceAllString(d.brief, "")); when != "" {
				return when + "的低角度" + lit + "掠入画面，"
			}
		}
		return "按" + lit + "布光，"
	}
	where := absentFromFrame.ReplaceAllString(d.brief, "") + "。" + d.scene
	switch {
	case containsAny(where, "主光", "侧光", "侧逆", "顺光", "逆光", "顶光", "轮廓光", "硬光", "背光", "光从", "光源", "打光方向", "窗光", "月光", "自然光"):
		return "沿用现场光向，"
	case nightScene(where):
		if src := ambientKey.FindString(where); src != "" {
			return "以" + src + "所在侧为亮侧，"
		}
		return "保留夜色，以现场最亮处为光源方向，"
	case containsAny(where, "窗边", "落地窗", "窗前", "窗外透", "窗户"):
		return "以靠窗一侧的散射光为主，"
	case containsAny(where, "日出", "清晨", "夕阳", "日落", "黄昏", "暮色", "晚霞"):
		return "低角度天光从侧后方掠入，"
	case containsAny(where, "室外", "白天", "户外", "街上", "露天") || d.kind == "water" || d.kind == "landscape" || d.kind == "heritage":
		return "以侧向天光拉开前后景，"
	case ambientKey.MatchString(where):
		return "以" + ambientKey.FindString(where) + "所在侧为亮侧，"
	case d.kind == "space":
		return "顺着现场明暗分区，"
	case d.kind == "fruit" || d.kind == "glass" || d.kind == "drink" || d.kind == "rain":
		return "侧后方窄光擦过轮廓，"
	}
	return "画外侧上方一面宽柔光作主光，"
}

func (d photography) lighting(effect string) string {
	key := d.keyLight()
	if bannedSource(d.brief, key) {
		key = "沿用现场光向，"
	}
	if effect == "" && keyOf(d.brief) == "" {
		return ""
	}
	where := d.brief + "。" + d.scene
	switch {
	case containsAny(keyOf(d.brief), "硬光", "硬朗的光") && (d.kind == "portrait" || d.kind == "dialogue"):
		effect = "让清晰的投影贴着面部结构落下，亮侧保住肤质，暗侧留出眼神"
	case d.kind != "illustration" && d.kind != "silhouette" && containsAny(d.scene, "推开门", "门被推开", "推门而入", "门缓缓打开") &&
		!containsAny(where, "光线不变", "光线固定", "恒定光", "曝光不变", "光影不变"):
		effect = "门缝拉宽时，让地面的亮区随门沿展开，暗处仍看得清前后层次"
	case d.kind == "book" && turningPage.MatchString(d.scene):
		effect = "纸边翻起时，窄影从装订处滑向页角，亮面避开书名，纸白保留纹理"
	case d.kind == "glass" && containsAny(d.scene, "雾滴", "喷雾", "水雾"):
		effect = "用暗面衬出雾滴穿过亮区的一瞬，让每颗雾滴的反射有明暗层次"
	case effect == "":
		effect = "让亮面交代主体的形状，接触处保留一线暗影"
	}
	return key + effect + "。"
}
