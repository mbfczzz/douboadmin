package core

import (
	"strings"
	"testing"
)

// A breakdown names people by look, the user as they like. Each clause finds
// its person in every path: a one-click remake, the Agent (asked or noted by
// the model) and a released client's note after the prompt.
// Each row: 说法 / 女的保留 / 男的保留 / 原样写进提示词的.
func TestLooseNamesFindTheirPerson(t *testing.T) {
	for _, cast := range [][]faceReference{
		{{"女主", "@图片1"}, {"男主", "@图片2"}},
		{{"大衣女生", "@图片1"}, {"眼镜男生", "@图片2"}},
		{{"大衣女生", "@图片1"}},
		{{"主体", "@图片1"}},
	} {
		for _, row := range strings.Split(strings.TrimSpace(`
女主的衣服不变 / 服装 /  /
女生的衣服不变 / 服装 /  /
女的衣服不变 / 服装 /  /
那个女生的衣服不变 / 服装 /  /
她的衣服不变 / 服装 /  /
美女的衣服不变 / 服装 /  /
口罩女生的衣服不变 / 服装 /  /
穿大衣的女生衣服不变 / 服装 /  /
女生只换脸 / 发型、身形、服装 /  /
男生的头发不变 /  / 发型 /
男主只换脸 /  / 发型、身形、服装 /
男生衣服不变，女生只换脸 / 发型、身形、服装 / 服装 /
男女主的衣服都不变 / 服装 / 服装 /
他们的衣服都不变 / 服装 / 服装 /
衣服不变，女主走慢一点 / 服装 / 服装 / 女主走慢一点
其他人的衣服不变 /  /  / 其他人的衣服不变
店员的衣服不变 /  /  / 店员的衣服不变
女生保持原样 /  /  / 女生保持原样
女主换成@图片1，口罩女生的衣服不变 /  /  / 口罩女生的衣服不变
把长发女生换成@图片1，长发女生的衣服不变 / 服装 /  /
`), "\n") {
			part := strings.Split(row+" ", " / ")
			q, want, said := part[0], []string{part[1], part[2]}[:len(cast)], strings.TrimSpace(part[3])
			if len(cast) == 1 && strings.HasPrefix(q, "男") && !strings.HasPrefix(q, "男女") {
				continue // on a man who is not replaced
			}
			for i, e := range everyPath(t, cast, q) {
				var got []string
				for _, p := range cast {
					got = append(got, keptOf(e, p.Role))
				}
				if strings.Join(got, "|") != strings.Join(want, "|") || i < 2 && said != "" && !strings.Contains("|"+strings.Join(e.Notes, "|")+"|", "|"+said+"|") {
					t.Errorf("%v path %d %s: kept %q, want %q, notes %q", cast, i, q, got, want, e.Notes)
				}
			}
		}
	}
}

// Someone who is not replaced keeps their own clothes and hair, whatever they
// are called, and never lends them to the one who is.
func TestOthersKeepTheirOwnLook(t *testing.T) {
	for _, cast := range [][]faceReference{{{"女主", "@图片1"}}, {{"大衣女生", "@图片1"}}} {
		for q, kept := range map[string]string{
			"女主换成@图片1，口罩女生的头发染成红色": "", "女主换成@图片1，口罩女生换上西装": "", "女主换成@图片1，墨镜男的衣服不变": "",
			"女主换成@图片1，墨镜男戴上帽子": "", "女主换成@图片1，其他人换上工作服": "", "女主换成@图片1，旁边的女生换上西装": "",
			"女主换成@图片1，衣服不变，口罩女生的头发染成红色": "服装", "女主换成@图片1，衣服不变，墨镜男孩的头发不变": "服装", "女主换成@图片1，男生的头发不变": "",
		} {
			parts := strings.Split(q, "，")
			for i, e := range everyPath(t, cast, q) {
				if got := keptOf(e, cast[0].Role); got != kept {
					t.Errorf("%v path %d %s: kept %q", cast, i, q, got)
				}
				if i == 3 {
					continue // the note itself follows the prompt there
				}
				p, err := e.PersonPrompt(false, 2000)
				if err != nil || strings.Count(p, parts[len(parts)-1]) != 1 || !strings.Contains(p, "、发型、身形") || strings.Contains(p, "、整套穿着和配饰") != (kept == "") {
					t.Errorf("%v path %d %s\n%s\n%v", cast, i, q, p, err)
				}
			}
		}
	}
	// A pronoun means the only person there is, whichever they typed.
	e := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}, VideoMode: "motion"}, "他换上西装", false)
	if !e.meant("他换上西装", "女主") || e.meant("男生换上西装", "女主") || e.meant("其他人换上西装", "女主") || !e.meant("换上其他衣服", "女主") {
		t.Error("who is meant")
	}
	if e.AddPerson("男主", "图片2"); e.meant("他换上西装", "女主") || !e.meant("他换上西装", "男主") {
		t.Error("which of the two")
	}
}

// everyPath reads a request as each way into a prompt does.
func everyPath(t *testing.T, cast []faceReference, q string) []EditInstructions {
	t.Helper()
	ref := faceReplacement{Faces: cast, VideoMode: "motion"}
	asked := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, q, false)
	remake := EditInstructions{Source: "视频1", people: cast}
	if err := remake.Request(q); err != nil {
		t.Fatal(q, err)
	}
	noted := agentIdentityInstructions(facePlan{EditVideo: "@视频1", EditNotes: q}, ref, "按这个来", false)
	base, err := (EditInstructions{Source: "视频1", people: cast}).PersonPrompt(true, 2000)
	if err != nil {
		t.Fatal(err)
	}
	in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + q}
	PrepareVideoPrompt(&in)
	released := EditInstructions{Source: "视频1", people: cast}
	released.restorePersonScope(in.Prompt)
	return []EditInstructions{remake, asked, noted, released}
}
