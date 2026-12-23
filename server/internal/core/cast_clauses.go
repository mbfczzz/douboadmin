package core

import (
	"regexp"
	"slices"
	"strings"
)

// styleVerb opens a direction on someone's look.
const styleVerb = `(?:保留|沿用|只换|仅换|只替换|仅替换|` + lookNever + `(?:保留|沿用|` + lookChange + `))`

var styleAfterRole = regexp.MustCompile(`^(.+?)(?:的|也|都|全都)*(` + styleVerb + `.+|(?:原片)?` + lookList +
	`[^男女和与及、]{0,6}?(?:不变|也换|跟随图片|按图|原样|照旧|保留|` + lookNever + lookChange + `(?:掉|了)?|` + lookPhoto + `.*))$`)
var styleBeforeRole = regexp.MustCompile(`^(` + styleVerb + `)(.+?)的((?:原片|原)?(?:` + lookList + `|脸|人脸|面部|五官))$`)

// Match entire names. "女生" must not inherit a request for "眼镜女生".
func roleStyle(part string) ([]string, string) {
	if m := styleBeforeRole.FindStringSubmatch(part); m != nil {
		return castSplit.Split(m[2], -1), m[1] + m[3]
	}
	if m := styleAfterRole.FindStringSubmatch(part); m != nil {
		return castSplit.Split(m[1], -1), strings.ReplaceAll(m[2], "保持不变", "不变")
	}
	return nil, part
}

// A kept actor can have a styling instruction without the words 保持原样.
// Do not turn it into a shared preference for the actors being replaced.
func (e EditInstructions) unselectedActorStyle(part string) bool {
	if strings.ContainsAny(part, "@＠") || !revisesAppearance(part) && garmentLook.says(part) == 0 {
		return false
	}
	names, _ := roleStyle(leadRole.Replace(Compact(part)))
	for _, name := range names {
		role := portraitRole(name)
		if !castActorName.MatchString(role) {
			return false
		}
		for _, p := range e.people {
			if strings.Contains(leadRole.Replace(p.Role), role) || sameDialogueRole(role, p.Role) || sameActor(role, p.Role) {
				return false
			}
		}
	}
	return len(names) > 0
}

// strangers is the names by someone's look in a text that mean nobody
// replaced: they stay as they are, or whoever they could mean goes by another
// name there ("女主换成@图片1，口罩女生的衣服不变").
func strangers(text string, people []faceReference) (names []string) {
	if !lookCalled.MatchString(text) {
		return nil
	}
	parts := clauses(directions(leadRole.Replace(text)))
	for _, part := range parts {
		for _, name := range lookCalled.FindAllString(part, -1) {
			mine := func(p faceReference) bool {
				role, bare := leadRole.Replace(p.Role), strings.ReplaceAll(name, "的", "")
				return strings.Contains(role, bare) || strings.Contains(bare, role)
			}
			swapped := func(s string) bool { return strings.Contains(s, name) && len(pictureRefs(s)) > 0 }
			if slices.Contains(names, name) || slices.ContainsFunc(people, mine) || slices.ContainsFunc(parts, swapped) {
				continue
			}
			maybe := func(p faceReference) bool {
				return !otherSex(p.Role, name) && !slices.ContainsFunc(parts, func(s string) bool {
					refs := pictureRefs(s)
					photo := anyActor.MatchString(s) && len(refs) > 0 && (p.Image == "" || slices.Contains(refs, strings.TrimPrefix(p.Image, "@")))
					return !strings.Contains(s, name) && (photo || hasName(s, leadRole.Replace(p.Role)))
				})
			}
			if keptNote(part) && !ofLook(part, styleWords) || !slices.ContainsFunc(people, maybe) {
				names = append(names, name)
			}
		}
	}
	return names
}

var (
	// looseName is what people call the one woman or man replaced.
	looseName = regexp.MustCompile(`吉他|其[他它余]的?人?|[男女]主持人|(?:身?[穿戴]着?)?` + lookCalled.String() + `|[这那]?[个位名]?小?(?:[男女](?:主[角播]?|人|子|生|孩子?|士|的)|美女|姑娘|小姐姐|帅哥|小哥哥?|[她他])`)
	bySex     = strings.NewReplacer("她", "女", "姑娘", "女", "小姐姐", "女", "他", "男", "帅哥", "男", "小哥", "男")
	bothOf    = strings.NewReplacer("男女主角", "大家", "男女主", "大家", "他们", "大家", "她们", "大家")
	notLoose  = regexp.MustCompile(`^(?:吉他|其|.主持人)`)
	// anyRole tells nothing of who it is.
	anyRole = regexp.MustCompile(`^(?:主体|主角|人物?|模特|主播|博主|达人|演员|主持人)$`)
	// leadRoles are the names of whom a video is mostly on.
	leadRoles = regexp.MustCompile(`^[男女]?(?:主体|主角|模特儿?|主播|演员)$`)
)

var (
	opener   = regexp.MustCompile(opening + `(?P<she>` + looseName.String() + `)(?P<rest>$|[^们人].*)`)
	theyOnly = regexp.MustCompile(`^(?:让|把|将)?[她他]`)
)

// forAll is said of everyone replaced ("衣服都不变"), not of her hair and
// clothes ("头发和衣服都不变").
var forAll = regexp.MustCompile(`所有|全员|大家|每个|各自|[两二三]个?人|^` + lookWords + `[也全]*都`)

// castClauses tells who each clause of a note is about. One on the look
// without a name follows the person before it when the note goes person by
// person ("女主换成@图片1，衣服不变，男主换成@图片2", "女主只换脸，衣服别换");
// else it is everyone's. scoped: someone has a direction of their own.
func (e EditInstructions) castClauses(text string) (byRole map[string][]string, shared []string, scoped bool) {
	byRole = map[string][]string{}
	var roles, last, seen []string
	for _, p := range e.people {
		roles = append(roles, leadRole.Replace(p.Role))
	}
	clauses := splitOutsideQuotes(leadRole.Replace(directions(text)), subjectSeparators)
	styled := false // the clause before was on their look, not only the swap
	for i, clause := range clauses {
		part := Compact(clause)
		if e.unselectedActorStyle(part) {
			last = nil
			continue
		}
		names, rule := roleStyle(part)
		whose := slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(roles, portraitRole(name)) })
		if len(whose) > 0 {
			last, styled, scoped = whose, true, true
		} else if whose, rule = namedIn(part, roles), part; len(whose) > 0 {
			last, styled = whose, styled || lookNote(part) || garmentLook.says(part) > 0 // "女主的衣服保留原片"
		} else if len(last) > 0 && (lookNote(part) || garmentLook.says(part) > 0 || containsAny(part, "整个人", "整人", "全身", "整套")) {
			next := slices.ContainsFunc(namedIn(strings.Join(clauses[i+1:], "，"), roles), func(role string) bool { return !slices.Contains(seen, role) })
			if next || styled && !forAll.MatchString(part) {
				whose, styled, scoped = last, true, true
			}
		}
		for _, name := range whose {
			byRole[portraitRole(name)] = append(byRole[portraitRole(name)], rule)
		}
		if seen = append(seen, whose...); len(whose) == 0 {
			shared = append(shared, part)
		}
	}
	return byRole, shared, scoped
}

// namedIn is the roles a text names, "眼镜女生" never read as "女生" too.
func namedIn(text string, roles []string) (found []string) {
	longest := slices.SortedFunc(slices.Values(roles), func(a, b string) int { return len(b) - len(a) })
	for _, role := range longest {
		if hasName(text, role) {
			found = append(found, role)
			text = strings.ReplaceAll(text, role, "…")
		}
	}
	return found
}
