package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A chat model sees a picture only in the turn it comes with; every other
// turn it is told only "图片1", and it guessed (a portrait taken for the
// product an ad was about). So each project picture is looked at once by
// 视频理解 (one question, kept in picture_notes) and every Agent turn says
// what each one is, as a video's note does.

const (
	pictureAsk = "这张图片是用户上传的创作素材。只输出一行：先写类别（人物照、商品图、场景图、其他，四选一，按画面主体），再写全角冒号和不超过 35 字的主要内容：人物写成「性别年龄段，手持或旁边的商品，发型：长短和颜色，穿着：衣服款式和颜色」，没有或看不清的项不写，多人合照只写人数；商品写品类、颜色和包装；画面里摆放的商品也写上。不写其他内容。"
	// pictureNotesMax bounds what the notes add to the system prompt (held
	// for in billing.ChatSystemChars).
	pictureNotesMax  = 700
	pictureNoteRunes = 40               // of each there
	pictureKeptRunes = 60               // of each kept: a person's clothes come last
	picturesLooked   = 12               // looked at in one turn, at most
	pictureLookWait  = 20 * time.Second // the turn waits no longer for them
)

var pictureKinds = []string{"人物照", "商品图", "场景图", "其他"}

type pictureNote struct {
	Model  string    `json:"model"`
	Status string    `json:"status"` // done | failed
	Kind   string    `json:"kind"`   // one of pictureKinds
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}

// projectPictures: the project's pictures, id by 图片N, in that order.
func projectPictures(names map[string]string) []string {
	var ids []string
	for id, name := range names {
		if strings.HasPrefix(name, materialWords["image"]) {
			ids = append(ids, id)
		}
	}
	number := func(id string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(names[id], materialWords["image"]))
		return n
	}
	sort.Slice(ids, func(a, b int) bool { return number(ids[a]) < number(ids[b]) })
	return ids
}

// keptPicture is a picture's kept note and its row (version 0: none yet).
func keptPicture(ctx context.Context, s store.Store, owner, id string) (pictureNote, core.Record, error) {
	var n pictureNote
	row, err := s.Get(ctx, "picture_notes", id)
	if err == nil {
		if row.Owner != owner {
			return n, core.Record{}, core.ErrNotFound
		}
		err = json.Unmarshal(row.Data, &n)
	} else if errors.Is(err, core.ErrNotFound) {
		err = nil
	}
	return n, row, err
}

// seenPictures is what is known of each picture (by 图片N), looking at none.
func seenPictures(ctx context.Context, s store.Store, owner string, names map[string]string) map[string]pictureNote {
	seen := map[string]pictureNote{}
	for _, id := range projectPictures(names) {
		if n, _, err := keptPicture(ctx, s, owner, id); err == nil && n.Status == "done" {
			seen[names[id]] = n
		}
	}
	return seen
}

// pictureNotes is the system prompt's line on the project's pictures: the
// ones not seen yet are looked at now, together; one that could not be
// read is left out, and looked at again after a while.
func (p *DirectChat) pictureNotes(ctx context.Context, j core.Job) string {
	names := agentNames(ctx, p.Store, j)
	seen := map[string]pictureNote{}
	unseen := map[string]core.Record{}
	for _, id := range projectPictures(names) {
		n, row, err := keptPicture(ctx, p.Store, j.UserID, id)
		switch {
		case err != nil:
		case n.Status == "done":
			seen[names[id]] = n
		case n.Status == "failed" && time.Since(n.At) < videoNoteRetry:
		case len(unseen) < picturesLooked && p.Vision.Ready() && p.Assets != nil:
			unseen[id] = row
		}
	}
	if len(unseen) > 0 {
		_ = p.Store.Progress(ctx, j, 5, "正在查看图片…")
		wait, cancel := context.WithTimeout(ctx, pictureLookWait)
		var mu sync.Mutex
		var wg sync.WaitGroup
		for id, row := range unseen {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if n, ok := p.lookAtPicture(wait, j.UserID, id, row); ok {
					mu.Lock()
					seen[names[id]] = n
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		cancel()
		_ = p.Store.Progress(ctx, j, 10, "")
	}
	return renderPictureNotes(seen)
}

// agentNames: an Agent project turn's materials by id (none otherwise).
func agentNames(ctx context.Context, s store.Store, j core.Job) map[string]string {
	if j.Input.SessionID == "" || j.Input.Purpose != "" && j.Input.Purpose != "agent" {
		return nil
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return nil
	}
	return projectMaterials(ctx, s, j, session.AgentSession).names
}

// withPictureNotes adds the notes to the turn's system message.
func withPictureNotes(body map[string]any, notes string) {
	messages, _ := body["messages"].([]any)
	if len(messages) == 0 || notes == "" {
		return
	}
	if system, ok := messages[0].(map[string]string); ok && system["role"] == "system" {
		messages[0] = map[string]string{"role": "system", "content": system["content"] + notes}
	}
}

// lookAtPicture asks 视频理解 what one picture is and keeps the answer (a
// failure too, so it is not asked again at once; not a turn's timeout).
func (p *DirectChat) lookAtPicture(ctx context.Context, owner, id string, row core.Record) (pictureNote, bool) {
	refs, err := p.Assets(ctx, core.Job{UserID: owner, Input: core.JobInput{Assets: []string{id}}})
	if err != nil || len(refs) != 1 || refs[0].Type != "image" {
		return pictureNote{}, false
	}
	answer, err := p.Vision.Picture(ctx, refs[0].URL, pictureAsk, 200)
	if ctx.Err() != nil {
		return pictureNote{}, false
	}
	n := pictureNote{Status: "failed"}
	if err == nil {
		n = readPicture(answer)
	}
	n.Model, n.At = p.Vision.ModelID(), time.Now().UTC()
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	row.ID, row.Owner, row.Data = id, owner, core.Data(n)
	_, _ = p.Store.Put(done, "picture_notes", row, row.Version) // a conflict: another turn kept its own
	return n, n.Status == "done"
}

// readPicture: "人物照：年轻女性，白色毛衣" as its kind and what it shows.
func readPicture(answer string) pictureNote {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(answer), "\n", 2)[0])
	kind, note, found := strings.Cut(strings.Replace(line, ":", "：", 1), "：")
	if !found {
		kind, note = "", line
	}
	switch {
	case strings.Contains(kind, "人物") || strings.Contains(kind, "人像"):
		kind = "人物照"
	case strings.Contains(kind, "商品") || strings.Contains(kind, "产品"):
		kind = "商品图"
	case strings.Contains(kind, "场景") || strings.Contains(kind, "风景") || strings.Contains(kind, "背景"):
		kind = "场景图"
	default:
		kind = "其他"
	}
	note = strings.Trim(strings.TrimSpace(note), "。.\"“”")
	n := pictureNote{Status: "done", Kind: kind, Note: clipRunes(note, pictureKeptRunes)}
	if note == "" {
		n.Status = "failed"
	}
	return n
}

// renderPictureNotes: each picture with what it is, within pictureNotesMax.
func renderPictureNotes(seen map[string]pictureNote) string {
	if len(seen) == 0 {
		return ""
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	number := func(name string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(name, materialWords["image"]))
		return n
	}
	sort.Slice(names, func(a, b int) bool { return number(names[a]) < number(names[b]) })
	head := "\n【项目图片】（看图所得，不要向用户提这段的来源）"
	rule := "。图片按实际内容使用：人物照只作人物的长相、发型和穿着，商品图只作商品外观，场景图只作场景；商品叫什么、谁是谁以用户说的为准，看图可能认错；个别图对不上，先用能用的出方案，再说哪张没用。不要把人物照当商品，也不要把商品图当人物。"
	var list []string
	for _, name := range names {
		item := name + "：" + seen[name].Kind + "（" + clipRunes(seen[name].Note, pictureNoteRunes) + "）"
		if len([]rune(head+strings.Join(append(list, item), "；")+rule)) > pictureNotesMax {
			break
		}
		list = append(list, item)
	}
	return head + strings.Join(list, "；") + rule
}
