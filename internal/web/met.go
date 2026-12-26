package web

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// known is somebody this viewer has met, by what they last heard them called.
type known struct {
	id, name, colour string
	face             string // whose pictures show them
	party            bool
	look, clad       string   // what they had on when last seen, and in words if that isn't what they're drawn in
	worn             []string // everything this viewer has seen them in, which older lines still show
}

// meet is what an event teaches this viewer about whoever acts in it. People
// outside the party are known only once they've been seen to do something, so
// that a name isn't given away and nobody hidden is.
func (v *view) meet(e game.Event) {
	if e.Actor == "" || e.Actor == game.GM {
		return
	}
	name := v.called(e)
	c, party := v.campaign.Character(e.Actor)
	if party {
		name = c.Name
	}
	v.learn(known{id: e.Actor, name: name, face: v.face(e.Actor), party: party})
}

// face is whose pictures show someone: their own, or an extra's.
func (v *view) face(id string) string {
	return v.look.gallery.Face(id, v.state.Faces[id])
}

// called is what this viewer knows someone outside the party as, by the end of
// what they're doing. The whole table knows whatever anyone in the party does.
func (v *view) called(e game.Event) string {
	viewers := []string{v.As}
	if v.Everyone() {
		viewers = v.state.Present()
	}
	for _, who := range viewers {
		if e.Name != "" && e.Kind == game.Speech && e.Witnessed(who) {
			return e.Name
		}
		if name := e.Told[who]; name != "" {
			return name
		}
	}
	return e.Voice
}

func (v *view) meetStage() {
	for _, id := range v.stage.People {
		if c, ok := v.campaign.Character(id); ok {
			v.learn(known{id: id, name: c.Name, face: id, party: true})
		}
		if as, ok := game.InGuise(id); ok {
			v.learn(known{id: id, name: as, face: id})
		}
	}
}

// wears is what this viewer last saw someone in. Clothes changed out of sight
// aren't noticed until the two are together again.
func (v *view) wears(k known) (look, clad string) {
	together := v.placeOf(k.id) == v.placeOf(v.As) && slices.Contains(v.stage.People, k.id)
	if !v.Everyone() && k.id != v.As && !together {
		return k.look, k.clad
	}
	if _, posing := game.InGuise(k.id); posing {
		return k.look, v.state.Clad[v.state.Behind(k.id)]
	}
	if _, here := v.state.Cast[k.id]; !here && !k.party {
		return k.look, k.clad
	}
	return v.outfit(k), v.state.Clad[k.id]
}

// outfit is what someone really has on, as far as it has been drawn.
func (v *view) outfit(k known) string {
	wearing := v.state.Wearing[k.id]
	if v.state.Past == game.Telling && wearing == "" {
		wearing = art.Before
	}
	if _, drawn := v.look.gallery.Of(k.face, wearing, art.Neutral); !drawn {
		return art.Usual
	}
	return wearing
}

// changed is everyone this viewer knows whom the page should draw differently
// from now on.
func (v *view) changed() []Person {
	var all []Person
	for _, k := range slices.Clone(v.people) {
		k.face = v.face(k.id)
		k.look, k.clad = v.wears(k)
		v.learn(k)
		p := v.person(k)
		if last, sent := v.sent[k.id]; sent && reflect.DeepEqual(last, p) {
			continue
		}
		v.sent[k.id] = p
		all = append(all, p)
	}
	return all
}

func (v *view) learn(k known) {
	i := v.find(k.id)
	if i < 0 {
		k.colour, k.look = v.colour(k), art.Usual
		if v.state.Past == game.Telling {
			k.look = v.outfit(k)
		}
		v.people = append(v.people, k)
		i = len(v.people) - 1
	}
	before := v.people[i]
	if k.look == "" { // this is only about who they are
		k.clad = before.clad
	}
	k.colour, k.look, k.worn = before.colour, cmp.Or(k.look, before.look), before.worn
	if !slices.Contains(k.worn, k.look) {
		k.worn = append(slices.Clone(k.worn), k.look)
	}
	v.people[i] = k
	if len(before.worn) == 0 || before.name != k.name {
		v.spellings = v.spell()
	}
}

// colour is a party member's own, or the next one kept for people outside it.
func (v *view) colour(k known) string {
	if k.party {
		return v.look.party[k.id]
	}
	outsiders := 0
	for _, p := range v.people {
		if !p.party {
			outsiders++
		}
	}
	return v.look.theme.Others[outsiders%len(v.look.theme.Others)]
}

func (v *view) person(k known) Person {
	p := Person{ID: v.look.handle(k.id), Name: k.name, Party: k.party, Colour: k.colour, Known: v.learnt.About[k.id].Known, Here: v.learnt.About[k.id].Here, Seems: v.learnt.About[k.id].Seems, Promises: v.promises(k.id), Wondering: v.wondering(k.id), Notes: v.regards(k.id), Deeds: v.deeds(k.id), Clad: k.clad}
	if drawn, ok := v.look.gallery.Of(k.face, k.look, art.Neutral); ok {
		p.Look, p.Head = k.look, &drawn.Head
		p.Moods = v.look.gallery.MoodsOf(k.face, k.look)
	}
	p.Down, p.Dead, p.Conditions = v.learnt.Down(k.id), slices.Contains(v.learnt.Dead, k.id), v.conditions(k.id)
	c, ok := v.campaign.Character(k.id)
	if !ok {
		return p
	}
	p.Guise = v.learnt.Guises[k.id].As
	p.Looks = body(v.campaign.Appearance(k.id).Text)
	if v.Counts(k.id) {
		p.Numbers = numbers(c, v.state, v.Secrets())
		if v.Secrets() {
			p.Numbers.Money, p.Numbers.Things, p.Numbers.Gone = v.campaign.Money.Wealth(c.Purse(v.learnt)), v.learnt.Things[k.id], v.learnt.Parting[k.id]
			p.Numbers.Learnt = v.learnt.Lessons[k.id]
		}
	}
	return p
}

// numbers leaves out the class unless its owner is looking, since it can be the
// secret itself: a deserter's says so.
func numbers(c campaign.Character, s game.State, private bool) *Numbers {
	n := &Numbers{Level: c.Fact("Level"), Armour: c.Fact("Armor Class"), HitPoints: c.Points(s), Abilities: c.Sheet.Abilities}
	if private {
		n.Class, n.Skills = c.Fact("Class"), c.Sheet.Skills
		for _, what := range c.Sheet.Counts {
			now := c.Count(s, what)
			_, heals := c.Sheet.Cured(what.Name) // which has a way of its own to be used
			n.Counts = append(n.Counts, Count{Name: now.Name, Now: now.Now, Of: now.Of, Use: what.Usable() && !heals})
		}
	}
	return n
}

// body is a page without its heading.
func body(text string) string {
	if rest, ok := strings.CutPrefix(text, "# "); ok {
		_, text, _ = strings.Cut(rest, "\n")
	}
	return strings.TrimSpace(text)
}

// find is where somebody is among the people this viewer has met, or -1.
func (v *view) find(id string) int {
	return slices.IndexFunc(v.people, func(k known) bool { return k.id == id })
}

func (v *view) knows(id string) bool { return v.find(id) >= 0 }

// unmet is somebody outside the party who has never shown themselves, and unseen
// is one who hasn't since they got where they are. One of the party goes unseen
// only until their arrival has been described.
func (v *view) unmet(id string) bool { return !v.campaign.InParty(id) && !v.knows(id) }
func (v *view) unseen(id string) bool {
	if v.campaign.InParty(id) {
		return v.arriving[id]
	}
	_, posing := game.InGuise(id) // who came in like anybody else
	return !posing && !v.seen[id]
}

// around is who in the party this viewer could choose to be. Somebody looking
// through a character's eyes is offered only people that character has met, so
// that nobody's arrival is given away.
func (v *view) around() []string {
	present := v.campaign.Playing(v.state)
	if v.Everyone() {
		return present
	}
	if !slices.Contains(present, v.As) { // they have died, and whoever was watching may still turn away
		present = append(slices.Clone(present), v.As)
	}
	return slices.DeleteFunc(slices.Clone(present), func(id string) bool { return id != v.As && !v.knows(id) })
}

// met is whose pictures show the person a handle means, if this viewer has met
// them. Only then may they have one, unless they are choosing whom to play.
func (v *view) met(handle, look string) (string, bool) {
	if i := slices.IndexFunc(v.around(), func(id string) bool { return v.look.handle(id) == handle }); i >= 0 && look == art.Usual && v.Everyone() {
		return v.around()[i], true
	}
	i := slices.IndexFunc(v.people, func(k known) bool { return v.look.handle(k.id) == handle })
	if i < 0 || !slices.Contains(v.people[i].worn, look) {
		return "", false
	}
	return v.people[i].face, true
}
