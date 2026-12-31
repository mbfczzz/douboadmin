package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestAddedActorDoesNotBringBackTheRemovedReference(t *testing.T) {
	s := story(t)
	job := func(q string, ids ...string) core.Job {
		j := s.turn(q, ids...)
		j.Input.AgentTurn = &core.AgentTurn{Card: true, Skills: []string{}, Editors: []string{"editor"}, EditVideos: []string{"视频1"}}
		return j
	}
	s.save(job("城里的夜景，参考视频1", "old"), memoryPlan("参考@视频1的灯光，露天广场。"))
	const words = "花灯亮了，春天来了。"
	prev := memoryPlan("镜头1：广场上花灯亮起，孩子们追着风筝跑。\n【声音】画外旁白：“" + words + "”")
	s.save(job("不报参考视频一"), "已去掉视频1。\n"+prev)
	j := job("视频中添加口播人", "actor")
	if note := s.request(j); !strings.Contains(note, "增加出镜人物") || !strings.Contains(note, "不重新引用") {
		t.Error(note)
	}
	bad := "会替换原来的人，并沿用原声。\n```plan\n" + `{"kind":"video","title":"夜景","duration":15,"editVideo":"@视频1","editMode":true,"faceReplacement":{"videoMode":"motion","faces":[{"role":"口播男士","image":"@图片2"}]},"prompt":"将@视频1中的男士替换为@图片2，站在广场。","editPrompt":"换脸","prefer":"recast"}` + "\n```\n原来的声音没有保留。"
	got := markedPlan(t.Context(), s, j, bad)
	for _, want := range []string{"新增口播人", "广场上花灯亮起", "@图片2", words, "```plan"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s: %s", want, got)
		}
	}
	for _, bad := range []string{"@视频", "换脸", "替换", "faceReplacement", "editPrompt", "recast", "原声", "没有保留", "画外旁白"} {
		if strings.Contains(got, bad) {
			t.Errorf("%s: %s", bad, got)
		}
	}
}
func TestAddingAPersonIsNotChangingWhoIsThere(t *testing.T) {
	for _, q := range []string{"视频中添加口播人", "再加一个主持人", "把图片1中的人加进视频里", "保留男主，增加一位女主", "原人物不换，再加个人", "加一个路人走过"} {
		if core.AddedRole(q) == "" {
			t.Error(q)
		}
	}
	for _, q := range []string{"请换人", "不要加一个人", "加口播", "加一个人声", "加上主持人的声音", "添加主播的字幕", "加个角色的配音", "添加女主的服装", "把主持人换成图片1", "增加人物特写", "加个人物介绍", "男主说：“加一个主持人。”", "换男主，再加一名主持人", "保留女主", "加个镜头", "加上两个人的对白", "给人物加上口罩", "只给人物加背景", "加上女主的台词", "视频中不要添加口播人", "不增加新角色", "换个口播人"} {
		if core.AddedRole(q) != "" {
			t.Error(q)
		}
	}
	s := story(t)
	j := s.turn("视频1里添加一位主持人", "old", "actor")
	raw := "```plan\n" + `{"kind":"video","duration":15,"editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"主持人","image":"@图片2"}]},"prompt":"参考@视频1的广场镜头，@图片2的主持人在左边走来。"}` + "\n```"
	got := markedPlan(t.Context(), s, j, raw)
	if !strings.Contains(got, "新增主持人") || !strings.Contains(got, "@视频1") || strings.Contains(got, "faceReplacement") {
		t.Fatal(got)
	}
}
