package core

import (
	"regexp"
	"slices"
	"strconv"
)

// Only for "把这个项目里的视频按顺序拼成完整一部". Named clips, highlights,
// trims, earlier edits and a deliberate custom order still use the given list.
var (
	joinWhole = regexp.MustCompile(`(?:按顺序|按剧情|按先后|完整|全[部集]|所有|整部|从头到尾)`)
	joinSome  = regexp.MustCompile(`(?:第|前|后)[0-9零一二两三四五六七八九十]+|[0-9零二两三四五六七八九十]+[秒分段集条个]|不要|别|不含|不拼|不加|不接|不用|除了?|只|指定|删|去掉|开头|结尾|片头|片尾|精华|部分|精彩|节选|截取|倒序|反过来|前[面半]|后[面半]|旧版|原版|重拍`)
	joining   = regexp.MustCompile(postUnites)
)

func simpleJoin(fields map[string]any) bool {
	for key := range fields {
		switch key {
		case "kind", "title", "joint", "clips", "duration", "steps", "input":
		default:
			return false
		}
	}
	return true
}

func (r *Reel) completeCuts(cuts []postCut) ([]postCut, string) {
	q := Compact(r.Said)
	if r.About != "" || r.Sent != "" || !joining.MatchString(q) || !joinWhole.MatchString(q) || joinSome.MatchString(q) || len(r.named(q)) > 0 {
		return cuts, ""
	}
	takes, ok := r.Takes()
	if !ok || len(cuts) == 0 || len(cuts) >= len(takes) {
		return cuts, ""
	}
	for _, v := range r.Videos {
		if v.Part > 0 && v.Asset == "" {
			return cuts, ""
		}
	}
	last := 0
	for _, c := range cuts {
		v := r.find(c.video)
		if v == nil || v.Part <= last || c.from != 0 || c.to != 0 {
			return cuts, ""
		}
		last = v.Part
	}
	all := make([]postCut, 0, len(takes))
	for i, v := range takes {
		if v.Part != i+1 || slices.ContainsFunc(all, func(c postCut) bool { return c.video == v.Name }) {
			return cuts, ""
		}
		all = append(all, postCut{video: v.Name})
	}
	return all, "按剧情顺序拼接已完成的 " + strconv.Itoa(len(all)) + " 段，同一段有多版时用最新一版。"
}
