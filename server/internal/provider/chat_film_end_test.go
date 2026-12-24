package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"slices"
	"strings"
	"testing"
)

// An older mini-program, and anything outside a drama, sees no change.
func TestOtherTurnsStayAsTheyWere(t *testing.T) {
	d := filmProjectOf(t)
	d.begin()
	old := d.turn("接着拍下一段")
	if j := filmTurn(t.Context(), d, old, true); j.Input.AgentTurn != nil {
		t.Fatal("no snapshot, no drama")
	}
	old.Input.AgentTurn = &core.AgentTurn{}
	if j := filmTurn(t.Context(), d, old, true); filmStep(j) != nil {
		t.Fatal("an older mini-program was moved on")
	}
	for _, q := range []string{"这个提示词写得怎么样，先别生成", "帮我写发布文案和话题", "我还有多少积分"} {
		if j := filmTurn(t.Context(), d, d.ask(q), true); filmStep(j) != nil {
			t.Fatal(q)
		}
	}
	if len(d.cut) > 0 || len(d.labels()) != 5 {
		t.Fatal(d.cut, d.labels())
	}
}

// What the user sends to go on from comes before the last part.
func TestWhatTheUserSendsIsGoneOnFrom(t *testing.T) {
	d := filmProjectOf(t)
	own := filmStep(filmTurn(t.Context(), d, d.ask("接着这个视频往下拍", "source"), true))
	if own == nil || own.Part != 2 || own.Source != "视频2" || own.From != "source" || own.Frame != "图片3" || own.Last.Ratio != "9:16" {
		t.Fatalf("%+v", own)
	}
	if note := d.request(filmTurn(t.Context(), d, d.ask("接着这个视频往下拍", "source"), true)); !strings.Contains(note, "@视频2 往下拍") {
		t.Fatal(note)
	}
	d.cut = nil
	video := d.begin()
	d.put("assets", "shot", "u", map[string]any{"type": "image/jpeg", "frameOf": video, "frameAt": 12})
	row, _ := d.Get(t.Context(), "agent_sessions", "proj")
	session, _ := loadSession(t.Context(), d, d.turn(""))
	session.Assets = append(session.Assets, "shot")
	row.Data = core.Data(session.AgentSession)
	if _, err := d.Put(t.Context(), "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	sent := filmStep(filmTurn(t.Context(), d, d.ask("接着拍", "shot"), true))
	if sent.Picture != "shot" || sent.From != video || sent.Before != core.FilmMade || len(d.cut) > 0 {
		t.Fatalf("%+v %v", sent, d.cut)
	}
	// A picture of something else is what it is, and the last part's end stays.
	other := filmStep(filmTurn(t.Context(), d, d.ask("接着拍，衣服换成这张图里的", "actor"), true))
	if other.Picture != core.TailID(video) || len(d.cut) != 1 {
		t.Fatalf("%+v %v", other, d.cut)
	}
	// Someone recast in a part is no edit of the user's own video.
	cast := filmTurn(t.Context(), d, d.ask("接着拍，把撑伞的人换成这张图里的人", "actor"), true)
	if system := d.system(cast); strings.Contains(system, "【本轮人物替换】") || strings.Contains(system, "【本轮原片编辑】") {
		t.Fatal("told to edit an original")
	}
	if answer := markedPlan(t.Context(), d, cast, filmPlan(map[string]any{"prompt": "撑伞的人（@图片2）回头，林晚愣住。"})); !strings.Contains(answer, `"part":2`) || !strings.Contains(answer, "撑伞的人（@图片2）") || !strings.Contains(answer, "为首帧") {
		t.Fatal(answer)
	}
	if apart := filmStep(filmTurn(t.Context(), d, d.ask("下一段重新开场，不用接上一段"), true)); !apart.Apart || apart.Frame != "" {
		t.Fatalf("%+v", apart)
	}
}

// Subtitles removed from a part do not come back in the next one.
func TestTheVideoWithoutSubtitlesIsUsed(t *testing.T) {
	d := filmProjectOf(t)
	video := d.begin()
	j := d.turn("视频去字幕", video)
	j.Input.Kind, j.Input.Purpose, j.Input.SessionID, j.Input.Mix = "mix", "", "", &core.MixInput{RemoveSubtitles: &core.SubtitleRemoval{TrackOnly: true}}
	d.save(j, "asset:"+core.ResultID(j.ID))
	clean := core.ResultID(j.ID)
	d.put("assets", clean, "u", map[string]any{"type": "video/mp4", "duration": 30})
	s := filmStep(filmTurn(t.Context(), d, d.ask("接着拍"), true))
	if !slices.Equal(d.cut, []string{clean}) || s.Picture != core.TailID(clean) || s.From != video || s.Last.Prompt == "" {
		t.Fatalf("%+v %v", s, d.cut)
	}
	// A picture the user cut from it is still the end of that part.
	d.put("assets", "shot", "u", map[string]any{"type": "image/jpeg", "frameOf": clean})
	session, _ := loadSession(t.Context(), d, d.turn(""))
	session.Assets, session.row.Data = append(session.Assets, "shot"), nil
	session.row.Data = core.Data(session.AgentSession)
	if _, err := d.Put(t.Context(), "agent_sessions", session.row, session.row.Version); err != nil {
		t.Fatal(err)
	}
	if s = filmStep(filmTurn(t.Context(), d, d.ask("接着拍", "shot"), true)); s.Picture != "shot" || s.From != video {
		t.Fatalf("%+v", s)
	}
}

// Pictures drawn of the cast in the project are theirs from then on.
func TestTheCastsPortraitsJoinByThemselves(t *testing.T) {
	d := filmProjectOf(t)
	j := d.ask("先出林晚的定妆照")
	d.save(d.ask("做一个90秒的短剧"), filmPlan(map[string]any{"prompt": "雨夜，林晚接电话。", "part": 1, "film": rainFilm}))
	j.CreatedAt = d.now.Add(1)
	answer := markedPlan(t.Context(), d, filmTurn(t.Context(), d, j, true), filmPlan(map[string]any{"kind": "image", "role": "林晚", "title": "林晚定妆照", "prompt": "林晚，短发，米色风衣，全身照。", "resolution": "2K"}))
	if strings.Contains(answer, `"part"`) || strings.Contains(answer, "衔接") || !strings.Contains(answer, `"role":"林晚"`) {
		t.Fatal("a portrait was taken for a part", answer)
	}
	d.save(j, answer)
	picture := d.turn("林晚，短发，米色风衣，全身照。")
	picture.Input.Kind, picture.Input.Purpose = "image", ""
	d.save(picture, "asset:"+core.ResultID(picture.ID))
	if s := filmStep(filmTurn(t.Context(), d, d.ask("开始拍第一段"), true)); s.Part != 1 || len(s.Portraits) != 0 {
		t.Fatalf("not saved yet: %+v", s)
	}
	d.put("assets", core.ResultID(picture.ID), "u", map[string]any{"type": "image/png"})
	turn := filmTurn(t.Context(), d, d.ask("开始拍第一段"), true)
	if s := filmStep(turn); s.Portraits["林晚"] != "图片3" {
		t.Fatalf("%+v", s)
	}
	if answer = markedPlan(t.Context(), d, turn, filmPlan(map[string]any{"prompt": "雨夜，林晚接电话。", "part": 1})); !strings.Contains(answer, "林晚的长相和发型以@图片3为准") {
		t.Fatal(answer)
	}
}

// The plan written may be for another part than the one asked for, and a
// turn may be picked up again after a restart.
func TestTheReplyDecidesThePart(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	d.save(d.ask("接着拍"), filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里。", "part": 2}))
	d.make(2, "林晚冲进雨里。")
	again := d.ask("把追赶那一段的结尾改成她摔倒")
	j := filmTurn(t.Context(), d, again, true)
	if s := filmStep(j); s.Part != 3 {
		t.Fatalf("%+v", s)
	}
	reply := filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里，摔倒在地。", "part": 2})
	for name, turn := range map[string]core.Job{"as asked": j, "picked up": again} {
		answer := markedPlan(t.Context(), d, turn, reply)
		if !strings.Contains(answer, `"part":2`) || !strings.Contains(answer, `"from":"`+first+`"`) || !strings.Contains(answer, "以@"+d.labels()[core.TailID(first)]+"为首帧") {
			t.Errorf("%s: %s", name, answer)
		}
	}
	if answer := markedPlan(t.Context(), d, j, "这一段的结尾可以更有张力。"); answer != "这一段的结尾可以更有张力。" {
		t.Fatal(answer)
	}
}

// movedStore has the project changed by the user in the middle of a turn.
type movedStore struct {
	store.Store
	times int
}

func (s *movedStore) Put(ctx context.Context, table string, row core.Record, version int64) (core.Record, error) {
	if table == "agent_sessions" && s.times > 0 {
		s.times--
		now, _ := s.Get(ctx, table, row.ID)
		if _, err := s.Store.Put(ctx, table, now, now.Version); err != nil {
			return now, err
		}
	}
	return s.Store.Put(ctx, table, row, version)
}

func TestTheUsersOwnChangesToTheProjectWin(t *testing.T) {
	d := filmProjectOf(t)
	video := d.begin()
	busy := &movedStore{Store: d.Memory, times: 2}
	if s := filmStep(filmTurn(t.Context(), busy, d.ask("接着拍"), true)); s.Frame != "图片3" || d.labels()[core.TailID(video)] != "图片3" {
		t.Fatalf("%+v", s)
	}
	busy.times = 9
	d.make(2, "林晚冲进雨里。")
	if s := filmStep(filmTurn(t.Context(), busy, d.ask("接着拍"), true)); s.Part != 3 || s.Frame != "" || len(d.labels()) != 6 {
		t.Fatalf("%+v", s)
	}
}
