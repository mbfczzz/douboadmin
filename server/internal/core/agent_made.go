package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// What a project made is its material too: "用刚才的图做成视频" and "把刚生成的
// 视频里的女主换成图片1" need no upload. MadeUse is what a message takes from
// those works (api.attachMade adds them to it).
type MadeUse struct {
	Picture, Video madeWord
	Nth            int // which of the pictures made at once, 0: not said
}

type madeWord int

const (
	madeLast  madeWord = iota + 1 // "让它动起来": the work just made, if it is one
	madeNamed                     // "刚才生成的图", whatever was said since
	madeSet                       // "换第2张": one of several made at once
)

// Named is what remains of it when the message has a file of that kind.
func (w madeWord) Named() madeWord {
	if w == madeNamed {
		return w
	}
	return 0
}

const (
	madeWhen  = `(?:刚才|刚刚|刚|上一?|之前|前面|最新|已经)`
	madeDone  = `(?:生成|制作|设计|做|画|拍|出)(?:好|完|出来)?`
	madeOne   = `(?:那|这)?一?[张幅组个条段部次]?的?`
	madeStill = `(?:图|照片|海报|封面|定妆照|插画|写真|头像|[张幅]画)`
	madeMove  = `(?:视频|片子|短片|成片|片段)`
	madeWho   = `(?:人物|角色|形象|模特|[男女](?:主角?|孩|生|人)|人)`
)

var (
	madePicture = regexp.MustCompile(madeWhen + madeOne + `[^，,。；！？\n]{0,8}?` + madeStill + `|(?:你` + madeDone + `|(?:生成|制作|设计|做|画|出)(?:好|完|出来))的` + madeOne + `[^，,。；！？\n]{0,6}?` + madeStill)
	madeVideo   = regexp.MustCompile(madeWhen + madeOne + `[^，,。；！？\n]{0,6}?` + madeMove + `|(?:刚才|刚刚|刚|上)(?:` + madeDone + `的)?(?:那|这|一)[条段]|(?:你` + madeDone + `|(?:生成|制作|做|拍|出)(?:好|完|出来))的` + madeOne + `[^，,。；！？\n]{0,4}?` + madeMove)
	// Not one made here: the user's own file, or two things in one breath.
	notPicture = regexp.MustCompile(`上传|发|传|附|选|素材|视频|片子|换|改`)
	notVideo   = regexp.MustCompile(`上传|发|传|附|选|素材|图|照片|海报|封面|换|改|成视频`)
	madeOwn    = regexp.MustCompile(`(?:上传|发|传)(?:来|过|上来)?的|我(?:自己)?拍`)
	madeNot    = regexp.MustCompile(`(?:不要|别|不用|不再|无需|不需要)再?(?:用|参考|沿用|引用|带)`)

	// The picture just made is spoken of, or what is to become of it.
	lastPicture = regexp.MustCompile(`[这那]一?[张幅组]|[这那]个?(?:` + madeStill + `|` + madeWho + `)|` + madeStill + `片?[里中上]|[用以把让拿将给][它她他]|(?:生成|制作|设计|做|画|出)(?:好|完|出来)?的` + madeWho + `|` +
		`动起来|动一动|活起来|图生视频|首帧|(?:做|变|转|改|生)成一?[个条段]?[^，,。；！？\n]{0,6}(?:视频|动态|动画|短片)`)
	lastVideo = regexp.MustCompile(madeMove + `[里中的内]|画面[里中]|[这那]一?[条个段](?:视频|片子)?|成片|[把让给将]它`)
	madeTaken = regexp.MustCompile(`(?:参考|照着?|按照?|[用拿以]|根据)[^，,。；！？\n]{0,6}[这那]一?[张幅]`)
	madeCopy  = regexp.MustCompile(`(?:参考|模仿|照着?|跟着|按照?)[^，,。；！？\n]{0,12}(?:运镜|动作|镜头|节奏|走位|构图)`)

	madeChange = regexp.MustCompile(`(?:换|改|变|调)(?:成|为|到|掉|个|得|亮|暗|暖|冷)|去掉|去除|删掉|擦掉|抹掉|移除|加(?:上|个|几|一|副|点|些)|添加|[写打印]上|戴上|穿上|放大|抠图|高清|[深浅亮暗大小近远多少高低淡浓暖冷红白]一?(?:点|些)`)
	madeAgain  = regexp.MustCompile(`重新?(?:生成|拍|画|做|出|来|写)|再(?:来|生成|画|做|拍|出|写|加)(?:一[张条个版组次]|[几两多])|换一[张条版组]|另外?(?:一[张条个]|做|画|拍|出)|多(?:来|出|做|画)几`)
	madeSame   = regexp.MustCompile(`[这那]个?` + madeWho + `|同一?个?` + madeWho + `|[她他]的`) // 再生成一张这个人物的侧面照
	madeNth    = regexp.MustCompile(`第\s*([一二三四五六七八九1-9１-９])\s*[张幅个]`)
)

// UsesMade reads a message for them.
func UsesMade(q string) (use MadeUse) {
	text, files := filmText(canonicalFiles(q)), appendMaterialNames(nil, canonicalFiles(q), false)
	named := func(kind string) bool {
		return slices.ContainsFunc(files, func(name string) bool { return strings.HasPrefix(name, kind) })
	}
	spoken := func(found, not *regexp.Regexp) bool {
		return slices.ContainsFunc(found.FindAllString(text, -1), func(said string) bool { return !not.MatchString(said) })
	}
	again, change, words := madeAgain.MatchString(text), madeChange.MatchString(text), postTexts.MatchString(text)
	// 旁白换成女声, 第2段换成晚上 change something else, 换个画面 the picture
	// itself; its 标题 is part of it.
	_, other := MovesCover(q)
	picture := change && !other && !postTexts.MatchString(strings.ReplaceAll(text, "标题", "")) && !asksTimed(text) && !containsAny(text, "字幕") && !filmNamed.MatchString(text) && !GoesOn(q, false)
	switch {
	case madeNot.MatchString(text) || withoutPictures(q):
		return use
	case spoken(madePicture, notPicture):
		use.Picture = madeNamed
	case named("图片") || madeOwn.MatchString(text):
	case madeTaken.MatchString(text) || again && madeSame.MatchString(text) || !again && (lastPicture.MatchString(text) || picture):
		use.Picture = madeLast
	}
	if g := madeNth.FindStringSubmatch(text); g != nil {
		use.Nth = max(materialNumber(g[1], ""), materialNumber("", g[1]))
		if use.Picture == 0 && !again && !words && !named("图片") && !madeOwn.MatchString(text) && !strings.HasSuffix(g[0], "个") {
			use.Picture = madeSet
		}
	}
	// A scene change can need both actors of the finished video even when
	// the original plan had a portrait for just one of them.
	if KeepsPair(q) && !named("视频") && !madeOwn.MatchString(text) && !PostOnly(q) &&
		!containsAny(text, "不参考视频", "不用视频", "不用原片", "仅用图片", "只用图片") {
		use.Picture, use.Video = use.Picture.Named(), madeLast
		if spoken(madeVideo, notVideo) {
			use.Video = madeNamed
		}
		return use
	}
	swap := AgentRemakeEdit(q, true)
	if named("视频") || again || words || !swap && !change && !madeCopy.MatchString(text) || PostOnly(q) || GoesOn(q, false) || AgentTextOnly(q) {
		return use
	}
	if spoken(madeVideo, notVideo) {
		use.Video = madeNamed
	} else if swap || lastVideo.MatchString(text) {
		use.Video = madeLast
	}
	return use
}

// Of is the works a message takes, among the project's jobs (the newest
// first): their assets, "" for none, and how many pictures were made at
// once. kinds: what each of the project's materials is.
func (u MadeUse) Of(jobs []Job, kinds map[string]string) (picture, video string, set int) {
	made, drama := map[string]bool{}, false
	for _, j := range jobs {
		drama = drama || j.Input.Part > 0 || planWork(j).Part > 0
		if IsWork(j.Input.Kind) {
			for _, id := range resultAssets(j) {
				made[id] = true
			}
		}
	}
	sent := func(ids []string, kind string) bool {
		return slices.ContainsFunc(ids, func(id string) bool { return kinds[id] == kind && !made[id] })
	}
	// newest is the last finished work of a kind; for madeLast only one that
	// nothing was made, planned or sent after.
	newest := func(w madeWord, kind string) []string {
		for _, j := range jobs {
			is := j.Input.Kind
			if j.Input.Reworked() {
				is = "video"
			}
			switch {
			case w == 0 || j.Deleted || j.Blocked || j.Status == "failed":
			case is == kind && j.Status == "succeeded":
				return resultAssets(j)
			case w == madeLast && (IsWork(is) || planWork(j).JobID != ""), w != madeNamed && sent(j.Input.Assets, kind):
				return nil
			}
		}
		return nil
	}
	all := newest(u.Picture, "image")
	if u.Nth > 0 && (u.Picture == madeLast || u.Picture == madeSet) { // 换第2张, whatever was planned with the first
		if several := newest(madeSet, "image"); len(several) >= max(u.Nth, 2) {
			all = several
		} else if u.Picture == madeSet {
			all = nil
		}
	}
	if set = len(all); set > 0 {
		picture = all[min(max(u.Nth, 1), set)-1]
	}
	if drama || u.Video == madeLast && sent(slices.Collect(maps.Keys(kinds)), "video") {
		return picture, "", set // a part of a drama is planned again; else the user's own is meant
	}
	if all := newest(u.Video, "video"); len(all) > 0 {
		video = all[0]
	}
	return picture, video, set
}

// resultAssets are the stored files of a finished work.
func resultAssets(j Job) (ids []string) {
	refs, _ := ResultRefs(j.Result)
	for _, ref := range refs {
		if id, ok := strings.CutPrefix(ref, "asset:"); ok {
			ids = append(ids, id)
		}
	}
	return ids
}
