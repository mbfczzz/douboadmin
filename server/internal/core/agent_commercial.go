package core

import (
	"regexp"
	"strconv"
	"strings"
)

// Only the chosen commercial method, timing and one relevant material study
// are sent. The examples describe staging, never facts about a user's product.
const commercialMethod = `【广告创意】
先看本轮能见的图和视频拆解，分清要推广的商品或服务、使用者、环境与风格参考。每份素材按项目真实编号注明用途；只有模特、宠物或场景照时不能声称看过商品。指定准确包装而缺图就请补图，普通品类片可用内容物或使用过程收尾。没有提供品牌和广告语就不另造。
围绕一个观众能看见或听见的特点构思两种不同开场，选最贴合这次素材的一种落笔。质感片把材料受到光或力后的变化拍清楚，功能片把操作和结果放在同一次观察里，情感片用产品引起的一次行为变化表现关系，服务片拍一个具体难题如何被解决。别把每条广告都拍成主角的一天。
第一眼给出属于本品的视觉线索或第一声。中段安排一个最值得放大的瞬间，让观众看清变化如何发生。用同一物件、运动方向或声响连接前后，换景必须带来新信息。结尾回应开场，产品定格时交代主体位置、朝向、焦点和背景层次；服务或品牌故事可落在使用后的具体结果。除非用户另有指定，不用人物微笑或宠物看镜头代替产品收尾。
把这些选择写成实际画面，不输出策划表。交稿前静音检查能否认出在推广什么，再检查哪一镜让人记住它。若换个商品名字仍能成立，重写关键动作。保留用户明确规定的顺序、镜头数、风格和禁用项。`

const commercialLight = `【镜头与声场】定一处主光来源和方向、一组与实物相符的主辅色，写出高光或阴影如何沿材质变化。每镜指定构图、清楚的焦点和动作落点；移动镜头给出起幅、跟随关系和落幅，不移动时让主体或光产生变化。反打保持视线、物件位置与光向。若要声音，选一次与动作同步的标志性原声，在关键瞬间给它让出空间。无声片靠画面完成节奏。口播避免重复观众已经看见的事。`

const commercialVisualChoice = `未明确品类时，依据实际可见的参照选一种拍法。能操作的物件拍接触与反馈，食物拍质地变化，佩戴物拍尺度与贴合，动物参与时用低机位拍自然反应，空间拍遮挡逐步打开后的纵深。只有使用者照片、无法判断广告对象时，先问要推广什么，不凭画面里的道具猜。`

var adDuration = regexp.MustCompile(`([0-9]{1,3})\s*(?:秒|s\b)`)

// A beat is a change in what the viewer notices, not necessarily a cut.
// Exact times stay in shots.time. Don't mistake quoted shot ranges or a
// product's performance specification for the requested running time.
func commercialTiming(q string, continuous bool) string {
	if continuous {
		return "全程一个连续镜头，用一次沿途揭示或一次焦点交接完成开场、展示与落幅，不用剪辑、跳切或跨场景瞬移。"
	}
	d := 0
	if m := adDuration.FindAllStringSubmatchIndex(q, 2); len(m) == 1 && !sceneTiming.MatchString(q) {
		h := m[0]
		before, after := strings.TrimSpace(q[:h[0]]), strings.TrimSpace(q[h[1]:])
		if startsWithAny(after, "开盖", "充电", "速干", "见效", "加热", "出水", "内") ||
			strings.HasSuffix(before, "前") || strings.HasSuffix(before, "第") {
			return "镜头时长服从整条视频的要求，不把局部时间或商品参数当作成片时长。"
		}
		d, _ = strconv.Atoi(q[h[2]:h[3]])
	}
	switch {
	case d > 0 && d <= 8:
		return "短广告从动作将要发生的一瞬进入，只拍一次可读的变化和结果，最后留一拍看清商品。省掉无关环境空镜。"
	case d >= 9 && d <= 12:
		return "用两到三镜交代吸引点、关键动作和它的结果。让使用或材质变化占主要时间，结尾让商品在原场景里停稳。"
	case d > 15:
		return "长广告按事件分段，先建立一个悬念，再用实际使用揭晓，余下篇幅展示新的细节或结果。相邻段靠上一段末帧的构图、动作方向或声音接续。不要循环重复展示。"
	default:
		return "前约2秒就让产品或它独有的痕迹入画，最长的停留给决定性的使用细节，结尾约2秒让视线稳定。15秒通常用3至4镜，动作确有需要时可用5镜。别把大半时间花在接近产品上。只在分镜卡标秒数。"
	}
}

func commercialNotes(q, prev string, continuous bool, detail string) string {
	var b strings.Builder
	timing := q
	if prev != "" && !adDuration.MatchString(q) && !containsAny(q, "加长", "缩短", "时长") {
		timing = prev
	}
	pacing := commercialTiming(timing, continuous)
	if flexibleLength.MatchString(q) && !adDuration.MatchString(q) && !continuous {
		pacing = "按这次要求重新选择模型支持的时长。缩短时优先删过场，保留核心展示和可辨认的结果。加长时给动作和反应留出时间，不重复镜头。"
	}
	b.WriteString("\n" + commercialLight + "\n" + pacing)
	if detail == "" || detail == petPerformance {
		b.WriteString("\n" + commercialVisualChoice)
	}
	if wantsNewConcept(q) {
		b.WriteString("\n用户不满意原构思。保留已确认的商品、角色、参考图、文案和交付规格，换掉原片的观察视角或揭晓方式，把产品提前。不要只增加形容词、慢动作和镜头数量。只要求局部修改时严格限于指定部分。")
	}
	return b.String()
}
