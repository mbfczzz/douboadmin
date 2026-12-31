package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The same work on another original: "取消视频1用视频2", "原片换成这个", a better copy
// sent for the one before. Only the file is another one, and all that was asked
// for holds. So it does where the user says that ("按前面的指令做").

const itsVideo = `(?:[@＠]?视频[0-9]+|(?:[这那新刚旧老给你传发的一两个条段版份]|原来|之前|重新|上传|导出)*(?:原片|原视频|参考视频|视频|片子)|[这新刚](?:[传发的一个条段版份]|上传|导出)+)`

var (
	ofAVideo = regexp.MustCompile(itsVideo)
	// fileSwap is a message on no more than which video is used.
	fileSwap = regexp.MustCompile(`^(?:` +
		`(?:取消|不用|不要|别用|去掉|删[掉除]?|撤掉|替换|换掉?)` + itsVideo + `了?|` +
		`[把将]?` + itsVideo + `(?:不要|不用|不[再在]?[用做作]|作废|取消|删[掉除]?|撤掉|替换|换掉?|改)(?:[成为]?` + itsVideo + `|复刻|参考|原片|了)*|` +
		`(?:用|使用|采用|[换改][成为用]?|以|参考|复刻|提取|按照?)` + itsVideo + `(?:的内容|进行|代替|替换掉?|换掉?|复刻|参考|作为|制作|来|做|当|原片|为准|` + itsVideo + `)*|` +
		`(?:参考|原片|复刻)的?换[成为]` + itsVideo + `|保留` + itsVideo + `|` +
		`(?:替换|换)[后完好]了?|请|麻烦|帮我|我要|我想|现在|改|就|还是|都|好的?|那|然后|再|直接|重新|来|做|生成|吧|了|哈|谢谢|出方案|就?可以|就?行|即可|[，,。.、；;！!\s])+$`)
	// wishesHold: what was asked before is meant for what this message brings.
	wishesHold = regexp.MustCompile(`(?:按照?|照着?|沿用)(?:前面|上面|之前|刚才|以前)[^` + clauseEnd + `]{0,4}(?:要求|指令|方案|设定|说的|来|做)|` +
		`(?:前面|上面|之前|刚才|其[他它余])[^` + clauseEnd + `]{0,6}(?:要求|指令|设定)[^` + clauseEnd + `]{0,4}(?:不变|不动|照旧|一样|保持|沿用)`)
)

// asPlanned is a clause by which all else is as it was planned ("其他的不变", "人物还是图片1").
var asPlanned = regexp.MustCompile(`^(?:其[他它余](?:的|人物|内容|要求|部分)*|别的|剩下的?|人物|人脸|照片|图片|参考图|衣服|服装|穿着|造型|打扮|装扮|发型|要求|内容|台词|字幕|背景|音乐|声音|时长|比例|全部|一切)+(?:都|也|就|全部|全|要)*` +
	`(?:不[变动改换]|照旧|一样|保持(?:不变|原样)?|沿用|还是(?:用)?(?:之前|原来|[@＠]?图片[0-9]+)(?:的|(?:和|、|与|跟)[@＠]?图片[0-9]+)*)(?:了|吧|就行|即可)*$`)

// movedOnly is a message without such clauses: "衣服不变" is on those of the last plan,
// not of the new original.
func movedOnly(q string) string {
	return withoutClauses(q, asPlanned.MatchString)
}

// onceMoved is what a message asks beside the other original: "把视频1换成视频2" is done.
func onceMoved(q string) string {
	return withoutClauses(q, func(part string) bool {
		return asPlanned.MatchString(part) || ofAVideo.MatchString(part) && fileSwap.MatchString(part)
	})
}

func withoutClauses(q string, drop func(string) bool) string {
	return withoutLeftOvers(eachClause(q, func(part, _ string) string {
		if drop(strings.Join(strings.Fields(part), "")) {
			return leftOver
		}
		return part
	}))
}

// otherOriginalOf is the video that a message puts in the place of the last
// work's, asking for nothing else or for the same as before, "" for any other
// message.
func (m AgentMemory) otherOriginalOf(in JobInput, names map[string]string) string {
	was, sent := m.Active().original(), TurnFiles(in, names, "视频")
	q := strings.Join(strings.Fields(movedOnly(canonicalFiles(instructions(in.Prompt)))), "")
	if was == "" || !wishesHold.MatchString(q) && !((len(sent) > 0 || ofAVideo.MatchString(q)) && fileSwap.MatchString(q)) {
		return ""
	}
	if len(sent) == 0 {
		sent = requestedVideos(q)
	}
	if len(sent) != 1 || sent[0] == was || !slices.Contains(slices.Collect(maps.Values(names)), sent[0]) {
		return ""
	}
	return sent[0]
}

// original is the one video a work is made from.
func (w MemoryWork) original() string {
	if videos := videoMentions(w.Prompt + "\n@" + w.Edit); w.Kind == "video" && len(videos) == 1 {
		return videos[0]
	}
	return ""
}

// rebase has the last work be of another video, which has a length and a shape
// of its own.
func (m *AgentMemory) rebase(video string, names map[string]string) {
	m.Files = maps.Clone(m.Files)
	for _, w := range []*MemoryWork{&m.Draft, &m.Confirmed} {
		if was := w.original(); was != "" {
			delete(m.Files, was)
			if w.Prompt = otherFile(w.Prompt, was, video); w.Edit != "" {
				w.Edit = video
			}
		}
	}
	m.bindText("@"+video, names)
	if m.Settings.Ratio, m.moved = "", true; !m.Timed {
		m.Settings.Duration = 0
	}
}

// MovedNote tells the model of it: it may take "用视频2替换视频1" for a wish to put
// the one into the other.
func (m AgentMemory) MovedNote() string {
	if !m.moved {
		return ""
	}
	return "【换了原片】用户只是把原片换成 @" + m.Active().original() + "，不再用原来那段。前面的要求全部照旧：照上一版的方案，按这段视频重新出一版，人物按这段里看得见的特征称呼，时长和画幅跟这段走。"
}

// nameAnew calls the people of the last work, whose photos stay, as they look in
// the other original.
func (m *AgentMemory) nameAnew(cast, now []faceReference) {
	var names []string
	for _, last := range cast {
		for _, p := range now {
			if role := portraitRole(p.Role); "@"+strings.TrimPrefix(strings.TrimSpace(p.Image), "@") == last.Image && role != "" && role != last.Role {
				names = append(names, last.Role, role)
			}
		}
	}
	for _, w := range []*MemoryWork{&m.Draft, &m.Confirmed} {
		w.Prompt = strings.NewReplacer(names...).Replace(w.Prompt)
	}
}

// calledVideos writes a video that is called by its number alone ("不用视频1") as
// @视频1, the way a message names one.
func calledVideos(q string) string {
	return markedFiles(q, func(name string) bool { return strings.HasPrefix(name, "视频") })
}
