package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// secFixture: user-a signed in with WeChat; WeChat finds text containing
// "违规词" risky and answers media checks with a trace id.
func secFixture(t *testing.T) (*Server, string, *[]string) {
	a, one, _ := setup(t)
	return a, one, secWeChat(t, a)
}

func secWeChat(t *testing.T, a *Server) *[]string {
	enableWeChat(a)
	_, _ = a.Store.Put(t.Context(), "wechat_identities", core.Record{ID: "user-a", Owner: "user-a", Data: core.Data(map[string]string{"openid": "openid-a"})}, 0)
	var mu sync.Mutex
	asked := &[]string{}
	a.WeChat.HTTP = wxTransport(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*asked = append(*asked, r.URL.Path+" "+string(raw))
		mu.Unlock()
		body := `{"access_token":"private-token","expires_in":7200}`
		switch r.URL.Path {
		case "/wxa/msg_sec_check":
			body = `{"errcode":0,"errmsg":"ok","result":{"suggest":"pass","label":100}}`
			if strings.Contains(string(raw), "违规词") {
				body = `{"errcode":0,"errmsg":"ok","result":{"suggest":"risky","label":20002}}`
			}
		case "/wxa/media_check_async":
			body = `{"errcode":0,"errmsg":"ok","trace_id":"trace-1"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return asked
}

func TestRiskyTextIsRefusedAndPassingTextGoesThrough(t *testing.T) {
	a, one, asked := secFixture(t)
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "画一张含违规词的图", Resolution: "1K", Ratio: "1:1", Assets: []string{}}
	w := call(a, "POST", "/api/jobs", one, "risky-key", in)
	if w.Code != 400 || !strings.Contains(w.Body.String(), unsafeText) {
		t.Fatal(w.Code, w.Body.String())
	}
	if !strings.Contains(strings.Join(*asked, "\n"), `"openid":"openid-a"`) || !strings.Contains(strings.Join(*asked, "\n"), `"version":2`) {
		t.Fatal("msgSecCheck v2 with the user's openid not used", *asked)
	}
	// The admin sees what was refused, where and why.
	entry := waitLog(t, a, core.AuditQuery{Categories: []string{core.LogSecurity}}, func(e core.AuditEntry) bool { return e.Error != "" })
	if entry.ActorID != "user-a" || entry.Summary != "违规 · 色情" || entry.Error != "微信判定违规（色情），已拦截「提交生成任务」" {
		t.Fatal(entry)
	}
	in.Prompt = "画一只猫"
	if w = call(a, "POST", "/api/jobs", one, "clean-key", in); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	me, _ := a.Store.Put(t.Context(), "users", core.Record{ID: "user-a", Owner: "user-a", Data: core.Data(map[string]string{"nickname": "小明"})}, 0)
	if w = call(a, "PUT", "/api/me", one, "", map[string]any{"version": me.Version, "nickname": "违规词"}); w.Code != 400 || !strings.Contains(w.Body.String(), unsafeText) {
		t.Fatal("risky nickname kept", w.Code, w.Body.String())
	}
}

// A template recipe's prompt is the operator's, not the user's words: it is
// not judged under the user's openid (a verdict would block the template).
func TestATemplateRecipeIsNotJudgedAsTheUsersWords(t *testing.T) {
	a, admin, user, body := importFixture(t)
	a.Objects = &countingObjects{}
	body["publish"] = true
	if w := call(a, "POST", "/api/admin/templates/import", admin, "", body); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	rows, _ := a.Store.List(t.Context(), "templates", "")
	var tpl core.Template
	_ = json.Unmarshal(rows[0].Data, &tpl)
	tpl.Prompt += "违规词"
	rows[0].Data = core.Data(tpl)
	_, _ = a.Store.Put(t.Context(), "templates", rows[0], rows[0].Version)
	for _, id := range []string{"person", "product"} {
		_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/jpeg", "size": 100})}, 0)
	}
	_, _ = a.Billing.Adjust(t.Context(), "user-a", "recipe-credit", "admin", "test balance", 100000)
	asked := secWeChat(t, a)
	in := core.JobInput{Kind: "video", TemplateID: rows[0].ID, Model: "import-choice", Resolution: "1080p", Ratio: "9:16", Duration: 30, Assets: []string{"product", "person"}, ImageSlots: []int{6, 1}}
	var price struct{ Units int64 }
	_ = json.Unmarshal(call(a, "POST", "/api/jobs/quote", user, "", in).Body.Bytes(), &price)
	in.ExpectedCostUnits = &price.Units
	w := call(a, "POST", "/api/jobs", user, "recipe-key", in)
	if w.Code != 202 || strings.Contains(strings.Join(*asked, "\n"), "违规词") {
		t.Fatal("the operator's recipe judged as the user's", w.Code, w.Body.String())
	}
	// A retry submits the stored input: the recipe already bound in.
	in.Prompt = tpl.Prompt
	checkPendingThenFail(t, a, user, w.Body.String(), in)
	if w := call(a, "POST", "/api/jobs", user, "recipe-retry-key", in); w.Code != 202 || strings.Contains(strings.Join(*asked, "\n"), "违规词") {
		t.Fatal("a retried recipe judged as the user's", w.Code, w.Body.String())
	}
}

// Every save sends the nickname and bio: words already kept are not judged
// again (a later stricter verdict must not block an avatar change).
func TestProfileJudgesOnlyWhatChanged(t *testing.T) {
	a, one, asked := secFixture(t)
	row, err := a.Store.Put(t.Context(), "users", core.Record{ID: "user-a", Owner: "user-a", Data: core.Data(map[string]string{"nickname": "旧昵称违规词", "bio": "旧简介"})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	*asked = nil
	w := call(a, "PUT", "/api/me", one, "", map[string]any{"version": row.Version, "nickname": "旧昵称违规词", "bio": "旧简介"})
	if w.Code != 200 || strings.Contains(strings.Join(*asked, "\n"), "msg_sec_check") {
		t.Fatal("unchanged words judged again", w.Code, w.Body.String(), *asked)
	}
	row, _ = a.Store.Get(t.Context(), "users", "user-a")
	w = call(a, "PUT", "/api/me", one, "", map[string]any{"version": row.Version, "nickname": "旧昵称违规词", "bio": "新简介违规词"})
	if w.Code != 400 || !strings.Contains(w.Body.String(), unsafeText) {
		t.Fatal("a changed bio not judged", w.Code, w.Body.String())
	}
}

func TestTextPassesWhenWeChatCannotJudge(t *testing.T) {
	a, one, _ := secFixture(t)
	a.WeChat.HTTP = wxTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader("bad gateway"))}, nil
	})
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "违规词", Resolution: "1K", Ratio: "1:1", Assets: []string{}}
	if w := call(a, "POST", "/api/jobs", one, "outage-key", in); w.Code != 202 {
		t.Fatal("an outage stopped creating", w.Code, w.Body.String())
	}
}

func TestLongTextIsCheckedInPieces(t *testing.T) {
	got := pieces(strings.Repeat("字", 2500*5+10), 2500, 4)
	if len(got) != 4 || len([]rune(got[0])) != 2500 {
		t.Fatal(len(got))
	}
	if len(pieces("", 2500, 4)) != 0 {
		t.Fatal("empty text checked")
	}
	// The longest prompt a model may take is checked to its end.
	if all := pieces(strings.Repeat("字", 100000), secPiece, secPieces); len(all) != 40 || len([]rune(all[39])) != 2500 {
		t.Fatal("a long prompt's end left unchecked", len(all))
	}
}

type checkStore struct{ Objects }

func (checkStore) CheckURL(_ context.Context, key, kind string, ms int) (string, error) {
	return "https://oss.test/" + key + "?kind=" + kind, nil
}

func TestUploadIsJudgedAndARiskyOneCannotBeUsed(t *testing.T) {
	a, one, asked := secFixture(t)
	a.Objects = checkStore{a.Objects}
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "pic", Owner: "user-a", Data: core.Data(map[string]any{"key": "uploads/pic.png", "type": "image/png", "size": 10})}, 0)
	row, _ := a.Store.Get(t.Context(), "assets", "pic")
	a.checkMedia(t.Context(), Identity{ID: "user-a", Role: "user"}, 3, "asset", "pic", assetFiles(row))
	waitFor(t, func() bool { _, e := a.Store.Get(t.Context(), "content_checks", "trace-1"); return e == nil })
	if all := strings.Join(*asked, "\n"); !strings.Contains(all, `"media_type":2`) || !strings.Contains(all, "uploads/pic.png") {
		t.Fatal(all)
	}
	push := `{"Event":"wxa_media_check","trace_id":"trace-1","version":2,"errcode":0,"result":{"suggest":"risky","label":20002}}`
	if err := a.mediaChecked(t.Context(), push); err != nil {
		t.Fatal(err)
	}
	if inputs := a.generationInputs(t.Context(), []string{"pic"}); inputs[0].Blocked != "色情" {
		t.Fatal("the admin cannot see the risky input", inputs)
	}
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "换个背景", Resolution: "1K", Ratio: "1:1", Assets: []string{"pic"}}
	if w := call(a, "POST", "/api/jobs", one, "pic-key-1", in); w.Code != 400 || !strings.Contains(w.Body.String(), "内容安全") {
		t.Fatal(w.Code, w.Body.String())
	}
	// A repeated push changes nothing.
	if err := a.mediaChecked(t.Context(), push); err != nil {
		t.Fatal(err)
	}
}

func TestRiskyWorkIsTakenDownFromSharesAndFeatured(t *testing.T) {
	a, _, _ := secFixture(t)
	j := core.NewJob("user-a", "work-key", core.JobInput{Kind: "image", Model: "demo-image", Prompt: "猫"})
	j.Status, j.Result = "succeeded", "asset:work-pic"
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "work-pic", Owner: "user-a", Data: core.Data(map[string]any{"key": "results/work-pic", "type": "image/png"})}, 0)
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "user-a", Owner: "user-a", Data: core.Data(map[string]any{"nickname": "甲"})}, 0)
	if _, err := a.Store.CreateJob(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if err := a.checkShareAccess(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	c := contentCheck{Target: "work", TargetID: j.ID, Kind: "image", Status: "pending"}
	_, _ = a.Store.Put(t.Context(), "content_checks", core.Record{ID: "trace-w", Owner: "user-a", Data: core.Data(c)}, 0)
	xmlPush := `<xml><Event><![CDATA[wxa_media_check]]></Event><trace_id><![CDATA[trace-w]]></trace_id><result><suggest><![CDATA[risky]]></suggest><label>20001</label></result></xml>`
	if err := a.mediaChecked(t.Context(), xmlPush); err != nil {
		t.Fatal(err)
	}
	if err := a.checkShareAccess(t.Context(), j); err == nil {
		t.Fatal("a risky work is still shown")
	}
	// Nor used again as a material (我的作品).
	if row, _ := a.Store.Get(t.Context(), "assets", "work-pic"); !strings.Contains(string(row.Data), `"secCheck":"risky"`) {
		t.Fatal("its file can still be used", string(row.Data))
	}
	// 作品管理 marks it, and lists it under 违规下架.
	shown := j
	a.presentJob(t.Context(), &shown)
	if !shown.Blocked || shown.BlockReason != "时政" {
		t.Fatal(shown.Blocked, shown.BlockReason)
	}
	page, err := a.Store.JobPage(t.Context(), core.JobQuery{Page: 1, Size: 20, Works: true, Deleted: "blocked"})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != j.ID {
		t.Fatal(page.Items, err)
	}
	row, _ := a.Store.Get(t.Context(), "content_checks", "trace-w")
	var kept contentCheck
	_ = json.Unmarshal(row.Data, &kept)
	if kept.Status != "done" || kept.Suggest != "risky" || kept.Label != 20001 {
		t.Fatal(kept)
	}
}

func waitFor(t *testing.T, done func() bool) {
	for range 200 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// A long text is judged to its end, a few pieces at a time; when WeChat
// fails, the rest is not sent (nor logged) one by one.
func TestALongTextIsJudgedToItsEndAndAnOutageStopsEarly(t *testing.T) {
	a, _, asked := secFixture(t)
	r := httptest.NewRequest("POST", "/api/jobs", nil)
	r = r.WithContext(context.WithValue(r.Context(), identityKey, Identity{ID: "user-a", Role: "user", WeChatOpenID: "openid-a"}))
	if !a.textRisky(r, 2, strings.Repeat("海边日落。", 6000)+"违规词") {
		t.Fatal("what comes after 30000 harmless characters went unchecked")
	}
	checks := func() (n int) {
		for _, s := range *asked {
			if strings.HasPrefix(s, "/wxa/msg_sec_check") {
				n++
			}
		}
		return
	}
	_ = checks()
	var failed atomic.Int32
	a.WeChat.HTTP = wxTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/wxa/msg_sec_check" {
			failed.Add(1)
			return nil, fmt.Errorf("network down")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"access_token":"t","expires_in":7200}`))}, nil
	})
	if a.textRisky(r, 2, strings.Repeat("海边日落。", 20000)) {
		t.Fatal("an outage refused the text")
	}
	if n := int(failed.Load()); n > secParallel+secGiveUp {
		t.Fatal("an outage still sent every piece:", n)
	}
	// One failed piece does not let a risky one later in the text through.
	var calls atomic.Int32
	a.WeChat.HTTP = wxTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"access_token":"t","expires_in":7200}`
		if r.URL.Path == "/wxa/msg_sec_check" {
			raw, _ := io.ReadAll(r.Body)
			if calls.Add(1) == 1 {
				return nil, fmt.Errorf("a blip")
			}
			body = `{"errcode":0,"errmsg":"ok","result":{"suggest":"pass","label":100}}`
			if strings.Contains(string(raw), "违规词") {
				body = `{"errcode":0,"errmsg":"ok","result":{"suggest":"risky","label":20002}}`
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if !a.textRisky(r, 2, strings.Repeat("海边日落。", 10000)+"违规词") {
		t.Fatal("one failed piece let the rest through")
	}
}
