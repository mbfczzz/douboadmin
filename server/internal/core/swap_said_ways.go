package core

import "regexp"

const (
	saidVideo = `@?(?:原?视频|原片|片子|影片)[0-9]*\s*(?:[里中内上]面?)?的?`
	saidPhoto = `(?P<photo>@图片[0-9]+)\s*(?:[里中上]面?)?的?`
	saidWhom  = `(?P<who>(?:` + saidVideo + `)?(?:` + fullName + `|人物?|主体))`
	saidThen  = `(?P<then>[\s，,。；;]|$)`
	putFor    = `(?:替换|更换|换)`
)

type wayToSay struct {
	said  *regexp.Regexp
	plain string
}

func inWords(said, plain string) wayToSay {
	return wayToSay{regexp.MustCompile(`(?m)` + said), plain}
}

// saidPlainly has the many ways to ask for a swap end in one, in this order:
// 谁换成@图片1. Each has what it is for beside it.
var saidPlainly = []wayToSay{
	// What stands around a wish, or runs into it.
	inWords(`（[^（）]*）|\([^()]*\)`, ""), // 女生（黑衣）换成图片1
	inWords(`——`, "，"),                 // 女主换成图片1——短发，戴眼镜
	inWords(`^\s*(?:[0-9]{1,2}|[一二三四五六七八九十])\s*[、.．)）]\s*`, ""),                                                                     // 1. 女主换成图片1
	inWords(`^\s*[「『“"]((?:把|将|用|让|请|帮|给)[^」』”"\n]*)[」』”"]?`, "$1"),                                                                 // “把女主换成图片1”
	inWords(`(^|[。；;，,])\s*【[^【】\n]{1,14}】`, "$1"),                                                                                  // 【修改】女主换成图片1
	inWords(`除了?((?:把|将)[^，,。；;\n]{1,40}?)(?:以外|之外|外)`+saidThen, "$1$then"),                                                         // 除将女主换成图片1外，其余不变
	inWords(`([^\s，,。；;])(其[他它余][^，,。；;\n]{0,6}不[变动])`, "$1，$2"),                                                                    // 人物换成图片1其他都不变
	inWords(`([成为]\s*@图片[0-9]+)([^，,。；;\n@的里中上][^，,。；;\n@]{0,11}?`+putFor+`)`, "$1，$2"),                                             // 女主换成图片1男主换成图片2
	inWords(`(@图片[0-9]+)\s*[这那][张幅](?:图片?|照片|相片)`, "$1"),                                                                            // 图片1这张照片
	inWords(`(@图片[0-9]+)\s*的?(`+faceWord+`)(?:[、和与及][^，,。；;：:、\n]{1,8})+`, "${1}的$2"),                                               // 图片1的脸、发型与身形
	inWords(`(?:(?:和|与|跟|及|以及|、)(?:本人的?)?(?:`+lookThings+`|外[貌形表观]|气质|身[形材])|的?外[貌形表观])(?P<puts>[也都全部一起]*`+putFor+`[成为])`, "$puts"), // 人和衣服都换成图片1
	inWords(`(?:整[人套体个段]|完整|彻底|完全|全面|全部|本人|严格)+地?((?:的?`+faceWord+`)?`+putFor+`[成为])`, "$1"),                                        // 老人整人替换为图片1
	inWords(`(^|[\s，,。；;：:把将给让])片[中里]的?`, "${1}视频里的"),                                                                               // 把片中的女主换成图片1
	inWords(saidPhoto+`(?:`+fullName+`|人物?)的(?:样子|形象|模样|外[貌形表观]|`+faceWord+`)`, "${photo}的样子"),                                      // 图片1中女主的样子
	inWords(`((?:视频|原片)[0-9]*)中间`, "${1}里中间"),                                                                                       // 视频1中间的女生
	inWords(`[pP]([成为])\s*(@图片)`, "换$1$2"),                                                                                          // 女主P成图片1
	inWords(`([成为])我(?:自己|本人)?的?(?:`+faceWord+`|样子|形象|照片)`, "${1}我"),                                                                // 女主换成我的脸
	// The face, or 换人, said apart from whose it is.
	inWords(`(^|[。；;，,：:\s]|帮我|请)换[人脸][\s，,：:]*(@图片)`, "${1}人物换成$2"),                                                                        // 换人：图片1
	inWords(`(^|[\s，,。；;：:])[只仅]+(`+faceWord+putFor+`)`, "$1$2"),                                                                            // 仅脸部替换为图片1的人
	inWords(`(@图片[0-9]+)\s*换脸\s*(@视频[0-9]+)`, "${2}人物换成$1"),                                                                                 // 图片1换脸视频1
	inWords(`换(?:一?个|一下)?脸[\s，,：:]*(?:[用按以]|(?:替?换|改)[成为])\s*(@图片)`, "换脸成$1"),                                                               // 给女主换脸，用图片1
	inWords(`([^不要别用\s，,。；;：:])换脸\s*(@图片)`, "${1}换成$2"),                                                                                     // 视频1女孩换脸图片1
	inWords(`(^|[\s，,。；;：:请我]|视频[0-9]*)[只仅]?`+putFor+`掉?`+saidWhom+`[\s，,：:]+(?:`+putFor+`[成为]|用)?\s*(?P<photo>@图片)`, "${1}${who}换成$photo"), // 只换男主，换成图片1
	// The photo first.
	inWords(putFor+`掉?([^成为作到换，,。；;：:\n][^换，,。；;：:\n]{0,23}?)[成为]\s*(@图片)`, "${1}换成$2"),                                                                                   // 替换视频1的人物为图片1
	inWords(`[用拿以由让请]?\s*`+saidPhoto+`[^，,。；;\n@]{0,10}?(?:@视频[0-9]+[里中]?面?)?(?:代替|替代|取代|顶替|`+putFor+`)掉?`+saidWhom+`(?:的`+faceWord+`)?`+saidThen, "${who}换成$photo$then"), // 图片1的人代替视频1里的女主
	inWords(saidPhoto+`(?:人物?|[男女].|模特|`+faceWord+`)换[到进在]\s*`+saidWhom+`(?:的?(?:`+faceWord+`|身|头)上?)?`+saidThen, "${who}换成$photo$then"),                                  // 把图片1的脸换到女主脸上
	inWords(saidPhoto+`(?:人物?|[男女].|模特|`+faceWord+`)换[到进在]\s*(?P<film>`+saidVideo+`)`+saidThen, "${film}人物换成$photo$then"),                                                 // 把图片1的人换到视频1里
	inWords(`[用拿以]我(?:自己)?(?:的?`+faceWord+`)?(?:来|去)?(?:代替|`+putFor+`)掉?([^成为作到掉，,。；;\n][^，,。；;\n]{0,23})`, "${1}换成我"),                                                    // 用我的脸替换视频里的脸
}
