package core

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	viewSize       = regexp.MustCompile(`极近特写|大特写|特写|中近景|中远景|近景|中景|远景|全景|半身|全身景|微距|俯拍|仰拍|低机位|高机位|平视|越肩|过肩`)
	stillView      = regexp.MustCompile(`固定(?:大?特写|[中近远全]景|中近景|近景|平视|俯拍|构图|机位|镜头)|(?:景|特写|机位|相机|镜头)(?:全程|保持)?(?:固定|静止|不动)`)
	lensTravel     = regexp.MustCompile(`推进|推近|缓推|慢推|轻推|快推|推镜|前推|推入|推向|推到|推至|拉远|拉开|后拉|拉镜|后退运镜|侧移|平移|横移|移镜|摇镜|摇向|摇到|摇摄|跟拍|跟移|跟镜|跟到|跟随拍摄|环绕|绕拍|升降|航拍|下摇|上摇|下移|上移|变焦|手持`)
	forbidMotion   = regexp.MustCompile(`(?:不(?:能|要|用|需|许|做)?|别|勿|禁止|避免|拒绝|取消)(?:有|再|任何|用|做|镜头|相机|大幅|快速|频繁|缓慢|推拉|俯拍|仰拍|运镜|移动|摄像机|晃动|` + lensTravel.String() + `|推|拉|摇|移|绕|镜|和|与|或|、)+(?:[，。、；！,.!;\s]|$)`)
	operator       = regexp.MustCompile(`(?:镜头|摄影机|相机|机位|运镜|画框|稳定器)[^，,。；;\n]{0,14}$`)
	physicalMotion = regexp.MustCompile(`手[持拿握]|[指手]尖?|袖口|[他她它]|把|将|推动|杯|书|门|商品|拉链|人物|男[人生主]|女[人生主]|身体|脚步|椅子|影子|视线|目光|光斑|反光|亮带|焦点|画中|产品|主光|灯光|高光|亮边|光束|光线|阴影|剧情|瓶身|车身`)
)

func hasTravel(text string) bool {
	return travelWord(text) != ""
}

// Distinguish an actor carrying an object from a handheld shot; a hand
// bringing a prop closer does not move the camera.
func travelWord(text string) string {
	if !lensTravel.MatchString(text) {
		return ""
	}
	text = forbidMotion.ReplaceAllString(text, "")
	for _, at := range lensTravel.FindAllStringIndex(text, -1) {
		word := text[at[0]:at[1]]
		before := text[:at[0]]
		if sep := strings.LastIndexAny(before, "，,。；;：:\n、"); sep >= 0 {
			before = before[sep:]
		}
		if word == "手持" && !startsWithAny(text[at[1]:], "跟", "拍", "镜", "运镜", "摄影", "相机", "机位", "感", "纪实", "视角") && !operator.MatchString(before) {
			continue
		}
		if !operator.MatchString(before) && physicalMotion.MatchString(before) && !strings.HasSuffix(word, "拍") {
			continue
		}
		return word
	}
	return ""
}

func (d photography) cameraPlan(p facePlan) string {
	if d.fixed {
		return d.holdView()
	}
	if path := d.requestedPath(); path != "" {
		return path
	}
	if d.frame != "" || d.kind == "paper" {
		return d.framing()
	}
	heads := shotStarts(p.Prompt)
	if d.one {
		return d.trackingView()
	}
	if len(heads) == 0 {
		if len(p.Shots) > 1 {
			return d.framing()
		}
		if plan := d.shotPlan(d.scene, 0, 1); plan != "" {
			return plan
		}
		return d.framing()
	}
	if len(heads) > shownShots {
		return ""
	}
	var notes []string
	for i, h := range heads {
		end := len(p.Prompt)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		action := visibleStaging(shotBody(p.Prompt[h[1]:end]))
		now := d.atShot(action)
		told := now.shotPlan(action, i, len(heads))
		if told != "" && (len(notes) == 0 || !strings.HasSuffix(notes[len(notes)-1], told)) {
			notes = append(notes, "镜头"+strconv.Itoa(i+1)+told)
		}
	}
	if len(notes) == 0 {
		return d.framing()
	}
	return strings.TrimRight(strings.Join(notes, "；"), "。") + "。"
}

// Existing motion has priority. Resolve a focal destination, not a second
// movement. When nothing motivates a move, compose the visible action.
func (d photography) shotPlan(action string, i, count int) string {
	beat := d.beat(action)
	still := stillView.MatchString(action) || fixedView(action)
	if beat.end != "" {
		if still {
			return "固定构图，" + beat.trigger + "把焦点留在" + beat.end
		}
		if hasTravel(action) {
			return beat.trigger + "减速，焦点落在" + beat.end
		}
		if forbidMotion.MatchString(d.brief) || forbidMotion.MatchString(action) || hasTravel(d.brief) {
			return beat.trigger + "保住" + beat.end + "的清晰度"
		}
		if viewSize.MatchString(action) {
			return "沿用本镜景别，" + beat.trigger + "让视线落在" + beat.end
		}
		if i+1 == count && count > 1 || containsAny(action, "转台", "旋转") {
			return beat.still()
		}
		return beat.start + "，" + beat.trigger + d.travel(action) + "，停在" + beat.end
	}
	if hasTravel(action) || still || viewSize.MatchString(action) {
		return ""
	}
	return strings.TrimSuffix(d.framing(), "。")
}

func (d photography) travel(action string) string {
	switch {
	case d.kind == "book" && containsAny(action, "指尖", "手指", "食指", "拇指") && containsAny(action, "划", "滑"):
		return "沿字行短移"
	case d.kind == "book" && turningPage.MatchString(action):
		return "守住书脊这条轴线"
	case d.kind == "vehicle":
		return "侧向同速跟拍"
	case d.kind == "cosmetic" || d.kind == "shoe":
		return "稳住构图"
	case containsAny(action, "倒入", "倾倒", "注入", "流进"):
		return "沿液流轻轻下摇"
	case containsAny(action, "视线相接", "对视", "回眸", "回头", "看向镜头"):
		return "将焦点由近处交给眼睛"
	case containsAny(action, "踩", "踏", "水纹", "涟漪"):
		return "稳住画框"
	case containsAny(action, "穿过门", "走进门", "门后", "推门", "递给", "递过", "接过"):
		return "沿动作方向短移"
	case containsAny(action, "走进", "走向", "落座") && containsAny(action, "坐到", "坐下", "落座"):
		return "随步伐短移"
	case containsAny(action, "脚步", "跑过", "奔跑", "跑步"):
		return "侧向同速跟拍"
	case containsAny(action, "烟花", "灯笼", "身后", "露出全貌"):
		return "缓慢后拉"
	case containsAny(action, "按下", "破开", "掰开", "咬开", "喷出", "压下喷头", "喷洒"):
		return "稳住画框"
	}
	return "顺势缓推"
}

// A static shot is a composition in its own right. These choices also
// work when an actor or object moves within a locked frame.
func (d photography) framing() string {
	switch d.kind {
	case "silhouette":
		return "让主体与背景亮区错位取景，保留轮廓间的空隙，动作最清楚时收稳。"
	case "hands":
		return "近景框住手部的活动范围，机位略偏向操作侧，焦点守在指尖接触的位置。"
	case "back":
		return "机位留在人物身后，以肩线和前方空间交代方向，不越过肩线露出正脸。"
	case "concealed":
		return "构图只留可见的动作与轮廓，用画框边缘保持遮挡，避开反射面。"
	case "paper":
		return "贴近纸边斜侧取景，让纸面向远处虚化，焦点停在层叠的页边。"
	case "shoe":
		return "贴近地面留出落脚空间，把焦点放在鞋面与地面相接的轮廓上。"
	case "portrait", "nightPortrait":
		return "焦点留在近眼，视线所向一侧留白，表情变化时保住眼睛和嘴部。"
	case "dialogue":
		return "以两人视线为轴，同侧取景，给听者留出反应空间，目光交会时落稳。"
	case "book":
		if turningPage.MatchString(d.scene) {
			return "焦平面与展示的纸面平行，书的四角都留在画框内，翻页时不跟着纸边来回对焦。"
		}
		return "展示面与焦平面平行，书的四角都留在画框内，纸面文字最清楚。"
	case "fruit", "food":
		return "沿食物表面低角度取景，焦平面穿过最能看清质地的一层，边缘留下尺寸参照。"
	case "produce":
		return "侧前方近景交代完整轮廓，留一处大小参照，焦点放在表皮明暗交界处。"
	case "cosmetic":
		return "近景拍清质地，保持观察距离和曝光一致，用同一处纹理作比较。"
	case "vehicle":
		return "低机位沿车身线条取景，轮胎接地点留在画内，车头方向留出空间。"
	case "drink", "glass":
		return "避开正面反光，用轮廓线分开透明部分和背景，焦点守在亮暗交界处。"
	case "animal":
		return "机位贴近动物视线的高度，给它正朝向的一侧留出空间。"
	case "heritage":
		if d.fixed || hasTravel(d.scene) || forbidMotion.MatchString(d.brief) {
			return "斜侧取景，让近处纹理与远处轮廓同框，用前后景的明暗差打开纵深。"
		}
		return "从斜侧近景的纹理起，沿表面缓慢横移，等前景边缘让出纵深便停稳，让局部与远处同框。"
	case "space", "landscape":
		return "用近处的实边框住远景，让视线沿纵深走向明暗交界处。"
	case "finish", "object", "fabric":
		return "保住外轮廓与支点，焦点落在材质变化最清楚的边缘。"
	case "rain", "water":
		return "用近处反光作前景，保持远处轮廓稳定，让细小的波动先被看见。"
	case "illustration":
		return "沿原画透视组织前后层次，视线落在关键动作的轮廓上。"
	}
	return ""
}

func (d photography) holdView() string {
	if angle := chosenAngle(d.brief); angle != "" {
		return angle + "，固定机位与焦距，动作前后都留出轮廓和视线空间。"
	}
	if d.kind == "dialogue" {
		return "固定机位，保留两人之间的视线通道，反应用画内的停顿和表情完成。"
	}
	if d.framing() == "" {
		return "固定机位与焦距，让动作起点和落点都留在画框内。"
	}
	return "固定机位与焦距，" + d.framing()
}

func (d photography) trackingView() string {
	beat := d.beat(d.scene)
	if beat.end == "" {
		return d.framing()
	}
	if forbidMotion.MatchString(d.brief) && !hasTravel(d.scene+d.brief) {
		return "连续取景，" + beat.trigger + "将焦点留在" + beat.end + "。"
	}
	if hasTravel(d.scene + d.brief) {
		return "沿既定路径连续取景，" + beat.trigger + "减速，停在" + beat.end + "。"
	}
	return beat.start + "，沿同一方向缓慢靠近，" + beat.trigger + "收住，焦点落在" + beat.end + "。"
}
