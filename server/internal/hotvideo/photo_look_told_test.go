package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

// Behind our own template the model of a covered swap is told what the photo shows
// (core/swap_look.go). What the user speaks of in the template is theirs alone.
func TestWhatThePhotoShowsNeverContradictsTheUser(t *testing.T) {
	const (
		all    = "棕黑色齐耳短发，中分，鹅蛋脸，戴黑框眼镜，留山羊胡"
		noHair = "鹅蛋脸，戴黑框眼镜，留山羊胡"
	)
	b := &vision.Breakdown{}
	for _, name := range []string{"女主", "男主", "长发女生", "白衬衫男士", "光头大哥", "戴帽子的男士", "络腮胡大叔", "店员"} { // names are no wishes
		b.Subjects = append(b.Subjects, vision.Subject{Name: name, Kind: "person"})
	}
	for left, requests := range map[string]string{
		all: `
女主：
长发女生：
长发女生 白衬衫男士：
女主：背景换成海边，去掉字幕
女主：让她看着镜头说话，声音换成男声
女主：衣服换成红裙子
女主 男主：店员保持原样
光头大哥：
女主：发型用图片1的
女主：发型和衣服都换成图片里的
女主：背景换成理发店
女主：脸不要变形，表情自然一点，多眨眼`,
		noHair: `
女主：发型不变
女主：头发保留原来的
女主：长发不变
女主：发型保持原样
女主：扎马尾
女主：头发长一点
女主：刘海不变
女主：发色不变
女主：头发染成红色
女主：剃光头
女主：不要刘海
女主：我现在是长头发了
女主：只换脸
女主：把脸换成图片1的脸，其他都不变
长发女生：改成寸头
长发女生 白衬衫男士：白衬衫男士改成寸头`,
		"棕黑色齐耳短发，中分，鹅蛋脸，留山羊胡": `
女主：不要戴眼镜
女主：把眼镜摘掉
女主：戴墨镜
长发女生 白衬衫男士：长发女生不要戴眼镜`,
		"棕黑色齐耳短发，中分，鹅蛋脸，戴黑框眼镜": `
男主：胡子刮掉`,
		"棕黑色齐耳短发，中分，戴黑框眼镜，留山羊胡": `
女主：脸瘦一点
女主：脸型改成瓜子脸`,
	} {
		for _, line := range strings.Split(strings.TrimSpace(requests), "\n") {
			names, request, _ := strings.Cut(line, "：")
			var swaps []Swap
			for i, name := range strings.Fields(names) {
				swaps = append(swaps, Swap{Name: name, Picture: i + 1})
			}
			ref, err := CheckedRemakePrompt(b, Original{Request: request}, 10, 5000, len(swaps), swaps)
			if err != nil {
				t.Fatal(line, err)
			}
			edit, err := EditPromptFor(b, len(swaps), 5000, swaps, request)
			if err != nil {
				t.Fatal(line, err)
			}
			for _, prompt := range []string{ref, edit} {
				people, video := core.SwappedOut(prompt)
				if len(people) != len(swaps) || video != 1 {
					t.Fatal(people, video, prompt)
				}
				if got := core.LookFor(all, prompt, people); got != left {
					t.Errorf("%s: %s\n%s", line, got, prompt)
				}
				if core.HairFromPhoto(prompt, people) != strings.Contains(left, "短发") || core.PicksInPhoto(prompt) || core.NamesMissingPicture(prompt, len(swaps)) || core.SwapsForATime(prompt) {
					t.Errorf("%s: %s", line, prompt)
				}
			}
		}
	}
}
