package provider

import (
	"doubo/server/internal/core"
	"regexp"
	"slices"
)

// The model may take two pictures for each other, or draw the person from a
// product's picture with the person's own photo right beside it. What the
// pictures were seen to be tells which is meant: no need to ask.

// rightPictures is a reply with such pictures where they belong, itself where
// that is not certain. sent are those of this message.
func rightPictures(reply, question string, seen map[string]pictureNote, sent []string, shown ...string) string {
	all := newMisuses(reply, question, seen, shown...)
	fixed := reply
	switch {
	case len(all) == 2 && all[0].kind != all[1].kind:
		fixed = tradeNames(reply, all[0].name, all[1].name)
	case len(all) == 1 && all[0].kind == "商品图":
		if who := unusedPhoto(reply, seen, sent); who != "" {
			fixed = personFrom(reply, all[0].name, who)
		}
	}
	if fixed != reply && len(misuses(fixed, question, seen)) == 0 {
		return fixed
	}
	return reply
}

var anyPicture = regexp.MustCompile(`图片[0-9]+`)

func tradeNames(reply, a, b string) string {
	return anyPicture.ReplaceAllStringFunc(reply, func(name string) string {
		switch name {
		case a:
			return b
		case b:
			return a
		}
		return name
	})
}

// unusedPhoto is the one photo of a person that a reply leaves out, of those
// just sent or, where a message has none, of the project; "" for more.
func unusedPhoto(reply string, seen map[string]pictureNote, sent []string) string {
	used, photo := core.AgentReferencedNames("", reply), ""
	for name, n := range seen {
		if n.Kind != "人物照" || len(sent) > 0 && !slices.Contains(sent, name) {
			continue
		}
		if photo != "" || slices.Contains(used, name) {
			return ""
		}
		photo = name
	}
	return photo
}

var (
	// faceBound is the picture a plan binds a face to.
	faceBound   = regexp.MustCompile(`("image"\s*:\s*"[@＠]?)(图片[0-9]+)(")`)
	personThere = regexp.MustCompile(`@(图片[0-9]+)(\s*(?:中的|里的|的)?\s*(?:人物|[男女](?:主角?|生|孩|子|人|士)|模特|主角|演员|长相|五官|脸|发型))`)
	personHere  = regexp.MustCompile(`((?:人物|[男女](?:主角?|生|孩|子|人|士)|模特|主角|演员|长相|五官|脸型|发型)[^，。；;、\n@]{0,10}?(?:以|用|参考|按照?|来自|沿用|为|是|[:：])\s*)@(图片[0-9]+)`)
)

// personFrom draws the people whom a reply takes from one picture from another.
func personFrom(reply, from, photo string) string {
	reply = faceBound.ReplaceAllStringFunc(reply, func(s string) string {
		if m := faceBound.FindStringSubmatch(s); m[2] == from {
			return m[1] + photo + m[3]
		}
		return s
	})
	reply = personThere.ReplaceAllStringFunc(reply, func(s string) string {
		if m := personThere.FindStringSubmatch(s); m[1] == from {
			return "@" + photo + m[2]
		}
		return s
	})
	return personHere.ReplaceAllStringFunc(reply, func(s string) string {
		if m := personHere.FindStringSubmatch(s); m[2] == from {
			return m[1] + "@" + photo
		}
		return s
	})
}

// picturesRight is that for a plan which still keeps to what the user said of
// each picture.
func (c *planCheck) picturesRight(reply, said string, holds func(string) bool) string {
	if len(misuses(reply, said, c.seen)) == 0 {
		return reply
	}
	if fixed := rightPictures(reply, said, c.seen, c.memory.Pictures, c.lastShown()); fixed != reply && holds(fixed) {
		return fixed
	}
	return reply
}

// lastShown is the plan the user was last shown, or had made, of this work,
// read once: what a picture was used for there is not asked about again.
func (c *planCheck) lastShown() string {
	if w := c.memory.Active(); c.shown == nil && w.JobID != "" {
		shown := ""
		if old, err := c.store.Job(c.ctx, w.JobID); err == nil && old.UserID == c.j.UserID && old.Input.Kind == "chat" && !old.Deleted && !old.Blocked && old.Input.SessionID == c.j.Input.SessionID {
			shown = old.Result
		} else if err == nil && old.UserID == c.j.UserID && old.Input.Kind != "chat" && !old.Deleted && !old.Blocked && old.Input.SessionID == c.j.Input.SessionID {
			shown = "```plan\n" + string(core.Data(map[string]string{"prompt": old.Input.Prompt})) + "\n```"
		}
		shown = core.WithoutTimes(shown) // as the model wrote it, which is what a fragment of it is matched to
		c.shown = &shown
	}
	if c.shown == nil {
		return ""
	}
	return *c.shown
}
