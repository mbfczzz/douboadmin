package core

import (
	"regexp"
	"strings"
)

// Choose one visual problem to solve, not a list of styles. All text
// sent to the system message is static, including on a follow-up.
var visualStudies = map[string]string{
	"drama":       "用观众比角色多知道或少知道的那件事选机位。对话先定两人轴线，反打让同一侧的光在两张脸上形成不同明暗。关键话落下才给听者一次近景，让先前没看见的反应改变判断。",
	FilmSkill:     "上一段光源、视线与运动方向作为本段起点。用一个有因果的明暗变化标出转折，机位随知情者变化；末镜停在能接下去的动作上。",
	"dramasale":   "先让观众站在误会者这边，证据进入画面才换视角。人物受光不跳变，产品从暗背景中分离；用接触前后同一处细节完成反转。",
	"talk":        "用眼平近景建立交流，眼神光要稳，背后明度让开脸。只在话锋改变时改变景别，动作可跨切，声音不断；独白可用一次极轻靠近，停在听众最想看清的表情。",
	"knowledge":   "同一问题用相同机位、倍率、光向和曝光对照，只有要解释的变量变化。先让观众看见区别再解释，焦点落到能验证结论的位置。",
	"store":       "用门口与店内的明暗差建立走向，过门平顺过渡曝光。跟一项服务或操作从开始到交付，镜头在手与物相接前到位，留给观众看清结果。",
	"vlog":        "以拍摄者的视线决定高度和转向，环境光照到哪就在哪里停下来。手持有脚步的惯性，看到关键细节时收稳，不把生活拍成刻意摆拍。",
	"unboxing":    "沿开合方向布侧光，封口将开时固定住位置，遮挡退开让第一束亮边交代轮廓，看到真实尺寸后再靠近细节。",
	"comic":       "把明暗块当作层次，近中远层只按原画透视错动。跟一条视线或动作线落到关键格，在表情读清处停稳。保持原画媒介。",
	"showcase":    "让明暗交界沿最能辨认商品的曲面或结构走，控制反射不遮标记。产品在转就稳住相机；相机在绕就固定物体，不同时追两个运动。",
	"product":     "用同一件商品的状态差做记忆点。让斜光显出使用前不明显的纹理或边界，操作到关键处机位反而收稳，让观众亲眼看到变化。人说话时保住眼神，特写给操作结果。",
	"adfilm":      "安排一次视觉揭示：从局部亮边读到材质，再用构图交代它为什么值得看。用减速停稳让结果有时间被辨认，别每镜都慢推。",
	"general":     "先选观察位置。拍氛围就守住能看见时间经过的光影，拍动作就从将发生的瞬间跟至结果，拍关系就把关键反应留到最后。空镜也要让观众看到变化。",
	"dialogue":    "以说话人和听者的视线定轴，脸的亮面始终朝同一光源。关键一句前让观众看清谁开口，话落后给听者留一拍。用停顿和表情拍出关系，不给已有台词另编反转。",
	"singing":     "看得清口型和换气，手和道具不挡嘴。用侧后亮边把表演者从背景分开，眼神光稳定。按乐句起落安排一次取景变化，尾音收住时让表情留一拍，不猜原声的拍点。",
	"greeting":    "把镜头当成被祝福的人。眼平取景，背景亮点让开脸，眼神光稳定。现场说话先有目光交流，说完让笑意自然落下。旁白或无声时只用眼神和动作传情。",
	"celebration": "从已有画面里挑一处能看见时间流逝的细节，先看它被照亮的局部，再显出它和周围的关系。变化落下后把最后一拍留给祝福，保留指定的声音与文字形式，不擅加人物或节庆道具。",
	"handwork":    "让手指、工具与接触面同框，掠射光显出受力前后的纹理。相机在动作发生前就位，动作完成后留半拍给观众辨认结果，不用切镜跳过过程。",
}

var (
	// 手工、手表、手机 and 手提包 describe a subject, not a framing.
	handsOnly    = regexp.MustCompile(`(?:只|仅)(?:拍摄?|露出?|见|展示|出现)(?:双|一只|两只|右|左)?手(?:部|掌|臂|指|背|和|在|做|拿|握|捏|触|碰|操作|的动作|的特写|[，。！、：,；\s]|$)|全程手部`)
	lockedCamera = regexp.MustCompile(`(?:固定的?|锁定|锁死)(?:镜头|机位|摄影机|相机|视角|构图|画面|俯拍|仰拍|平视)|(?:相机|机位|摄影机|镜头|画面)(?:全程|一直|保持|完全|都|要|绝对)*(?:固定|锁死|静止|(?:不|别|不要)移?动)|(?:不要|不需要?|不用|禁止|无|别)(?:(?:任何|有)?运镜|移动(?:相机|镜头|机位|摄影机))|定机位|静止画面|不推不拉`)
	notLocked    = regexp.MustCompile(`(?:不要|别|不能|不许|不想要?|不用|取消|不要用|不要再|避免)(?:全程|一直|再|用|使用|保持|老是|总是)*$`)
	lockEvery    = regexp.MustCompile(`全程|始终|全片|整个视频|所有镜头|每一?个?镜头|从头到尾`)
	localView    = regexp.MustCompile(`(?:最[前后]|片尾|开[场头]|收尾|结尾|首镜|末镜|尾镜|第[一二三四五六七八九十0-9]+(?:个)?(?:镜|段)|镜头\s*[一二三四五六七八九十0-9]+|[前后第到至—–~\-]\s*\d+\s*秒|\d+\s*秒[后内处时])`)
)

func fixedView(q string) bool {
	var fixed bool
	if holdThenMove.MatchString(q) && hasTravel(q) && !lockEvery.MatchString(q) {
		return false
	}
	many := len(shotName.FindAllString(q, 2)) > 1 || len(timeLabel.FindAllString(q, 2)) > 1
	for _, s := range strings.FieldsFunc(q, func(r rune) bool { return strings.ContainsRune("。；!?！？\n", r) }) {
		for _, hit := range lockedCamera.FindAllStringIndex(s, -1) {
			if (many || localView.MatchString(s)) && !lockEvery.MatchString(s[:hit[1]]) {
				continue
			}
			if s[hit[0]:hit[1]] == "不推不拉" && hasTravel(s) {
				continue
			}
			fixed = !notLocked.MatchString(s[:hit[0]])
		}
	}
	return fixed
}

func photographyGuide(subject, q, prev string, continuous bool) string {
	study := visualStudies[subject]
	if study == "" {
		return ""
	}
	if fixedView(q) || fixedView(prev) && !mentionsMovement(q) && !changesSubject(q) {
		study = "用户要固定机位。选能同时看清动作起点和结果的构图，把变化交给画内的表演、遮挡或光影。机位、焦距和画框都不动，别借变焦模拟推镜。"
	} else if restrictedFrame(q) != "" {
		study = "按要求保留遮挡。用轮廓、动作的停顿与接触投影交代情绪。先检查取景范围和反射面，运镜全程不越过用户限定的可见范围。"
		if continuous {
			study += "构图变化在同一条路径上完成。"
		}
	} else if continuous {
		study = "先画出一条连续可走的路径。用景深、前景掠过速度和主体距离做层次，让光源位置固定，人物穿过明暗交界。相机在关键动作前收稳，不另切特写。"
	} else if containsAny(q, "雨夜", "夜雨", "夜景", "街灯", "霓虹", "夜市", "灯会", "烟花") && subject != "comic" {
		study = "夜景先找画内可信的亮处，亮部留色，暗处留轮廓。高亮掠过时曝光跟住主体，不能整幅忽明忽暗。用遮挡、反光或人物转向，把注意力从环境交给指定主体。"
	} else if containsAny(q, "古迹", "古镇", "古建", "故居", "遗址", "文旅", "博物馆", "园林", "非遗", "故宫", "古城") {
		study = "先在一道真实的磨损、纹理或影子上看见时间，再让观众认清它在空间里的位置。沿真实动线用前后景视差打开一层空间，停在能印证解说的细节，不编史实。"
	}
	if critiquesVisuals(q) && containsAny(q, "光线", "光影", "灯光", "打光") {
		study += "改光先保留现场光源，压低无关亮面，把明暗分界放到关键动作经过的位置。"
	} else if critiquesVisuals(q) && containsAny(q, "运镜", "镜头", "机位") {
		study += "改运镜先找动作和信息变化的时刻，删掉无动机的推近。落幅多给观众看清一个关键细节。"
	} else if subject != "adfilm" && (critiquesVisuals(q) || wantsNewConcept(q)) {
		study += "改稿先定位平淡的那一镜，换起幅、光源位置或揭示时机中最有效的一处。写清观众这次能多看到什么，别给旧句加形容词。"
	}
	return "\n【拍摄取舍】" + study
}

func mentionsMovement(q string) bool {
	return strings.Contains(q, "镜") || containsAny(q, "机位", "跟拍", "推近", "拉远", "环绕", "横移", "手持", "相机")
}
