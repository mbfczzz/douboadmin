package core

import (
	"regexp"
	"strings"
)

// A landing must be something we can actually see in this shot. The
// camera starts on a spatial reference, moves for a reason, then rests
// on the result. Never read out an object mentioned only in a line.
type cameraBeat struct {
	start, trigger, end string
}

var (
	turningPage = regexp.MustCompile(`(?:翻|掀|揭|展开)[^。！？\n]{0,8}(?:书|页|目录)|翻阅`)
	openFruit   = regexp.MustCompile(`剥开|拨开|掰开|撕开|分开|切开|果肉露出`)
)

func (d photography) beat(shot string) cameraBeat {
	has := func(terms ...string) bool { return containsAny(shot, terms...) }
	switch {
	case d.frame != "" || d.kind == "paper":
		return cameraBeat{}
	case d.kind == "book" && has("指尖", "手指", "食指", "拇指") && has("目录", "内页", "行字") && has("划", "停", "指向", "滑"):
		return cameraBeat{"从斜上方收进手和内页", "手指一动", "指尖停下的那一行"}
	case d.kind == "book" && turningPage.MatchString(shot):
		return cameraBeat{"贴着书脊看页边", "书页翻起时", "纸边落稳后的内页"}
	case d.kind == "book" && has("封面", "书名", "扶正", "举书", "合上书"):
		return cameraBeat{"让书的上下边都入画", "封面朝向观众时", "完整的封面"}
	case d.kind == "fruit" && openFruit.MatchString(shot):
		return cameraBeat{"从果实轮廓近景起", "裂缝打开时", "刚露出的果肉断面"}
	case d.kind == "fruit" && has("果粒", "果肉", "汁水", "果瓣"):
		return cameraBeat{"从果肉的侧面近景起", "汁液亮点出现时", "果肉最清晰的一层"}
	case (has("喷头") && has("压下", "按下") || has("喷出", "喷洒")) && has("喷雾", "雾滴", "水雾"):
		return cameraBeat{"侧面近景留出喷射方向", "喷出的瞬间", "光里最清楚的一层雾滴"}
	case has("锅盖") && has("揭开", "掀开", "抬起", "打开"):
		return cameraBeat{"从锅沿和盖子相接的近景起", "盖沿离开时", "刚露出的锅内细节"}
	case has("走进", "走向", "走到") && has("坐到", "坐下", "落座") && peopleInScene(shot):
		return cameraBeat{"从侧面中景留出落座的位置", "人物走近时", "坐稳后的肩线和表情"}
	case has("合上盒", "盖上盖", "扣上盖", "扣紧"):
		return cameraBeat{"斜侧近景看两边对位", "将要扣合时", "闭合处的接缝"}
	case has("拇指", "手指", "指尖") && has("按下", "按钮", "卡扣", "开关", "按动"):
		return cameraBeat{"从指尖和按压处同框起", "手指接触时", "按下后发生变化的位置"}
	case has("封条", "撕开包装", "拆开包装", "打开盒盖", "掀开盒盖"):
		return cameraBeat{"从包装的斜上方起", "封口打开时", "露出的第一处实物细节"}
	case has("倒入", "倾倒", "注入", "流进") && has("水", "酒", "液", "茶", "咖啡", "杯"):
		return cameraBeat{"从容器边缘的侧面近景起", "液体落下时", "液面波纹收拢的位置"}
	case has("折断", "掰开", "酥皮破", "切开", "咬开") && d.kind == "food":
		return cameraBeat{"从食物侧面近景起", "表面裂开时", "新露出的断面"}
	case has("眼神", "视线", "对视") && has("对方", "两人", "对视", "反打"):
		return cameraBeat{"沿两人的视线轴同侧取景", "视线相接时", "接住目光的那张脸"}
	case has("递给", "递过", "交给", "接过", "交到"):
		return cameraBeat{"从交接双方同框起", "物件换手时", "接手的一方"}
	case d.kind == "nightPortrait" && has("烟花", "灯笼") && has("身后", "远处", "夜空") && has("人物", "他", "她", "男子", "女子", "人群"):
		return cameraBeat{"以人物肩线框住亮处", "背景亮起时", "近处仍能看清的表情"}
	case has("回头", "回眸", "回望") && peopleInScene(shot):
		return cameraBeat{"从肩线以上近景起", "转头时", "回望的眼神"}
	case has("抬头", "抬眼", "抬起头"):
		return cameraBeat{"从眼平半身构图起", "目光抬起时", "双眼和眉间的细微变化"}
	case has("看向镜头", "望向镜头", "看着镜头", "直视镜头"):
		return cameraBeat{"与眼睛等高取景", "视线对准镜头时", "眼神和嘴角的变化"}
	case has("推门", "打开门", "门被推开", "穿过门", "走进门", "跨进门"):
		return cameraBeat{"以门边作近景遮挡", "门内空间显露时", "门后第一层清晰的景物"}
	case d.kind == "vehicle" && has("行驶", "驶过", "开过", "驶入", "加速", "转弯"):
		return cameraBeat{"从轮轴高度收进车身和路面", "车身经过时", "车轮与路面相接的实处"}
	case d.kind == "cosmetic" && has("推开", "涂开", "抹开", "延展"):
		return cameraBeat{"侧面近景让涂抹方向留有余量", "膏体延展开时", "涂层由厚到薄的交界"}
	case d.kind == "shoe" && has("落脚", "落地", "踏下", "蹬地", "起跑"):
		return cameraBeat{"贴地拍鞋侧与地面", "鞋底受力时", "鞋面折线与落脚点"}
	case has("奔跑", "跑过", "跑向", "跑步") && has("人", "他", "她", "运动员", "男", "女", "脚") && !has("身后", "远处", "背景里"):
		return cameraBeat{"从侧面全身景起", "脚步提速时", "下一次落脚的重心"}
	case has("路面", "积水", "水洼") && has("踩", "踏", "脚步"):
		return cameraBeat{"贴近地面取低机位", "脚落下时", "被打碎的水面反光"}
	case has("水面", "池水", "河面", "湖面") && has("倒影", "水纹", "涟漪", "波纹"):
		return cameraBeat{"从贴水的低角度起", "水纹扩开时", "波纹与静水交界处"}
	case has("转动", "旋转", "转台") && d.kind == "finish":
		return cameraBeat{"正面近景让轮廓完整", "物体转动时", "亮边经过的结构转角"}
	case has("衣摆", "裙摆", "下摆") && has("扬起", "飘起", "转身", "旋转", "摆动", "走动"):
		return cameraBeat{"从侧面留足下摆空间", "下摆扬起时", "布料回落的边缘"}
	case has("猫", "小狗", "耳朵", "鼻尖") && d.kind == "animal":
		return cameraBeat{"从动物眼高取近景", "注意力转移时", "视线朝向的一侧"}
	}
	return cameraBeat{}
}

func (b cameraBeat) still() string {
	return strings.TrimPrefix(strings.TrimSuffix(b.start, "起"), "从") + "，固定画框，" + b.trigger + "把焦点留在" + b.end
}
