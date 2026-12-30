package core

import (
	"regexp"
	"strings"
)

// The user may call someone by a name no list has ("霸总", "小明", "UP主"). It is
// taken for one when a photo of someone replaced, or a person, takes its place.
// "台词改成我爱你" and "海报换成图片1" are other wishes.

const (
	saidThing = `台词|对白|对话|文案|话术|解说词?|开场白|结束语|广告[词语牌]|歌词|弹幕|水印|[标口]号|标[志题语签]|角标|字幕?|二维码|(?i:logo)|` + voiceName + `|` +
		`声音?|音[乐效色量]|嗓音|口[音型]|语[气速调言]|方言|歌曲?|曲子`
	toldThing = `[店品片地人昵书歌曲]名|名[字称]|昵称|品牌名?|价[格钱位]?|折扣|优惠|日期|时间|地址|电话|号码|数[字量]|内容|主题|剧[情本]|故事|情节|结[局尾]|开头|片[头尾段]|流程|` +
		`视[角频]|[焦重]点|时长|比例|尺寸|清晰度|画[质面幅]|特效|封面|详情页|版本`
	bodyThing = `头部?|脑袋|[上下]半身|身体|全身|整体|皮肤|[肤发]色|气质|[样外][貌形表观]|造型|眼睛|嘴巴|手指|[左右双]手`
	hungThing = `海报|[招门工]牌|灯箱|横幅|[相画]框|壁[纸画]|墙[纸面]|贴[纸画]|名片|菜单|杂志|报纸|证件|国?旗|抱枕|手机壳|屏[幕保]|桌面|投影|大屏|图[案片]?|照片`
	atPlace   = `[店馆厅室场院房屋街道滩巷]|公园|学校|天空|[窗门]外|地方|位置|城市|国家|海边|草原|森林|沙漠|夜景|季节|天气|年代|朝代`
	someThing = `商品|产品|包装|道具|东西|物品?|款式?|颜色|面料|材质|布料|花纹|沙发|手机|电[脑视]|键盘|耳机|话筒|麦克风|咖啡|饮料|零食|[蛋糕]{2}|水果|面膜|口红|香水|[面护].?霜|精华液?|洗面奶|牙膏|牛奶|玩具|吉他|` +
		`衣架|床单|窗帘|地[毯板]|天花板|[动宠]物|猫咪|兔|机器人|(?:^|[^掌])门|(?:^|[^小春翠阿])花|[包杯瓶碗盘车船椅凳桌床柜窗墙灯书笔树草猫狗鸟鱼球伞钱卡盒袋箱酒水茶]`
)

var (
	// aThingToo is a name for a thing, or tells of someone's look.
	aThingToo = regexp.MustCompile(`(?:` + photoThing + `|` + sceneThing + `|` + lookWords + `|` + accessory + `|` + faceWord + `|` + saidThing + `|` + toldThing + `|` + hungThing + `|` + atPlace + `|` + someThing + `|^(?:` + bodyThing + `|(?:原?(?:视频|片子?|影片)|画面|镜头)[0-9]*(?:[里中上内]面?)?|[里中上内]面?))子?$`)

	// recast is a swap without the photo's number ("把她换成我"), byPhotoOf the
	// photo or the person in it, byOther another person ("我女儿", "这位老师").
	recast    = regexp.MustCompile(`(?P<who>[^` + clauseEnd + `]{1,24}?)(?:的?(?:整个人|` + faceWord + `))?[也都全部]*(?:替?换|[改变]|更换|替代)(?:[成为作]|到)\p{Zs}*(?P<by>[^` + clauseEnd + `]+?)` + fine)
	byPhotoOf = regexp.MustCompile(photoWord + `|^(?:模特|自己|[我她他](?:自己|本人)?|上传的?(?:人物?|[这那][个位张])?|[这那第][^` + clauseEnd + `]{0,3}[张个位])(?:的?样子)?$`)
	byOther   = regexp.MustCompile(`^[我她他这那第][^了是爱要想把被给跟和与在当做说` + clauseEnd + `]{0,14}$`)
)

// swapsWhom is who and by what in such a swap, nil for any other change.
func swapsWhom(line string) map[string]string {
	m := named(recast, line)
	if by := m["by"]; byPhotoOf.MatchString(by) || byOther.MatchString(by) && isWhom.MatchString(by) {
		return m
	}
	return nil
}

// allThrough is when, and nobody ("从头到尾都换成@图片1的人"); "前面领舞" is one.
var allThrough = regexp.MustCompile(`^(?:从(?:开?头|一?开始|第[一1][秒帧])(?:起|开始)?(?:到(?:尾|底|结尾|结束|最后(?:一[秒帧])?))?|一开始|[前后]` + numeral + `秒|一直|始终|全[程片部]|[前后]+[面边]?|到(?:最后|结尾|底)|每一?[秒帧]钟?|整[个条段]|[都也的])+$`)

// whoever is a name that tells nothing of being a person.
func whoever(words string) string {
	name := bareName(words)
	if n := len([]rune(name)); n < 2 || n > 8 || allThrough.MatchString(name) || strings.Contains(name, "的") || notWhom.MatchString(name) || whichOne.MatchString(name) || aThingToo.MatchString(name) || !tellsWhom(name) {
		return ""
	}
	return name
}
