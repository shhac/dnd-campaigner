package game

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file has one of the party pass for somebody else. To whoever doesn't know
// better, that's another person altogether: another id, with a name and a past of its
// own. What happens is recorded as it is, and rewritten for each of them by For.

// guisePrefix marks who one of the party is taken for. What follows is what people
// call them, so an id says its own name.
const guisePrefix = "guise/"

// Guise is who somebody is taken for.
type Guise struct {
	As    string   `json:"as"`              // what whoever doesn't know them would call them
	Names []string `json:"names"`           // what they really go by
	Knows []string `json:"knows,omitempty"` // and who sees through it
}

// ID is who this is, to anybody who doesn't know better.
func (g Guise) ID() string { return guisePrefix + g.As }

func (g Guise) fools(by string) bool { return !slices.Contains(g.Knows, by) }

// InGuise is what the person that somebody is taken for is called, and whether an id
// is of one.
func InGuise(id string) (string, bool) { return strings.CutPrefix(id, guisePrefix) }

// Beheld is who somebody takes another to be.
func (s State) Beheld(by, id string) string { return beheld(s.Guises, by, id) }

func beheld(guises map[string]Guise, by, id string) string {
	if g, ok := guises[id]; ok && by != GM && by != "" && by != id && g.fools(by) {
		return g.ID()
	}
	return id
}

// BeheldAll is that for several people.
func (s State) BeheldAll(by string, ids []string) []string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, s.Beheld(by, id))
	}
	return all
}

// Behind is who somebody really is.
func (s State) Behind(id string) string {
	for who, g := range s.Guises {
		if g.ID() == id {
			return who
		}
	}
	return id
}

// Follow applies an event, and has a list of people somebody had in mind keep up with
// it: when they see who somebody is, that's who was there all along.
func (s *State) Follow(by string, e Event, ids []string) []string {
	about := slices.Concat([]string{e.Actor, e.Owner}, e.Who)
	before := s.BeheldAll(by, about)
	s.Apply(e)
	if !e.Witnessed(by) {
		return ids
	}
	ids = slices.Clone(ids)
	for i, was := range before {
		if now := s.Beheld(by, about[i]); now != was {
			for n := range ids {
				if ids[n] == was {
					ids[n] = now
				}
			}
		}
	}
	return ids
}

// guised keeps up with who passes for whom. Whoever saw through somebody once does
// again when they go about as the same person.
func (s *State) guised(e Event) {
	switch {
	case e.Kind == Dress:
		for _, id := range e.Who {
			// Whoever took them for somebody else before only sees that person change.
			saw := slices.DeleteFunc(slices.Clone(e.SeenBy), func(by string) bool { return s.Beheld(by, id) != id })
			delete(s.Guises, id)
			if e.Guise == nil {
				continue
			}
			g := *e.Guise
			key := id + "\n" + g.As
			g.Knows = union(s.known[key], saw, []string{id})
			s.known[key], s.Guises[id] = g.Knows, g
		}
	case e.Kind == Recognised:
		s.seenThrough(e.Owner, e.Who)
	case e.Kind == Speech && e.Name != "":
		s.seenThrough(e.Actor, e.SeenBy)
	}
}

func (s *State) seenThrough(id string, by []string) {
	if g, ok := s.Guises[id]; ok {
		g.Knows = union(g.Knows, by)
		s.known[id+"\n"+g.As], s.Guises[id] = g.Knows, g
	}
}

func union(lists ...[]string) []string {
	all := slices.Concat(lists...)
	slices.Sort(all)
	return slices.Compact(all)
}

// ownWords are the kinds whose text is somebody's own, and isn't put into other
// words: a name said aloud is heard, and the GM is asked first about one of its own.
var ownWords = []Kind{Speech, Narration, Prompt, Described, Altered, Journal, Noted, Note, Inner, Kept, Nudge, Recap, Changed, Aside, Promised, Reached, Grew}

// For is an event as somebody perceives it who may take one of the party for somebody
// else. It goes through everything the event holds, so that a field added later can't
// give away what the others keep.
func (e Event) For(by string) Event {
	e = e.heardOnly(by)
	fooled := map[string]Guise{}
	for id, g := range e.Guises {
		if beheld(e.Guises, by, id) != id {
			fooled[id] = g
		}
	}
	if len(fooled) == 0 {
		return e
	}
	// Whoever says what they do in words of their own may be as wrong about them, and
	// then means the person they know.
	sees := GM
	if slices.Contains([]Kind{Action, Attempt, Move, Wish, Ready}, e.Kind) {
		sees = e.Actor
	}
	var fields map[string]any
	raw, err := json.Marshal(e)
	if err == nil {
		err = json.Unmarshal(raw, &fields)
	}
	if err != nil {
		return Event{Seq: e.Seq, At: e.At, Kind: e.Kind, SeenBy: e.SeenBy}
	}
	for _, own := range []string{"guises", "guise", "told", "voice", "name", "kind"} {
		delete(fields, own)
	}
	for name, value := range fields {
		plain := name == "text" && slices.Contains(ownWords, e.Kind)
		fields[name] = mapped(value, func(s string) string {
			for id, g := range fooled {
				switch {
				case s == id:
					return g.ID()
				case !plain && beheld(e.Guises, sees, id) == id:
					s = Renamed(s, g.Names, g.As)
				case name == "text" && e.Kind == Speech && beheld(e.Guises, e.Actor, id) == id:
					s = renamedAmid(s, g)
				}
			}
			return s
		})
	}
	var seen Event
	if raw, err = json.Marshal(fields); err == nil {
		err = json.Unmarshal(raw, &seen)
	}
	if err != nil {
		return Event{Seq: e.Seq, At: e.At, Kind: e.Kind, SeenBy: e.SeenBy}
	}
	seen.Kind, seen.At, seen.Voice, seen.Told, seen.Name = e.Kind, e.At, e.Voice, e.Told, e.Name
	if g, ok := fooled[e.Actor]; ok {
		seen.Voice = g.As
	}
	return seen
}

// mapped puts every string in something decoded from JSON through a function.
func mapped(value any, by func(string) string) any {
	switch v := value.(type) {
	case string:
		return by(v)
	case []any:
		for i := range v {
			v[i] = mapped(v[i], by)
		}
	case map[string]any:
		for name, inside := range v {
			delete(v, name)
			v[by(name)] = mapped(inside, by)
		}
	}
	return value
}

// renamedAmid is Renamed for what's done in the middle of some words, and not for the
// words: a name said aloud is heard.
func renamedAmid(text string, g Guise) string {
	return amid.ReplaceAllStringFunc(text, func(done string) string { return Renamed(done, g.Names, g.As) })
}

// Renamed has a text call somebody something else, wherever it has one of their
// names. The longest are looked for first.
func Renamed(text string, names []string, as string) string {
	names = slices.Clone(names)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	var out strings.Builder
	for at := 0; at < len(text); {
		name := ""
		if before, _ := utf8.DecodeLastRuneInString(text[:at]); at == 0 || !unicode.IsLetter(before) {
			for _, n := range names {
				after, _ := utf8.DecodeRuneInString(text[at+min(len(n), len(text)-at):])
				if n != "" && strings.HasPrefix(text[at:], n) && !unicode.IsLetter(after) {
					name = n
					break
				}
			}
		}
		if name != "" {
			out.WriteString(starting(out.String(), as))
			at += len(name)
			continue
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		out.WriteString(text[at : at+size])
		at += size
	}
	return out.String()
}

// starting is a name with a capital letter if a sentence starts with it.
func starting(before, name string) string {
	before = strings.TrimRight(before, " \n“\"")
	if before != "" && !strings.ContainsAny(before[len(before)-1:], ".!?") {
		return name
	}
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(first)) + name[size:]
}
