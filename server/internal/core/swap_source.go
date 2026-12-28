package core

import (
	"regexp"
	"strconv"
	"strings"
)

// What a video's prompt says of its source in our own words: read back when it
// is submitted, whichever page it comes from.

var (
	sourceOfRow = regexp.MustCompile(`将\s*@视频([0-9]+)\s*中的`)
	// Our lines without the name of the video. The 创作 page takes it out of the
	// prompt with the file, and puts none back when the video is added again.
	hollowLead   = regexp.MustCompile(`((?:^|\n)\s*(?:参考|编辑))(\s*(?:的[^\n。]{0,40}` + ShotOrder + `|，(?:保留原片的|整人替换，沿用)` + ShotOrder + `|复刻。|，主体替换。|。\s*【主体))`)
	hollowRow    = regexp.MustCompile(`(【主体(?:替换·最高优先级)?】将|` + legacyShortPriority + `将)(\s*中的)`)
	hollowPerson = regexp.MustCompile(`替换为(\s*中的人物)`)
)

// SwappedOut is who a video prompt takes out of its source, by the names in
// its 【主体】 row, and the number of that video (视频1): 0 for nobody.
func SwappedOut(prompt string) (people []string, video int) {
	base, _, _ := strings.Cut(canonicalFiles(prompt), remakeNoteMarker)
	for _, p := range renderedPortraits(base) {
		people = append(people, p.Role)
	}
	if m := sourceOfRow.FindStringSubmatch(base); m != nil && len(people) > 0 {
		video, _ = strconv.Atoi(m[1])
	}
	if video == 0 {
		return nil, 0
	}
	return people, video
}

// CoveredFaces tells a model of the features hidden in the source video that it
// is sent (provider/source_video.go): what is blurred there is not to be made so.
func CoveredFaces(video int) string {
	return "【遮挡】@视频" + strconv.Itoa(video) + "中被替换人物的眉眼、鼻子和嘴部做了模糊遮挡，只为去掉原来的长相，不是画面效果。成片的五官按人物图生成，从头到尾清晰完整，不出现模糊、马赛克和遮挡痕迹，口型跟着台词自然张合。"
}

// NameFiles puts the names back that our lines lost with a file which the user
// took out and added again: "参考的场景…将中的女主" says nothing of which video, and
// nobody was replaced in it. Only where a single file can be meant.
func NameFiles(prompt string, videos, images int) string {
	if n := unnamed(prompt, "视频", videos); n > 0 {
		for _, hollow := range []*regexp.Regexp{hollowLead, hollowRow} {
			if at := hollow.FindStringSubmatchIndex(prompt); at != nil {
				prompt = prompt[:at[3]] + "@视频" + strconv.Itoa(n) + prompt[at[4]:]
			}
		}
	}
	if n := unnamed(prompt, "图片", images); n > 0 && len(hollowPerson.FindAllString(prompt, 2)) == 1 {
		at := hollowPerson.FindStringSubmatchIndex(prompt)
		prompt = prompt[:at[2]] + "@图片" + strconv.Itoa(n) + prompt[at[2]:]
	}
	return prompt
}

// unnamed is the one file of a kind that a prompt can have left out: the only
// one there is, or the only one that it does not name; else 0.
func unnamed(prompt, kind string, count int) (left int) {
	if count < 2 {
		return count
	}
	named := map[string]bool{}
	for _, m := range explicitFile.FindAllStringSubmatch(canonicalFiles(prompt), -1) {
		named[m[1]+m[2]] = true
	}
	for n := 1; n <= count; n++ {
		if !named[kind+strconv.Itoa(n)] {
			if left > 0 {
				return 0
			}
			left = n
		}
	}
	return left
}
