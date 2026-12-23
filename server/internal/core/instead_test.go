package core

import (
	"strings"
	"testing"
)

// A later wish on how much of something, on where a thing is or on who else
// is there takes the place of the earlier one, noted by the model or not.
func TestAWishInThePlaceOfAnother(t *testing.T) {
	wishTurns(t, `
女主1|妆浓一点|妆淡一点|妆淡一点
女主1|妆浓一点|妆不要太浓|妆不要太浓
女主1|妆浓一点，口红换成红色|素颜就行|素颜就行
女主1|妆浓一点|不要化妆|不要化妆
女主1|妆浓一点|还是原来的妆容好看|
女主1|灯光亮一点，桌上放一束花|灯光暗一点|桌上放一束花，灯光暗一点
女主1|灯光亮一点|光线再亮一点|光线再亮一点
女主1|灯光亮一点，桌上放一束花|灯光不用调了|桌上放一束花
女主1|灯光亮一点|灯光恢复正常|
女主1|脸瘦一点|脸圆一点|脸圆一点
女主1|年轻一点|成熟一点|成熟一点
女主1|桌上放一束花，灯光亮一点|花放到窗边|灯光亮一点，花放到窗边
女主1|桌上放一束花|花换成蛋糕|桌上放蛋糕
女主1|桌上放一束花|桌上不要放东西|桌上不要放东西
女主1|桌上放一束花|花不要了|
女主1|墙上挂一幅画|画换成海报|墙上挂一幅海报
女主1|手里的产品换成@图片2，背景换成海边|手里换成一瓶水|背景换成海边，手里换成一瓶水
女主1|手里的产品换成@图片2，背景换成海边|手里不要拿东西|背景换成海边，手里不要拿东西
女主1|拿着奶茶|手里不要拿东西|手里不要拿东西
女主1|旁边加两个顾客，背景换成海边|只留女主一个人|背景换成海边，只留女主一个人
女主1|旁边加两个顾客|不要其他人|不要其他人
女主1|旁边加两个顾客|一个顾客就行|旁边加一个顾客
女主1|手里拿着@图片2的口红|放桌上吧|@图片2的口红放桌上吧
女主1|手里拿着@图片2的口红|口红放桌上吧|@图片2的口红放桌上吧
女主1|手里拿着@图片2的口红|手里不要拿了，放桌上|手里不要拿了，@图片2的口红放桌上
女主1|桌上放@图片2的口红|口红放到窗边|@图片2的口红放到窗边
女主1|桌上放一束花|放窗边吧|花放窗边吧
女主1|手里拿一杯咖啡，桌上放一束花|放窗边吧|手里拿一杯咖啡，桌上放一束花，放窗边吧|手里拿一杯咖啡，桌上放一束花
女主1|镜头固定，全程微笑|镜头推近一点|全程微笑，镜头推近一点
女主1|镜头推近一点，全程微笑|镜头还是固定吧|全程微笑，镜头还是固定吧
女主1|镜头固定，全程微笑|别一直笑|镜头固定，别一直笑
女主1|背景换成海边|背景音乐不要了|背景换成海边，背景音乐不要了
女主1|声音换成甜一点的，戴墨镜|声音正常一点|戴墨镜，声音正常一点
女主1|下雨天，女主撑一把伞|雨停了吧|女主撑一把伞，雨停了吧
女主1|下雨天，女主撑一把伞|出太阳|出太阳，女主撑一把伞
女主1|下雨天，女主撑一把伞|伞收起来|下雨天，伞收起来`)
}

// What is only done with a thing, or on something else, leaves that wish.
func TestAWishBesideAnother(t *testing.T) {
	var rows []string
	for _, row := range strings.Split(`手里的产品换成@图片2|给产品一个特写；把产品放到桌上；产品再大一点；产品拿近一点；产品不要变形
妆浓一点|口红换成红色；脸再瘦一点；灯光亮一点；笑得自然一点
桌上放一束花|灯光亮一点；桌子换成白色；墙上挂一幅画；店名改成“小明家”；花再多一点
旁边加两个顾客|顾客站远一点；后面的人虚化；再加一只猫
音乐大声一点|说话小声一点；灯光亮一点
再加一只猫|猫放到沙发上`, "\n") {
		first, list, _ := strings.Cut(row, "|")
		for _, next := range strings.Split(list, "；") {
			rows = append(rows, "女主1|"+first+"|"+next+"|"+first+"，"+next+"|"+first)
		}
	}
	for _, row := range rows {
		f := strings.Split(row, "|")
		ref, edit := twoTurns(t, f, f[2])
		for _, text := range []string{ref, edit} {
			if got := wishes(text); !strings.Contains(got, f[1]) || !strings.Contains(got, f[2]) {
				t.Errorf("%s: %s", row, got)
			}
		}
	}
}

// "旁边的男生也换掉" is on someone else than the only one put in.
func TestOneMoreIsNotTheOneAlready(t *testing.T) {
	for _, q := range []string{"旁边的男生也换掉", "旁边的男生也换了吧", "男主也换掉"} {
		m := seenPeople()
		turnPlan(t, &m, "女主换成@图片1"+editMark, shortPlan, "", people("女主1")...)
		ref, edit := turnPlan(t, &m, q+editMark, shortPlan, q, people("女主1")...)
		for _, text := range []string{ref, edit} {
			if cast := renderedPortraits(text); !samePortraitCast(people("女主1"), cast) {
				t.Errorf("%s: %v", q, cast)
			}
		}
	}
}

// A scene has one time of day and one weather.
func TestAnotherTimeOrWeather(t *testing.T) {
	wishTurns(t, `
女主1|改成晚上，窗外下雪|白天吧|改成白天，窗外下雪
女主1|改成晚上，窗外下雪|改成下雨|改成晚上，窗外下雨
女主1|背景换成黄昏的海边|还是白天吧|背景换成白天的海边
女主1|换成夏天|冬天吧|换成冬天
女主1|背景换成海边|改成晚上|背景换成海边，改成晚上
女主1|墙上写着“晚上好”|改成白天|墙上写着“晚上好”，改成白天`)
}
