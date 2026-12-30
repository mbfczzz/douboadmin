package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What the model of a swap is told beside the user's prompt when its source video
// was made ready (provider/source_video.go), and only then: the prompt that they
// see stays theirs.

// anyPicture is one that a prompt speaks of, however it is written.
var anyPicture = regexp.MustCompile(`(?:图片|照片|(?:^|[^片意截原配贴插地草构底封附拼长组九出])图)\s*` + aNumber + `|第\s*` + aNumber + `\s*张`)

const aNumber = `(?:([0-9０-９]+)|([一二三四五六七八九]))`

// SwapPhotos is which photo (图片1) takes the place of each of these people, in
// their order, 0 where the prompt does not tell.
func SwapPhotos(prompt string, people []string, photos int) []int {
	of := make([]int, len(people))
	base, _, _ := strings.Cut(canonicalFiles(prompt), remakeNoteMarker)
	for _, p := range renderedPortraits(base) {
		n, _ := strconv.Atoi(strings.TrimPrefix(p.Image, "@图片"))
		if i := slices.Index(people, p.Role); i >= 0 && n <= photos {
			of[i] = n
		}
	}
	if len(people) == 1 && photos == 1 { // in the user's own words
		of[0] = 1
	}
	return of
}

// NamesMissingPicture: the prompt speaks of a picture with a higher number than
// there are of them.
func NamesMissingPicture(prompt string, photos int) bool {
	return slices.ContainsFunc(anyPicture.FindAllStringSubmatch(prompt, -1), func(m []string) bool {
		return max(materialNumber(m[1], m[2]), materialNumber(m[3], m[4])) > photos
	})
}

// CoveredFaces tells a model of the faces blurred in the source video that it is
// sent: what is hidden there is not to be made so, and is no closed eye. hair: the
// original's goes too, all of it, as it is easily kept in the first pictures. An
// edit is not told to follow the original, whose person that pulls back.
func CoveredFaces(video int, hair, edit bool) string {
	gone, eyes := "他们原来的五官不再出现", "眼睛睁闭和看的方向照原片，"
	if hair {
		gone = "他们原来的五官、发型和发际线不再出现，头发整体换掉，不是给原来的头发换颜色"
	}
	if edit {
		eyes = ""
	}
	return "【遮挡】@视频" + strconv.Itoa(video) + "中被替换人物的脸做了模糊遮挡，只为去掉原来的长相，不是画面效果，也不是闭眼。成片从第一帧起，被替换人物每次出镜都是人物图里的人，" + gone +
		"。脸全程清晰完整，不留模糊、马赛克和遮挡痕迹；除指定修改外，" + eyes + "说话时自然睁眼、自然眨眼，口型跟着台词自然张合。"
}

// Newcomer is one who takes a place in the source video: whose, which photo is
// theirs, what they look like in it and, if there is one, the picture of their
// head alone.
type Newcomer struct {
	Role        string
	Photo, Head int
	Look        string
}

// NewcomersRow says in words who is there from the first picture on. A model that
// is only handed a photo may begin with the original's person and change to the new
// one on the way. shaped: their faces are to have another shape.
func NewcomersRow(list []Newcomer, shaped bool) string {
	var people, heads []string
	for _, one := range list {
		if one.Photo == 0 || one.Look == "" && one.Head == 0 {
			continue
		}
		who, photo := one.Role, "@图片"+strconv.Itoa(one.Photo)
		if len(list) == 1 {
			who = "被替换的人物"
		} else if tellsClothes(who) || tellsHair(who) { // which is not to be drawn again
			who = "由" + photo + "替换的人物"
		}
		look := who + "从第一帧起，每次出镜都是" + photo + "里的人"
		if one.Look != "" {
			look += "：" + one.Look
		}
		people = append(people, look)
		if one.Head > 0 {
			heads = append(heads, "@图片"+strconv.Itoa(one.Head)+"是"+photo+"里同一个人的大头照")
		}
	}
	if len(people) == 0 {
		return ""
	}
	row := "【人物图】" + strings.Join(people, "；") + "。"
	if len(heads) > 0 {
		same := "脸型、五官"
		if shaped {
			same = "五官"
		}
		row += strings.Join(heads, "，") + "，" + same + "以大头照为准，不是另外的人。"
	}
	return row
}

// WithNewcomers puts that row behind the one that names them, or at the end.
func WithNewcomers(prompt, row string) string {
	lines := strings.Split(strings.TrimRight(prompt, "\n "), "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), subjectPriority+"将") {
			lines[i] += "\n" + row
			return strings.Join(lines, "\n")
		}
	}
	return strings.Join(append(lines, row), "\n")
}
