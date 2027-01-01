package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/store"
)

// directorFacts are what the plans of a turn are checked against.
func (p *DirectChat) directorFacts(ctx context.Context, j core.Job, files projectFiles) director.Facts {
	models := planModels(ctx, p.Store, "video")
	f := director.Facts{Files: map[string]director.File{}, Ways: map[string][]string{}, Makers: makersOf(models), Pictures: makersOf(planModels(ctx, p.Store, "image"))}
	seen := seenPictures(ctx, p.Store, j.UserID, files.names)
	for id, name := range files.names {
		one := director.File{Kind: "image"}
		n, _ := strconv.Atoi(strings.TrimLeft(name, "图片视频音"))
		switch {
		case strings.HasPrefix(name, "视频"):
			one = director.File{Kind: "video", Seconds: files.seconds[n-1], Frame: files.shapes[n-1], Note: keptVideoNote(ctx, p.Store, j.UserID, id)}
			f.Ways[name] = waysOf(j, models, files, name)
		case strings.HasPrefix(name, "音频"):
			one = director.File{Kind: "audio", Seconds: files.audio[n-1]}
		default:
			one.Shows, one.Note, one.Key = seen[name].Kind, seen[name].Note, files.pictureKeys[n-1]
		}
		f.Files[name] = one
	}
	f.Picked, f.Loud = core.PickedSubjects(j.Input.Prompt), keepsSound(j)
	f.Tried, f.Made = wayBefore(ctx, p.Store, j)
	for _, id := range j.Input.Assets {
		name := files.names[id]
		if name == "" || slices.Contains(f.Attached, name) {
			continue
		}
		if f.Attached = append(f.Attached, name); strings.Contains(j.Input.AgentTurn.Made, "@"+name) {
			f.Brought = append(f.Brought, name)
		}
	}
	return f
}

// waysOf are the ways open to change a video of the project.
func waysOf(j core.Job, models []core.Model, files projectFiles, name string) (ways []string) {
	editors, videos := turnEdit(j)
	if opensRecast(j) && slices.ContainsFunc(turnRecasts(j), func(r core.RecastModel) bool {
		return slices.Contains(r.Ways, core.RecastSwap) && slices.Contains(r.Videos, name)
	}) {
		ways = append(ways, core.RecastWay)
	}
	if canReferencePerson(models, files.seconds, name) {
		ways = append(ways, "ref")
	}
	if len(editors) > 0 && slices.Contains(videos, name) {
		ways = append(ways, "edit")
	}
	return ways
}

// keptVideoNote is what a video was seen to show, "" if nobody looked yet.
func keptVideoNote(ctx context.Context, s store.Store, owner, id string) string {
	var n videoNote
	if row, err := s.Get(ctx, "video_notes", id); err != nil || row.Owner != owner || json.Unmarshal(row.Data, &n) != nil || n.Status != "done" {
		return ""
	}
	return clipRunes(n.Note, directorVideoRun)
}

// state is how things stand, told beside the newest message and in place of
// every earlier telling.
func (d *desk) state(ctx context.Context, s store.Store, j core.Job, files projectFiles) string {
	b := strings.Builder{}
	b.WriteString("【现在的情况】（系统提供，以这里为准）\n素材：")
	whole := d.toldWhole()
	list := []string{}
	for _, word := range []string{"图片", "视频", "音频"} {
		for n := 1; ; n++ {
			name := word + strconv.Itoa(n)
			one, ok := d.facts.Files[name]
			if !ok {
				break
			}
			line := "\n- " + name
			if slices.Contains(d.facts.Brought, name) {
				line += "（用户说的就是它）"
			} else if slices.Contains(d.facts.Attached, name) {
				line += "（这条消息发来的）"
			}
			switch {
			case word == "图片" && one.Note != "":
				line += "：" + one.Shows + "，" + one.Note
			case word == "视频":
				if line += long(one.Seconds); one.Frame > 0 {
					line += "，画幅 " + director.Shape(one.Frame)
				}
				if slices.Contains(whole, name) {
					line += "。看到的内容：" + one.Note
				} else if one.Note != "" {
					line += "。大致内容：" + clipRunes(one.Note, 80)
				} else if why := d.unread[name]; why != "" {
					line += "。" + why
				} else {
					line += "。画面还没看到，不要描述它的内容"
				}
			case word == "音频":
				line += long(one.Seconds) + "，你听不到内容"
			}
			list = append(list, line)
		}
	}
	if len(list) == 0 {
		b.WriteString("还没有。人物、商品和场景用文字写清，不写编号。")
	}
	b.WriteString(strings.Join(list, ""))
	if len(list) > 0 {
		b.WriteString("\n（图片只有附在这条消息后面的你看得见，其余的只知道上面这句说明。）")
	}
	if made := j.Input.AgentTurn.Made; made != "" {
		b.WriteString("\n" + made)
	}
	b.WriteString(d.facts.Makes())
	if len(d.plans) > 0 {
		b.WriteString("\n已有方案（# 后面是卡片上的编号；用户说「方案一」「第一版」时先看是指编号还是第几版）：")
		for i, n := range d.plans {
			b.WriteString(fmt.Sprintf("\n- #%d，第 %d 版《%s》", n.card, i+1, n.title))
			if n.known {
				b.WriteString("：" + clipRunes(strings.Join(n.plan.Asks, "；"), 120))
			} else if i < len(d.plans)-1 {
				b.WriteString(fmt.Sprintf("（旧格式，内容没列在这里；要看它或回到它，先调用 edit_plan 写 base=%d）", n.card))
			}
			if words := d.saidIn(i); words != "" {
				b.WriteString("。台词：" + words)
			}
		}
		last := d.plans[len(d.plans)-1]
		if d.shown = map[int]bool{last.card: true}; last.known {
			b.WriteString(fmt.Sprintf("\n当前方案 #%d 的全部内容（edit_plan 就是改它，no 是第几镜，nth 是全片第几句台词）：\n%s", last.card, last.plan.Shown()))
		} else {
			b.WriteString(fmt.Sprintf("\n当前方案 #%d 是旧格式，要改它就用 make_plan 完整重写，没让改的内容原样保留：\n%s", last.card, clipRunes(last.words, 12000)))
		}
		for _, n := range d.others() {
			d.shown[n.card] = true
			b.WriteString(fmt.Sprintf("\n之前的方案 #%d 的全部内容（要改这一条，写 base=%d）：\n%s", n.card, n.card, n.plan.Shown()))
		}
	}
	if d.facts.Tried != "" {
		b.WriteString("\n最近一次改原片用的是" + director.Ways[d.facts.Tried] + "（" + d.facts.Made + "）。")
	}
	if AgentNote != nil {
		if note := AgentNote(ctx, j); note != "" {
			b.WriteString("\n\n" + note)
		}
	}
	return b.String()
}

// saidIn is what is said in one of the earlier plans, where that is not what is
// said in the next: "台词还是用方案一的".
func (d *desk) saidIn(i int) string {
	words := func(p director.Plan) (out string) {
		for _, l := range p.Lines() {
			out += l.Who + "「" + l.Text + "」"
		}
		return out
	}
	if i < len(d.plans)-6 || i == len(d.plans)-1 {
		return ""
	}
	said := words(d.plans[i].plan)
	if said == words(d.plans[i+1].plan) {
		return ""
	}
	return clipRunes(said, 400)
}

// others are the newest plans of the other works in the project, as far as
// there is room: "包子那条加一句" is said while the one at hand is on something else.
func (d *desk) others() (out []numbered) {
	seen, room := map[int]bool{d.plans[len(d.plans)-1].plan.Work: true}, directorOthers
	for _, n := range slices.Backward(d.plans) {
		if !n.known || seen[n.plan.Work] {
			continue
		}
		if room -= len([]rune(n.plan.Shown())); room < 0 || len(out) == 2 {
			break
		}
		seen[n.plan.Work], out = true, append(out, n)
	}
	return out
}

// wayBefore is the mode in which the newest video of an original was made, and
// what became of it.
func wayBefore(ctx context.Context, s store.Store, j core.Job) (way, state string) {
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, ExcludeChat: true, CreatedBefore: j.CreatedAt, Page: 1, Size: 5})
	if err != nil {
		return "", ""
	}
	for _, made := range page.Items {
		if way = core.WayMade(made.Input); way != "" {
			return way, cmp.Or(map[string]string{"succeeded": "已完成", "failed": "失败了"}[made.Status], "还在生成")
		}
	}
	return "", ""
}

// toldWhole are the videos whose notes are told in full: those of this message,
// then the newest, as far as there is room. A project can have dozens.
func (d *desk) toldWhole() (out []string) {
	names := slices.Clone(d.facts.Attached)
	for n := len(d.facts.Files); n > 0; n-- {
		names = append(names, "视频"+strconv.Itoa(n))
	}
	room := directorVideos
	for _, name := range names {
		one := d.facts.Files[name]
		if one.Kind != "video" || one.Note == "" || slices.Contains(out, name) {
			continue
		}
		if room -= len([]rune(one.Note)); room < 0 {
			break
		}
		out = append(out, name)
	}
	return out
}

func long(seconds float64) string {
	if seconds <= 0 {
		return "：时长未知"
	}
	return fmt.Sprintf("：%.4g 秒", seconds)
}

// makersOf are models as far as a plan has to fit them.
func makersOf(models []core.Model) (out []director.Maker) {
	models = slices.Clone(models)
	slices.SortStableFunc(models, func(a, b core.Model) int { return a.Sort - b.Sort })
	for _, m := range models {
		one := director.Maker{Name: m.Name, Sizes: m.Resolutions, Ratios: m.Ratios, Longest: float64(core.RefVideoSeconds(m)), Sounds: float64(core.RefAudioSeconds(m))}
		for _, s := range m.Durations {
			if s >= 1 && s <= core.MaxVideoSeconds {
				one.Seconds = append(one.Seconds, s)
			}
		}
		for _, word := range references(m) {
			one.Takes = append(one.Takes, map[string]string{"图片": "image", "视频": "video", "音频": "audio"}[word])
		}
		if len(one.Takes) == 0 && (slices.Contains(m.Modes, "i2v") || slices.Contains(m.Modes, "keyframe") || slices.Contains(m.Modes, "i2i")) {
			one.Takes = []string{"image"}
		}
		out = append(out, one)
	}
	return out
}
