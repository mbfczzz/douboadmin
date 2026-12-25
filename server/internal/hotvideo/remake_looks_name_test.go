package hotvideo

import (
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

// The breakdown names people by their looks: that tells which one of several
// is replaced, and keeps nothing of the original's clothes or hair.
func TestRemakeNamesPeopleByLooks(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "白裙女生", Kind: "person"}, {Name: "黑西装男士", Kind: "person"}},
		Shots:    []vision.Shot{{End: 5, Scene: "餐厅", Action: "【白裙女生】看着【黑西装男士】"}},
	}
	e, err := swapInstructions(b, 1, []Swap{{Name: "白裙女生", Picture: 1}}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, reference := range []bool{true, false} {
		got, err := e.PersonPrompt(reference, 2000)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"将@视频1中的白裙女生主体替换为@图片1中的人物。", "整套穿着和配饰全部换成", "也不能穿原片服装", "黑西装男士保持原样", "原片角色称呼只用于定位"} {
			if !strings.Contains(got, want) {
				t.Errorf("reference %v lacks %s:\n%s", reference, want, got)
			}
		}
		if strings.Count(got, "白裙") != 1 {
			t.Errorf("the original's clothes are said again:\n%s", got)
		}
	}
}
