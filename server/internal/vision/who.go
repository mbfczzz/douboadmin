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
// each cutting is from; only: they are all of the only face that was found in it;
// sure: these people do show in it, and all that matter are on this sheet.
func (c *Client) WhoIs(ctx context.Context, sheetURL string, people, places []string, only, sure bool) ([]int, error) {
	count, form, sole := len(places), `{"faces":[0,1]}`, ""
	if count == 1 {
		form = `{"faces":[1]}`
	}
	if only {
		sole = "全片只找到这一个人的脸：除非性别、年龄、衣着或位置明显对不上，否则就是要找的人物。"
	} else if sure {
		sole = "要找的人物都在这段视频里露过脸：先找最像的，没有一张对得上才不选。"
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
		if v := number(n); v == math.Trunc(v) && v > 0 && int(v) <= len(people) {
			who[i] = int(v)
		}
	}
	return who, nil
}

// Spot is a face in one of several pictures: the how-manieth of them, whose it is,
// and where its middle is, in shares of the picture's width and height.
type Spot struct {
	Picture, Who int
	X, Y         float64
}

// Uncovered looks over a video whose pictures are to hide these people's faces.
// They are put together in one picture: first each person as they were, in the
// order of the list, then so many moments of the video. It says where one of
// them can still be told by the face.
func (c *Client) Uncovered(ctx context.Context, sheetURL string, people []string, moments int) ([]Spot, error) {
	first, last := len(people)+1, len(people)+moments
	text, err := c.Picture(ctx, sheetURL, fmt.Sprintf(`这张图由同一段视频里的画面拼成，每格左上角有编号。
第 1 到第 %d 格是原片里的人物本人，用来对照：%s。
第 %d 到第 %d 格是这段视频按先后截的画面，上面这些人的脸应该都已经打码：眉毛和鼻子糊掉，眼睛和嘴只剩模糊的影子。
逐格检查第 %d 到第 %d 格：有没有哪一格里，上面某个人的脸（侧脸也算）没有打码，眉眼和鼻子仍然清楚、认得出就是对照格里的长相？
这些都不算：别的人脸清楚（他们不该打码）；眉毛和鼻子已经糊了，哪怕还看得出眼睛和嘴的大概；只凭头发和衣服认得出；背对镜头、被挡住，或者小得看不出五官。
只输出一个 JSON 对象，不要其他文字：{"clear":[{"n":5,"who":1,"x":0.5,"y":0.3}]}。n 是格号，who 是对照格的编号，x、y 是这张脸的中心在那一格里从左到右、从上到下的位置（0 到 1）。都没有就输出 {"clear":[]}。`,
		len(people), numbered("", people), first, last, first, last), 600)
	if err != nil {
		return nil, err
	}
	var said struct {
		Clear []struct{ N, Who, X, Y json.Number }
	}
	if data := core.LooseJSON(text); data == nil || json.Unmarshal(data, &said) != nil {
		return nil, errors.New("看不出哪些画面没遮住：" + clip(text, 120))
	}
	var spots []Spot
	for _, one := range said.Clear {
		n, who, x, y := number(one.N), number(one.Who), number(one.X), number(one.Y)
		if n >= float64(first) && n <= float64(last) && who >= 1 && who <= float64(len(people)) && x >= 0 && x <= 1 && y >= 0 && y <= 1 {
			spots = append(spots, Spot{int(n) - first, int(who), x, y})
		}
	}
	return spots, nil
}

// Captioned says whether there are captions put on a video between two heights, in
// hundredths from the top, of so many of its pictures put together in one.
func (c *Client) Captioned(ctx context.Context, sheetURL string, moments, top, foot int) (bool, error) {
	text, err := c.Picture(ctx, sheetURL, fmt.Sprintf(`这张图由同一段视频里的 %d 张截图拼成，每格左上角有编号。
看每格从上往下 %d%% 到 %d%% 的位置：那里有没有后期加在画面上的字幕，也就是跟着说话或歌声出现的台词、歌词、解说文字？
这些都不算：招牌、门头、包装、标签、衣服、海报、屏幕上本来就有的字；人脸、头发、栏杆、花纹这类没有字的画面。
只输出一个 JSON 对象，不要其他文字：有就写 {"captions":true}，没有就写 {"captions":false}。`, moments, top, foot), 100)
	if err != nil {
		return false, err
	}
	var said struct{ Captions *bool }
	if data := core.LooseJSON(text); data == nil || json.Unmarshal(data, &said) != nil || said.Captions == nil {
		return false, errors.New("看不出有没有字幕：" + clip(text, 120))
	}
	return *said.Captions, nil
}

// number is what a model wrote as one, -1 for what is none.
func number(n json.Number) float64 {
	if v, err := n.Float64(); err == nil && !math.IsNaN(v) {
		return v
	}
	return -1
}

// numbered is a list in one line: 1=女主；2=男主.
func numbered(what string, list []string) string {
	out := make([]string, len(list))
	for i, one := range list {
		out[i] = what + strconv.Itoa(i+1) + "=" + one
	}
	return strings.Join(out, "；")
}
