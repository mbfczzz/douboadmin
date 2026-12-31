package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// "换视频中的脸" and "提取视频文案", said long after the video was sent, are of a
// video of the project though they name none. It is the one the words tell
// (第一个视频), else the one last sent or worked on; the turn is run as if it had
// been named, so that nobody is asked to send it again.

// VideoTurn is what a message means by 视频.
type VideoTurn struct {
	Prompt  string   // the message, with the videos named
	Names   []string // 视频2; several: 两个视频都分析一下
	Changes bool     // one is to be changed, or made again
	Reads   bool     // what they show is needed
	Sure    bool     // the words tell which; else it is the last spoken of
	None    bool     // a video is spoken of, and the project has none
	Missing []string // …or not the one told of (第三个视频, of two): those it has,
	Made    int      // and how many it made itself
	Which   []string // one of these is to be changed, and nothing tells which
}

// Open: there is something to tell the Agent, or the user.
func (t *VideoTurn) Open() bool {
	return t != nil && (len(t.Names) > 0 || t.Unknown() || len(t.Which) > 0)
}

// Unknown: the video spoken of is not in the project.
func (t *VideoTurn) Unknown() bool { return t != nil && (t.None || len(t.Missing) > 0) }

// MayMeanVideo: a message may be of a video it neither brings nor names. Only
// then is the talk before it read for which one (VideosMeant).
func MayMeanVideo(in JobInput) bool {
	q := in.Prompt
	if t := in.AgentTurn; t != nil && t.Made != "" && len(videoMentions(t.Made)) > 0 && KeepsPair(q) {
		return false // attachMade already named the cast reference, no second video to look up
	}
	if in.filmStep() != nil || in.Purpose != "" && in.Purpose != "agent" || lettersIn(q) > 200 || len(NamedVideos(q)) > 0 || madeHere.MatchString(q) && !bySender.MatchString(q) {
		return false // named, or one made here
	}
	if AddedRole(q) != "" && !containsAny(q, "原视频", "原片", "上传的视频") {
		return false
	}
	return changesVideo(q) || AsksContent(q) && !AsksOfService(q) || AsksPost(q) && videoWord(q) != nil || AsksOfAFile(q)
}

// VideosMeant reads a message that brings no video and names none. talk: the
// project's jobs before it, the newest first.
func VideosMeant(in JobInput, names map[string]string, talk []Job) VideoTurn {
	q := in.Prompt
	if !MayMeanVideo(in) || len(TurnFiles(in, names, "视频")) > 0 || slices.ContainsFunc(talk, func(j Job) bool { return j.Input.Part > 0 || planWork(j).Part > 0 }) {
		return VideoTurn{} // sent with it, or a drama, whose parts are its videos
	}
	changes, asks := changesVideo(q), AsksContent(q) && !AsksOfService(q)
	said := saidVideos{own: ownVideos(names), mine: bySender.MatchString(q)}
	planned, words := false, false // a video is planned there; one of them from words alone
	for _, j := range talk {
		if work := j.Input.Kind == "video" || j.Input.Kind == "mix"; work && j.Status != "failed" && !j.Blocked {
			said.made++
		} else if w := planWork(j); !work && w.Kind == "video" {
			planned, words = true, words || len(videoMentions(w.Prompt+"\n"+w.Edit)) == 0
		}
	}
	if len(said.own) == 0 { // nothing of the kind is there, nor planned: the user thinks to have sent one
		return VideoTurn{None: said.made == 0 && !planned && AsksOfAFile(q)}
	}
	last, held, since := videosSpokenOf(q, talk, said.own, names, !changes)
	said.last = last
	for _, j := range talk {
		if sent := TurnFiles(j.Input, names, "视频"); j.Input.Kind == "chat" && len(sent) > 0 {
			said.sent = sent
			break
		}
	}
	prompt, called, unclear, beyond := said.call(q)
	switch {
	case beyond && (said.mine || !words):
		return VideoTurn{Missing: said.own, Made: said.made}
	case held:
		return VideoTurn{} // the talk is of a work made from words, which may be what is meant
	case len(called) > 0 && !unclear:
		return VideoTurn{Prompt: prompt, Names: called, Changes: changes, Reads: changes || asks, Sure: true}
	case !changes && !asks || unclear || lettersIn(q) > 100:
		return VideoTurn{}
	}
	if n := len(said.own); len(last) == 0 && changes && n > 1 {
		last = said.own // none was ever spoken of
	} else if len(last) == 0 { // …or not for a hundred messages: the newest
		last, since = said.own[n-1:], min(n-1, 1)
	}
	if len(last) > 1 && changes {
		return VideoTurn{Which: last} // which of them? It is asked
	} else if len(last) > meantMost {
		return VideoTurn{} // more than one message is told of
	}
	// The work at hand is on it: nobody need be told which one is taken.
	return VideoTurn{Prompt: NameVideo(q, strings.Join(last, "和")), Names: last, Changes: changes, Reads: true, Sure: since == 0}
}

// Told is what the user reads of a video taken for the one they mean: only
// where the project has others.
func (t *VideoTurn) Told(names map[string]string) string {
	if t == nil || len(t.Names) == 0 || t.Sure || len(ownVideos(names)) <= len(t.Names) {
		return ""
	}
	return "这次按项目里的" + strings.Join(t.Names, "和") + "来；想用别的，说一下编号就行。"
}

// tookVideo is that line at the head of an earlier reply.
var tookVideo = regexp.MustCompile(`^这次按项目里的(视频[0-9]+)来；`)

// Note is what the Agent is told of them.
func (t *VideoTurn) Note() string {
	switch {
	case t == nil:
		return ""
	case t.None:
		return "【项目里还没有视频】用户说到了视频，可是这个项目里没有。不要编它的内容，也不要按它出方案：请用户点输入框旁的「视频」把它发上来；之前发在别的项目里的，点顶部「切换」回到那个项目。"
	case len(t.Missing) > 0:
		return "【用户说的视频不在项目里】" + t.has("@") + "。告诉用户现在有哪几个，请他把要说的那个发上来（点输入框旁的「视频」），或说一下编号；不要拿别的视频当成它。"
	case len(t.Which) > 0:
		return "【用户说的视频】可能是@" + strings.Join(t.Which, "、@") + "里的任何一段，用户没说是哪一段：先问要用哪一段（说编号就行），不要自己挑一段出方案，也不要让用户重新上传。"
	case len(t.Names) == 0:
		return ""
	}
	note := "【用户说的视频】就是项目里的@" + strings.Join(t.Names, "、@") + "，之前的对话里已经有了：就按它回答或出方案，不要让用户重新上传，也不要问是哪一段。"
	if t.Changes {
		note += "要换人而没说换成谁时，用上文说定的人物照；没有说定，只问用哪张照片。"
	}
	return note
}

// has tells the videos of a project that lacks the one told of.
func (t *VideoTurn) has(at string) string {
	has := "项目里现在有" + at + strings.Join(t.Missing, "、"+at)
	if t.Made > 0 {
		has += "，和在这里生成的 " + strconv.Itoa(t.Made) + " 条"
	}
	return has
}

// Absent is what a plan on some video is answered with, where the user told
// of one that is not there, or of one among several: no other is taken for it.
func (t *VideoTurn) Absent(reply string) string {
	if t == nil || len(t.Missing)+len(t.Which) == 0 {
		return ""
	}
	for _, block := range planFence.FindAllStringSubmatch(reply, -1) {
		if len(videoMentions(block[2])) == 0 {
			continue
		}
		if n := len(t.Which); n > 0 {
			return "项目里有" + strings.Join(t.Which, "、") + "，要用的是哪一段视频？说一下编号就行，比如「" + t.Which[n-1] + "」。"
		}
		return "没有找到你说的那个视频，" + t.has("") + "。要用的是哪一段视频？说一下编号就行，比如「" + t.Missing[len(t.Missing)-1] + "」。"
	}
	return ""
}

// changesVideo: a message asks for a change to a video, or for another like it.
func changesVideo(q string) bool {
	if freshBrief(instructions(q)) || OnlySets(q) || AsksPost(q) && PostOnly(q) {
		return false
	}
	if videoWord(q) == nil {
		return faceAt(q) >= 0 && !AgentTextOnly(q)
	}
	return AgentRemakeEdit(q, true) || itsScene.MatchString(q) || remakesLike.MatchString(q)
}

var (
	// swapOfFace speaks of no video: 帮我换脸, 把脸换掉.
	swapOfFace   = regexp.MustCompile(`(?:换|替换)(?:一?[个张]|一下|下|掉)?(人?脸)(?:$|[^\p{Han}]|[吧吗呢啊了成为])|(人?脸)部?(?:全都|全部|都|也|给我)?(?:替换|更换|换)(?:$|[^不得没])`)
	declinesFace = regexp.MustCompile(`(?:不要|不用|不想|不需要|无需|别|不)(?:再|给我|帮我|把)?(?:换|替换|人?脸)`)
	// itsScene: what else of a video is changed while the rest stays.
	itsScene = regexp.MustCompile(`(?:视频|原片)(?:里面|里|中|内)?的?(?:背景|场景|环境|衣服|服装|穿搭)(?:都|也|给我|全部)?(?:替换|更换|换|改)(?:$|[^不得没])|(?:换|替换|更换)(?:一下|掉)?(?:视频|原片)(?:里面|里|中|内)?的?(?:背景|场景|环境|衣服|服装|穿搭)`)
)

// faceAt is where a message that speaks of no video has the face to be
// changed, -1 for none, or that of a picture.
func faceAt(q string) int {
	at := swapOfFace.FindStringSubmatchIndex(q)
	if at == nil || theVideo.MatchString(q) || dialogueQuote.MatchString(q) || declinesFace.MatchString(q) {
		return -1
	}
	face := max(at[2], at[4])
	if aPicture.MatchString(q[:face]) || containsAny(q[:face], "海报", "封面", "头像", "图") {
		return -1
	}
	return face
}

// videosSpokenOf are the videos (of own) that a project's talk was last about,
// and how many messages on other things came since; held: a work since has
// none, and may be what is meant. asks: of what a video shows, which one made
// since shows too.
func videosSpokenOf(q string, newest []Job, own []string, names map[string]string, asks bool) (last []string, held bool, since int) {
	sent, bare := bySender.MatchString(q), videoWord(q) == nil
	for _, j := range newest {
		kind, about := j.Input.Kind, TurnFiles(j.Input, names, "视频")
		switch {
		case j.Blocked || j.Status == "failed" && kind != "chat":
			continue
		case kind == "chat":
			if len(about) == 0 {
				about = NamedVideos(j.Input.Prompt)
			}
			if g := tookVideo.FindStringSubmatch(j.Result); len(about) == 0 && g != nil {
				about = []string{g[1]} // as its reply said
			} else if len(about) == 0 && len(own) > 0 {
				about = videosByPlace(j.Input.Prompt, own)
			}
			if w := planWork(j); len(about) == 0 {
				if about = videoMentions(w.Prompt + "\n" + w.Edit); len(about) == 0 && !sent && (w.Kind == "video" || w.Kind == "image" && bare) {
					return nil, true, since // planned from words, or a picture to change the face of
				}
			}
		case kind == "image" && !bare, kind != "video" && kind != "mix" && kind != "image":
			continue
		case kind == "video" && len(about) == 1 && !asks: // made from it: that is the one worked on
		case !sent:
			return nil, true, since // a video made from words, a mix, or a picture
		}
		about = slices.DeleteFunc(about, func(name string) bool { return !slices.Contains(own, name) })
		if slices.Sort(about); len(about) > 0 {
			return slices.Compact(about), false, since
		}
		if kind != "chat" || !AsksContent(j.Input.Prompt) && !changesVideo(j.Input.Prompt) {
			since++ // else it went on about the same video, whichever that is
		}
	}
	return nil, false, since
}

// PutVideoRight gives a plan the video that is meant, where the model took
// another one. One told shot by shot is of what the other shows: it stays as
// it is, and the user is asked.
func PutVideoRight(reply string, t *VideoTurn) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if t == nil || !t.Changes || len(t.Names) != 1 || len(at) != 1 {
		return reply
	}
	var p facePlan
	if json.Unmarshal([]byte(reply[at[0][4]:at[0][5]]), &p) != nil || strings.TrimSpace(shotText(p)) != "" {
		return reply
	}
	videos := videoMentions(p.Prompt + "\n" + p.EditVideo)
	if len(videos) != 1 || videos[0] == t.Names[0] {
		return reply
	}
	return sameVideo(videos[0]).ReplaceAllString(reply, t.Names[0]+"$1")
}

// sameVideo is a video's name as text has it, not 视频10 for 视频1.
func sameVideo(name string) *regexp.Regexp {
	return regexp.MustCompile(`视频[\p{Zs}]*` + strings.TrimPrefix(name, "视频") + `([^0-9０-９]|$)`)
}
