package core

import (
	"regexp"
	"strings"
)

// Terse revision requests often carry neither the product nor its use.
// Only inherit cues for a revision, never paste past user text into system.
var directionRevision = regexp.MustCompile(`^(?:这版|这个|这个版本|上版|上一版|感觉|还是|帮我|再|请|想要|要|有点|太|更|不够|能不能|给我|，|,|\s)*(?:普通|一般|平淡|俗|没创意|像流水账|不像广告|有电影感|有质感|高级|自然|真实|重写|重新来|换个|再来|重做|改成|改为|改一下|只改|只要|镜头|开头|结尾|缩短|加长|不要字幕|去掉字幕|按这个|用这个|按刚才)`)

func wantsNewConcept(q string) bool {
	return containsAny(q, "太普通", "太平淡", "没创意", "像流水账", "不像广告", "换个创意", "换个拍法", "重新构思")
}

func changesSubject(q string) bool {
	return containsAny(q, "换产品", "换个产品", "换成另一个主题", "换成另一个题材", "改拍", "换主题", "换个主题", "重新开始", "全新", "换个题材")
}

func revisionBrief(question string, history []Job) string {
	if len(history) == 0 || changesSubject(question) || !(directionRevision.MatchString(question) || wantsNewConcept(question)) {
		return ""
	}
	for i := len(history) - 1; i >= 0 && i >= len(history)-6; i-- {
		prev := strings.ToLower(history[i].Input.Prompt)
		if changesSubject(prev) || materialDetail(prev) != "" || !(directionRevision.MatchString(prev) || wantsNewConcept(prev)) {
			return prev
		}
	}
	return ""
}

// A method supplies craft, never a second selected skill. For example,
// optimizing a product prompt does not require an upload or start a job.
func AgentDirection(pinned []string, question string, history ...Job) string {
	return AgentMemory{}.DirectionFor(pinned, question, history)
}

// Short revisions can outlive the history window. Use prior subject cues
// to select static notes, without copying user content to the system prompt.
func (m AgentMemory) DirectionFor(pinned []string, question string, history []Job) string {
	id := "general"
	if len(pinned) > 0 {
		id = pinned[0]
	}
	q := strings.ToLower(question)
	prev := revisionBrief(q, history)
	format := outputFormat(q)
	if m.revises(q) && !m.empty() {
		if m.Brief != "" {
			prev = strings.ToLower(m.Brief)
		}
		if format == "" && briefSubject(q) == "" {
			format = m.Active().Kind
		}
	}
	out := creativeDirection(id, q, prev, format)
	if (m.empty() || !m.revises(q)) && speaksUp(id, q, format) {
		out += speechAll
	}
	return out
}

// A dedicated editor knows the output format. A phrase such as "用这张
// 海报拍视频" must not turn a video edit into a still (or vice versa).
func creativeDirection(id, q, prev, format string) string {
	method := skillMethods[id]
	if method == "" {
		return ""
	}
	topic := briefSubject(q)
	if format == "image" {
		topic = stillSubject(q)
	} else if format == "video" && isStill(topic) {
		topic = briefSubject("视频 " + strings.NewReplacer("视频封面", "", "图片提示词", "", "生图提示词", "").Replace(q))
		if isStill(topic) {
			topic = "general"
		}
	}
	subject := id
	switch id {
	case "general", "optimize", "review", "thrifty", "hook", "variants":
		subject = topic
		if subject == "" && prev != "" {
			subject = briefSubject(prev)
		}
		if (id == "optimize" || id == "general") && subject == "" {
			subject = "general"
		}
	}
	// A still or a local change to an existing clip takes priority over a
	// new commercial shoot, even when the project still has adfilm selected.
	if subject == "adfilm" && (isStill(topic) ||
		topic == "remake" || topic == "remix" || declinesAd(q)) {
		if topic == "" || topic == "adfilm" {
			topic = "general"
		}
		subject = topic
		if id == "adfilm" {
			id, method = topic, skillMethods[topic]
		}
	}
	// General requests with a clear genre need only the specialist's method.
	if id == "general" && subject != "" {
		id, method = subject, skillMethods[subject]
	}
	var b strings.Builder
	b.WriteString("\n【本轮写法】只用于与当前任务相符的部分，用户原话、素材和明确限制优先。例子只演示写法，禁止把示例的物件、剧情和卖点带入无关题目。不要输出内部规则。\n")
	b.WriteString(method)
	if subject != "" && subject != id {
		b.WriteString("\n【题材参考】只借用与题目相符的表现手法，不改变用户要的输出类型。\n")
		b.WriteString(skillMethods[subject])
	}
	b.WriteString(craftPass(id, subject, q))
	if isStill(subject) {
		b.WriteString("\n静态图片取最能看清主体与材质的一瞬，只写单幅画面，省去运镜、过程和声音。")
		b.WriteString(stillDetail(q))
		return b.String()
	}
	if id == "teardown" || id == "douyin" || id == "copy" {
		return b.String()
	}
	detail := materialDetail(q)
	if detail == "" && prev != "" && (topic == "" || topic == briefSubject(prev)) {
		detail = materialDetail(prev)
	}
	continuous := singleTake(q)
	if !containsAny(q, "镜", "快切", "剪辑", "蒙太奇") && singleTake(prev) {
		continuous = true
	}
	if subject == "adfilm" {
		b.WriteString(commercialNotes(q, prev, continuous, detail))
	} else if continuous {
		b.WriteString("\n若要求连续长镜头，只沿一条可走通的路径写清起幅、跟随对象、经过的遮挡和落幅。时间分段代表同一次拍摄内的动作节点，不写切镜或跳轴。")
	}
	switch subject {
	case "general", "store", "product", "unboxing", "dramasale", "adfilm", "showcase", "knowledge", "vlog", "talk", "drama":
		if detail != "" {
			b.WriteString("\n【品类细节】只采用本次实际商品或主体适用的部分。\n" + detail)
		}
	}
	if containsAny(q, "首尾帧", "尾帧", "最后一帧图") {
		b.WriteString("\n若指定了起止两张图，按实际编号区分起点和终点。找两帧中共同的空间参照，分清物体在动还是相机在动，补齐中间的运动轨迹，让速度在终点收住。只绑定用户指定的帧，不把人物照当尾帧。")
	}
	if containsAny(q, "卡点", "踩点", "踩鼓点", "跟着节拍") {
		b.WriteString("\n若要求音乐同步，指定哪些画面动作落在重拍、哪些动作在拍前开始，弱拍留给动作余势。未提供节拍信息时只写相对节奏，不能声称听出了音频内容、速度或精确时间。")
	}
	return b.String()
}

func singleTake(q string) bool {
	return containsAny(q, "一镜到底", "不切镜", "连续长镜头") && !containsAny(q, "不要一镜到底", "不用一镜到底", "取消一镜到底")
}

// Specific objectives precede general words like 广告 or 口播. For an
// ambiguous or very short follow-up the model still has the chat history.
func briefSubject(q string) string {
	video := containsAny(q, "视频", "广告片", "运镜", "开箱", "短剧", "口播", "分镜", "一镜到底", "带货", "动起来", "拍一条")
	switch {
	case (containsAny(q, "复刻视频", "复刻这条", "原片动作", "同款视频", "换脸") || video && containsAny(q, "复刻", "换人", "换成我", "替换人物")) &&
		!containsAny(q, "不要复刻", "不用复刻", "不要换脸", "不换脸"):
		return "remake"
	case containsAny(q, "视频延长", "延长视频", "续写", "续拍", "编辑原片", "二创"):
		return "remix"
	case !video && containsAny(q, "套图", "商品海报", "电商封面", "主图", "商品图", "产品图"):
		return "poster"
	case !video && containsAny(q, "写真", "证件照", "人像照片"):
		return "portrait"
	case containsAny(q, "生图提示词", "图片提示词", "视频封面") || !video && containsAny(q, "广告图", "海报", "静物图", "一张图", "插画", "试衣", "换穿"):
		return "image"
	case containsAny(q, "剧情带货", "短剧带货") || containsAny(q, "带货", "种草") && containsAny(q, "剧情", "小剧场", "短剧"):
		return "dramasale"
	case containsAny(q, "开箱", "拆箱"):
		return "unboxing"
	case containsAny(q, "探店", "到店体验", "门店打卡", "逛店"):
		return "store"
	case containsAny(q, "漫画", "漫剧", "分格", "条漫", "漫改"):
		return "comic"
	case containsAny(q, "口播", "对镜讲", "出镜讲", "对着镜头说", "真人讲解"):
		return "talk"
	case containsAny(q, "科普", "知识解说", "原理", "教学", "知识讲解", "教程", "讲清楚"):
		return "knowledge"
	case containsAny(q, "带货", "卖货", "促单", "种草", "下单", "商品视频", "产品视频"):
		return "product"
	case containsAny(q, "品牌片", "广告", "tvc", "宣传片", "品牌短片") && !declinesAd(q):
		return "adfilm"
	case containsAny(q, "产品展示", "商品展示", "产品特写", "转台", "360度", "360°"):
		return "showcase"
	case containsAny(q, "短剧", "反转剧情", "小剧场", "小短片", "剧情片", "剧情反转"):
		return "drama"
	case strings.Contains(q, "为什么") && video:
		return "knowledge"
	case containsAny(q, "vlog", "生活记录", "记录日常", "随手拍", "通勤日常", "旅行日记"):
		return "vlog"
	}
	return ""
}

func declinesAd(q string) bool {
	// “不要广告语” and “不要广告字幕” restrict copy, not the genre.
	return noAdStyle.MatchString(q) || containsAny(q, "别拍成广告", "去掉广告感", "不想要广告感")
}

var noAdStyle = regexp.MustCompile(`(?:不要|不拍|不做|不要拍)广告(?:感|风|片|腔|味|[，。！、,；\s]|$)`)
