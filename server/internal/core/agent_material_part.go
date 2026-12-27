package core

import "regexp"

// "去掉视频上的水印" and "不要视频最后3秒" are about something in the video, "不要视频了"
// is about the video. What follows the name tells the two apart; read as the
// second, the first would get the original left out and no plan at all.
const (
	partCount = `[0-9０-９一二两三四五六七八九十几]`
	// partOwn comes before what is meant: "去掉视频原来的字幕".
	partOwn = `(?:(?:那|这|某)(?:个|些|段|行|句|种|处|几个)?|所有的?|全部的?|任何|一切|多余的?|不(?:需要|必要|要)的|(?:原来|原有|原本|本身|自带|后加)的?)`
	// partWhere is a place in the picture, partWhen one in time.
	partWhere = `中|里|的|内[的部那]|外面|[上下](?:的|面|边|方|角|那|所有)|[左右]|[顶底][部上下端边]|角落|四[角周]|边[缘角]|周围|旁边`
	partWhen  = `开[头场]|开始的|片[头尾]|结尾|末尾|尾[部巴]|最[前后][的面那这段几两]|最后(?:` + partCount + `+\s*个?[秒段句帧幕镜分]|部分)|` +
		`[前后](?:[面半段几两]|` + partCount + `+\s*个?[秒段句帧幕镜分])|第\s*` + partCount + `|秒|[-~～—到至:：]\s*[0-9０-９]`
	partSound = `[音声噪歌唱]|原[声音]|源声|[配杂]音|配乐|伴奏|[人男女童]声|口播|台词|对[白话]|旁白|解说|念白|说话|讲话|背景|环境音|插曲|bgm`
	partLaid  = `字|文[字案本]|水印|logo|标[志识记签题]|[台角图商]标|花字|弹幕|贴[纸图片]|特效|滤镜|转场|边框|[黑白]边|遮[罩挡]|马赛克|二维码|号|[账帐]号|(?:抖音|快手|微信)号|昵称|用户名|日期|时间|进度条|广告`
	partSeen  = `人[物像脸影群头]|人$|男|女|主[角体播]|角色|模特|演员|路人|行人|观众|小孩|孩子|脸|衣服|服[装饰]|裤|裙|鞋|帽|眼镜|口罩|首饰|耳环|项链|发型|头发|道具|产品|商品|物品|杂物|多余|其[他它](?:人|的|字)|` +
		`场景|动作|表情|镜头|运镜|机位|构图|灯光|光线|画[面质幅]|颜色|色[彩调]|风格|节奏|剧情|情节`
	partOther = `编号|时长|长度|大小|尺寸|格式|清晰度|封面|比例|分辨率|帧|速度|脚本|提示词|分镜|播放|素材库|参考图`
	// partNot is what the new video is not to be ("不要视频出现字幕").
	partNot = `太|过[于长短快慢]|出现|显示|变[形样色声]|模糊|抖动|卡顿|[有带加](?:字|文字|水印|logo|声|音|旁白|配音|特效|滤镜|黑边|任何|多余|其[他它])`
)

var (
	partOfFile = regexp.MustCompile(`^(?i:` + partOwn + `*(?:` + partWhere + `|` + partWhen + `|` + partSound + `|` + partLaid + `|` + partSeen + `|` + partOther + `|` + partNot + `)|多余|(?:原来|原有|自带|不需要)的)`)
	// One sound right after another is a list of them: "不要音乐音效".
	soundLast = regexp.MustCompile(`(?i:音[乐频]|配乐|bgm)$`)
	soundNext = regexp.MustCompile(`^(?i:音[乐效]|配[音乐]|人声|旁白|口播|台词|对白|解说|歌|唱|bgm)`)
)

// ofPart: what follows a file's name is of something in the file.
func ofPart(after string) bool { return partOfFile.MatchString(after) }
