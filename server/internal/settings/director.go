package settings

import (
	"regexp"
	"strings"
)

// Director is who gets the Agent's loop (package director), as set in
// 服务接入配置 → 对话模型.
type Director struct {
	All    bool
	Users  []string // phone numbers or user ids
	Thinks string   // how much the model reasons before it answers: low, high or not ("")
	Reads  bool     // it reads its plan over before the user gets it
}

// phone is a number as people write one: +86 139 1234 5678.
var phone = regexp.MustCompile(`(^|[,，、;；\s])(?:\+?86[- ]?)?(1[0-9]{2})[- ]?([0-9]{4})[- ]?([0-9]{4})\b`)

// DirectorOf reads it. Nobody gets it until it is switched on.
func DirectorOf(v Values) Director {
	d := Director{All: v["AGENT_DIRECTOR"] == "all", Thinks: v.Get("AGENT_DIRECTOR_THINK", "low"), Reads: v.Get("AGENT_DIRECTOR_READ", "on") == "on"}
	if d.Thinks == "off" {
		d.Thinks = ""
	}
	if v["AGENT_DIRECTOR"] == "some" {
		d.Users = strings.FieldsFunc(phone.ReplaceAllString(v["AGENT_DIRECTOR_USERS"], "$1$2$3$4"), func(r rune) bool { return strings.ContainsRune(",，、;； \t\n", r) })
	}
	return d
}
