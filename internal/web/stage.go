package web

import (
	"cmp"
	"maps"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// notice is when this viewer finds out who is around. The log doesn't tell those
// left behind when someone has slipped away, so a character notices when the GM next
// describes something, or when they go somewhere themselves.
func (v *view) notice(e game.Event, shown bool) {
	if e.Kind == game.Recap {
		if shown {
			v.lookBack(e)
		}
		return
	}
	if v.recalling && shown {
		v.recalling, v.longAgo = false, false
		v.lookAround(cmp.Or(v.As, v.focus(e)))
	}
	if shown {
		v.sight(e)
	}
	moved := (e.Kind == game.Move || e.Kind == game.Arrival || e.Kind == game.Prologue) && slices.Contains(e.Who, v.As)
	switch {
	case shown && e.Walked() && e.Actor != v.As && !v.offStage(e.Actor):
		v.leaving = e.Actor
	case v.Everyone():
		if shown {
			v.lookAround(v.focus(e))
		}
	case moved || e.Kind == game.Session || e.Kind == game.Narration:
		v.lookAround(v.As)
	case e.Kind == game.Passing:
		v.passes(e)
	case e.Kind == game.Setting || e.Kind == game.Time || e.Kind == game.Rest:
		v.stage.Picture, v.stage.Night = v.backdrop(v.stage.Place) // but not who is there, which they may not have noticed
	case v.appears(e):
		v.stage.People = append(slices.Clone(v.stage.People), e.Actor)
	}
}

// lookBack sets the stage as this viewer last saw it at a moment of the last
// session. A page with no place is about now, wherever they are.
func (v *view) lookBack(e game.Event) {
	v.recalling = true
	v.longAgo = e.Place != ""
	if !v.longAgo {
		v.lookAround(v.As)
		return
	}
	then := v.last[e.Place]
	v.stage.Place, v.stage.Picture, v.stage.Night = e.Place, then.Picture, then.Night
	v.stage.People = slices.DeleteFunc(slices.Clone(e.Who), v.unmet)
}

// leave takes whoever has walked away off the stage, unless they've come back.
func (v *view) leave() {
	if v.leaving != "" && v.placeOf(v.leaving) != v.stage.Place {
		v.stage.People = v.stageWithout([]string{v.leaving})
	}
	v.leaving = ""
}

// sight is who an event shows to be there, among people outside the party and
// those who have only just joined it.
func (v *view) sight(e game.Event) {
	v.seen[e.Actor] = true
	delete(v.arriving, e.Actor)
	if e.Kind == game.Narration {
		maps.DeleteFunc(v.arriving, func(id string, _ bool) bool {
			c, ok := v.campaign.Character(id)
			return ok && c.Mentioned(e.Text)
		})
	}
	if e.Kind != game.Move {
		return
	}
	for _, id := range e.Who {
		v.seen[id] = v.knows(id)
	}
}

// arrives notes that the GM has brought in one of the party, which somebody
// else learns only by seeing them.
func (v *view) arrives(e game.Event) {
	if e.Kind != game.Arrival || e.Actor != game.GM || v.Everyone() {
		return
	}
	for _, id := range e.Who {
		v.arriving[id] = id != v.As
	}
}

// passes takes whoever was seen to go off the stage, and puts on whoever came.
func (v *view) passes(e game.Event) {
	v.stage.People = v.stageWithout(e.Who)
	if e.Closed {
		return
	}
	for _, id := range e.Who {
		v.seen[id] = v.knows(id)
	}
	v.stage.People = append(v.stage.People, slices.DeleteFunc(slices.Clone(e.Who), v.unseen)...)
}

// loseSight forgets that someone was seen once they have gone anywhere, noticed
// or not. If they come back without showing themselves, nobody has told this
// viewer, whose page mustn't either.
func (v *view) loseSight(e game.Event) {
	if e.Kind != game.Move && e.Kind != game.Enter && e.Kind != game.Exit {
		return
	}
	for _, id := range e.Who {
		delete(v.seen, id)
	}
}

// appears is whether someone who wasn't on stage has just been seen to act.
func (v *view) appears(e game.Event) bool {
	return e.Actor != "" && e.Actor != game.GM && !slices.Contains(v.stage.People, e.Actor) && v.placeOf(e.Actor) == v.placeOf(v.As)
}

// lookAround sets the stage to wherever somebody is.
func (v *view) lookAround(who string) {
	place := v.stage.Place
	if at := v.placeOf(who); at != "" {
		place = at
	}
	picture, night := v.backdrop(place)
	v.stage.Place, v.stage.Picture, v.stage.Night, v.stage.People = place, picture, night, slices.DeleteFunc(v.state.BeheldAll(v.As, v.state.Company(place)), v.unseen)
}

// backdrop is a handle for a place's picture, which this viewer may have from
// now on, and whether it's a dark one. The handle says nothing itself, because a
// picture's name could.
func (v *view) backdrop(place string) (handle string, night bool) {
	drawn, light, ok := v.look.gallery.Shown(place, v.state.Scenery(place))
	if !ok {
		return "", false
	}
	file := drawn.File(light)
	handle = v.look.handle(file)
	v.backdrops[handle] = file
	return handle, light == game.Night || light == "dark"
}

// placeName is what to call a place on the page. The party starts somewhere that
// play has no name for, but the campaign's picture of it may.
func (v *view) placeName(place string) string {
	if place != game.OpeningPlace {
		return place
	}
	opening, _, _ := v.look.gallery.Shown(place, game.Look{})
	return opening.Name
}

// focus is whoever's place an event happens in, for someone watching the table.
func (v *view) focus(e game.Event) string {
	if e.Actor != "" && e.Actor != game.GM {
		return e.Actor
	}
	for _, id := range append(slices.Clone(e.Who), e.SeenBy...) {
		if id != game.GM && v.placeOf(id) != "" {
			return id
		}
	}
	return ""
}

func (v *view) placeOf(id string) string {
	place, _ := v.state.Where(v.state.Behind(id))
	return place
}

// othersBusy stands for one of the party that a viewer can't see, without saying
// which. Their cards already show who isn't there.
const othersBusy = "elsewhere"

// thinker is who this viewer can tell is thinking. Anyone else out of their sight
// is the Game Master's business, so it reads as that.
func (v *view) thinker(id string) string {
	if id == "" || id == game.GM {
		return id
	}
	id = v.state.Beheld(v.As, id)
	if slices.Contains(v.stage.People, id) || (v.campaign.InParty(id) && v.Everyone()) {
		return v.look.handle(id)
	}
	if v.campaign.InParty(id) {
		return othersBusy
	}
	return game.GM
}

func (v *view) offStage(id string) bool { return !slices.Contains(v.stage.People, id) }

func (v *view) stageWithout(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(v.stage.People), func(id string) bool { return slices.Contains(ids, id) })
}

// keepPlace puts on the stage what the place is like.
func (v *view) keepPlace() {
	sight := v.state.Sights[v.stage.Place]
	v.stage.Here, v.stage.Known = sight.Now(), sight.Known[v.As]
	if v.state.Has(v.As, game.Blinded) {
		v.stage.Here = ""
	}
	if !v.Everyone() {
		v.stage.Ways, v.stage.Earshot = sight.Ways, len(sight.Earshot) > 0
	}
}

// keepWeather puts on the stage what's falling here, and how wet it has left the
// people in it. Somebody indoors knows only of weather they've been out in.
func (v *view) keepWeather() {
	s, over := v.state, v.state.Sights[v.stage.Place].Over
	v.stage.Falls, v.stage.Outside, v.stage.Wet = s.Falls(v.stage.Place), "", nil
	if over == game.OpenSky {
		v.sky = s.Sky
	}
	if over == game.Roof && s.Falling() && v.sky == s.Sky {
		v.stage.Outside = s.Sky
	}
	for _, id := range v.stage.People {
		if wet, ok := s.Wet[s.Behind(id)]; ok {
			if v.stage.Wet == nil {
				v.stage.Wet = map[string]string{}
			}
			v.stage.Wet[id] = wet.How
		}
	}
}

func (v *view) wet(people map[string]string) map[string]string {
	shown := make(map[string]string, len(people))
	for id, how := range people {
		shown[v.look.handle(id)] = how
	}
	return shown
}

// keepTime puts the hour on the stage, and what this viewer knows to be coming.
// Somebody watching the whole table is told only what one of the party knows,
// unless they have asked for the private parts.
func (v *view) keepTime() {
	clock, when := v.state.Clock, v.campaign.Time
	if clock == 0 {
		return
	}
	v.stage.Hour, v.stage.Coming = when.Say(clock), nil
	for _, d := range v.learnt.Deadlines {
		if v.Private || slices.ContainsFunc(d.Known, v.campaign.InParty) {
			v.stage.Coming = append(v.stage.Coming, Coming{What: d.What, By: when.Say(d.Due), Late: d.Due <= clock})
		}
	}
}

// keepAims puts on the stage what those in it are trying to do. A character
// knows only their own.
func (v *view) keepAims() {
	here := []string{v.As}
	if v.Everyone() {
		here = v.state.At(v.stage.Place)
	}
	var aims []string
	sharing := map[string][]string{}
	for _, id := range here {
		what := v.learnt.Aims[id].What
		if what == "" {
			continue
		}
		if sharing[what] == nil {
			aims = append(aims, what)
		}
		sharing[what] = append(sharing[what], id)
	}
	aims = slices.DeleteFunc(aims, func(what string) bool { return v.Everyone() && !v.open(sharing[what], here) })
	v.stage.Aims = nil
	for _, what := range aims {
		who := v.names(sharing[what])
		if len(sharing[what]) == len(here) {
			who = ""
		}
		v.stage.Aims = append(v.stage.Aims, Aim{who, what})
	}
}

// keepElsewhere puts on the stage where the rest of the party are. Only somebody
// watching everyone could go there, and a character doesn't know.
func (v *view) keepElsewhere() {
	v.stage.Elsewhere = nil
	if !v.Everyone() {
		return
	}
	for _, id := range v.state.Present() {
		place := v.placeOf(id)
		if place == "" || place == v.stage.Place {
			continue
		}
		name := v.placeName(place)
		i := slices.IndexFunc(v.stage.Elsewhere, func(s Spot) bool { return s.Place == name })
		if i < 0 {
			i = len(v.stage.Elsewhere)
			v.stage.Elsewhere = append(v.stage.Elsewhere, Spot{Place: name})
		}
		v.stage.Elsewhere[i].Who = append(v.stage.Elsewhere[i].Who, v.look.handle(id))
	}
}

// open is whether an aim can be shown to somebody watching everyone who hasn't
// asked for secrets. One that a person doesn't share with the party around them
// may rest on something they're keeping quiet.
func (v *view) open(sharing, beside []string) bool {
	return v.Secrets() || len(sharing) > 1 || !slices.ContainsFunc(beside, func(id string) bool {
		return v.campaign.InParty(id) && !slices.Contains(sharing, id)
	})
}
