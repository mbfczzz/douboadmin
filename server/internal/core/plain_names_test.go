package core

import (
	"strings"
	"testing"
)

// What a sentence says around a name is no part of it: the 【主体】 row has
// "女主主体", never "这次女主主体" or "女主应该主体".
func TestNamesWithoutTheWordsAround(t *testing.T) {
	var rows []string
	for _, lead := range strings.Split("应该是|其实是|就是|意思是|我是说|一定要|必须|需要|希望|这次|这回|现在|还是|那就|所以|只要|首先|先|同时|对|好的|嗯|需求：|人物替换：|主体替换|整条视频|每个镜头的|"+
		"从头到尾|改一下|重新来|再来一条|复刻这个视频|按照原片|参考视频1|编辑视频1|视频1里|你好|可以|1|1.|第一步", "|") {
		rows = append(rows, "女主1|"+lead+"女主换成@图片1|女主1")
	}
	for _, mid := range strings.Split("这次|现在|应该|还是|一定|需要|必须|请|给我|我想|从头到尾|全片|整个|整个人|整体|本人|角色|这个人|那个角色|那边|呢|的话", "|") {
		rows = append(rows, "女主1 男主2|女主"+mid+"换成@图片1，男主"+mid+"换成@图片2|女主1 男主2")
	}
	castTurns(t, strings.Join(rows, "\n"))
	for words, want := range map[string]string{
		"把视频里的老板娘": "老板娘", "【女主】": "女主", "那个穿红裙的女生": "穿红裙的女生", "女主角色": "女主", "男主这两个角色": "男主", "女主也给我": "女主",
		"先新娘": "新娘", "要博主": "博主", "先小明": "小明",
		// A name may begin or end as such words do.
		"先生": "先生", "对面的女生": "对面的女生", "都市女孩": "都市女孩", "按摩师": "按摩师", "编辑": "编辑", "黑衣女人": "黑衣女人", "动漫人物": "动漫人物",
		"个子高的女生": "个子高的女生", "那个个头很小的女生": "个头很小的女生", "一个女生": "女生",
		"最后一个女生": "最后一个女生", "女主的妈妈": "女主的妈妈", "外卖小哥": "外卖小哥",
	} {
		if got := bareName(words); got != want {
			t.Errorf("%s: %q, want %q", words, got, want)
		}
	}
}

// Two swaps in one breath, or in as few words as can be, are two all the
// same, with whichever of them the plan forgets.
func TestTwoSwapsInOneBreath(t *testing.T) {
	castTurns(t, `
女主1|女主换成@图片1男主换成@图片2|女主1 男主2
女主1|女主换成@图片1和男主换成@图片2|女主1 男主2
男主2|女主换成@图片1的同时男主换成@图片2|女主1 男主2
女主1|女主用@图片1，男主的话换成@图片2|女主1 男主2
女主1|人物替换：女主-@图片1，男主-@图片2|女主1 男主2
女主1|@图片1女主，@图片2男主|女主1 男主2
女主1|女主换@图片1，男主换@图片2|女主1 男主2
女主1|女主和男主这两个角色分别换成@图片1和@图片2|女主1 男主2`)
	for text, want := range map[string]string{
		"女主换成@图片1里的样子，男主戴帽子": "女主换成@图片1里的样子，男主戴帽子",
		"把图片1里的女主换成图片2":      "把图片1里的女主换成图片2",
		"用图片1和图片2替换女主和男主":    "用图片1和图片2替换女主和男主",
		"女主的话改成“再见”":         "女主的话改成“再见”",
	} {
		if got := punctuated(text); got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
}

// Someone may be told by what they do not wear or do.
func TestNamedByWhatTheyLack(t *testing.T) {
	castTurns(t, `
女主1|把不戴眼镜的女生换成@图片1，背景换成海边|不戴眼镜的女生1|背景换成海边
女主1 男主2|把没说话的女生换成@图片1，男生换成@图片2|没说话的女生1 男主2
女主1|把没戴帽子的女生换成@图片1，戴帽子的男生换成@图片2|没戴帽子的女生1 戴帽子的男生2
女主1 女生2|把不戴眼镜的女生换成@图片1，戴眼镜的女生换成@图片2|不戴眼镜的女生1 戴眼镜的女生2
女主1 男主2|把不戴眼镜的女生换成@图片1，男生换成@图片2|不戴眼镜的女生1 男主2 / 女主1 男主2|女生戴墨镜|不戴眼镜的女生1 男主2|不戴眼镜的女生戴墨镜`)
	for _, line := range []string{"女主不换成@图片1", "女主没换成@图片1", "不要把女主换成@图片1", "不是女主换成@图片1"} {
		if cast := castIn(line); cast != nil {
			t.Errorf("%s: %v", line, cast)
		}
	}
}

// A photo of 小姐姐 or 美女 is of her, and hers is what she holds in it.
func TestWhoAPhotoShows(t *testing.T) {
	castTurns(t, `
女主1|女主换成@图片1的小姐姐|女主1
女主1|女主换成@图片1里的美女，背景也用@图片1的|女主1|背景也用@图片1的
女主1|女主换成@图片1，拿@图片1里小姐姐的包|女主1|拿@图片1里小姐姐的包
女主1|女主换成@图片1，@图片1里的小孩也加进来|女主1|@图片1里的小孩也加进来`)
}
