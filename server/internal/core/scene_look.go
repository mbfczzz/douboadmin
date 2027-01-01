package core

// A material or a gesture must be present in the actual picture before
// it can drive a shot. A shirt on a presenter isn't a fashion commercial.
func (d photography) study(pins []string) string {
	q, scene := d.brief, d.scene
	genre := shootingSubject(q)
	if len(pins) == 1 && (genre == "" || genre == "general") {
		genre = pins[0]
	}
	switch {
	case genre == "comic" || containsAny(scene, "漫画分格", "原画线条", "二维动画", "水墨画", "剪纸动画"):
		return "illustration"
	case d.frame != "" && d.frame != "concealed":
		return d.frame
	case d.frame == "concealed":
		// Give a product its own material and edge lighting even if the
		// presenter cannot be shown.
		if containsAny(scene, "产品", "商品", "包装") {
			return "object"
		}
		return "concealed"
	case paperWithoutWords.MatchString(q) && containsAny(scene, "一本书", "书名", "书页", "书封", "书脊", "绘本", "翻书", "纸张"):
		return "paper"
	case containsAny(scene, "反打", "对峙", "一男一女", "相视一笑") ||
		containsAny(scene, "两人", "两个人", "二人") && containsAny(scene, "对视", "交谈", "对话", "面对面", "同框", "相视", "说话") ||
		containsAny(scene, "男主", "男生") && containsAny(scene, "女主", "女生") && containsAny(scene, "对视", "相互", "面对", "看向对方"):
		return "dialogue"
	case peopleInScene(scene) && !selling.MatchString(q) && (genre == "talk" || genre == "drama" || containsAny(q, "元旦", "祝福", "拜年", "新春", "新年", "贺岁", "问候", "讲话") ||
		(genre == "" || genre == "general") && containsAny(scene, "原声口播", "口型同步", "出镜口播", "对口型", "对镜口播") &&
			!containsAny(scene, "商品特写", "产品特写", "近景展示", "试吃", "试穿", "展示商品", "包装特写")):
		if nightScene(q + scene) {
			return "nightPortrait"
		}
		return "portrait"
	case containsAny(scene, "书籍", "书封", "书页", "书名", "翻书", "绘本", "一本书", "荐书", "这本书", "书脊", "书的封面"):
		return "book"
	case containsAny(scene, "果肉", "果瓣", "果粒", "果囊", "汁水") && containsAny(scene, "果", "柚", "橙", "西瓜", "荔枝"):
		return "fruit"
	case containsAny(scene, "果皮", "水果", "鲜果", "苹果", "蜜柚", "橙子", "草莓", "荔枝", "葡萄", "西瓜", "柚子") && !containsAny(scene, "果汁", "手机", "电脑", "葡萄酒", "水果味"):
		return "produce"
	case containsAny(scene, "车身", "前轮", "轮胎", "车轮", "轿车", "汽车", "跑车") && (containsAny(q, "汽车", "轿车", "赛车", "跑车", "车辆", "车身", "驾驶", "追车") || genre == "showcase") && !containsAny(scene, "自行车", "摩托车"):
		return "vehicle"
	case containsAny(scene, "膏体", "面霜", "粉底", "口红", "唇膏", "精华液", "乳液"):
		return "cosmetic"
	case containsAny(scene, "咖啡液", "茶汤", "杯沿", "液面", "酒液", "气泡水", "摇晃酒杯", "奶泡"):
		return "drink"
	case containsAny(scene, "雾滴", "香水瓶", "玻璃瓶", "透明瓶", "玻璃杯"):
		return "glass"
	case containsAny(scene, "皮脆", "酥皮", "糕点", "面包", "蛋糕", "饼干", "巧克力", "烤肉", "红肠", "菜品", "美食", "食物", "食材", "锅中", "筷子", "汤汁", "断面", "切面", "肉质", "面条"):
		return "food"
	case containsAny(scene, "耳机", "腕表", "手表", "戒指", "项链", "首饰", "珠宝", "耳饰", "金属", "表盘") &&
		(containsAny(q, "珠宝", "耳机", "首饰", "金属", "表盘", "腕表", "手表", "戒指", "项链") || genre == "showcase"):
		return "finish"
	case nightScene(q+scene) && peopleInScene(scene):
		return "nightPortrait"
	case containsAny(scene, "穿搭", "裙摆", "面料", "袖口", "衣摆", "织纹", "驳领", "大衣", "衬衫") &&
		containsAny(q, "穿搭", "服装", "面料", "服饰", "试穿", "版型", "显瘦", "时装", "走秀"):
		return "fabric"
	case containsAny(scene, "猫粮", "狗粮", "干粮", "湿粮", "猫咪", "橘猫", "猫爪", "小狗", "狗狗", "幼犬"):
		return "animal"
	case containsAny(scene, "鞋带", "鞋底", "运动鞋", "跑鞋", "球鞋", "长靴") && containsAny(q, "鞋", "靴"):
		return "shoe"
	case containsAny(scene, "包装", "包装盒", "封条", "盒盖", "瓶盖", "杯盖", "卡扣", "开箱", "产品", "商品"):
		return "object"
	case containsAny(scene, "雨滴", "雨幕", "积水", "雨夜", "雨丝", "细雨", "雨水", "下雨"):
		return "rain"
	case containsAny(scene, "河面", "海面", "水面", "池水", "水波", "湖面", "海浪") && !peopleInScene(scene):
		return "water"
	case peopleInScene(scene):
		return "portrait"
	case containsAny(scene, "古城", "古迹", "古镇", "石板路", "砖墙", "古建", "城墙", "雕花", "瓦当", "老街"):
		return "heritage"
	case containsAny(scene, "入口", "长廊", "庭院", "园林", "门洞", "门框", "屋檐", "窗棂", "街巷", "展厅", "客房", "大厅", "建筑", "店内"):
		return "space"
	case containsAny(scene, "山谷", "海边", "山脊", "田野", "森林", "远山", "草地", "山间", "山峰", "林间", "茶园", "云海"):
		return "landscape"
	}
	return ""
}

func peopleInScene(scene string) bool {
	return containsAny(scene, "人物", "女主", "男主", "女孩", "男孩", "女人", "男人", "女生", "男生", "女性", "男性", "女士", "男士",
		"出镜", "口播", "顾客", "师傅", "店员", "主持人", "正对镜头", "开口说", "眼神", "面部", "脸颊", "抬眼", "低头", "她", "他在", "他向", "母亲", "父亲", "妈妈", "爸爸", "孩子", "老人")
}

// The light describes its physical effect. Use relative palette choices
// so an unknown product is never assigned a colour or material.
type lightStudy struct{ effect, palette string }

// A plan can open on a person and reveal the product several shots later.
// Re-evaluate the visible subject per shot. Only a specific detail can
// inherit a material (e.g. a page belongs to the book just introduced).
func (d photography) atShot(action string) photography {
	d.scene = action
	switch {
	case d.kind == "illustration":
	case d.kind == "book" && containsAny(action, "内页", "翻书", "举书", "合上书", "封面", "页角", "目录"):
	case d.kind == "nightPortrait" && peopleInScene(action):
	default:
		d.kind = d.study(nil)
	}
	return d
}

var lightStudies = map[string]lightStudy{
	"heritage":      {"用斜光擦出表面凹凸，让细小投影勾出磨损的边缘，远处仍能读出空间", "以原有材质为主色，近处纹理留住细微色差，远处随空气透视减淡"},
	"silhouette":    {"以亮背景衬出剪影，主体内部保持暗面，只让轮廓和留白交代动作", "靠明度区分前后轮廓，环境色只留在亮部，暗面保持干净"},
	"hands":         {"手指在接触面上投下短影，让指腹施力的方向清楚可见，亮面保留纹理", "保持手部肤色自然，操作区域与背景分出明暗，手指边缘不染色"},
	"back":          {"让光沿肩线擦出窄亮边，头部轮廓与远处分开，背部暗面保留纹理", "保留人物衣着原色，用明度分开肩背与远景"},
	"concealed":     {"侧后光擦亮动作的外轮廓，让遮挡处保持暗面，反光不泄露画外细节", "用明暗分离动作与背景，保留可见材质的本色"},
	"paper":         {"用侧光擦出纸面纤维和页边的窄影，亮部保留纸张厚薄变化", "以纸白为中性基准，暗部保留细微色差"},
	"book":          {"亮面避开书名，纸边的窄影显出页与页的厚度，指影不压住字面", "书封原色最醒目，纸白作中性基准，周围杂色压低一档"},
	"fruit":         {"让光透进果肉，汁液的亮点留在边缘，明亮处仍看得清纤维", "果肉保留原色和深浅差异，亮点接近白，背景低饱和"},
	"produce":       {"从表皮擦出细微起伏，边缘亮度逐渐过渡到暗面，留住完整形状", "保留果实本身的颜色差异，背景降低彩度，让最饱满的一侧先被看见"},
	"cosmetic":      {"用一道宽亮面交代质地，明暗交界仍看得清细纹，涂抹前后曝光一致", "锁住白平衡和实物色相，周围环境色不染到试色区域"},
	"vehicle":       {"让环境反射顺着车身折线连续延伸，暗面保留钣金起伏，轮胎下有实影", "保留车漆本色，环境反光隔出明暗面，玻璃与车身不糊成一片"},
	"food":          {"让表面起伏有细小阴影，最亮处仍有纹理，接触面留一线暗部", "保留食物本色，亮面与暗面有细微色差，暗部不染灰绿"},
	"drink":         {"透光留住液体的厚薄差，表面亮带随波纹收窄，最亮处仍有层次", "保留饮品原色，反光接近中性，背景降低彩度"},
	"glass":         {"用一条长反射描出曲率，对侧留细暗边，正面保持通透可读", "保留透明材质的本色，环境色只落在边缘反射里"},
	"finish":        {"窄亮边紧邻一条暗反射，沿曲面显出弧度，不让高光吞掉刻纹", "高光中性，暗部保留材质原色，背景少用抢眼的反射色"},
	"fabric":        {"擦过面料的光显出织纹，褶皱暗部有细节，转动时高光沿折线走", "以面料原色为准，背景降彩度，肤色和衣料不互相染色"},
	"shoe":          {"低斜光扫出鞋面纹路，鞋底贴地的窄影交代受力，亮边不溢出", "保留鞋面本色，地面压低彩度，让轮廓先被看见"},
	"object":        {"用一宽一窄的明暗面分出结构，反光避开正面标记，接触阴影紧贴实物", "用商品原色领画面，周围降低饱和度，白色区域保留层次"},
	"animal":        {"柔和亮边勾出毛尖，暗面保留毛色与纹理，眼中只留细小光点", "按原有毛色分出层次，环境色收敛，不给浅色毛发染色"},
	"portrait":      {"眼窝有微弱反射补光，鼻影短而软，背景比脸暗半档，转头时曝光不抽动", "以自然肤色为基准，背景比前景低饱和，脸部亮面不过白"},
	"nightPortrait": {"侧面微弱补光托住眼窝，远处亮点保留颜色，脸部曝光不随背景明灭", "肤色保持中性，环境色只勾侧脸和肩线，暗部留层次"},
	"dialogue":      {"明暗分界留在脸侧，暗侧眼神可读。两人的脸朝向不同，亮面都朝同一个光源", "各自肤色保持自然，背景降彩度，用明暗分开前后关系"},
	"rain":          {"让背向光的区域托出细亮的雨线，反光保留纹理，避免整面发白", "反光只带出光源本色，暗部压低饱和度，留出远近灰阶"},
	"water":         {"以掠射亮点刻出波纹，暗面留出倒影层次，曝光不跟着闪点跳动", "水色承接周围环境的倒影，亮点中性，远景降低对比"},
	"space":         {"用近处的暗面框住纵深，侧光擦亮结构的边缘，亮部仍看清纹理", "以空间原有材质为主色，远处降低饱和度，亮面不过白"},
	"landscape":     {"让近处暗面和远处亮面形成纵深，保留亮部纹理与远景的空气层次", "近景保留本色，远景降低反差和彩度，亮暗交界留出细微色差"},
	"illustration":  {"沿原画明暗块塑形，保留线条收笔和留白，不额外叠写实反光", "沿用原画主色，点色只引向当前动作，跨格保持色块关系"},
}

func (d photography) design(field string, p facePlan) string {
	style := lightStudies[d.kind]
	switch field {
	case "light":
		return d.lighting(style.effect)
	case "color":
		if d.monochrome() {
			return "全片守住同一灰阶，主体边缘与背景错开一个明度层次，暗处保留纹理。"
		}
		if style.palette != "" {
			return style.palette + "。"
		}
	case "camera":
		return d.cameraPlan(p)
	}
	return ""
}
