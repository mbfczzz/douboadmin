package core

import (
	"slices"
	"strings"
	"testing"
)

func readingOf(old ...string) *turnReading {
	t := &turnReading{left: map[string]string{}, old: old}
	t.AddPerson("女主", "图片1")
	return t
}

// A later turn says one thing more. What is left of an earlier direction,
// from "旧要求 / 新的一句 / 旧要求还剩下的".
func TestLaterDirectionLeavesTheRest(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
背景换成海边 / 背景换成雪山 /
背景换成海边 / 背景更换为雪山 /
背景换成海边 / 背景换成大自然 /
背景换成海边 / 背景换成太空 /
背景换成加拿大雪山 / 背景换成海边 /
背景换成海边 / 场景改成咖啡馆 /
把餐厅换成咖啡馆 / 背景换成海边 /
背景换成海边 / 背景虚化 / 背景换成海边
背景虚化 / 背景换成海边 / 背景虚化
背景换成海边 / 背景虚化一点 / 背景换成海边
背景换成海边 / 背景里加一只猫 / 背景换成海边
背景换成海边 / 背景加点花 / 背景换成海边
背景换成海边 / 背景里的招牌去掉 / 背景换成海边
背景里的女生保持原样 / 背景换成雪山 / 背景里的女生保持原样
把招牌改成“欢迎” / 把招牌改成“再见” /
再加一只猫 / 再加一只狗 / 再加一只猫
桌上的杯子换成@图片2 / 桌上的杯子换成@图片3 /
桌上的杯子换成@图片2 / 背景换成雪山 / 桌上的杯子换成@图片2
镜头推近 / 镜头拉远 /
光线调亮 / 光线调暗 /
节奏加快 / 节奏放慢 /
动作快一点 / 动作慢一点 /
动作幅度大一点 / 动作换成挥手 / 动作幅度大一点
音乐换成轻快的 / 音乐换成舒缓的 /
音乐换成轻快的 / 音乐小声一点 / 音乐换成轻快的
音乐大声 / 音乐小声一点 /
音乐换成轻快的 / 静音 /
旁白：“大家好” / 女主说：“欢迎” / 旁白：“大家好”
旁白：大家好 / 旁白语速慢一点 / 旁白：大家好
上衣换成白衬衫 / 裤子换成黑色 / 上衣换成白衬衫
上衣换成白衬衫 / 外套换成风衣 / 上衣换成白衬衫
上衣换成白衬衫 / 换成黑色T恤 / 上衣换成黑色T恤
上衣换成白衬衫 / 换上白色婚纱 /
上衣换成白衬衫 / 衣服换成蓝色 / 上衣换成衬衫
穿红色连衣裙 / 衣服换成蓝色 / 穿连衣裙
穿红色连衣裙 / 外套换成风衣 / 穿红色连衣裙
穿红色连衣裙 / 换上西装 /
换上西装 / 衣服换成蓝色 / 换上西装
换上西装 / 不要穿裙子 / 换上西装
衣服换成红色 / 衣服换成蓝色 /
衣服换成红色 / 裤子换成黑色 / 衣服换成红色
外套不变 / 衣服换成蓝色 /
外套不变 / 外套换成黑色 /
外套不变 / 裤子换成黑色 / 外套不变
裙子别换 / 换上白色婚纱 /
保留西装 / 戴墨镜 / 保留西装
不要穿裙子 / 衣服换成蓝色 / 不要穿裙子
不要穿裙子 / 穿红色连衣裙 /
衣服上的logo去掉 / 衣服换成蓝色 / 衣服上的logo去掉
衣服上的logo去掉 / 换上白色婚纱 / 衣服上的logo去掉
衣服不要变形 / 换上西装 / 衣服不要变形
鞋子换成黑色皮鞋 / 鞋子换成运动鞋 /
鞋子换成黑色皮鞋 / 鞋子换成红色 / 鞋子换成皮鞋
鞋子换成黑色皮鞋 / 衣服换成红色 / 鞋子换成黑色皮鞋
戴墨镜 / 戴帽子 / 戴墨镜
头发染成红色 / 头发染成金色 /
头发染成红色 / 发型改成短发 / 头发染成红色
发型改成短发 / 头发染成金色 / 发型改成短发
发型改成金色短发 / 头发染黑 / 发型改成短发
头发扎起来 / 发型改成短发 /
头发长一点 / 头发短一点 /
发型改成短发 / 头发长一点 / 发型改成短发
发色不变 / 发型改成短发 / 发色不变
发色不变 / 头发染成红色 /
店员头发颜色不变 / 店员头发改成短发 / 店员头发颜色不变
身材瘦一点 / 身材胖一点 /
店员换上工作服 / 衣服换成蓝色 / 店员换上工作服
店员换上工作服 / 店员换上西装 /
店员保持原样 / 衣服换成蓝色 / 店员保持原样
眼镜男生保持原样 / 戴眼镜 / 眼镜男生保持原样
眼镜男生保持原样 / 不要眼镜 / 眼镜男生保持原样
卷发女生保持原样 / 大衣女生换上西装 / 卷发女生保持原样
卷发女生保持原样 / 背景里的女生去掉 / 卷发女生保持原样
背景里的女生保持原样 / 卷发女生换个姿势 / 背景里的女生保持原样
背景里的女生保持原样 / 背景的那个女生去掉 /
背景里加一个女生 / 背景里的女生去掉 /
其他人的衣服不变 / 衣服换成蓝色 / 其他人的衣服不变
旁边的女生换上西装 / 换上白色婚纱 / 旁边的女生换上西装
戴墨镜 / 墨镜女生戴上帽子 / 戴墨镜
静音 / 不要旁白了 / 静音
静音 / 恢复原声 /
`), "\n") {
		part := append(strings.Split(row, " / "), "")
		old, line, want := part[0], strings.TrimSuffix(part[1], " /"), part[2]
		r := readingOf(old)
		r.read(line, line)
		left, changed := r.left[old]
		if !changed {
			left = old
		}
		if left != want || r.unclear {
			t.Errorf("%s, then %s: left %q, want %q", old, line, left, want)
		}
	}
}

// A later turn takes something back: only what it means goes, and a clause
// with nothing more to say does not reach the prompt.
func TestLaterTurnTakesBackOnlyWhatItMeans(t *testing.T) {
	draft := []string{"背景换成海边", "背景虚化一点", "背景里的女生保持原样", "头发染成红色", "发型改成短发", "穿红色连衣裙", "戴墨镜", "旁白：“大家好”", "音乐换成轻快的",
		"把招牌改成“欢迎”", "再加一只猫", "桌上的杯子换成@图片2", "镜头推近", "店员保持原样", "衣服上的logo去掉"}
	for _, tc := range []struct {
		line string
		done bool
		gone []string
	}{
		{"背景不换了", true, []string{"背景换成海边"}},
		{"背景恢复原来的", true, []string{"背景换成海边", "背景虚化一点"}},
		{"背景不要虚化", true, []string{"背景虚化一点"}},
		{"背景不要海边", true, []string{"背景换成海边"}},
		{"头发不染了", true, []string{"头发染成红色"}},
		{"女主的头发不染了", true, []string{"头发染成红色"}},
		{"头发不要短发", false, []string{"发型改成短发"}},
		{"头发算了", true, []string{"头发染成红色", "发型改成短发"}},
		{"衣服别换了", false, []string{"穿红色连衣裙"}}, // and the original's stay
		{"裙子不穿了", true, []string{"穿红色连衣裙"}},
		{"不要穿裙子", false, []string{"穿红色连衣裙"}},
		{"墨镜不戴了", true, []string{"戴墨镜"}},
		{"墨镜去掉", true, []string{"戴墨镜"}},
		{"女主不要戴墨镜", false, []string{"戴墨镜"}},
		{"不要旁白了", true, []string{"旁白：“大家好”"}},
		{"旁白删掉", true, []string{"旁白：“大家好”"}},
		{"音乐不换了", true, []string{"音乐换成轻快的"}},
		{"音乐去掉", false, []string{"音乐换成轻快的"}}, // the original's too
		{"声音用原片的", true, []string{"旁白：“大家好”", "音乐换成轻快的"}},
		{"招牌不用改了", true, []string{"把招牌改成“欢迎”"}},
		{"背景里的招牌去掉", false, []string{"把招牌改成“欢迎”"}},
		{"背景里的女生去掉", false, []string{"背景里的女生保持原样"}},
		{"猫不要了", true, []string{"再加一只猫"}},
		{"杯子不换了", true, []string{"桌上的杯子换成@图片2"}},
		{"镜头不要推近", true, []string{"镜头推近"}},
		{"店员不用保持了", true, []string{"店员保持原样"}},
		{"都不要了", true, draft},
		{"恢复原样", true, draft},
		{"只换人就行", true, draft},
		// Nothing of these is taken back.
		{"背景里的杂物去掉", false, nil},
		{"别戴帽子", false, nil},
		{"动作不要太快", false, nil},
		{"人物不要变形", false, nil},
		{"背景还是原来的", false, nil}, // it did not take
		{"衣服没换", false, nil},
		{"头发不够红", false, nil},
		{"背景特别假", false, nil},
		{"背景很好", false, nil},
	} {
		r := readingOf(draft...)
		r.read(tc.line, tc.line)
		var gone []string
		for _, note := range draft {
			if left, changed := r.left[note]; changed && left == "" {
				gone = append(gone, note)
			}
		}
		if !slices.Equal(gone, tc.gone) || len(r.settled) > 0 != tc.done || r.unclear {
			t.Errorf("%s: took back %q, settled %q, unclear %v", tc.line, gone, r.settled, r.unclear)
		}
	}
	for line, left := range map[string]string{"衣服不要红色": "穿连衣裙", "裙子不要红色的": "穿连衣裙", "红色连衣裙不要了": ""} {
		r := readingOf(draft...)
		if r.read(line, line); r.left["穿红色连衣裙"] != left {
			t.Errorf("%s: %q", line, r.left["穿红色连衣裙"])
		}
	}
	// "背景不变" about what the draft changed means that version.
	r := readingOf(draft...)
	if r.read("背景不变", "背景不变"); len(r.left) > 0 || !slices.Equal(r.settled, []string{"背景不变"}) {
		t.Errorf("背景不变: %+v", r.left)
	}
	r = readingOf(draft...)
	if r.read("不要大海", "不要大海"); !r.unclear {
		t.Error("不要大海: the model is to tell what it means")
	}
}
