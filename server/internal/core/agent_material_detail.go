package core

import (
	"regexp"
	"strings"
)

// Target phrases carry more weight than props. In "穿衬衫的男生拍耳机广告"
// the shirt is not the product. A replacement overrides the old brief.
var productPhrase = regexp.MustCompile(`([^，,。；;\n]{1,18}?)(?:的)?(?:广告|宣传片|品牌片|带货|种草|tvc|推广片|产品展示)`)

func materialDetail(q string) string {
	for _, verb := range []string{"产品换成", "商品改成", "改拍", "产品是", "商品是", "主推"} {
		if _, target, found := strings.Cut(q, verb); found {
			product, _, _ := strings.Cut(target, "，")
			cue := categoryCue(product, target)
			if cue != "" || verb != "主推" {
				return cue
			}
		}
	}
	if _, target, found := strings.Cut(q, "换成"); found {
		if cue := categoryCue(target, target); cue != "" {
			return cue
		}
	}
	if match := productPhrase.FindStringSubmatch(q); match != nil {
		name := []rune(match[1])
		// Prefer the nearest product noun over an earlier person or setting.
		for _, size := range []int{2, 4, 8, len(name)} {
			if cue := categoryCue(string(name[max(0, len(name)-size):]), q); cue != "" {
				return cue
			}
		}
	}
	return categoryCue(q, q)
}

// Product cues supplement the effective brief. Keep the visual observation
// useful on its own; camera motion and sync sound are for video only.
func categoryCue(q, context string) string {
	switch {
	case containsAny(q, "猫粮", "狗粮", "犬粮", "宠物粮", "宠物食品", "宠物零食", "猫吃粮", "猫吃猫食", "狗吃粮", "猫条", "猫罐头", "狗罐头", "猫饭", "犬食", "湿粮", "猫干粮", "狗干粮", "猫咪冻干", "猫咪零食", "cat food", "dog food"):
		return petFoodDetail(context)
	case containsAny(q, "猫砂", "猫爬架", "猫窝", "猫玩具", "逗猫", "狗窝", "牵引绳", "宠物用品", "宠物玩具", "宠物饮水"):
		return "宠物用品从动物眼高观察。以爪子落点、毛发接触面或牵引绳松紧交代尺度和真实反馈。人的手只做必要操作，露出产品的关键结构。不要用宠物摆拍、拟人表演或夸张效果代替功能。"
	case containsAny(q, "穿搭", "服装", "外套", "连衣裙", "大衣", "衬衫", "面料", "针织", "羽绒服", "西装", "牛仔裤", "裙子"):
		return "服饰看版型与垂感。用肩线、腰线或下摆做比较基准，侧光显出织纹，锁住肤色和服装原色。动态画面让布料跟随重心移动，人物停下后衣摆才回落。展示细节后给完整轮廓，别全程拍脸。"
	case containsAny(q, "运动鞋", "跑鞋", "球鞋", "长靴", "箱包", "背包", "手提包", "皮包", "行李箱"):
		return "鞋包交代受力点与真实尺度。让观众看清落脚时鞋面折线、提起时包带绷紧或拉链齿依次闭合，按实物只选其一。保留缝线、金属件和开合方向，结尾看清完整外形。"
	case containsAny(q, "香水", "香氛", "香薰", "精油"):
		return "香气用具体环境反应暗示。玻璃靠暗边勾轮廓、透光显示液面；若确有喷头，微距捕捉压下喷头后雾滴穿过窄光束，主光避开正面标签。香调和留香时间只采用用户资料。"
	case containsAny(q, "口红", "美妆", "粉底", "护肤", "面霜", "精华液", "防晒", "面膜", "彩妆"):
		return "美妆用侧光显示膏体切面、延展性或涂开后的边缘。试色锁定白平衡、曝光和肤色，不靠换光证明效果，不虚构前后功效。"
	case containsAny(q, "保温杯", "水杯", "水壶", "随行杯", "咖啡机"):
		return "器具优先表现与使用者接触的结构。确认杯盖、把手或按钮如何工作，用手的受力方向和机构真实反馈解释便利性。不要把旋盖改成弹盖，不用热气证明保温时长。"
	case containsAny(q, "咖啡", "奶茶", "饮料", "果汁", "气泡水", "汽水", "茶饮", "饮品", "牛奶", "茶叶"):
		return "饮品根据实际温度和质地选择液面、泡沫、冷凝水或蒸汽中的一个细节。让背光穿过杯沿，保留标签可读的角度。视频里以液面涟漪平复或最后一滴落下作收束，不让冷热特征互相矛盾。"
	case containsAny(q, "食品", "美食", "火锅", "甜点", "面包", "蛋糕", "烘焙", "零食", "巧克力", "拉面", "炸鸡", "饼干", "牛排", "披萨", "烤肉", "餐饮"):
		return "食物只选一种符合冷热和质地的变化，如薄皮断裂、汤汁挂壁或切面露出。用侧逆光交代断面与边缘，保留一处参照让人看清大小。视频让原声对准变化发生的一瞬，停留到质地可辨，别只拍食客表情。"
	case containsAny(q, "耳机", "数码", "键盘", "智能手表", "充电器", "手机壳", "音箱", "平板电脑", "笔记本电脑", "相机产品"):
		return "数码产品以手指或接口交代尺度，明确接触位置和操作后的可见反馈。金属边缘用窄条高光勾出，镜面避开杂乱反射。只展示已有依据的结构和功能，不臆造屏幕、指示灯或性能数据。"
	case containsAny(q, "手表", "腕表", "珠宝", "项链", "戒指", "首饰", "耳环", "黄金饰品"):
		return "首饰腕表用稳定支点、暗部反射和窄条亮边表现精度。焦点在镶嵌边缘、刻度或连接处停住；实戴时交代与皮肤的接触和比例。避免靠满屏闪光淹没工艺。"
	case containsAny(q, "汽车", "新能源车", "轿车", "跑车", "suv", "车身", "车灯"):
		return "车辆以一条真实车身折线、灯组或座舱操作为视觉线索。保持车轮接地、前进方向和环境反射一致。行驶镜头交代相机与车的相对速度，静态外观用移动反光揭示曲面，不编续航、速度或辅助驾驶能力。"
	case containsAny(q, "家电", "吸尘器", "扫地机", "洗衣机", "清洁剂", "收纳", "家具", "沙发", "床垫", "家居"):
		return "家居用品在真实空间里交代尺度，固定一个环境参照展示使用前后同一位置的变化。清洁类看清接触面和经过的路线，软装看清承重后的变形与回弹。不要用剪辑伪造效果或实验数据。"
	case containsAny(q, "民宿", "楼盘", "房产", "酒店", "样板间", "室内设计", "空间设计"):
		return "空间片按真实动线建立门窗、入口与主体区的位置。用近处遮挡打开纵深，让一处能体现用途的生活细节承担记忆点。保持垂直线、窗外朝向与日照一致，不虚构相邻房间或景观。"
	case containsAny(q, "软件", "小程序", "应用程序", "saas", "客户端", "app广告"):
		return "软件与服务先交代一个用户正在处理的具体麻烦，再让一次真实操作产生可辨的结果。屏幕只展示有依据的界面和状态；缺少素材时用情境与动作表达价值，精确界面留给后期，不虚构指标。"
	case containsAny(q, "猫咪", "小猫", "橘猫", "橘花猫", "橘白猫", "小狗", "狗狗", "宠物", "布偶猫", "金毛", "柴犬", "猫吃", "猫玩"):
		return petPerformance
	}
	return ""
}

const petPerformance = "动物表演以真实刺激带出自然反应，例如声源先出现，近侧耳朵先转，视线再跟过去。保持斑纹分布、四足支撑、身体比例和目光方向。除非明确要求拟人化，不安排动物捧碗、摆拍或对镜微笑。"

func petFoodDetail(q string) string {
	texture := "先分清干粮与湿粮。干粮看颗粒滚动、断面和落碗声，湿粮看肉丝分离、酱汁挂边与轻微舔食声。仅选与实物匹配的一种，形态未知时避免写死配方。"
	wet := containsAny(q, "湿粮", "猫条", "罐头", "肉泥", "鲜食", "肉酱")
	dry := containsAny(q, "干粮", "干猫粮", "干狗粮", "颗粒粮", "膨化粮")
	if wet && !dry {
		texture = "湿粮选与实物一致的细节，如勺背离开时湿润表面留下浅痕，或肉丝随勺分开。用侧逆光显示水润边缘，声音贴合轻柔的舔食，不出现干粮脆响。"
	} else if dry && !wet {
		texture = "干粮用掠过表面的侧光显出颗粒纹理。可以从碗沿一粒粮的滚动或近距离落碗声入手，跟到它停下，再看见鼻尖靠近。咀嚼声只在实际咬下时出现，颗粒数量与碗的位置接得上。"
	}
	return "宠物食品的主角是食物，宠物的反应让观众感受到吸引力。宠物照只约束动物，不能据此推断粮食形态、配方或品牌。\n" +
		texture + "\n" + petPerformance +
		"若拍广告，尽早给食物一次无遮挡的近景，气味用须毛或鼻尖的细微变化表现，避免反复拍低头闻碗。末镜让焦点回到真实商品或碗内可见的食物，动物仍处在合理的背景位置。别把吃相写成营养或功效证明。"
}
