package core

import "testing"

var twoPeople = []faceReference{{"长发女生", "@图片1"}, {"棕色外套男士", "@图片2"}}

// Beside a swap the model writes how well it is to be done, whatever comes to
// it. None of that is something else to change, so that the same request is
// always recommended the same way.
func TestTheModelsOwnRemarksChangeNothing(t *testing.T) {
	const said = "把长发女生换成图片1，棕色外套男士换成图片2"
	for _, part := range []string{"保留固定机位", "固定机位", "保留原片所有动作、走位、表情、口型", "沿用原视频时长和画幅", "其余人物身份不变", "不改变原片内容", "除主体外其他内容不做改动", "除人物外不做任何修改", "仅替换主体", "不影响其他人物",
		"无其他修改", "没有其他要求", "暂无", "人物自然融入画面", "人物与背景光影自然融合", "无抠图感", "面部特征全程稳定一致", "五官清晰", "与参考图高度相似", "提高人脸相似度", "严格还原@图片1的人物形象", "以@图片1为唯一人物参考", "全程保持同一人物",
		"侧脸和转身也要保持一致", "替换要彻底", "不残留原人物特征", "避免出现原人物的脸", "避免变脸、串脸", "无重影、无闪烁", "手指正常", "动作自然连贯", "口型与原声精准匹配", "真人实拍效果", "写实风格", "避免AI感", "高清画质", "整体画面和谐统一", "替换后效果逼真",
		"整个人替换", "不只换脸", "含服装、发型、鞋子", "服饰配饰一并替换", "长发女生接替原角色的所有动作", "由@图片1人物完成原片全部动作", "完整复刻原视频动作和运镜", "水印保持原样", "产品不变形", "人物居中", "保留俯拍视角", "12秒", "竖屏9:16",
		"两人身份不要互换", "两人位置不变", "保持两人的站位和互动关系", "按角色分别替换", "左边是@图片1", "长发女生和棕色外套男士同时替换", "两人服装均按各自图片", "以及其他学员、队形、动作、机位和背景音乐", "桌面整洁", "神态从容"} {
		if asksElse(part, twoPeople, said) {
			t.Errorf("%q changes something else", part)
		}
	}
	for _, part := range []string{"画面中不要出现多余的人", "更像真人", "效果更好", "与原图一致"} {
		if asksElse(part, twoPeople, "把长发女生换成图片1的人，要像真的一样") {
			t.Errorf("%q changes something else", part)
		}
	}
	if asksElse("人物自然融入画面", []faceReference{{"人物", "@图片1"}}, "除人物外其他保持不变") {
		t.Error("whom it is of is in the user's words too, and that is no wish")
	}
}

// What is changed, in the user's words or put in others by the model, and what
// only keeps the original or says the swap once more.
func TestWhatADirectionChanges(t *testing.T) {
	for part, want := range map[string]bool{
		"口型同步": false, "更加自然": false, "更加一致": false, "不要AI感": false, "背景不要换": false, "其余都不变": false, "换得自然一点": false, "口型对得上就行": false, "表情别太僵硬": false, "相似度高一点": false,
		"长发女生替换为@图片1": false, "人物必须替换成@图片1": false, "女讲师替换@图片2": false, "@图片1为短发女士": false, "把长发女生换成@图片1的外国人": false, "人物换成@图片1的猫": false, "那个骑车的小伙子换成我": false, "骑车的小伙子替换成@图片1": false, "大熊猫换成@图片1": false, "路上的人换成@图片1": false, "旁边的人换成我": false, "其中一个人换成@图片1": false, "其他人也换成@图片1": true, "其他人都换掉": true, "所有镜头中的长发女生均替换": false,
		"人物以@图片1为准": false, "按照@图片1的样子": false, "发型和@图片1一样": false, "衣服也换成@图片1的": false, "服装必须换成@图片1的服装": false, "鞋子也按@图片1": false, "帽子也要": false, "把头换成@图片1的": false,
		"白鹅替换长发女生": false, "戴草帽的白鹅接替围观女童": false,
		"背景换成海边": true, "背景必须换成@图片1的背景": true, "场景以@图片1为准": true, "背景跟@图片1一样": true, "姿势跟@图片1一样": true, "光线和@图片3一致": true, "整体感觉和@图片3一致": true, "杯子换成@图片3": true, "包包换成@图片2里的包包": true, "换个背景": true, "原来的背景不要": true, "原片背景虚化": true,
		"长发女生穿@图片3的衣服": true, "白裙替换女主的衣服": true, "两人服装分别换成红色和蓝色": true, "发型分别改为长发和短发": true, "服装保持黑色西装": true, "长发女生戴上墨镜": true, "保留原片动作并戴眼镜": true, "身材更丰满": true,
		"长发女生的台词换掉": true, "用男声代替女声": true, "说：“你好”": true, "不要台词": true, "文案用我的": true, "原声放大": true, "使用原视频声音": false, "化淡妆": true, "加字幕": true, "原视频加个字幕": true, "原片的水印不要": true, "去掉水印": true,
		"长发女生的表情换成微笑": true, "全程保持微笑": true, "动作幅度大一点": true, "画面更明亮": true, "整体保持日系风格": true, "全程保持夜景": true, "改成傍晚": true, "景别改为全景": true, "镜头改为背面": true, "原视频慢放": true, "镜头2移到开头": true,
		"保留原片场景并加一只猫": true, "结尾给长发女生特写": true, "性别改为男性": true, "画面仅保留长发女生": true, "不要原片男主": true, "男主替换为一位帅哥": true, "路人替换为学生": true, "路人也换脸": true, "后面的人也换掉": true, "身后的人也换掉": true, "后面的人换成别人": true, "后面的人换成@图片1": false,
	} {
		if asksElse(part, twoPeople, part) != want {
			t.Errorf("%q changes something else: %v", part, !want)
		}
	}
	// In words of the model's own, of what the user spoke of.
	for part, said := range map[string]string{"体型苗条": "瘦一点", "全程保持笑容": "要一直笑着", "画面保持夜晚氛围": "要晚上的感觉", "冬季场景": "冬天", "肤色更深": "黑一点", "环绕运镜": "镜头转一圈", "画面不出现文字": "画面里不要出现字", "女主身穿西装": "穿正装",
		"整体色调偏暖": "整体调成暖色", "长发女生始终直视镜头": "让她一直看着镜头", "长发女生落泪": "让她哭", "镜头固定不动": "改成固定镜头", "长发女生站位偏左": "人站左边一点",
		"桌面整洁干净": "桌子收拾一下",
		"眼神看向镜头": "眼睛看镜头", "背景中不出现其他人": "后面的人不要", "其他人物换脸": "其他人的脸也要换掉"} {
		if !asksElse(part, twoPeople, "把女主换成图片1，"+said) {
			t.Errorf("%q is what %q asks for", part, said)
		}
	}
}
