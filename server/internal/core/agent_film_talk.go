package core

import "regexp"

// filmTalk: asked about, not asked for. How something is done, what to do
// next, the app and its points, or a thing to talk of: no video goes on from
// that, whatever word of going on it has (接下来讲讲怎么发布, 下一个视频还要扣
// 积分吗, 接下来做什么, 怎么延长视频, 继续上一个话题).
var (
	filmAsking = regexp.MustCompile(`吗|[？?]|怎么|如何|怎样|什么|啥|多少|能不能|可不可以|是不是|会不会|要不要|哪`)
	filmChat   = regexp.MustCompile(`讲讲|讲一?下|说说|说一?下|聊聊|聊一?下|介绍一?下|解释一?下|告诉我|话题|问题|聊天`)
	filmTale   = regexp.MustCompile(`故事|剧情|情节|[段集幕]|结局`)
	filmWhat   = regexp.MustCompile(`(?:做|拍|干|写|弄|发|用)(?:什么|啥|哪)|^(?:怎么|如何|怎样|为什么|为啥)`)
)

// filmWish: what the next video is wished to be, said after 下一个视频.
var filmWish = regexp.MustCompile(`^[，,\s]*我?(?:想|要|打算|准备|计划)(?:要|再)?(?:拍|做|生成|写|出|制作|创作)`)

func filmTalk(q string) bool {
	return postService.MatchString(q) && filmAsking.MatchString(q) || filmChat.MatchString(q) && !filmTale.MatchString(q) || filmWhat.MatchString(q)
}
