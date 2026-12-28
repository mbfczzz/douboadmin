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

// WhoIs says which of these people is framed in each of count cuttings from one
// video, numbered from 1 and put together in a single picture: their places in the
// list from 1, 0 for none of them.
func (c *Client) WhoIs(ctx context.Context, sheetURL string, people []string, count int) ([]int, error) {
	names := make([]string, len(people))
	for i, name := range people {
		names[i] = strconv.Itoa(i+1) + "=" + name
	}
	text, err := c.Picture(ctx, sheetURL, fmt.Sprintf(`这张图由同一段视频里的 %d 张截图拼成，每张左上角有编号，黄框框住一张脸。视频里有这些人物：%s。逐张判断黄框里的人是上面哪一个：依据性别、年龄、发型和衣服；称呼比较笼统或看不出是谁时（女主、男主、主角、只有名字），指出镜最多、最突出的那位。黄框里不是其中任何一个，或者没有框住人脸，就填 0；框外的人不算。只输出一个 JSON 对象，不要其他文字：{"faces":[0,1]}，按编号顺序，一共 %d 个数。`,
		count, strings.Join(names, "；"), count), 400)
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
