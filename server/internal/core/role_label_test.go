package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// A plan's prompt may have the assignment in a row of its own. The label of that
// row is none of the person's name.
func TestARoleIsWithoutTheLabelOfItsRow(t *testing.T) {
	names := map[string]string{"v1": "视频1", "p1": "图片1", "p2": "图片2"}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	q := "把视频1复制过来，图片1和图片2为男女主角"
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: AsGiven(q), Assets: []string{"v1", "p1", "p2"}}
	for _, prompt := range []string{"参考@视频1复刻。【主体】蓝衣男士换成@图片2；白衣女生换成@图片1。", "【将@视频1中的主体】蓝衣男士换成@图片2，白衣女生换成@图片1。"} {
		for _, faces := range []string{`[]`, `[{"role":"主体】蓝衣男士","image":"@图片2"},{"role":"白衣女生","image":"@图片1"}]`} {
			reply := "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 10, "title": "x", "ratio": "9:16", "prompt": prompt, "editVideo": "@视频1", "shots": []any{},
				"faceReplacement": json.RawMessage(`{"videoMode":"motion","faces":` + faces + `}`)})) + "\n```"
			p := FirstMemory(in, names).Planned(reply, in).Hearing(q)
			got := p.PrepareVideoPlan(reply, in.Prompt, have)
			if !strings.Contains(got, "【主体】将@视频1中的蓝衣男士主体替换为@图片2中的人物；将白衣女生主体替换为@图片1中的人物。") || strings.Contains(got, "主体】蓝衣") || !strings.Contains(got, `"role":"蓝衣男士"`) {
				t.Errorf("%s with %s: %s", prompt, faces, got)
			}
		}
	}
	for role, want := range map[string]string{"主体】蓝衣男士": "蓝衣男士", "【主体】女主": "女主", "【女主】": "女主", "女主": "女主", "红衣【女主】": "红衣【女主】", "主体": "主体"} {
		if got := portraitRole(role); got != want {
			t.Errorf("%s: %s", role, got)
		}
	}
}
