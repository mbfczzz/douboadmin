package director

import (
	"maps"

	"doubo/server/internal/llm"
)

// The tools the model works with. What a field is for is said here, beside the
// field, and not in the system prompt.
const (
	MakePlan = "make_plan"
	EditPlan = "edit_plan"
	HandOver = "hand_over"
)

type object = map[string]any

func text(about string) object { return object{"type": "string", "description": about} }
func whole(about string) object {
	return object{"type": "integer", "description": about}
}
func choice(about string, of ...string) object {
	return object{"type": "string", "enum": of, "description": about}
}
func list(about string, of object) object {
	return object{"type": "array", "description": about, "items": of}
}
func fields(required []string, of object) object {
	return object{"type": "object", "properties": of, "required": required}
}

func lineField(about string) object {
	return list(about, fields([]string{"who", "text"}, object{
		"who":     text("谁说的，用 cast 里的称呼，不写「我」；旁白写「旁白」，几个人一起说写「两人一起」或「众人」"),
		"text":    text("说的原话，逐字，不带引号、说话人和动作说明"),
		"voice":   choice("不填就是在画面里张嘴说", "旁白", "画外音", "内心独白"),
		"how":     text("这一句怎么说：方言、快慢、轻重、情绪。只写在这里，每句写各自的，别处不再写；没有就不填"),
		"caption": text("字幕跟说的话不一样时才填，如英文配音配中文字幕，写那句中文"),
	}))
}

const shotLines = "这一镜里说出来的话，按先后；没人说话就留空数组"

var castField = list("片中每个重要的人、动物、商品、场景各一项。有图的写清用哪张图，没图的写清长相", fields([]string{"name"}, object{
	"name":  text("称呼，全片统一，如「女主」「老板」「橘猫」「保温杯」"),
	"files": list("素材编号，如 [\"图片2\"]；同一个人的多张照片都列上；音频也可以放这里", object{"type": "string"}),
	"use":   text("这些素材用来做什么，如「长相、发型和服装以图为准」「瓶身外观以图为准」「作为口播原声」"),
	"look":  text("图里没有而需要补充的样子；没有图时写清年龄、发型、穿着。旁白只写是谁的声音，如「中年男声」，快慢轻重写在每句的 how"),
}))

func described(of object, about string) object {
	of = maps.Clone(of)
	of["description"] = about
	return of
}

var originalField = fields([]string{"video", "use"}, object{
	"video": text("哪段视频，如「视频1」"),
	"use": choice("change：在这段视频上换人、换东西、改局部，其余照原片（同时还要改时长或横竖屏，也是它；只改这些的用 hand_over）；这时只填 original（全片要守的要求还可以写 rules），不填 cast、scene、style、light、color、camera、sound 和 shots。"+
		"reference：参考它的风格、场景或节奏，重新拍一条", "change", "reference"),
	"for": text("use=reference 时：只参考它的什么，如「雨夜街道的场景和冷色调」"),
	"swaps": list("use=change 时：把原片里的谁换成哪张图片里的人", fields([]string{"who", "to"}, object{
		"who":   text("原片里的人，不超过 12 字，用看得见的特征称呼，如「长发女主播」「穿格子衬衫的男士」"),
		"to":    text("图片编号，如「图片1」。一个人只能用一张：他发了几张，就选正脸最清楚的。要换成的人只在项目的另一段视频里，不用请他另外发照片：写那段视频和他正脸最清楚的时刻，如「视频1第3秒」，系统会截下来当人物图"),
		"keep":  list("用户明确要保留原片人物的哪些：hair 发型、outfit 衣服、body 身形；没说就不填", object{"type": "string", "enum": []string{"hair", "outfit", "body"}}),
		"wears": text("用户另外指定他穿什么才填，写衣服本身，如「红色唐装」「@图片3那件蓝色风衣」；没说就不填，穿照片里的"),
	})),
	"changes": list("use=change 时：除了换人和被换的人穿什么，用户还明确要改的每一处，写成改完的样子，一处一条，如「背景换成海边日落」。只写画面里看得见的。没有就不填", object{"type": "string"}),
	"stays":   list("use=change 时：用户特意说了要保持不变的，写成名词，如「背景」「女生的脸和发型」「字幕」。没提到的本来就不变，不用写", object{"type": "string"}),
	"lines": lineField("use=change 时：用户要求换掉原片说的话，或换成别人的声音来说，才填；没要求就不填，原声会整个保留。填了，原片的声音（连背景音乐）会整段去掉，由模型照这里重新配音，" +
		"所以要把全片说的话逐句写全：用户给的照原话，没给的照看到的内容里听到的原话；不知道原话就先问用户要"),
	"mute":  object{"type": "boolean", "description": "use=change 时：用户要求去掉原片的声音才填 true"},
	"sound": text("use=change 时：用户对原片的声音还有别的要求才填，如「不要背景音乐」「换成男声」。写在这里，不写进 changes；没有就不填"),
	"way":   choice("只在用户点名要用哪种模式，或对上一次那种模式生成的结果不满意、要换一种再试时填：recast 复刻模式，ref 参考模式，edit 编辑模式", "recast", "ref", "edit"),
})

var seriesField = fields([]string{"parts"}, object{
	"title": text("全剧的名字"),
	"total": whole("用户说了全部加起来多少秒才填；各段 seconds 相加必须等于它"),
	"parts": list("每条视频一项，按先后，第一项就是这次的方案", fields([]string{"seconds", "story"}, object{
		"title":   text("这一段的名字"),
		"seconds": whole("这一条视频几秒。用户说的是每条多长还是总共多长，要分清"),
		"story":   text("这一段发生什么；用户给这一段写了台词的，把原话连说话人一起写进来"),
	})),
})

// planProperties are the fields of a plan but its shots.
func planProperties() object {
	return object{
		"asks":          list("动笔前先列：用户到现在为止提过、现在还有效的每一条要求，照他的话短写。旧的被新的推翻了就去掉", object{"type": "string"}),
		"kind":          choice("video 视频，image 单张图片", "video", "image"),
		"title":         text("不超过 16 字"),
		"duration":      whole("视频总秒数。用户说了就照用户的；没说，新拍的按内容定：没台词一般 15；有台词按每秒 4 个字算够，再给动作和停顿留时间，别让人赶着念。在原片上改不填"),
		"fixed_total":   object{"type": "boolean", "description": "用户自己说了总共几秒（“15秒左右”也算）就填 true：以后加镜头、改台词，总时长都不变，由系统重新分给各镜。是你定的就不填"},
		"fixed_times":   object{"type": "boolean", "description": "只有用户自己说了从几秒到几秒才填 true，各镜 seconds 严格照他的。他没说就不填，系统会按台词长短分配"},
		"ratio":         text("9:16、16:9、1:1、3:4 或 4:3；用户没说用 9:16，说了要在大屏幕、电视、投影或电脑上放的用 16:9。在原片上改（use=change）时跟原片一样，不填；他要改成横屏或竖屏才写"),
		"resolution":    text("视频 480p、720p、1080p，没说用 720p；图片 1K、2K、4K，没说用 2K"),
		"original":      originalField,
		"cast":          castField,
		"rules":         list("用户提过的、全片都要守的要求和禁止项，一条一句，照他的意思写；再加上保证前后一致必需的（同一个人的衣服不变）。他没提过的禁止项不要自己加。字幕和文字写在 captions，不写在这里", object{"type": "string"}),
		"captions":      choice("画面上后加的字。都没提就不填，不要替他决定。none：用户自己说了不要字幕、不要文字，或要去掉原片的字幕。only：他要画面上打出某几个字（标题、祝福语、活动），把那几个字原样写进对应镜头的 picture。speech：他要给说的话配字幕。原片的字幕要留着就不填", "none", "only", "speech"),
		"captions_look": text("用户对字幕、标题这些后加的字的样子有要求才填：大小、颜色、字体、位置，如「大字，黄色，放在画面上方」"),
		"scene":         text("地点、时间、环境里看得见的东西"),
		"style":         text("画面质感，如「手机原相机实拍，自然肤质」；用户指定的风格原样写进来。横竖屏只写在 ratio"),
		"light":         text("主光是什么、从哪边来、软硬冷暖，擦过哪里，影子落在哪，什么时候变。只写光和空间，不点名照着谁"),
		"color":         text("主色、辅色、点缀色各在什么东西上；肤色和商品本色不偏"),
		"camera":        text("全片运镜的手法和节奏，一两句，如「手持跟拍为主，人动镜头才动，推近都慢而稳，说话时停住」。不写拍到谁、拍到什么、从哪开始到哪结束：那些写在各镜自己的 camera 里，改了镜头才不会对不上"),
		"sound":         text("全片的环境声、音效和音乐，不写人怎么说话、怎么笑；只在某一镜出现的声音写进那一镜的 picture；用到音频素材写「@音频1」，是说话或唱歌的录音，还要在开始放它的那一镜的 picture 里写上「@音频1」。没有要求时可写与动作对应的现场声"),
		"series":        described(seriesField, "只在用户要把一个故事分成几条视频、一段一段拍时填。shots 和 duration 只写第一段。用户要一条完整视频，或只是一条视频里有几个段落，都不填"),
		"picture":       text("kind=image 时：完整的画面描述，主体、姿态、构图、景别、环境；图上要有字就原样写出来，只写用户给的字，不另加店名和标语；他说了写哪几个字，就只有那几个字，上一版的其他字也去掉。video 不填"),
	}
}

// Offer is what the app can take: a series. Else the tools are the same in
// every turn, for they stand at the beginning of what the provider has in its
// cache.
type Offer struct{ Series bool }

// Tools are what the model may call.
func (o Offer) Tools() []llm.Tool {
	made, set := planProperties(), planProperties()
	if !o.Series {
		delete(made, "series")
		delete(set, "series")
	}
	made["shots"] = list("新拍的视频按先后写每个镜头，最多 12 个；use=change 和图片不填", fields([]string{"seconds", "picture", "camera", "lines"}, object{
		"seconds": object{"type": "number", "description": "这一镜几秒，加起来等于 duration"},
		"picture": text("画面：景别和机位，谁在哪，做什么动作、怎么起怎么落，结果是什么。写看得见的，不写台词；画面里要出现的字（海报、招牌、贴纸）原样写出来，只写用户给的字"),
		"camera":  text("镜头怎么动，只写一种：跟着哪个动作、多快、停在哪。动就直接写怎么动（如「缓慢推近，停在她的眼睛」），前面不写「固定机位」；不动才只写「固定机位」；景别变化写在这里就不要在 picture 里再写一遍"),
		"lines":   lineField(shotLines),
	}))
	made["not_spoken"] = list("用户这条消息每行前面有行号时：把不用说出来的行（对你的要求、画面和动作说明、备注）的行号都列在这里；剩下的每一行都要在某个镜头的 lines 里说出来。没有行号就填空数组", object{"type": "integer"})
	made["reply"] = text("最后写：对用户说的一两句话，说到的每一处都要是方案里真写了的，不说每镜几秒（系统会再分配）。用户这次还问了问题，或还要了标题、话题、文案，就在这里一并答全（给他复制的文字单独放一个代码块）。不写「接下来」的选项")
	needs := []string{"asks", "kind", "title", "not_spoken", "reply"}
	tools := []llm.Tool{{Name: MakePlan, Description: "交一份完整的新方案。用在：第一次出方案；用户给了新剧本或新想法；改动大到要重写。",
		Parameters: fields(needs, made)}}
	tools = append(tools, llm.Tool{Name: EditPlan, Description: "在已有方案上改，也用来补正这一轮刚交的方案。只交要改的部分，没写的系统一字不动地保留。例：改时长只写 {\"set\":{\"duration\":30}}；" +
		"改第 2 镜台词只写 {\"shots\":[{\"no\":2,\"lines\":[…该镜改后的全部台词]}]}；回到方案 3 并改成 15 秒写 {\"base\":3,\"set\":{\"duration\":15}}。改了人物、场景、风格，或新加了要求（不笑、不说话、镜头别动）时，逐个核对没动的镜头和 camera、light、color 等字段，有跟它冲突的词就一起改。",
		Parameters: fields([]string{"reply"}, object{
			"base": whole("在哪一版上改，填方案编号；不填就是当前方案"),
			"set":  object{"type": "object", "description": "要整项替换的字段。列表类字段（asks、cast、rules）和 original 写改后的完整内容，不变的部分也要写上", "properties": set},
			"shots": list("要改、要加、要删的镜头", fields([]string{"no"}, object{
				"no":      whole("第几镜，按当前方案的编号"),
				"do":      choice("change 改这一镜（默认），insert_after 在它后面加一镜（no=0 加在最前），remove 删掉", "change", "insert_after", "remove"),
				"seconds": object{"type": "number", "description": "只在要改这一镜的秒数时填。总时长跟着变；用户定过总时长的不变，别的镜头匀出时间来——他要的是整条跟着变长变短，就同时在 set 里写新的 duration"},
				"hold":    object{"type": "boolean", "description": "用户点名要这一镜多停一会儿、拍久一点时填 true，seconds 写得比上一版长；时间不够时从别的镜头匀，不从这一镜减"},
				"picture": text("改后的完整画面"),
				"camera":  text("改后的运镜"),
				"lines":   lineField(shotLines),
			})),
			"not_spoken": list("用户这条消息里给了几句新台词时填：不用说出来的行的行号（对你的要求、画面说明、备注）", object{"type": "integer"}),
			"reply":      text("最后写：改了什么，一两句话，说到的每一处都要是方案里真改了的，不说每镜几秒（系统会再分配）。用户这次还问了问题，或还要了标题、话题、文案，就在这里一并答全（给他复制的文字单独放一个代码块）。不写「接下来」的选项"),
		})})
	return append(tools, llm.Tool{Name: HandOver, Description: "这一轮交给专门的流程，不用重新生成：next_part，接着已经拍好的视频往下拍：连续剧的第 2 段或后面的段，用户说「接着拍」，或把一段视频往后、往前延长几秒；" +
		"finished_video，加工项目里已有的视频（做好的成片、用户上传的都算），画面里的人和东西不改：加字幕、去字幕、打标题、配音、配乐、去原声、去杂音、剪短、变速、拼接、改画幅、调色、截图、用它的画面做封面；接着改之前给的后期方案也是（配音不会改嘴型；它不会用图片做片头片尾，也不会生成新画面：要接一段新的，先用 make_plan 把那几秒做成一条短视频，告诉用户做好后说一声「拼在后面」）；" +
		"recast，用户点名要复刻模式里的「动作迁移」或「创意改写」。",
		Parameters: fields([]string{"to"}, object{"to": choice("交给谁", "next_part", "finished_video", "recast")})})
}
