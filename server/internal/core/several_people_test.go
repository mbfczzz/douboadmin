package core

import (
	"slices"
	"strings"
	"testing"
)

// people reads a cast, each by the number of their photo ("女主1 男主2").
func people(text string) (cast []faceReference) {
	for _, name := range strings.Fields(text) {
		cast = append(cast, faceReference{name[:len(name)-1], "@图片" + name[len(name)-1:]})
	}
	return cast
}

// seenPeople is a project whose three pictures were seen to be of people.
func seenPeople() AgentMemory {
	return AgentMemory{Looks: map[string]string{"图片1": "年轻人", "图片2": "年轻人", "图片3": "年轻人"}}
}

// castTurns runs rows of "what the plan has | the request | who is put in",
// each after the one before it on a line, with the request noted and not.
func castTurns(t *testing.T, rows string) {
	t.Helper()
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		for _, noted := range []bool{false, true} {
			m := seenPeople()
			for _, turn := range strings.Split(row, " / ") {
				f := strings.Split(strings.TrimSpace(turn), "|")
				q, notes := strings.TrimSpace(f[1]), ""
				if noted {
					notes = q
				}
				prompt, edit := turnPlan(t, &m, q+editMark, shortPlan, notes, people(f[0])...)
				for _, text := range []string{prompt, edit} {
					if cast := renderedPortraits(text); !samePortraitCast(people(f[2]), cast) {
						t.Errorf("%s, noted %v: %v", turn, noted, cast)
					}
					want := []string(nil)
					if len(f) > 3 {
						want = strings.Split(strings.TrimSpace(f[3]), "；")
					}
					if got := asksFor(text); !slices.Equal(got, want) {
						t.Errorf("%s, noted %v: %q", turn, noted, got)
					}
				}
			}
		}
	}
}

// A list of as many photos as people goes in its order without 分别, too.
func TestPhotoListNeedsNoRespectively(t *testing.T) {
	castTurns(t, `
女主1 男主2|把女主和男主换成@图片1和@图片2|女主1 男主2
女主2 男主1|男主、女主换成@图片1、@图片2|女主2 男主1
女主1 男主2|用@图片1和@图片2替换女主和男主|女主1 男主2
女主1 男主2|女主男主都换成@图片1@图片2|女主1 男主2
女主1 男主2|男女主换成@图片2和@图片1|女主1 男主2
左边的女生1 右边的女生2|左边的和右边的换成@图片1和@图片2|左边的女生1 右边的女生2
女主1|把女主和男主换成@图片1和@图片2|女主1 男主2
小明1|把小明和小红换成@图片1和@图片2|小明1 小红2
女主1 男主2|把两个人换成@图片1和@图片2|女主1 男主2`)
	// Another order than the list's is wrong, and so is a photo too few.
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	for _, q := range []string{"把女主和男主换成@图片2和@图片1", "女主、男主和店员换成@图片1和@图片2"} {
		if got := PrepareAgentVideoPlan(portraitCard("", people("女主1 男主2")...), q+editMark, have); planFence.MatchString(got) && strings.HasPrefix(q, "把") {
			t.Error(q, got)
		}
	}
	e := EditInstructions{Source: "视频1", people: people("女主1 男主2")}
	if err := e.Request("把女主和男主换成图片2和图片1"); err == nil {
		t.Error("remake took the photos the other way round")
	}
	for text, want := range map[string]string{
		"把女主和男主换成图片1和图片2":    "把女主和男主分别换成@图片1和@图片2",
		"背景和灯光换成图片1和图片2":     "背景和灯光换成@图片1和@图片2",
		"女主说：“你和我换成图片1和图片2”": "",
		"女主和男主分别换成图片1和图片2":   "女主和男主分别换成@图片1和@图片2",
		"女主换成图片1和图片2里的样子":    "女主换成@图片1和@图片2里的样子",
		"女主和男主换成图片1，背景换成图片2": "女主和男主换成@图片1，背景换成@图片2",
	} {
		if got := MaterialDirections(text); want != "" && got != want || strings.Contains(text, "说") && strings.Contains(got, "分别") {
			t.Errorf("%s: %s", text, got)
		}
	}
}

// People told apart by where they are or by a look leave no line on the swap
// among the changes, whatever the plan calls them.
func TestOneOfSeveralByPlaceOrLook(t *testing.T) {
	castTurns(t, `
左边的女生1 右边的男生2|左边的换成@图片1，右边的换成@图片2|左边的女生1 右边的男生2
左边的女生1 右边的男生2|左边换成@图片1，右边换成@图片2|左边的女生1 右边的男生2
高个子男生1 矮个子男生2|高的那个换成@图片1，矮的换成@图片2|高个子男生1 矮个子男生2
穿红衣服的女生1 穿蓝衣服的女生2|穿红衣服的换成@图片1，穿蓝衣服的换成@图片2|穿红衣服的女生1 穿蓝衣服的女生2
第一个女生1 第二个女生2|第一个换成@图片1，第二个换成@图片2|第一个女生1 第二个女生2
女主1 男主2|两个人都换，女主@图片1，男主@图片2|女主1 男主2
女主1 男主2|女的用@图片1，男的用@图片2|女主1 男主2`)
}

// Whom the plan forgets of those the request puts in is put in all the same,
// and whom it puts in too many left out.
func TestPlanHasEveryoneTheRequestPutsIn(t *testing.T) {
	castTurns(t, `
女主1|女主换成@图片1，男主换成@图片2|女主1 男主2
男主2|女主换成@图片1，男主换成@图片2|女主1 男主2
女主1|女主@图片1，男主@图片2|女主1 男主2
女主1|@图片1是女主，@图片2是男主|女主1 男主2
女主1|她换成@图片1，他换成@图片2|女主1 男生2
女主1|女主换成@图片1，把老板娘换成@图片2|女主1 老板娘2
左边的女生1|左边的女生换成@图片1，右边的换成@图片2|左边的女生1 右边的人2
左边的女生1|左边的女生换成@图片1，右边的女生换成@图片2，右边的女生戴帽子|左边的女生1 右边的女生2|右边的女生戴帽子
小明1|把小明换成@图片1，把小红换掉，用@图片2|小明1 小红2
女主1 男主2|女主换成@图片1，男主换成@图片2，店员换成@图片3|女主1 男主2 店员3
女主1 男主2|只把女主换成@图片1|女主1
女主1|女主换成@图片1，机器人换成@图片2|女主1|机器人换成@图片2
女主1|女主换成@图片1，衣服换成@图片2|女主1|衣服换成@图片2
女主1|女主换成@图片1，背景换成@图片2|女主1|背景换成@图片2`)
	for _, row := range []string{
		"女主1|女主换成@图片1，男主换成@图片9|女主1", // no such picture
		"|女主换成@图片1，男主换成@图片2|女主1 男主2",
		"女主1 男主2|女主换成@图片1，男主不换|女主1",
		"女主1 男主2|女主换成@图片1，男主保持不变|女主1",
		"女主1|女主换成@图片1，男主先不换，男主以后用@图片2|女主1",
		"女主1|女主换成@图片1，@图片2是男主，男主不换|女主1",
		"女主1|女主换成@图片1，男主换成@图片2，说错了，只换女主|女主1",
		"女主1|男主用他自己的脸|女主1",
	} {
		f := strings.Split(row, "|")
		have := map[string]bool{"图片1": true, "图片2": true}
		if cast := seenPeople().wholeCast(facePlan{}, people(f[0]), f[1], have); !samePortraitCast(cast, people(f[2])) {
			t.Error(row, cast)
		}
	}
}

// On the next turn everyone of the last version stays, whatever the plan
// forgets, unless the user takes them out.
func TestNextTurnKeepsEveryonePutIn(t *testing.T) {
	const both = "女主1 男主2|女主换成@图片1，男主换成@图片2|女主1 男主2 / "
	castTurns(t, `
女主1|女主换成@图片1，戴墨镜|女主1|戴墨镜 / 男主2|男主也换成@图片2|女主1 男主2|女主戴墨镜
女主1|女主换成@图片1，戴墨镜|女主1|戴墨镜 / 女主1|男主也换成@图片2|女主1 男主2|女主戴墨镜
女主1|女主换成@图片1|女主1 / 女主1|把店员也换掉，用@图片2|女主1 店员2
女主1|女主换成@图片1|女主1 / 女主1|旁边那个男的也换成@图片2|女主1 旁边那个男生2
女主1|女主换成@图片1|女主1 / 男主2|男主换成@图片2|男主2
女主1|女主换成@图片1|女主1 / 女主1|把男主换成@图片2|女主1 男主2
`+both+`女主1|女主戴墨镜|女主1 男主2|女主戴墨镜
`+both+`男主2|背景换成海边|女主1 男主2|背景换成海边
`+both+`女主1|男主戴帽子|女主1 男主2|男主戴帽子
`+both+`男主3|男主换成@图片3|女主1 男主3
`+both+`女主1 男主2|男主不换了|女主1
`+both+`女主1 男主2|取消男主的替换|女主1
`+both+`女主1 男主2|男主恢复原来的样子|女主1
`+both+`女主1 男主2|只换女主|女主1
`+both+`女主1 男主2|女主不换了，男主戴帽子|男主2|男主戴帽子
女主1 男主2 店员3|女主换成@图片1，男主换成@图片2，店员换成@图片3|女主1 男主2 店员3 / 店员3|店员戴帽子|女主1 男主2 店员3|店员戴帽子
妈妈1 爸爸2|妈妈换成@图片1，爸爸换成@图片2|妈妈1 爸爸2 / 女主3 爸爸2|她换成@图片3|妈妈3 爸爸2
妈妈1 女儿2|妈妈换成@图片1，女儿换成@图片2|妈妈1 女儿2 / 妈妈1 女二3|第二个换成@图片3|妈妈1 女儿3
妈妈1 女儿2|妈妈换成@图片1，女儿换成@图片2|妈妈1 女儿2 / 女儿3|女儿换成@图片3|妈妈1 女儿3
顾客1 店员2|顾客换成@图片1，店员换成@图片2|顾客1 店员2 / 店员3|店员换成@图片3|顾客1 店员3
女主1|女主换成@图片1|女主1 / 女主2|把背景里的人换成@图片2|背景里的人2`)
	// Only what may be on whether they are replaced at all is left to the plan.
	m := seenPeople()
	turnPlan(t, &m, "女主换成@图片1，男主换成@图片2"+editMark, shortPlan, "", people("女主1 男主2")...)
	have := map[string]bool{"视频1": true, "视频2": true, "图片1": true, "图片2": true}
	for want, requests := range map[string]string{
		"女主1 男主2": "男主看镜头|男主不像|男主的脸崩了|他笑一下|女主和男主换个位置|男主的衣服不变|只换女主的衣服|其他不变，女主戴墨镜|不要换衣服|只换脸|背景不要换|重新生成|女主衣服用原来的",
		"女主1":     "男主留着|他留着|男主还是视频里的人|男主换个人|其他人不换了|只要女主|女主再像一点，别动男主|不换了|男主恢复原样|重新来，女主换成@图片1",
	} {
		for _, q := range strings.Split(requests, "|") {
			if cast := m.wholeCast(facePlan{EditVideo: "@视频1"}, people("女主1"), q, have); !samePortraitCast(cast, people(want)) {
				t.Error(q, cast)
			}
		}
	}
	// Not of a draft on another video.
	if cast := m.wholeCast(facePlan{EditVideo: "@视频2"}, people("男主2"), "视频2的男主也换成@图片2", have); len(cast) != 1 {
		t.Error(cast)
	}
}

// "照片弄反了" exchanges the photos of the two, once.
func TestPhotosTheOtherWayRound(t *testing.T) {
	const both = "女主1 男主2|女主换成@图片1，男主换成@图片2|女主1 男主2 / "
	var rows []string
	for _, q := range []string{"照片弄反了", "两个人的照片对调一下", "你把图片用反了", "把两张照片换过来", "女主和男主的照片互换", "照片弄反了，换过来", "人反了，改过来", "把他们俩换过来", "弄反了，应该是女主用@图片2，男主用@图片1"} {
		for _, plan := range []string{"女主1 男主2", "女主2 男主1", "女主2"} {
			rows = append(rows, both+plan+"|"+q+"|女主2 男主1")
		}
	}
	rows = append(rows, both+"女主1 男主2|是不是弄反了？|女主1 男主2", both+"女主1 男主2|两个人的衣服互换|女主1 男主2|两个人的衣服互换",
		both+"女主1 男主2|两个人位置互换|女主1 男主2|两个人位置互换", both+"女主1 男主2|女主和男主换个位置|女主1 男主2|女主和男主换个位置",
		"女主1 男主2 店员3|女主换成@图片1，男主换成@图片2，店员换成@图片3|女主1 男主2 店员3 / 女主1 男主2 店员3|女主和店员的照片弄反了|女主3 男主2 店员1")
	castTurns(t, strings.Join(rows, "\n"))
}
