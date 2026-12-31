package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A picture is called by its number in the project, in any numerals ("图2",
// "图二", "照片2"), by its place in this message ("第二张"), or, when that has
// only one, by pointing at it ("这张图", "照片里的"). A generator only gets
// those its prompt names as @图片N.

const (
	fileNumber = `(?:([0-9０-９]+)|([一二三四五六七八九十]+))`
	photoWord  = `(?:人物图|照片|相片|图片?)`
	pointing   = `(?:[这那该][张个幅]|我?(?:上传|发|给)的(?:[这那][张个幅])?|[她他我]的)`
)

var (
	byNumber = regexp.MustCompile(`([@＠]\s*)?(` + photoWord + `|音频)[\p{Zs}\t]*` + fileNumber + `(?:[\p{Zs}\t]*[这那]张(?:` + photoWord + `)?)?`)
	byPlace  = regexp.MustCompile(`第[\p{Zs}\t]*` + fileNumber + `[\p{Zs}\t]*张(参考图|` + photoWord + `)?`)
	pointed  = regexp.MustCompile(`(` + pointing + `)?` + photoWord + `|([这那]张)`)
	pointsAt = regexp.MustCompile(pointing + `$`)
	// thisOne is a thing the message shows ("背景换成这个", "穿这件衣服").
	thisOne = regexp.MustCompile(`(?P<use>(?:[换改变替][成为]|[用按照像]|参考|(?P<on>[穿戴拿抱加放摆贴]))[上着]?)[这那][个件套款条双顶只幅副支枚把辆](?P<of>` + lookWords + `|` + accessory + `子?|` + photoThing + `|包|商品|产品|道具)?$`)
	// thisThing is one by its name anywhere ("把这个产品放桌上"), putTo what is
	// done with it.
	thisThing = regexp.MustCompile(`[这那][个件套款条双顶只幅副支枚把辆](` + lookWords + `|` + accessory + `子?|包|商品|产品|道具)`)
	putTo     = regexp.MustCompile(`[给穿戴拿提拎背抱挎捧举加放摆]|出现|入镜|展示`)
	alters    = regexp.MustCompile(`[换改变染]|[吗哪]|什么|怎么`)
	// nameEnds is what may follow a name that could read as other words too
	// ("图一样", "第一张桌子", "图案").
	nameEnds = regexp.MustCompile(`^(?:[\p{Zs}\t、：:（）()中的里上是就也用当作做为给来换改变替穿戴放和与跟及或不别都没有]|去掉|删|撤|取消|了$|一[样致]|图片?[0-9０-９一二三四五六七八九十]|$)`)
	partOf   = regexp.MustCompile(`^(?:[里中]|上?的)`)
	// itsPhoto may come before one that is not pointed at, unlike "背景图".
	itsPhoto = regexp.MustCompile(`(?:^|[用按照考跟像和与同连成为以从在把将给是穿戴带拿着要欢留借沿取有不别除掉去换上发我她他\p{Zs}\t]|自己的?|人物|模特|人像|(?:` + castActor + `|[她他我])的?)$`)
	takesOf  = regexp.MustCompile(`(?:[换改变替][成为]|[用按照跟和像与同]|参考|照着)$`)
	// another is not that one ("另一张照片", "刚才那张图").
	another  = regexp.MustCompile(`(?:第[^` + clauseEnd + `]{1,3}|另外?|别的|其[他它余]的?|[两二三四五几多]|之前|刚[才刚]|上次|原来|前面|开始)的?[一这那]?[张个幅]?(?:参考)?$`)
	compound = []string{"地", "截", "插", "构", "意", "版", "拼", "贴", "缩", "原", "底"}
)

// itsPicture is one not wanted, called by whose it is ("男主的图片不要了", "去掉
// 杯子的图").
var itsPicture = regexp.MustCompile(`^(?:请|把|将|那|就)*(?P<no>不要|不用|别用|去掉|删掉?|撤掉?|取消)?(?P<whose>[^` + clauseEnd + `的@]{1,8})的(?:[这那]张)?` + photoWord + `(?P<not>[就也都先]*(?:不要|不用|别用|去掉|删掉?|撤掉?|取消))?[了吧]*$`)

func (m AgentMemory) byOwner(part, _ string) string {
	it := named(itsPicture, Compact(part))
	if it["no"]+it["not"] == "" {
		return part
	}
	for _, p := range m.lastCast() {
		if hasName(it["whose"], p.Role) {
			return "不要" + p.Image + "了"
		}
	}
	for _, note := range draftNotes(m.Active().Prompt) {
		if refs := pictureRefs(note); len(refs) == 1 && strings.Contains(note, it["whose"]) {
			return "不要@" + refs[0] + "了"
		}
	}
	return part
}

// labelled is a request with its pictures and sounds by their project labels.
func (m AgentMemory) labelled(text string) string {
	return eachClause(text, func(part, _ string) string {
		return besideWords(part, func(s string) string {
			s = rename(byNumber, rename(byPlace, s, m.placed), numberedFile)
			if len(m.Pictures) == 1 {
				s = m.pointedAt(rename(pointed, s, m.only))
			}
			return s
		})
	})
}

// wellPut has every wish between commas and every picture by its label, which
// help to tell each other ("衣服换成这件 背景换成@图片2").
func (m AgentMemory) wellPut(text string) string {
	return eachClause(m.labelled(punctuated(m.labelled(text))), m.byOwner)
}

func (m AgentMemory) placed(name []string, _, after string) string {
	n := materialNumber(name[1], name[2])
	switch {
	case name[3] == "" && !nameEnds.MatchString(after) || n == 0:
		return ""
	case len(m.Pictures) == 0:
		return projectLabel("图片", n)
	case n > len(m.Pictures):
		return ""
	}
	return "@" + m.Pictures[n-1]
}

func numberedFile(name []string, before, after string) string {
	count := name[1] == "" && startsWithAny(after, "张", "个", "幅", "份", "条", "段", "秒", "组", "套")
	if count || name[4] != "" && !nameEnds.MatchString(after) || name[2] == "图" && endsWithAny(before, compound...) {
		return ""
	}
	kind := "图片"
	if name[2] == "音频" {
		kind = name[2]
	}
	return projectLabel(kind, materialNumber(name[3], name[4]))
}

func projectLabel(kind string, n int) string {
	if n < 1 || n > MaxAgentAssets {
		return ""
	}
	return "@" + kind + strconv.Itoa(n)
}

// only is the one picture of this message, where nothing else is meant.
func (m AgentMemory) only(name []string, before, after string) string {
	switch {
	case strings.HasSuffix(before, "@") || !nameEnds.MatchString(after) || another.MatchString(before):
	case name[1]+name[2] != "", partOf.MatchString(after) && itsPhoto.MatchString(before), takesOf.MatchString(before):
		return "@" + m.Pictures[0]
	}
	return ""
}

// theirPhoto: a photo without a number, after these words, is that of the
// person put in.
func theirPhoto(before string) bool {
	return (itsPhoto.MatchString(before) || pointsAt.MatchString(before)) && !another.MatchString(before)
}

// pointedAt has a thing changed into "这个" be that picture's ("背景换成这个").
func (m AgentMemory) pointedAt(s string) string {
	it := named(thisOne, s)
	if soundNote(s) || subtitlePreference(s) != 0 || refuses(s) {
		return s
	}
	if thing := thisThing.FindStringSubmatchIndex(s); it == nil && thing != nil && putTo.MatchString(s) && !alters.MatchString(s) {
		return s[:thing[0]] + "@" + m.Pictures[0] + "里的" + s[thing[2]:]
	}
	if it == nil || it["on"] == "" && (anyActor.MatchString(s) || containsAny(s, "人", "她", "他", "脸", "字", "说")) {
		return s
	}
	if it["of"] != "" {
		it["of"] = "里的" + it["of"]
	}
	return thisOne.ReplaceAllLiteralString(s, "") + it["use"] + "@" + m.Pictures[0] + it["of"]
}

// rename rewrites what a pattern finds, read with what is before and after
// it; one given no name stays.
func rename(pattern *regexp.Regexp, text string, name func(found []string, before, after string) string) string {
	var out strings.Builder
	at := 0
	for _, span := range pattern.FindAllStringSubmatchIndex(text, -1) {
		found := make([]string, len(span)/2)
		for i := range found {
			if span[2*i] >= 0 {
				found[i] = text[span[2*i]:span[2*i+1]]
			}
		}
		if label := name(found, text[:span[0]], text[span[1]:]); label != "" {
			out.WriteString(text[at:span[0]] + label)
			at = span[1]
		}
	}
	return out.String() + text[at:]
}

// TurnFiles is the labels of the files of a kind a message carries, in order.
func TurnFiles(in JobInput, names map[string]string, kind string) (files []string) {
	for _, id := range in.Assets {
		if name := names[id]; strings.HasPrefix(name, kind) {
			files = append(files, name)
		}
	}
	return files
}

// materialsIn is the pictures and sounds a line names outside of its quotes.
func materialsIn(line string) []string {
	names := appendMaterialNames(nil, canonicalFiles(unquoted(line)), false)
	return slices.DeleteFunc(names, func(name string) bool { return strings.HasPrefix(name, "视频") })
}
