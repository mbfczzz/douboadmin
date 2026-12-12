package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"strings"
)

// 按文案配画面: the scorer also picks a shot for each sentence of the script.
const arrangeSystem = `
先把每句话的主体、动作、状态与素材逐项对应。讲操作时用发生操作的镜头，讲结果时给结果，前后对照顺序不可颠倒。相邻句优先保持人物、环境和动作方向连续。缺少精确匹配时选不误导的相关环境或细节，不用相反画面凑数。
另外，下面给出文案分句。请为每一句挑一个画面最贴合这句话内容的镜头（可以重复使用，但尽量让相邻两句用不同的镜头、整体用到不同的视频），在同一个 JSON 对象里加上 "lines"，按句子顺序给出：{"videos":[...],"lines":[{"video":1,"shot":2},{"video":2,"shot":1}]}。video 是素材编号（图片也算），shot 是镜头编号（图片填 1），都从 1 开始，句数必须与文案分句一致。`

// arrangeLines: the sentences to show over their shots, none unless 按文案配画面.
func arrangeLines(j core.Job) []string {
	if !j.Input.Mix.Arrange || strings.TrimSpace(j.Input.Prompt) == "" {
		return nil
	}
	return mixplan.Sentences(j.Input.Prompt)
}

// picksOf reads the lines of the scorer's reply strictly: one shot per
// sentence, each of a video whose shots were scored; else none (the cut is
// made as usual).
func picksOf(reply string, order []int, scored map[int][]mixplan.Shot, n int) []mixplan.Pick {
	from, to := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	var parsed struct {
		Lines []struct{ Video, Shot int } `json:"lines"`
	}
	if n == 0 || from < 0 || to <= from || json.Unmarshal([]byte(reply[from:to+1]), &parsed) != nil || len(parsed.Lines) != n {
		return nil
	}
	out := []mixplan.Pick{}
	for _, l := range parsed.Lines {
		if l.Video < 1 || l.Video > len(order) || l.Shot < 1 || l.Shot > len(scored[order[l.Video-1]]) {
			return nil
		}
		out = append(out, mixplan.Pick{Clip: order[l.Video-1], Shot: l.Shot - 1})
	}
	return out
}
