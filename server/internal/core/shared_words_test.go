package core

import "testing"

// Two directions may share a word and be on two things: a place and what it
// sells, a thing and what it says, clothes and how they move. Both stand.
func TestSharedWordsOnTwoThings(t *testing.T) {
	wishTurns(t, `
女主1|把餐厅换成咖啡馆|桌上放一杯咖啡|把餐厅换成咖啡馆，桌上放一杯咖啡
女主1|桌上放一杯咖啡|把餐厅换成咖啡馆|把餐厅换成咖啡馆，桌上放一杯咖啡
女主1|把餐厅换成咖啡馆|餐厅里放一盆花|把餐厅换成咖啡馆，餐厅里放一盆花
女主1|把餐厅换成咖啡馆，桌上放一杯咖啡|咖啡不要了|把餐厅换成咖啡馆
女主1|背景换成花店，手里拿一束花|花不要了|背景换成花店
女主1|背景换成篮球场|衣服换成篮球服|背景换成篮球场，衣服换成篮球服
女主1|背景换成奶茶店|手里拿着奶茶|背景换成奶茶店，手里拿着奶茶
女主1|桌上放一瓶香水|给香水一个特写|桌上放一瓶香水，给香水一个特写
女主1|手里拿着手机|手机屏幕显示“来电”|手里拿着手机，手机屏幕显示“来电”
女主1|手里拿着手机|手机壳换成粉色|手里拿着手机，手机壳换成粉色
女主1|穿红色连衣裙|裙摆随风飘动|穿红色连衣裙，裙摆随风飘动
女主1|穿白色婚纱|提着裙摆走路|穿白色婚纱，提着裙摆走路
女主1|穿西装|把西装扣上|穿西装，把西装扣上
女主1|戴帽子|手扶着帽子|戴帽子，手扶着帽子`)
}

// The same thing with another value is one: the later stands.
func TestSharedWordsOnOneThing(t *testing.T) {
	wishTurns(t, `
女主1|手里拿着花|手里拿着书|手里拿着书
女主1|桌上放一瓶香水|手里拿着香水|手里拿着香水
女主1|把招牌改成“欢迎”|招牌改成“打折”|招牌改成“打折”
女主1|墙上写着“新品”|墙上的字改成“热卖”|墙上写着“热卖”
女主1|桌上放一杯咖啡|桌上的咖啡换成果汁|桌上放果汁
女主1|手里拿着手机|手机换成平板|手里拿着平板
女主1|背景换成咖啡馆|背景换成图书馆|背景换成图书馆
女主1|衣服换成篮球服|衣服换成西装|衣服换成西装`)
	// The model's own words for one of them are no second one.
	if ref, _ := twoTurns(t, []string{"女主1", "戴墨镜", "加一只猫"}, "画面中出现一只猫"); wishes(ref) != sorted("戴墨镜，画面中出现一只猫") {
		t.Error(wishes(ref))
	}
}
