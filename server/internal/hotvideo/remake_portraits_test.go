package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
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
			if err != nil || strings.Count(p, "女主主体替换为@图片1中的人物") != 1 || !strings.Contains(p, "男主、店员保持原样") {
				t.Fatal(p, err)
			}
			if limit == 125 && !strings.Contains(p, "仅换指定角色") || limit == 2000 && !strings.Contains(p, "【重申】女主"+core.PersonTimeline) {
				t.Fatal(limit, p)
			}
		}
		p, err := render(2000, man, woman, Swap{Name: "茶杯", Picture: 1})
		for _, want := range []string{"女主主体替换为@图片1", "男主主体替换为@图片2", "茶杯替换为@图片1", "店员保持原样", core.GroupTimeline} {
			if err != nil || !strings.Contains(p, want) {
				t.Fatal(want, p, err)
			}
		}
	}
}

func TestManyPortraitsKeepRolesInBothModes(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{
		{Name: "女主", Kind: "person"}, {Name: "男主", Kind: "person"}, {Name: "眼镜女生", Kind: "person"},
		{Name: "女生", Kind: "person"}, {Name: "店员", Kind: "person"},
	}}
	all := []Swap{{Name: "女生", Picture: 3}, {Name: "眼镜女生", Picture: 1}, {Name: "男主", Picture: 2}, {Name: "店员", Picture: 5}, {Name: "女主", Picture: 4}}
	for size := 3; size <= len(all); size++ {
		for _, limit := range []int{250, 2000} {
			edit, err := EditPrompt(b, 5, limit, all[:size])
			if err != nil {
				t.Fatal(err)
			}
			ref, err := CheckedRemakePrompt(b, Original{}, 6, limit, 5, all[:size])
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{ref, edit} {
				if strings.Count(p, "主体替换为@图片") != size || strings.Count(p, core.FaceReplacementPriority) != 1 || !strings.Contains(p, "不得串脸") {
					t.Fatal(p)
				}
				for i, s := range all {
					label := fmt.Sprintf("@图片%d", s.Picture)
					if i < size {
						if strings.Count(p, label) != 1 || !strings.Contains(p, s.Name+"主体替换为"+label+"中的人物") {
							t.Error(s, p)
						}
					} else if strings.Contains(p, label) || !strings.Contains(p, s.Name) || !strings.Contains(p, "保持原样") {
						t.Error("unselected actor", s, p)
					}
				}
				if err := core.CheckReplacementPhotos(p, []string{"a", "b", "c", "d", "e"}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
