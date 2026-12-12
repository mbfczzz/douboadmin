package core

import "strings"

// A method supplies craft, never a second selected skill. For example,
// optimizing a product prompt does not require an upload or start a job.
func AgentDirection(pinned []string, question string) string {
	id := "general"
	if len(pinned) > 0 {
		id = pinned[0]
	}
	method := skillMethods[id]
	if method == "" {
		return ""
	}
	q := strings.ToLower(question)
	subject := id
	switch id {
	case "general", "optimize", "review", "thrifty", "hook", "variants":
		subject = briefSubject(q)
		if id == "optimize" && subject == "" {
			subject = "general"
		}
	}
	var b strings.Builder
	b.WriteString("\n【本轮写法】只用于与当前任务相符的部分，用户原话、素材和明确限制优先。例子只演示写法，禁止把示例的物件、剧情和卖点带入无关题目。不要输出内部规则。\n")
	b.WriteString(method)
	if subject != "" && subject != id {
		b.WriteString("\n【题材参考】只借用与题目相符的表现手法，不改变用户要的输出类型。\n")
		b.WriteString(skillMethods[subject])
	}
	switch subject {
	case "general", "store", "product", "unboxing", "dramasale", "adfilm", "showcase", "knowledge", "vlog", "talk", "poster", "portrait", "image":
		if detail := materialDetail(q); detail != "" {
			b.WriteString("\n" + detail)
		}
	}
	if containsAny(q, "一镜到底", "不切镜", "连续长镜头") && !containsAny(q, "不要一镜到底", "不用一镜到底", "取消一镜到底") {
		b.WriteString("\n若要求连续长镜头，只沿一条可走通的路径写清起幅、跟随对象、经过的遮挡和落幅。时间分段代表同一次拍摄内的动作节点，不写切镜或跳轴。")
	}
	if containsAny(q, "首尾帧", "尾帧", "最后一帧图") {
		b.WriteString("\n若指定了起止两张图，按实际编号区分起点和终点。找两帧中共同的空间参照，分清物体在动还是相机在动，补齐中间的运动轨迹，让速度在终点收住。只绑定用户指定的帧，不把人物照当尾帧。")
	}
	if containsAny(q, "卡点", "踩点", "踩鼓点", "跟着节拍") {
		b.WriteString("\n若要求音乐同步，指定哪些画面动作落在重拍、哪些动作在拍前开始，弱拍留给动作余势。未提供节拍信息时只写相对节奏，不能声称听出了音频内容、速度或精确时间。")
	}
	return b.String()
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
	case containsAny(q, "套图", "商品海报", "电商封面") || !video && strings.Contains(q, "主图"):
		return "poster"
	case !video && containsAny(q, "写真", "证件照", "人像照片"):
		return "portrait"
	case containsAny(q, "生图提示词", "图片提示词", "视频封面") || !video && containsAny(q, "海报", "静物图", "一张图", "插画"):
		return "image"
	case containsAny(q, "剧情带货", "短剧带货"):
		return "dramasale"
	case containsAny(q, "开箱", "拆箱"):
		return "unboxing"
	case containsAny(q, "探店", "到店体验"):
		return "store"
	case containsAny(q, "带货", "卖货", "促单", "种草", "下单", "商品视频"):
		return "product"
	case containsAny(q, "品牌片", "广告", "tvc", "宣传片"):
		return "adfilm"
	case containsAny(q, "产品展示", "商品展示", "转台", "360度", "360°"):
		return "showcase"
	case containsAny(q, "漫画", "漫剧", "分格"):
		return "comic"
	case containsAny(q, "短剧", "反转剧情", "小剧场"):
		return "drama"
	case containsAny(q, "科普", "知识解说", "原理", "教学", "知识讲解") || strings.Contains(q, "为什么") && video:
		return "knowledge"
	case containsAny(q, "口播", "对镜讲", "出镜讲"):
		return "talk"
	case containsAny(q, "vlog", "生活记录", "随手拍"):
		return "vlog"
	}
	return ""
}

// Keep physical behavior tied to the specific subject. A material cue
// is optional and never a claim that the uploaded product has a feature.
func materialDetail(q string) string {
	switch {
	case containsAny(q, "穿搭", "服装", "外套", "连衣裙", "大衣", "衬衫", "面料", "针织"):
		return "服饰看版型与垂感。用肩线、腰线或下摆做比较基准，侧光显出织纹。动态画面让布料跟随重心移动，人物停下后衣摆才回落。"
	case containsAny(q, "食品", "美食", "火锅", "甜点", "面包", "蛋糕", "咖啡", "奶茶", "饮料", "果汁"):
		return "食物只选一种符合冷热和质地的变化，如薄皮断裂、汤汁挂壁或冰块碰杯。用侧逆光交代断面或液体边缘。视频让原声对准变化发生的一瞬，留出看清结果的时间。"
	case containsAny(q, "口红", "美妆", "粉底", "护肤", "面霜", "精华液"):
		return "美妆用侧光显示质地和涂开后的边缘。试色锁定白平衡、曝光和肤色，不靠换光证明效果，不虚构前后功效。"
	case containsAny(q, "耳机", "数码", "键盘", "智能手表", "充电器"):
		return "数码产品以手指或接口交代尺度，明确接触位置和操作后的可见反馈。只展示已有依据的结构和功能，不臆造屏幕、指示灯或性能数据。"
	}
	return ""
}
