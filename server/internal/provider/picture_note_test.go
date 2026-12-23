package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// A project picture not sent this turn is still known for what it is: looked
// at once by 视频理解, kept, and told to the chat model every turn.
func TestProjectPicturesAreSeenOnceAndTold(t *testing.T) {
	s, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"好的"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`, 200)
	ctx := t.Context()
	var looks atomic.Int32
	answer := "人物照：年轻女性，黑色长发，白色毛衣"
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"image_url"`) || !strings.Contains(string(raw), "https://x/p") {
			t.Error("the picture was not sent to 视频理解", string(raw))
		}
		looks.Add(1)
		_, _ = io.WriteString(w, string(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})))
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	p.Assets = func(_ context.Context, job core.Job) ([]core.Reference, error) {
		refs := []core.Reference{}
		for _, id := range job.Input.Assets {
			refs = append(refs, core.Reference{URL: "https://x/" + id + ".jpg", Type: "image"})
		}
		return refs, nil
	}
	for _, a := range []struct{ id, typ string }{{"v1", "video/mp4"}, {"p1", "image/jpeg"}} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: a.id, Owner: "u", Data: core.Data(map[string]string{"type": a.typ})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"v1", "p1"}})}, 0)
	j.Input.SessionID = "proj"
	if _, err := p.Generate(ctx, j); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal((*bodies)[0]["messages"])
	for _, want := range []string{"【项目图片】", "图片1：人物照（年轻女性，黑色长发，白色毛衣）", "不要把人物照当商品"} {
		if !strings.Contains(string(raw), want) {
			t.Fatal(want, string(raw))
		}
	}
	// Again: told from what was kept, not looked at again.
	if got := p.pictureNotes(ctx, j); looks.Load() != 1 || !strings.Contains(got, "图片1：人物照") {
		t.Fatal(looks.Load(), got)
	}
	// One that could not be read is not asked about again at once.
	_, _ = s.Put(ctx, "assets", core.Record{ID: "p2", Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0)
	row, _ := s.Get(ctx, "agent_sessions", "proj")
	row.Data = core.Data(core.AgentSession{Skill: "general", Assets: []string{"v1", "p2"}})
	_, _ = s.Put(ctx, "agent_sessions", row, row.Version)
	answer = ""
	if got := p.pictureNotes(ctx, j); got != "" || looks.Load() != 2 {
		t.Fatal(looks.Load(), got)
	}
	if got := p.pictureNotes(ctx, j); got != "" || looks.Load() != 2 {
		t.Fatal("asked again at once", looks.Load())
	}
	for in, want := range map[string]pictureNote{
		"商品图：白色香薰蜡烛，玻璃杯装": {Status: "done", Kind: "商品图", Note: "白色香薰蜡烛，玻璃杯装"},
		"人像:男生": {Status: "done", Kind: "人物照", Note: "男生"}, "海边日落": {Status: "done", Kind: "其他", Note: "海边日落"},
	} {
		if got := readPicture(in); got != want {
			t.Fatal(in, got)
		}
	}
}

// A talkative note keeps the product in hand and the clothes, while the Agent
// is told no more of it than before.
const longPerson = "人物照：二十多岁年轻女性，手持玻璃罐香薰蜡烛，发型：黑色中长发半扎，穿着：米白色高领针织毛衣外搭深棕色羊毛大衣"

func TestALongNoteKeepsTheProductInHand(t *testing.T) {
	n := readPicture(longPerson)
	if told := renderPictureNotes(map[string]pictureNote{"图片1": n}); !strings.HasSuffix(n.Note, "羊毛大衣") || !strings.Contains(told, "香薰蜡烛") || strings.Contains(told, "羊毛大衣") {
		t.Fatal(n.Note, told)
	}
	if long := readPicture(longPerson + strings.Repeat("鞋", 20)).Note; len([]rune(long)) != pictureKeptRunes+1 || !strings.HasSuffix(long, "鞋…") {
		t.Fatal(long)
	}
	if at := strings.Index(pictureAsk, "手持"); at < 0 || at > strings.Index(pictureAsk, "发型：") {
		t.Fatal("the product goes before the clothes, which may be cut", pictureAsk)
	}
}

// A person photo is not a product's look, nor a product picture a person:
// the plan becomes a question, unless the user said so this turn.
func TestPlansUsePicturesForWhatTheyAre(t *testing.T) {
	plan := func(prompt string) string {
		return "```plan\n" + string(core.Data(map[string]any{"kind": "video", "prompt": prompt})) + "\n```"
	}
	person := map[string]pictureNote{"图片1": {Status: "done", Kind: "人物照", Note: "年轻女性，白色毛衣"}}
	candle := plan("女子瞥见烛台上燃着的@图片1香薰蜡烛。【约束】香薰蜡烛外观以@图片1为准，不编造功效。")
	if got := pictureMisuse(candle, "参考@视频1做一条香薰蜡烛广告", person); !strings.Contains(got, "@图片1 是一张人物照片") || !strings.Contains(got, "香薰蜡烛") || strings.Contains(got, "```") {
		t.Fatal(got)
	}
	for _, ok := range []struct{ reply, question string }{
		{candle, "@图片1 是香薰蜡烛的包装图"},           // the user said what it is
		{plan("服装外观以@图片1为准，女生转身"), "换上这套衣服"}, // a person photo lends clothes
		{plan("全片女主外观以@图片1为准"), "把女主换成图片1"},  // and the person
		{plan("香薰蜡烛外观以@图片10为准"), "做蜡烛广告"},    // another picture
		{plan("@图片1中的女生拿起蜡烛"), "做蜡烛广告"},
	} {
		if got := pictureMisuse(ok.reply, ok.question, person); got != "" {
			t.Fatal(ok, got)
		}
	}
	holding := map[string]pictureNote{"图片1": {Status: "done", Kind: "人物照", Note: "年轻女性手持白色蜡烛"}}
	if got := pictureMisuse(candle, "做广告", holding); got != "" {
		t.Fatal("the photo shows the candle too:", got)
	}
	product := map[string]pictureNote{"图片2": {Status: "done", Kind: "商品图", Note: "白色香薰蜡烛"}}
	face := "```plan\n" + `{"kind":"video","prompt":"女主拿起蜡烛","faceReplacement":{"faces":[{"role":"女主","image":"@图片2"}]}}` + "\n```"
	for _, bad := range []string{face, plan("@图片2中的女生走进来")} {
		if got := pictureMisuse(bad, "做广告", product); !strings.Contains(got, "@图片2 是一张商品图") {
			t.Fatal(bad, got)
		}
	}
	if got := pictureMisuse(plan("@图片2中的商品放在桌上"), "做广告", product); got != "" {
		t.Fatal(got)
	}
}

// The check runs on the reply before it is saved: the card becomes a question.
func TestRepliesAreCheckedAgainstWhatPicturesAre(t *testing.T) {
	s, _, j, _ := directFixture(t, `{}`, 200)
	ctx := t.Context()
	for _, a := range []struct{ id, typ string }{{"v1", "video/mp4"}, {"p1", "image/jpeg"}} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: a.id, Owner: "u", Data: core.Data(map[string]string{"type": a.typ})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"v1", "p1"}})}, 0)
	_, _ = s.Put(ctx, "picture_notes", core.Record{ID: "p1", Owner: "u", Data: core.Data(pictureNote{Status: "done", Kind: "人物照", Note: "年轻女性，白色毛衣"})}, 0)
	j.Input.SessionID, j.Input.Prompt = "proj", "参考@视频1做一条香薰蜡烛广告"
	reply := "方案如下\n```plan\n" + `{"kind":"video","prompt":"参考@视频1的镜头顺序。女子身旁是@图片1香薰蜡烛。香薰蜡烛外观以@图片1为准。"}` + "\n```"
	if got := markedPlan(ctx, s, j, reply); !strings.HasPrefix(got, "@图片1 是一张人物照片") {
		t.Fatal(got)
	}
	j.Input.Prompt = "参考@视频1做一条香薰蜡烛广告，@图片1 就是这款蜡烛"
	if got := markedPlan(ctx, s, j, reply); !strings.Contains(got, "```plan") {
		t.Fatal("the user said what the picture is:", got)
	}
}

// A person swap says the photo's hair and clothes from the kept note, only
// for the photo it is about, and the note asks for them by label.
func TestSwapPlanSaysTheNotedLook(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for id, kind := range map[string]string{"p1": "image/jpeg", "p2": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Assets: []string{"p1", "v1", "p2"}})}, 0)
	for id, answer := range map[string]string{"p1": "人物照：男性，发型：短发，穿着：灰色西装", "p2": "人物照:年轻女性，发型：黑色长直发，穿着：白色高领毛衣，手持：香薰蜡烛"} {
		note := readPicture(answer)
		if note.Kind != "人物照" || note.Status != "done" {
			t.Fatal(note)
		}
		_, _ = s.Put(ctx, "picture_notes", core.Record{ID: id, Owner: "u", Data: core.Data(note)}, 0)
	}
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "复刻这条视频，把女主换成图片2的人"})
	plan := "```plan\n" + `{"kind":"video","prompt":"女主走进来。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片2"}]}}` + "\n```"
	got := markedPlan(ctx, s, j, plan)
	if !strings.Contains(got, "女主主体替换为@图片2") || !strings.Contains(got, "（黑色长直发，白色高领毛衣）") || strings.Contains(got, "灰色西装") || strings.Contains(got, "香薰") {
		t.Fatal(got)
	}
	if !strings.Contains(pictureAsk, "发型：") || !strings.Contains(pictureAsk, "穿着：") {
		t.Fatal(pictureAsk)
	}
	if looks := personLooks(map[string]pictureNote{"图片1": {Kind: "商品图", Note: "穿着：红裙的玩偶"}}); len(looks) != 0 {
		t.Fatal(looks)
	}
}
