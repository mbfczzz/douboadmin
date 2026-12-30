package core

import (
	"strings"
	"testing"
)

const photosLook = "棕黑色齐耳短发，中分，国字脸，戴黑框眼镜，留山羊胡"

// What the photo shows is told to the model, but for what the user speaks of: theirs
// is the last word. Here they typed it all by hand; hotvideo has our own template.
func TestTheUsersWordStandsAboveThePhotosLook(t *testing.T) {
	const swap, noHair = "把视频1里的女主换成图片1的人", "国字脸，戴黑框眼镜，留山羊胡"
	for left, lines := range map[string]string{
		photosLook: `
把视频1里的女主换成图片1的人
把视频1里的女主换成图片1的人，背景换成海边，动作和镜头都不变
把视频1里的女主换成图片1的人，发型也用图片1的
把视频1里的女主换成图片1的人，发型和衣服都换成照片里的
女主换成图片1的脸、发型与身形
把视频1里的长发女生换成图片1的人
把视频1里的女主换成图片1的人，台词改成“必须买它”`,
		noHair: `
把视频1里女主的脸换成图片1的脸，其他都不变
只换脸，把视频1里女主的脸换成图片1的脸
仅脸部替换为图片1的人，其余照原片
把视频1里的女主换成图片1的人，发型不变
把视频1里的女主换成图片1的人，染成金发
把视频1里的女主换成图片1的人，银发
把视频1里的女主换成图片1的人，保留她的丸子头
把视频1里的女主换成图片1的人，要金色的大波浪
把视频1里的女主换成图片1的人，波波头不变
把视频1里的女主换成图片1的人，秃头
把视频1里的女主换成图片1的人，剃光
把视频1里的女主换成图片1的人，妆发不变
把视频1里的女主换成图片1的人，造型和服装都不变
把视频1里的女主换成图片1的人，发饰不变
把视频1里的女主换成图片1的人，梳大背头
把视频1里的女主换成图片1的人，扎起来
把视频1里女主的长相换成图片1的，其他都不变
把视频1里的女主换成图片1的人，图片1的人头发染成红色
把视频1里的女主换成图片1的人，不要用图片1的发型
把视频1里的女主换成图片1的人，头发比照片里长一点`,
		"棕黑色齐耳短发，中分，国字脸，留山羊胡": `
把视频1里的女主换成图片1的人，不戴眼镜
把视频1里的女主换成图片1的人，眼镜摘掉
把视频1里的女主换成图片1的人，戴墨镜`,
		"棕黑色齐耳短发，中分，国字脸，戴黑框眼镜": `
把视频1里的男主换成图片1的人，不要胡子
把视频1里的男主换成图片1的人，胡子刮掉`,
		"棕黑色齐耳短发，中分，戴黑框眼镜，留山羊胡": `
把视频1里的女主换成图片1的人，脸瘦一点
把视频1里的女主换成图片1的人，脸型改成瓜子脸
把视频1里的女主换成图片1的人，要瓜子脸，尖下巴`,
	} {
		for _, prompt := range strings.Split(strings.TrimSpace(lines), "\n") {
			people, _ := SwapSaid(prompt, 1, 1)
			if len(people) != 1 {
				t.Fatal(prompt, people)
			}
			if got := LookFor(photosLook, prompt, people); got != left {
				t.Errorf("%s: %s", prompt, got)
			}
			if shaped := ShapesFace(prompt, people); shaped == strings.Contains(left, "国字脸") {
				t.Errorf("%s: another shape %v", prompt, shaped)
			}
			if hair := HairFromPhoto(prompt, people); hair != strings.Contains(left, "短发") {
				t.Errorf("%s: hair of the photo %v", prompt, hair)
			}
		}
	}
	if got := LookFor("", swap, nil); got != "" {
		t.Errorf("%q", got)
	}
}

// Whoever looks at a photo of several alone may take another one of them.
func TestWhomTheyMeanInAPhotoOfSeveral(t *testing.T) {
	for want, lines := range map[bool]string{true: `
照片里左边的是我
@图片1里左边的是我
把视频1里的女主换成图片1左边的女生
女主换成图片1里右边那个人
女主换成图片1中间的女生
女主换成照片里戴眼镜的女生
女主换成图片1里穿红裙子的人
女主换成@图片1里最左边的
女主换成图片1里第二个女生`, false: `
把视频1里的女主换成图片1的人
把视频1里左边的女生换成图片1的人
视频1里左边的女生换成图片1，右边的男生换成图片2
将@视频1中的女主主体替换为@图片1中的人物
女主换成照片里的人，前面的镜头不变
脸型、眉眼、鼻唇、肤色、发型、身形、整套穿着和配饰全部换成人物图里的样子。
女主换成图片1里的女生，坐在左边说话
女主换成图片1的人，衣服也用图片1穿的
女主换成图片1的人，让图片1穿上白衬衫
女主换成图片1的人，图片1右下角的水印不要
女主换成图片1的人，不要图片1后面的背景
女主换成图片1的人，图片1左脸有颗痣，要保留
女主换成图片1的人，头发用图片1的长发`} {
		for _, prompt := range strings.Split(strings.TrimSpace(lines), "\n") {
			if PicksInPhoto(prompt) != want {
				t.Errorf("%v is not right: %s", !want, prompt)
			}
		}
	}
}

func TestOnlyWhatCanBeDrawnIsSaidOfAHead(t *testing.T) {
	for said, want := range map[string]string{
		"棕黑色齐耳短发，碎刘海盖住额头，圆脸。": "棕黑色齐耳短发，碎刘海盖住额头，圆脸", "黑色长卷发、中分；鹅蛋脸，看不清耳朵，面带微笑，背景是车内": "黑色长卷发，中分，鹅蛋脸",
		"“寸头，方脸，戴黑框眼镜”": "寸头，方脸，戴黑框眼镜", "秃顶，留白胡子": "秃顶，留白胡子", "短发，没有刘海": "短发，没有刘海", "无": "", "无。": "", "图里没有人": "", "": "", "气质温柔，妆容精致": "", "穿白色毛衣": "",
		"照片里没有人脸": "", "没有露脸": "", "照片里没有人物，只有一只棕色的狗，圆脸": "", "一只圆脸的橘猫，短发": "", "对不起，我不能描述图中人物的脸部特征": "", "抱歉，无法识别脸型": "",
		"短发，" + strings.Repeat("很", 60) + "，圆脸": "短发，圆脸",
	} {
		if got := HeadInWords(said); got != want {
			t.Errorf("%s: %q", said, got)
		}
	}
}
