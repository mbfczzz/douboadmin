package core

func isStill(id string) bool {
	return id == "image" || id == "poster" || id == "portrait"
}

func stillSubject(q string) string {
	switch {
	case containsAny(q, "主图", "商品图", "产品图", "商品海报", "套图", "电商封面"):
		return "poster"
	case containsAny(q, "写真", "人像", "形象照", "证件照", "肖像"):
		return "portrait"
	}
	return "image"
}

// A still needs its own material and layout decisions. Don't recycle film
// directions such as pan, sound cues or a sequence of product reveals.
func stillDetail(q string) string {
	switch {
	case containsAny(q, "证件照", "一寸照", "二寸照"):
		return "证件照正面平视、双肩平衡、头顶留白。尺寸、背景色和衣领按指定选项，保留本人五官比例，不添加配饰、相框或标尺。"
	case containsAny(q, "试衣", "换装", "换穿", "换衣服"):
		return "试衣区分人物图与服装图。依原姿态决定领口、袖口、腰线和衣摆的位置，保留手、头发与衣物的前后遮挡；服装图里的脸和场地不带入。"
	case containsAny(q, "静物", "商品", "产品", "主图", "包装"):
		return "商品正面关键区域无遮挡，确定承托面和接触阴影。玻璃用反射边界分离背景，金属用连续窄亮边，织物用掠射光看经纬。只用符合实物的一种。只有正面照时不要发明背面和内部结构。"
	case containsAny(q, "海报", "封面", "招贴", "宣传图"):
		return "先给一个主视觉确定阅读入口。标题区有连贯的明暗底，不压住脸或核心物件。竖屏避开边缘遮挡，横幅沿视线方向留空间。没有提供文案时保留可排字区域。"
	case containsAny(q, "旅行", "风景", "建筑", "室内", "空间"):
		return "以前景边界确定观看位置，中景放视觉中心，远景用空气透视拉开深度。建筑透视线方向一致，室内窗景与投影光向一致。"
	case containsAny(q, "猫", "狗", "宠物"):
		return "相机放在动物眼高附近，眼睛是清晰焦点。按原图保留毛色分区、耳尖和胡须，明确四足支撑和接触阴影，避免人的手势。"
	case containsAny(q, "插画", "绘本", "漫画", "海报设计"):
		return "选定线条笔触、色块关系与纸面质感，靠剪影和负形区分主体；沿用已给角色的造型语言，不擅自改成摄影。"
	}
	return ""
}
