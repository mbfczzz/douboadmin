package director

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// Made is a call of make_plan.
type Made struct {
	Plan
	NotSpoken []int  `json:"not_spoken"`
	Reply     string `json:"reply"`
}

// Changed is a call of edit_plan.
type Changed struct {
	Edit
	NotSpoken []int  `json:"not_spoken"`
	Reply     string `json:"reply"`
}

// Read has the arguments of a call in v. Without a strict schema a model writes
// "15秒" for 15, one thing where a list of them goes, or a list as a text with
// JSON in it: what the tool's own schema leaves no doubt about is put right,
// for that is no reason to ask again. What is written where no field is, or in
// a shape that nothing can be made of, is told in missed by its name.
func Read(tool, arguments string, v any) (missed []string, err error) {
	got, whole := first(arguments)
	if !whole {
		// Broken in the usual ways (a straight quote or a line break in a
		// value), if it was written to its end.
		fixed := core.LooseJSON(arguments)
		if fixed == nil || !strings.HasSuffix(strings.TrimSpace(arguments), "}") || json.Unmarshal(fixed, &got) != nil || len(bare(string(raw(got)))) < len(bare(arguments))*49/50 {
			return nil, errors.New("参数不是合法的 JSON，按工具的格式重新交一次。字符串里的双引号用中文引号，换行写成 \\n。")
		}
	}
	if call, ok := got.(map[string]any); ok && tool == MakePlan {
		missed = strayed(call)
	} else if ok && tool == EditPlan {
		missed = placed(call)
	}
	for _, t := range (Offer{Series: true}).Tools() {
		if t.Name == tool {
			r := reader{lost: missed}
			got = r.coerced(got, t.Parameters.(object), "")
			missed = r.lost
		}
	}
	err = json.Unmarshal(raw(got), v)
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) {
		return missed, fmt.Errorf("「%s」的格式不对，按工具的定义重新填。", wrong.Field)
	}
	return missed, err
}

// Missed is that for the model: the rest is kept.
func Missed(names []string) []Problem {
	if len(names) == 0 {
		return nil
	}
	return []Problem{hard("「" + strings.Join(names, "」「") + "」没有这个字段或格式不对，写在里面的内容没有用上。按工具的定义把这几处重新填到该放的字段里（要改的字段放进 set，镜头的改动放进 shots），其余的已经收下。")}
}

// first is the JSON that a call begins with, if it is whole and nothing stands
// behind it but signs or the end of some markup.
func first(arguments string) (got any, whole bool) {
	d := json.NewDecoder(strings.NewReader(arguments))
	if d.Decode(&got) != nil {
		return nil, false
	}
	return got, bare(markup.ReplaceAllString(arguments[d.InputOffset():], "")) == ""
}

var markup = regexp.MustCompile(`</?[a-zA-Z_:]+[^<>]*>`)

// ofOriginal are the fields of an original that a model may write beside it.
var ofOriginal = []string{"video", "use", "for", "swaps", "changes", "stays", "mute", "way"}

// strayed has what a new plan says of its original inside that, and tells the
// names that there is no place for.
func strayed(call map[string]any) (unknown []string) {
	original, _ := call["original"].(map[string]any)
	for name, value := range call {
		switch {
		case slices.Contains(ofOriginal, name):
			if original == nil {
				original = map[string]any{}
			}
			if original[name] == nil {
				original[name] = value
			}
			delete(call, name)
		case name != "shots" && name != "not_spoken" && name != "reply" && !slices.Contains(planFields, name):
			unknown = append(unknown, name)
		}
	}
	// What one of them says and no other field does would be lost without a word.
	unknown = slices.DeleteFunc(unknown, func(name string) bool {
		said := texts(call[name])
		delete(call, name)
		all := bare(string(raw(call)))
		return !slices.ContainsFunc(said, func(s string) bool { return len([]rune(bare(s))) > 3 && !strings.Contains(all, bare(s)) })
	})
	if original != nil {
		call["original"] = original
	}
	slices.Sort(unknown)
	return unknown
}

// texts are all texts in a value.
func texts(v any) (out []string) {
	switch v := v.(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, one := range v {
			out = append(out, texts(one)...)
		}
	case map[string]any:
		for _, one := range v {
			out = append(out, texts(one)...)
		}
	}
	return out
}

// placed has what an edit changes where it belongs: fields of the plan in set,
// and shots, which a model puts among those as often as not, beside it. It
// tells the names that there is no place for.
func placed(call map[string]any) (unknown []string) {
	set := map[string]any{}
	for _, given := range listed(call["set"]) { // one thing, or each field by itself
		if fields, ok := given.(map[string]any); ok {
			for name, value := range fields {
				set[name] = value
			}
		}
	}
	shots := listed(call["shots"])
	if list := listed(set["shots"]); len(list) > 0 {
		for i, one := range list { // told from the first on where they have no numbers
			if shot, ok := one.(map[string]any); ok && shot["no"] == nil {
				shot["no"] = float64(i + 1)
			}
		}
		shots = append(shots, list...)
	}
	for _, one := range shots {
		if shot, ok := one.(map[string]any); ok && len(shot) == 2 && shot["no"] != nil {
			if lines, set := shot["lines"]; set && lines == nil { // nothing else is changed: they are to go
				shot["lines"] = []any{}
			}
		}
	}
	_, beside := call["shots"]
	_, among := set["shots"]
	if (beside || among) && len(shots) == 0 { // null, or none
		call["no_shots"] = true
	}
	delete(set, "shots")
	for name, value := range call {
		switch {
		case slices.Contains([]string{"base", "set", "shots", "no_shots", "reply", "not_spoken"}, name):
			continue
		case !slices.Contains(planFields, name):
			unknown = append(unknown, name)
		case set[name] == nil:
			set[name] = value
		}
		delete(call, name)
	}
	if call["set"] = set; shots != nil {
		call["shots"] = shots
	}
	slices.Sort(unknown)
	return unknown
}

// listed is a value as a list, also where it is one thing or JSON in a text.
func listed(v any) []any {
	if text, ok := v.(string); ok {
		v = nil
		_ = json.Unmarshal([]byte(text), &v)
	}
	if list, ok := v.([]any); ok {
		return list
	} else if v == nil {
		return nil
	}
	return []any{v}
}

// others are words that models write for a choice, each with the choices that
// it may stand for.
var others = map[string][]string{
	"delete": {"remove"}, "del": {"remove"}, "删除": {"remove"}, "删掉": {"remove"}, "去掉": {"remove", "none"},
	"insert": {"insert_after"}, "add": {"insert_after"}, "append": {"insert_after"}, "插入": {"insert_after"}, "新增": {"insert_after"}, "加": {"insert_after"},
	"edit": {"change"}, "modify": {"change"}, "update": {"change"}, "replace": {"change"}, "修改": {"change"}, "改": {"change"},
	"ref": {"reference"}, "参考": {"reference", "ref"}, "参考模式": {"ref"}, "复刻": {"recast"}, "复刻模式": {"recast"}, "编辑": {"change", "edit"}, "编辑模式": {"edit"}, "reference": {"ref"}, "omni_ref": {"ref"}, "video_edit": {"edit"}, "object_swap": {"recast"},
	"视频": {"video"}, "图片": {"image"}, "图": {"image"}, "picture": {"image"}, "photo": {"image"},
	"画外": {"画外音"}, "独白": {"内心独白"}, "内心": {"内心独白"}, "os": {"内心独白"}, "心声": {"内心独白"},
	"字幕": {"speech"}, "加字幕": {"speech"}, "subtitle": {"speech"}, "subtitles": {"speech"}, "title": {"only"}, "text": {"only"},
	"无": {"none"}, "无字幕": {"none"}, "不要": {"none"}, "不要字幕": {"none"}, "去掉字幕": {"none"}, "off": {"none"}, "no": {"none"}, "false": {"none"},
	"发型": {"hair"}, "头发": {"hair"}, "衣服": {"outfit"}, "服装": {"outfit"}, "穿着": {"outfit"}, "身形": {"body"}, "身材": {"body"}, "体型": {"body"},
}

// chosen is the choice that a word stands for.
func chosen(word string, of []string) (string, bool) {
	word = strings.ToLower(strings.TrimSpace(word))
	for _, one := range append([]string{word}, others[word]...) {
		if i := slices.IndexFunc(of, func(s string) bool { return strings.EqualFold(s, one) }); i >= 0 {
			return of[i], true
		}
	}
	return "", false
}

var number = regexp.MustCompile(`-?[0-9]+(?:\.[0-9]+)?`)
