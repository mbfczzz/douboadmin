package core

import (
	"slices"
	"strings"
	"testing"
)

// The model may note part of a request, reword it, or note nothing. What it
// left out is written in once, but not what the request itself takes back.
// Each row: 要求 / 模型写的 / 提示词里该有的 / 保留原片的.
func TestForgottenWishesReachThePrompt(t *testing.T) {
	face := []faceReference{{"女主", "@图片1"}}
	for _, row := range strings.Split(strings.TrimSpace(`
穿红色连衣裙，衣服不要变形 / 衣服不要变形 / 衣服不要变形|穿红色连衣裙 /
上衣换成白衬衫，裤子换成黑色 / 上衣换成白衬衫 / 上衣换成白衬衫|裤子换成黑色 /
裤子换成黑色，上衣换成白衬衫 / 换上白衬衫 / 换上白衬衫|裤子换成黑色 /
穿红色连衣裙，衣服换成红色 / 衣服换成红色 / 衣服换成红色|穿红色连衣裙 /
衣服换成红色，穿红色连衣裙 / 穿红色连衣裙 / 穿红色连衣裙 /
穿红色连衣裙 / 身穿一条红色长裙 / 身穿一条红色长裙 /
穿裙子，算了还是穿西装 / 穿西装 / 穿西装 /
背景换成海边，不对，背景换成雪山 / 背景换成雪山 / 背景换成雪山 /
背景不变，算了，背景换成海边 / 背景换成海边 / 背景换成海边 /
背景换成海边，背景换成雪山 /  / 背景换成雪山 /
背景换成海边，背景虚化 / 背景换成海边 / 背景换成海边|背景虚化 /
背景换成海边，背景里加一只猫 / 背景为海边 / 背景为海边|背景里加一只猫 /
背景里的女生保持原样，背景换成海边 / 背景里的女生保持原样 / 背景换成海边|背景里的女生保持原样 /
衣服换成红色，算了，衣服不变 / 衣服不变 /  / 服装
衣服换成红色，衣服没换 /  / 衣服换成红色 /
衣服特别丑，头发有点短，换上西装 / 换上西装 / 换上西装 /
裙子别换，衣服不要红色 / 裙子别换 / 衣服不要红色|裙子别换 / 服装
镜头推近，镜头慢一点 / 镜头推近 / 镜头慢一点|镜头推近 /
戴墨镜，戴帽子 / 戴墨镜 / 戴墨镜|戴帽子 /
音乐换成轻快的，音乐小声一点 / 音乐换成轻快的 / 音乐小声一点|音乐换成轻快的 /
旁白：“大家好”，女主说：“欢迎” / 旁白：“大家好” / 女主说：“欢迎”|旁白：“大家好” /
女主说：“你好”，衣服要红色的，旁白：“穿上显瘦十斤”，镜头不要动 /  / 女主说：“你好”|旁白：“穿上显瘦十斤”|衣服要红色的|镜头不要动 /
招牌去掉，声音大一点，女主走慢一点 /  / 声音大一点|女主走慢一点|招牌去掉 /
桌上放一杯咖啡，把包放到桌上 /  / 桌上放一杯咖啡|把包放到桌上 /
换点别的道具，右下角加“限时特价” /  / 换点别的道具|右下角加“限时特价” /
手机屏幕显示“女主来电”，招牌写欢迎光临 / 招牌写欢迎光临 / 手机屏幕显示“女主来电”|招牌写欢迎光临 /
去掉字幕，手机屏幕显示“女主来电”，衣服上印着“上新” / 去掉字幕 / 手机屏幕显示“女主来电”|衣服上印着“上新” /
不要字幕，把招牌改成“女主同款”，旁白：“大家好” /  / 把招牌改成“女主同款”|旁白：“大家好” /
每个镜头都要换，换成草原背景 / 每个镜头都要换 / 换成草原背景 /
麻烦快一点，视频短一点 /  /  /
头发染成红色，发型改成短发 / 发型改成短发 / 发型改成短发|头发染成红色 /
头发染成红色，发型不变 /  / 头发染成红色 / 发型
头发染成红色，算了，头发不变 /  /  / 发型
发型改成短发，发色不变 /  / 发型改成短发|发色不变 /
头发颜色不变，发型改成短发 /  / 发型改成短发|头发颜色不变 /
衣服换成红色，衣服款式不变 /  / 衣服换成红色 / 服装
衣服颜色不变，换成西装 /  / 换成西装|衣服颜色不变 /
发型不变，颜色染成红色 /  / 颜色染成红色 / 发型
`), "\n") {
		part := strings.Split(row+" ", " / ")
		asked, noted, want := part[0], part[1], strings.FieldsFunc(part[2], func(r rune) bool { return r == '|' })
		m := AgentMemory{}
		prompt, edit := turnPlan(t, &m, "女主换成@图片1，"+asked+editMark, shortPlan, noted, face...)
		slices.Sort(want)
		for _, text := range []string{prompt, edit} {
			if got, kept := asksFor(text), keptIn(text, face); !slices.Equal(got, want) || kept != "女主"+strings.TrimSpace(part[3]) {
				t.Errorf("%s, noted %q\n got %q, kept %s\nwant %q, kept %s", asked, noted, got, kept, want, part[3])
			}
		}
	}
}

// keptIn is what each person keeps of the original's look in a prompt.
func keptIn(prompt string, faces []faceReference) string {
	e := EditInstructions{Source: "视频1", people: faces}
	e.restorePersonScope(prompt)
	var kept []string
	for _, p := range faces {
		kept = append(kept, p.Role+keptOf(e, p.Role))
	}
	return strings.Join(kept, "|")
}
