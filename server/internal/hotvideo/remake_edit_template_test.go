package hotvideo

import (
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

// Pictures sent with no named swap (no breakdown subjects): the edit never
// claims the people stay as they were while it replaces one of them.
func TestAnUnnamedSwapKeepsNoPeopleUnchanged(t *testing.T) {
	got, err := EditPrompt(nil, 1, 2000, nil)
	if err != nil || !strings.HasPrefix(got, "编辑@视频1，只改下列内容。\n【修改】用@图片1替换原片中对应的主体") || strings.Contains(got, "原片的人物") {
		t.Fatal(got, err)
	}
}

func TestRemakeAtRestaurantKeepsTheOtherRoles(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{
		{Name: "白衣女生", Kind: "person"}, {Name: "男顾客", Kind: "person"}, {Name: "服务员", Kind: "person"},
	}}
	swaps := []Swap{{Name: "白衣女生", Picture: 1}}
	for _, q := range []string{"只替换画面中说话人物的面部", "整个人按图片来"} {
		ref := RemakePrompt(b, Original{Request: q}, 10, 2000, 1, swaps)
		edit, err := EditPromptFor(b, 1, 2000, swaps, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{ref, edit} {
			if strings.Count(text, "男顾客、服务员保持原样") != 1 || strings.Count(text, "@图片1") != 1 || strings.Contains(text, "不能出现@视频1中的原人物") {
				t.Fatal(text)
			}
			only := strings.HasPrefix(q, "只替换")
			if strings.Contains(text, "保留原片服装") != only || strings.Contains(text, "不能穿原片服装") == only || strings.Contains(text, "整套穿着") == only {
				t.Fatal(q, text)
			}
		}
	}
}
