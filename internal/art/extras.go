package art

import (
	"cmp"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
)

// Ages are how old someone looks, as near as a stranger would guess.
var Ages = []string{"child", "young", "grown", "middle-aged", "old"}

// Sexes are what a stranger would take someone for.
var Sexes = []string{"man", "woman", "neither"}

const (
	extras = "extras/"
	// alike is how many words two descriptions have to share before one picture
	// can stand for the other.
	alike = 2
)

// Looks is how somebody the Game Master has made up would strike a stranger.
type Looks struct {
	People   string `json:"people"`
	Sex      string `json:"sex"`
	Age      string `json:"age"`
	Build    string `json:"build"`
	Hair     string `json:"hair"`
	Skin     string `json:"skin"`
	Clothes  string `json:"clothes"`
	Striking string `json:"striking"` // anything nobody could miss
}

// Shows is a description in the words that tags use.
func (w Looks) Shows() map[string]string {
	shows := map[string]string{"kind": w.People + " " + w.Sex, "age": w.Age, "build": w.Build, "hair": w.Hair, "skin": w.Skin, "clothes": w.Clothes, "marks": w.Striking}
	for key, text := range shows {
		shows[key] = strings.Trim(strings.TrimSpace(text), ".")
	}
	return shows
}

// Extras are the pictures of people drawn for their looks alone, who can stand
// for anybody of that description. They have no names, only numbers.
func (g Gallery) Extras() []string {
	if g.mu == nil {
		return nil
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	var all []string
	for _, key := range slices.Sorted(maps.Keys(g.pictures)) {
		if id, ok := strings.CutSuffix(key, "/"+Usual+"/"+Neutral); ok && strings.HasPrefix(id, extras) {
			all = append(all, id)
		}
	}
	return all
}

// Extra is one of them.
func (g Gallery) Extra(id string) (Picture, bool) {
	if !strings.HasPrefix(id, extras) {
		return Picture{}, false
	}
	return g.Of(id, Usual, Neutral)
}

// Suiting are the extras who could be mistaken for someone at a glance, the
// likest first. Close is how many of those are near enough to use unasked.
func (g Gallery) Suiting(want Looks, taken func(id string) bool) (ids []string, close int) {
	likeness := map[string]int{}
	for _, id := range g.Extras() {
		p, _ := g.Extra(id)
		if taken(id) || !p.passes(want) {
			continue
		}
		for _, of := range []string{"build", "hair", "skin", "clothes"} {
			likeness[id] += shared(want.Shows()[of], p.Shows[of])
		}
		ids = append(ids, id)
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(likeness[b], likeness[a]) })
	for _, id := range ids {
		if likeness[id] >= alike {
			close++
		}
	}
	return ids, close
}

func (p Picture) passes(want Looks) bool {
	if fold(p.Shows["kind"]) != fold(want.People+" "+want.Sex) || p.Shows["age"] != want.Age {
		return false
	}
	return strings.TrimSpace(want.Striking) == "" || shared(want.Striking, p.Shows["marks"]) > 0
}

// Description says who is in a picture, as a stranger would.
func (p Picture) Description() string { return Describe(p.Shows) }

// Describe puts tags into words.
func Describe(shows map[string]string) string {
	parts := []string{strings.TrimSpace(shows["age"] + " " + shows["kind"])}
	for _, of := range []struct{ key, before, after string }{
		{"build", "", ""}, {"hair", "hair ", ""}, {"skin", "", " skin"}, {"clothes", "wearing ", ""}, {"carrying", "carrying ", ""}, {"marks", "", ""},
	} {
		if seen := shows[of.key]; seen != "" && !slices.Contains([]string{"none", "nothing"}, seen) {
			parts = append(parts, of.before+seen+of.after)
		}
	}
	return strings.Join(parts, "; ")
}

func fold(s string) string { return strings.Join(plain(s), " ") }

func plain(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// shared is how many telling words two descriptions have in common.
func shared(a, b string) int {
	in := plain(b)
	found := map[string]bool{}
	for _, w := range plain(a) {
		if len(w) > 2 && !slices.Contains(filler, w) && slices.Contains(in, w) {
			found[w] = true
		}
	}
	return len(found)
}

var filler = strings.Fields("and the with over under her his its their one two for from round into out off very quite rather little bit like hair skin eyes wearing carrying clothes has who")
