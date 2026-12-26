package art

import (
	"cmp"
	"slices"
	"strings"
)

// Outfit is something someone has been drawn wearing.
type Outfit struct {
	Look    string
	For     string // what it's worn for, to go after "dressed"
	Clothes string
}

// Wardrobe is what someone has of their own to wear, their usual clothes first.
func (g Gallery) Wardrobe(id string) []Outfit {
	return slices.DeleteFunc(g.Drawn(id), func(o Outfit) bool { return strings.HasPrefix(o.Look, Worn) })
}

// Drawn is everything someone has been drawn wearing: what they have of their own,
// and whatever else anybody has put them in during a game.
func (g Gallery) Drawn(id string) []Outfit {
	if !strings.Contains(id, "/") {
		id = "party/" + id
	}
	if g.mu == nil {
		return nil
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	var all []Outfit
	for name, p := range g.pictures {
		if p.Look != Before && name == id+"/"+p.Look+"/"+Neutral {
			all = append(all, Outfit{Look: p.Look, For: p.For, Clothes: p.Shows["clothes"]})
		}
	}
	slices.SortFunc(all, func(a, b Outfit) int {
		return cmp.Or(unusual(a)-unusual(b), strings.Compare(a.Look, b.Look))
	})
	return all
}

func unusual(o Outfit) int {
	if o.Look == Usual {
		return 0
	}
	return 1
}

// Fitting is somebody to be drawn in clothes of their own choosing.
type Fitting struct {
	Face    string // whose pictures show them
	Picture string // how they usually look
	Look    string // what the outfit is to be called
	Clothes string // and what it is
	Shows   map[string]string
	// From is the description that their usual picture was drawn from, and Sum tells
	// when that changes.
	From, Sum string
}

// Outfit is one of the things someone has been drawn wearing.
func (g Gallery) Outfit(id, look string) (Outfit, bool) {
	all := g.Wardrobe(id)
	i := slices.IndexFunc(all, func(o Outfit) bool { return o.Look == look })
	if i < 0 {
		return Outfit{}, false
	}
	return all[i], true
}
