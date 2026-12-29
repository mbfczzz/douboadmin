package vision

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// WhoIs says which of these people is framed in each of some cuttings from one
// video, numbered from 1 and put together in a single picture: their places in
// the list from 1, 0 for none of them. places says where in the video's picture
// each cutting is from; only: they are all of the only face that was found in it.
func (c *Client) WhoIs(ctx context.Context, sheetURL string, people, places []string, only bool) ([]int, error) {
	count, form, sole := len(places), `{"faces":[0,1]}`, ""
	if count == 1 {
		form = `{"faces":[1]}`
	}
	if only {
		sole = "全片只找到这一个人的脸：除非性别、年龄、衣着或位置明显对不上，否则就是要找的人物。"
	}
	text, err := c.Picture(ctx, sheetURL, fmt.Sprintf(`这张图由同一段视频里的 %d 张截图拼成，每张左上角有编号，黄框框住一张脸。
要找的人物：%s。
每张截图里的人在原画面的位置：%s。
逐张判断黄框里的人是要找的哪一个，依据性别、年龄、发型和衣服。称呼说的是位置或远近时（左边的人、后面那位），先在最早的多人镜头里按原画面的位置认出是谁，脸越宽离镜头越近，再按长相和衣服认出其他截图里的同一个人。称呼笼统或看不出是谁时（女主、男主、主角、只有名字），指出镜最多、最突出的那位。%s黄框里不是其中任何一个，或者没有框住人脸，就填 0；框外的人不算。
只输出一个 JSON 对象，不要其他文字：%s，按编号顺序，一共 %d 个数。`,
		count, numbered("", people), numbered("截图", places), sole, form, count), 400)
	if err != nil {
		return nil, err
	}
	var said struct{ Faces []json.Number }
	if data := core.LooseJSON(text); data == nil || json.Unmarshal(data, &said) != nil || len(said.Faces) != count {
		return nil, errors.New("看不出截图里是谁：" + clip(text, 120))
	}
	who := make([]int, count)
	for i, n := range said.Faces {
		if v, err := n.Float64(); err == nil && v == math.Trunc(v) && v > 0 && int(v) <= len(people) {
			who[i] = int(v)
		}
	}
	return who, nil
}

// numbered is a list in one line: 1=女主；2=男主.
func numbered(what string, list []string) string {
	out := make([]string, len(list))
	for i, one := range list {
		out[i] = what + strconv.Itoa(i+1) + "=" + one
	}
	return strings.Join(out, "；")
}
