package web

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const narrator = "Game Master"

// word puts an event into words for this viewer.
func (v *view) word(e game.Event, line *Line) {
	line.From, line.FromName = v.from(e)
	line.Text, line.Mood = v.spans(e.Text), e.Mood
	switch e.Kind {
	case game.Speech:
		line.Text = v.spans(strings.Trim(e.Text, "“”\""))
		line.Quiet, line.Sung = len(e.To) > 0, e.Sung
	case game.Roll:
		line.Roll = &Roll{What: e.RolledFor(), Dice: e.Roll.Dice, Kept: e.Roll.Kept, Modifier: e.Roll.Modifier, Total: e.Roll.Total, Sides: e.Roll.Sides()}
		line.Text = nil
	case game.Move:
		line.From, line.FromName, line.Text = "", v.crowd(e.Who), nil
		line.How = game.NowAt(e.Place)
		if name := v.placeName(e.Place); name != "" {
			line.How = game.NowAt(name)
		}
		return
	case game.Dress:
		line.From, line.FromName, line.How, line.Text = "", v.crowd(e.Who), e.Text, nil
		return
	case game.Hurt, game.Dying, game.Afflict:
		v.bodily(e, line)
		return
	case game.Session:
		line.From, line.FromName, line.How, line.Text = "", "", "The session begins", nil
		if e.Closed {
			line.How = "The session ends"
		}
		return
	case game.Prologue:
		line.From, line.FromName, line.How, line.Text = "", "", e.Text, nil
		return
	case game.Beat:
		if !v.Private {
			line.Text = nil
		}
		return
	case game.Prompt:
		line.How = "asks " + v.names(e.Who)
		return
	case game.Enter:
		line.How = "brings in " + e.Name + ", known as “" + e.Voice + "”"
		return
	case game.Exit:
		line.How = "lets " + e.Voice + " go"
		return
	case game.Inner, game.Journal, game.Note, game.Ruling, game.Nudge:
		return
	}
	if v.everyone() {
		v.toTable(e, line)
	} else {
		v.toCharacter(e, line)
	}
	if e.Toward != "" {
		line.How = "to " + e.Toward
	}
}

func (v *view) from(e game.Event) (id, name string) {
	if e.Voice != "" && e.Actor == game.GM && e.Kind == game.Speech { // games from before everyone had their own player
		return game.GM, e.Voice
	}
	if e.Actor == "" || e.Actor == game.GM {
		return game.GM, narrator
	}
	return v.look.handle(e.Actor), v.name(e.Actor)
}

// toTable says who perceived something, for someone watching the whole table.
func (v *view) toTable(e game.Event, line *Line) {
	others := slices.DeleteFunc(e.Others(), v.unmet)
	line.Deaf = v.handles(v.stageWithout(append(others, e.Actor)))
	if line.Quiet {
		line.Aimed = v.handles(others)
	}
	missed := func(id string) bool { return id != e.Actor && !slices.Contains(others, id) }
	switch {
	case len(others) > 1 && !slices.ContainsFunc(v.state.Present(), missed):
		line.How = "to everyone"
	case len(others) > 2 && len(line.Deaf) == 0 && !slices.ContainsFunc(others, v.offStage):
		line.How = "to everyone here"
	case len(others) > 0:
		line.How = "to " + v.names(others)
	case line.Quiet:
		line.How = "to " + strings.Join(e.To, ", ")
	case e.Kind == game.Speech:
		line.How = "alone"
	case e.Actor != game.GM:
		line.How = "nobody else"
	}
}

// toCharacter says only what the character can tell: who a whisper was between,
// and what they did unseen. Whoever else took in something said aloud isn't
// theirs to know, and nor is whether someone they whispered to was there.
func (v *view) toCharacter(e game.Event, line *Line) {
	mine := e.Actor == v.As
	switch {
	case line.Quiet && mine:
		line.How = "to " + strings.Join(e.To, ", ")
		var aimed []string
		for _, id := range v.stage.People {
			if id != v.As && slices.ContainsFunc(e.To, func(to string) bool { return campaign.Goes(to, v.name(id)) }) {
				aimed = append(aimed, id)
			}
		}
		line.Aimed, line.Deaf = v.handles(aimed), v.handles(v.stageWithout(append(aimed, v.As)))
	case line.Quiet:
		heard := append([]string{v.As}, slices.DeleteFunc(e.Others(), func(id string) bool { return id == v.As })...)
		line.How = "to " + v.names(heard)
		line.Aimed, line.Deaf = v.handles(heard), v.handles(v.stageWithout(append(heard, e.Actor)))
	case mine && len(e.Others()) == 0 && (e.Kind == game.Action || e.Kind == game.Attempt):
		line.How = "nobody else"
		line.Deaf = v.handles(v.stageWithout([]string{v.As}))
	}
}

func (v *view) offStage(id string) bool { return !slices.Contains(v.stage.People, id) }

func (v *view) stageWithout(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(v.stage.People), func(id string) bool { return slices.Contains(ids, id) })
}

// name is what this viewer knows someone as.
func (v *view) name(id string) string {
	i := slices.IndexFunc(v.people, func(k known) bool { return k.id == id })
	if i >= 0 {
		return v.people[i].name
	}
	if c, ok := v.campaign.Character(id); ok {
		return c.Name
	}
	if role, ok := v.state.Cast[id]; ok && v.Private {
		return role.Called
	}
	return "someone"
}

func (v *view) names(ids []string) string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, v.name(id))
	}
	return strings.Join(all, ", ")
}

// crowd names the first few of a crowd and counts the rest, for a caption.
func (v *view) crowd(ids []string) string {
	const most = 4
	if len(ids) <= most+1 {
		return v.names(ids)
	}
	return fmt.Sprintf("%s and %d others", v.names(ids[:most]), len(ids)-most)
}

// Span is a stretch of text. One with a person in it is their name, and a
// written one was set apart with asterisks: an inscription, a letter, a stress.
type Span struct {
	Text    string `json:"t"`
	Person  string `json:"p,omitempty"`
	Written bool   `json:"w,omitempty"`
}

type spelling struct {
	runes    []rune
	person   string
	ordinary bool // also a word of the language, so not trusted to start a sentence
}

// spell lists the spellings of everyone this viewer can name, longest first. One
// that two people share is nobody's.
func (v *view) spell() []spelling {
	owners := map[string][]string{}
	for _, k := range v.people {
		name := k.name
		if c, ok := v.campaign.Character(k.id); ok {
			name = c.FullName
		}
		for _, s := range campaign.Spellings(name) {
			owners[s] = append(owners[s], k.id)
		}
	}
	var all []spelling
	for s, ids := range owners {
		if len(ids) == 1 {
			all = append(all, spelling{runes: []rune(straight(s)), person: v.look.handle(ids[0]), ordinary: v.look.words[strings.ToLower(s)]})
		}
	}
	slices.SortFunc(all, func(a, b spelling) int {
		if len(a.runes) != len(b.runes) {
			return len(b.runes) - len(a.runes)
		}
		return slices.Compare(a.runes, b.runes)
	})
	return all
}

func straight(s string) string { return strings.ReplaceAll(s, "’", "'") }

var written = regexp.MustCompile(`\*+([^*]+)\*+`)

// spans marks out the names and the written parts of a text.
func (v *view) spans(text string) []Span {
	var all []Span
	from := 0
	for _, m := range written.FindAllStringSubmatchIndex(text, -1) {
		all = append(all, v.named(text[from:m[0]], false)...)
		all = append(all, v.named(text[m[2]:m[3]], true)...)
		from = m[1]
	}
	return append(all, v.named(text[from:], false)...)
}

func (v *view) named(text string, written bool) []Span {
	runes, plain := []rune(text), []rune(straight(text))
	var all []Span
	from := 0
	for i := 0; i < len(plain); {
		s, ok := v.spellingAt(plain, i)
		if !ok {
			i++
			continue
		}
		if i > from {
			all = append(all, Span{Text: string(runes[from:i]), Written: written})
		}
		i += len(s.runes)
		all = append(all, Span{Text: string(runes[i-len(s.runes) : i]), Person: s.person, Written: written})
		from = i
	}
	if from < len(runes) {
		all = append(all, Span{Text: string(runes[from:]), Written: written})
	}
	return all
}

func (v *view) spellingAt(text []rune, i int) (spelling, bool) {
	if !unicode.IsUpper(text[i]) || (i > 0 && inWord(text[i-1])) {
		return spelling{}, false
	}
	for _, s := range v.spellings {
		end := i + len(s.runes)
		if end > len(text) || !slices.Equal(text[i:end], s.runes) || !endsWord(text[end:]) {
			continue
		}
		if s.ordinary && startsSentence(text[:i]) {
			continue
		}
		return s, true
	}
	return spelling{}, false
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '-' }

// endsWord allows a possessive, and nothing else that would make it another word.
func endsWord(rest []rune) bool {
	if len(rest) > 1 && rest[0] == '\'' && rest[1] == 's' {
		rest = rest[2:]
	}
	if len(rest) > 0 && rest[0] == '\'' {
		rest = rest[1:]
	}
	return len(rest) == 0 || !(unicode.IsLetter(rest[0]) || unicode.IsDigit(rest[0]))
}

func startsSentence(before []rune) bool {
	s := strings.TrimRight(string(before), " \t\n“\"'‘(")
	return s == "" || strings.ContainsAny(s[len(s)-1:], ".!?:") || strings.HasSuffix(s, "…")
}
