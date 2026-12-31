package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// usualResolution is what a film is made in, and dearer is what costs more.
const usualResolution = "720p"

var (
	dearer = regexp.MustCompile(`(?i)^(?:1080p|2k|4k)$`)
	// sharpAsked: how sharp the picture is to be, not how clearly one speaks.
	sharpAsked = regexp.MustCompile(`(?i)1080|[248]k(?:[^a-z]|$)|高清|超清|蓝光|清晰度|分辨率|画质|(?:画面|视频|图像|成片|照片|人物|更|最|再)[^` + clauseEnd + `]{0,4}清[晰楚]|清[晰楚](?:一?[点些]|的?画面|的?视频)`)
)

var (
	sentenceOrRow = regexp.MustCompile(`[^。！？!?；;\n]+`)
	// offersOther is no word on what the plan has: another way, or what a model or the original can.
	offersOther = regexp.MustCompile(`可以|如果|要是|想|需要|不够|选|[改换升][成到为用]*\s*[0-9]|最[长多高大]|上限|超[过出]|限制|支持|模型|原片|原视频|视频\s*[0-9]|参考`)
	// tellsPlan is where a reply speaks of the plan's own settings.
	tellsPlan = regexp.MustCompile(`时长|成片|全片|规格|按|做[成到]?|[缩压减剪][到成短]|控制在|生成|这[版条次]|[0-9]\s*[:：]\s*[0-9]|[横竖][屏版]|[0-9]\s*秒[^。；;]{0,4}[、，,/]|一气呵成`)
)

// UsualResolution has the plan of a film in 720p where the model wrote a dearer
// one that neither the user asked for nor the last film had.
func (m AgentMemory) UsualResolution(text, reply string) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(at) == 0 || sharpAsked.MatchString(text+"\n"+m.Brief+"\n"+m.Heard()) {
		return reply
	}
	b, fields := at[len(at)-1], map[string]json.RawMessage{}
	w := planWork(Job{ID: "plan", Result: reply})
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &fields) != nil || w.Kind != "video" || !dearer.MatchString(w.Resolution) ||
		w.Resolution == m.Settings.Resolution || w.Resolution == m.Active().Resolution || w.Resolution == m.Confirmed.Resolution {
		return reply
	}
	fields["resolution"] = Data(usualResolution)
	inWords := func(text string) string {
		return saidAsMade(text, func(one string) string {
			return strings.NewReplacer(w.Resolution, usualResolution, strings.ToUpper(w.Resolution), usualResolution).Replace(one)
		})
	}
	return inWords(reply[:b[4]]) + string(Data(fields)) + inWords(reply[b[5]:])
}

// saidAsMade is what a reply says beside a plan that was put right, sentence by sentence:
// "按 9:16、1080p 生成", not "想更清楚可以改成 1080p".
func saidAsMade(text string, right func(string) string) string {
	return sentenceOrRow.ReplaceAllStringFunc(text, func(one string) string {
		if offersOther.MatchString(one) || !tellsPlan.MatchString(one) {
			return one
		}
		return right(one)
	})
}
