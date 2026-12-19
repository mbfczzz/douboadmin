package hotvideo

import (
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
