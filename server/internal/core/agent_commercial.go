package core

import (
	"regexp"
	"strconv"
	"strings"
)

// Only the chosen commercial method, timing and one relevant material study
// are sent. The examples describe staging, never facts about a user's product.
const commercialMethod = `【广告创意】
分清商品或服务、使用者、环境和风格参考，按实际编号写明用途。只有模特、宠物或场景照不能声称看过商品。需准确包装而缺图才问，品牌与广告语不另造。
从本品独有的视觉线索或第一声切入。质感看材料受光或受力的变化，功能在同一观察里拍完操作与结果，情感靠产品引发的行为变化，服务拍清难题如何解决。想两种开场，只写最贴切的一种。
最长的停留给变化发生的一刻。用同一物件、方向或声响连接前后，换景须有新信息。结尾回应开场，产品定格交代朝向、焦点和背景层次，没包装图可落在内容物或使用结果上。别用微笑摆拍代替收尾。静音仍能认出在推广什么，换个品名也成立就重写关键动作。保留指定顺序和镜头数，不输出策划表。`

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
