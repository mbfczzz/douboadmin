package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

const cameraSpeed = `(?:微微|稍稍|轻轻|轻微|略微|逐渐|缓缓|缓慢|慢慢|平稳|平滑|匀速|小幅|快速|迅速|轻|慢|缓|快)*`
const cameraLead = `(^|[。；：:，,、\n])(?:镜头|相机|摄影机|机位)`
const cameraSide = `(?:(?:向|朝|往)[左右前后上下]|从左到右|从右到左)?`

var (
	// Only match camera instructions. Someone pushing a door or moving
	// a cup closer is an action, even if the camera is locked.
	cameraTo     = regexp.MustCompile(cameraLead + `(?:(?:从|由)[^。；：:，,、\n@＠不把将]{1,12}?)?` + cameraSpeed + cameraSide + cameraSpeed + `(?:跟到|跟随到|跟至|推近至|推近到|推进到|推进至|推到|推至|推向|移向|移至|移到|摇向|摇到)(?:了)?`)
	cameraNear   = regexp.MustCompile(cameraLead + cameraSpeed + `推近((?:[他她]的?|人物|女主|男主|女孩|男孩|双眼|眼睛|脸部|手部|指尖|书页|产品|商品|瓶身|包装|杯沿))`)
	cameraAlone  = regexp.MustCompile(cameraLead + cameraSpeed + cameraSide + cameraSpeed + `(?:推近|推进|后拉|拉远|缓推|前移|平移|横移|环绕|跟拍|摇摄|移动|变焦|靠近)(?:一点|一些|一小段)?([。；，,、\n]|$)`)
	cameraFrame  = regexp.MustCompile(cameraLead + `(?:从|由)(?:平视|正面|侧面)?(?:大?特写|[中远近全]景|中近景)` + cameraSpeed + `(?:推进?|推近|拉远|后拉)(?:至|到|成)(?:大?特写|中近景|[中远近全]景)`)
	cameraOrbit  = regexp.MustCompile(cameraLead + cameraSpeed + `(?:环绕|绕着?)(?:女主|男主|女孩|男孩|模特|人物|主体|她|他|产品|商品|瓶身)(?:转|移动)?(?:半|一|小半|大半)(?:圈|周)(?:[，,](?:逐渐|慢慢|缓缓)?(?:靠近|拉远|推近))?`)
	lookAt       = regexp.MustCompile(`(^|[。；：:，,、\n])镜头跟到`)
	lensChange   = regexp.MustCompile(`^(?:从)?(大?特写|中近景|[中远近全]景)起[，,]` + cameraSpeed + `(?:推进?|推近|拉远|后拉)(?:至|到|成)(双眼|手部|指尖|人物|产品|商品|瓶身|包装|杯沿)?(?:大?特写|中近景|[中远近全]景)([。；，,]|$)`)
	holdThenMove = regexp.MustCompile(`先.{0,9}固定|固定.{0,8}(?:再|随后|然后|之后|接着|转为|改为|起幅|起步)|(?:取消|不要|不用|别)固定`)
)

func sceneLocked(text string) bool {
	if heads := shotStarts(text); len(heads) > 0 {
		lead := text[:heads[0][0]]
		if !holdThenMove.MatchString(lead) && (fixedView(lead) || stillView.MatchString(lead)) {
			return true
		}
		text = theRow(text, ruledRow)
	}
	return !holdThenMove.MatchString(text) && fixedView(text)
}

// A stationary framing can still follow a gesture with focus. Do not
// edit speech, signs, role labels or timing. Also protect a move that the
// user specified after a stationary opening.
func stationaryShot(text string, forced bool) string {
	if !forced && (!hasTravel(text) || !stillView.MatchString(text) || holdThenMove.MatchString(text)) {
		return text
	}
	return outsideQuotes(text, func(s string) string {
		if !forced {
			return lookAt.ReplaceAllString(s, "${1}焦点跟到")
		}
		s = cameraFrame.ReplaceAllString(s, "${1}镜头保持固定")
		s = cameraOrbit.ReplaceAllString(s, "${1}机位固定")
		s = cameraTo.ReplaceAllString(s, "${1}焦点落在")
		s = cameraNear.ReplaceAllString(s, "${1}焦点落在${2}")
		return cameraAlone.ReplaceAllString(s, "${1}机位固定${2}")
	})
}

func (d photography) steadyPrompt(p facePlan, fields map[string]json.RawMessage) (string, bool) {
	text := p.Prompt
	if !d.fixed && (hasTravel(d.brief) || !strings.Contains(text, "镜头跟到")) {
		return text, false
	}
	heads := shotStarts(text)
	if len(heads) == 0 {
		heads = [][2]int{{0, 0}}
	}
	var edits []edit
	for i, h := range heads {
		end := len(text)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		if v := stationaryShot(text[h[1]:end], d.fixed); v != text[h[1]:end] {
			edits = append(edits, edit{h[1], end, v})
		}
	}
	next := withEdits(text, edits)
	if d.fixed {
		next = withRow(next, "【运镜】", func(row string) string {
			body := strings.TrimPrefix(row, "【运镜】")
			v := stationaryShot(body, true)
			if h := lensChange.FindStringSubmatchIndex(v); h != nil {
				v = "固定" + sub(v, h, 1) + focusText(sub(v, h, 2)) + v[h[6]:]
			}
			return "【运镜】" + v
		})
	}
	if next != text && (len([]rune(next)) > len([]rune(text)) || wordsIn(next) != wordsIn(text)) {
		return text, false
	}
	// The preview can describe a conflicting move even when the full
	// prompt is already correct. Keep line, time and unknown fields intact.
	var rows []map[string]json.RawMessage
	preview := false
	if json.Unmarshal(fields["shots"], &rows) == nil && len(rows) == len(p.Shots) {
		for i, row := range p.Shots {
			if next := stationaryShot(row.Scene, d.fixed); next != row.Scene && wordsIn(next) == wordsIn(row.Scene) {
				rows[i]["scene"] = Data(next)
				preview = true
			}
		}
	}
	if preview {
		fields["shots"] = Data(rows)
	}
	return next, preview
}

func focusText(target string) string {
	if target == "" {
		return ""
	}
	return "，焦点落在" + target
}
