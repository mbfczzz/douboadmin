package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

func TestRemakePortraitsRespectTheCast(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{
		{Name: "女主", Kind: "person"}, {Name: "男主", Kind: "person"},
		{Name: "店员", Kind: "person"}, {Name: "茶杯", Kind: "product"},
	}}
	for _, edit := range []bool{false, true} {
		render := func(limit int, swaps ...Swap) (string, error) {
			if edit {
				return EditPrompt(b, 2, limit, swaps)
			}
			return CheckedRemakePrompt(b, Original{}, 5, limit, 2, swaps)
		}
		woman := Swap{Name: "女主", Picture: 1}
		man := Swap{Name: "男主", Picture: 2}
		for _, limit := range []int{125, 2000} {
			p, err := render(limit, woman, man, Swap{Name: "店员", Picture: 1})
			if err == nil || p != "" || !strings.Contains(err.Error(), "「女主」和「店员」使用了同一张人物图") {
				t.Fatal(p, err)
			}
			p, err = render(limit, woman, woman)
			if err != nil || strings.Count(p, "女主替换为@图片1中的人物") != 1 || !strings.Contains(p, "男主、店员保持原样") {
				t.Fatal(p, err)
			}
			if limit == 125 && !strings.Contains(p, "仅换指定角色") || limit == 2000 && !strings.Contains(p, "【重申】女主"+core.PersonTimeline) {
				t.Fatal(limit, p)
			}
		}
		p, err := render(2000, man, woman, Swap{Name: "茶杯", Picture: 1})
		for _, want := range []string{"女主替换为@图片1", "男主替换为@图片2", "茶杯替换为@图片1", "店员保持原样", core.GroupTimeline} {
			if err != nil || !strings.Contains(p, want) {
				t.Fatal(want, p, err)
			}
		}
	}
}
