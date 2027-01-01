package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/store"
)

// How much of a talk goes along. The models read far more; what is said in a
// project is short once its plans are left out, and all of it can matter.
const (
	directorHistory  = 40000 // characters of earlier turns
	directorStep     = 10000 // …of which so many go at a time
	directorMessage  = 8000  // of one of the user's messages
	directorAnswer   = 4000  // of one of the Agent's, without its plan
	directorNewest   = 12000 // of its last
	directorVideoRun = 1500  // of what a video shows
	directorVideos   = 6000  // of what all of them show
	directorOthers   = 6000  // of the plans of other works than the one at hand
)

// withoutPlan is a reply's words. A text for the user to copy stands in a block
// of its own too, and stays.
func withoutPlan(reply string) string {
	return strings.TrimSpace(planBlock.ReplaceAllStringFunc(reply, func(block string) string {
		if m := planBlock.FindStringSubmatch(block); m[1] == "" && !promptKey.MatchString(m[2]) {
			return block
		}
		return ""
	}))
}

// withoutDraft is a reply as the old way is to see it: without the plan's fields
// that its card keeps for the loop (director.DraftField), which are no part of
// what that way writes, and would come back unchanged beside what it changed.
func withoutDraft(reply string) string {
	if !strings.Contains(reply, `"`+director.DraftField+`":`) {
		return reply
	}
	return planBlock.ReplaceAllStringFunc(reply, func(block string) string {
		body := planBlock.FindStringSubmatch(block)[2]
		fields := map[string]json.RawMessage{}
		if json.Unmarshal([]byte(body), &fields) != nil || fields[director.DraftField] == nil || fields[director.MarkField] == nil { // not a card of ours
			return block
		}
		delete(fields, director.DraftField)
		delete(fields, director.MarkField)
		return "```plan\n" + string(core.Data(fields)) + "\n```"
	})
}

// directorTurns are the talk before j with every reply as it was saved.
func directorTurns(ctx context.Context, s store.Store, j core.Job) ([]core.Job, error) {
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, CreatedBefore: j.CreatedAt, Page: 1, Size: 100})
	if err != nil {
		return nil, err
	}
	again := map[string]bool{j.Input.Revises: true} // asked once more in other words
	for _, old := range page.Items {
		again[old.Input.Revises] = true
	}
	out := []core.Job{}
	for i, old := range page.Items {
		if old.Input.Kind == "chat" && old.Status == "succeeded" && !again[old.ID] && !old.Blocked && old.ID != j.ID {
			old.Progress = page.Total - i // its place among all jobs of the project, as the app numbers its card
			out = append(out, old)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// plansOf are the plans given so far. One made here has its fields; of an
// older one only the card is known.
func plansOf(turns []core.Job) (out []numbered) {
	for _, t := range turns {
		cards := planBlock.FindAllStringSubmatch(withoutDraft(t.Result), -1)
		for i, m := range planBlock.FindAllStringSubmatch(t.Result, -1) {
			var card struct {
				Title, Prompt          string
				Duration               any
				Ratio, Resolution      string
				Draft                  json.RawMessage `json:"draft"`
				Of                     string          `json:"draftOf"`
				Shots, FaceReplacement json.RawMessage
			}
			if json.Unmarshal([]byte(m[2]), &card) != nil || card.Prompt == "" {
				continue
			}
			n := numbered{card: t.Progress, title: card.Title, words: cards[i][2]}
			// Changed by another hand since, the card says what it says and its fields do not.
			n.known = len(card.Draft) > 0 && card.Of == director.Mark(card.Prompt, card.Duration, card.Ratio, card.Resolution) && json.Unmarshal(card.Draft, &n.plan) == nil
			if n.known && n.plan.Work == 0 {
				n.plan.Work = n.card
			} else if !n.known {
				n.plan = fromCard(card.Shots, card.FaceReplacement)
				if n.plan.Work = n.card; len(out) > 0 && out[len(out)-1].title == n.title { // the same one, changed by the old way
					n.plan.Work = out[len(out)-1].plan.Work
				}
			}
			out = append(out, n)
		}
	}
	return out
}

// fromCard is what is known of a plan that has only its card: what is said in it,
// and who is replaced by whom. Its values can be of any type, as the old way
// takes them.
func fromCard(shots, faces json.RawMessage) (p director.Plan) {
	var rows []struct{ Line, OnCamera any }
	_ = json.Unmarshal(shots, &rows)
	for _, s := range rows {
		line, _ := s.Line.(string)
		who, _ := s.OnCamera.(string)
		p.Shots = append(p.Shots, director.Shot{Lines: director.SaidIn(line, who)})
	}
	var swapped struct {
		Faces []struct{ Role, Image string }
	}
	if _ = json.Unmarshal(faces, &swapped); len(swapped.Faces) > 0 {
		p.Original = &director.Original{Use: "change"}
		for _, f := range swapped.Faces {
			p.Original.Swaps = append(p.Original.Swaps, director.Swap{Who: f.Role, To: strings.TrimLeft(f.Image, "@＠ ")})
		}
	}
	return p
}

// talkOf is the talk so far, as much of its end as there is room for, and all
// that the user has written in it. It goes along as a text and not as messages
// of the model's own: with tools and reasoning on, DeepSeek takes no earlier
// answer without the reasoning that led to it, and that is not kept. A plan is
// not repeated in there; the one at hand is shown with the state of things.
func talkOf(turns []core.Job, plans []numbered, names map[string]string) (talk string, said []string) {
	rows, size := []string{}, 0
	for i, t := range turns {
		most := directorAnswer
		if i == len(turns)-1 { // what the user speaks of, if it is not a plan
			most = directorNewest
		}
		row := "用户：" + clipRunes(t.Input.Prompt, directorMessage) + attachedNote(t, names) + "\n你：" + ends(withoutPlan(t.Result), most)
		for _, n := range plans {
			if n.card == t.Progress {
				row += fmt.Sprintf("（给出方案 #%d《%s》）", n.card, n.title)
			}
		}
		row += workGiven(t)
		rows, size, said = append(rows, row), size+len([]rune(row)), append(said, t.Input.Prompt)
	}
	// The oldest go, several at a time: what is left begins with the same words
	// for some turns to come, which the provider then has in its cache.
	over := (size - directorHistory + directorStep - 1) / directorStep * directorStep
	for gone := 0; gone < over && len(rows) > 1; rows = rows[1:] {
		gone += len([]rune(rows[0]))
	}
	return strings.Join(rows, "\n"), said
}

// workGiven is the card of a reply that works on a finished video (后期), which
// the old way writes: what it does is for the model to know, and that changes
// to it are for that way again.
func workGiven(t core.Job) string {
	for _, m := range planBlock.FindAllStringSubmatch(t.Result, -1) {
		var card struct {
			Kind, Title string
			Steps       []string
		}
		if json.Unmarshal([]byte(m[2]), &card) == nil && card.Kind == "post" {
			return fmt.Sprintf("（给出后期方案 #%d《%s》：%s）", t.Progress, card.Title, strings.Join(card.Steps, "、"))
		}
	}
	return ""
}

// ends is a long text by its beginning and its end, which is where it goes on.
func ends(text string, most int) string {
	r := []rune(text)
	if len(r) <= most {
		return text
	}
	return string(r[:most*2/3]) + "\n……（中间略）……\n" + string(r[len(r)-most/3:])
}
