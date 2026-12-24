package web

import (
	"cmp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file decides what someone looking at the page is given. They get lines
// made for them, never the log's own events, because anything sent to a browser
// can be read there.

// Viewer is whose eyes the page looks through.
type Viewer struct {
	// As is a party member, or nobody for the whole table.
	As string
	// Private adds journals, private rolls and the Game Master's side for
	// someone watching the whole table. A character always has their own.
	Private bool
}

// everyone is whether the page is looking at the table, not through a character.
func (v Viewer) everyone() bool { return v.As == "" }

// secrets is whether private things that reach this viewer are shown.
func (v Viewer) secrets() bool { return v.Private || !v.everyone() }

// Line is one thing to show. N counts only what this viewer is shown, since a gap
// would say that something happened elsewhere.
type Line struct {
	N    int       `json:"n"`
	Kind game.Kind `json:"kind"`
	// From is whoever did it, and FromName what they were called at the time.
	From     string `json:"from,omitempty"`
	FromName string `json:"fromName,omitempty"`
	// How says who it was for, in words.
	How   string `json:"how,omitempty"`
	Quiet bool   `json:"quiet,omitempty"`
	Sung  bool   `json:"sung,omitempty"`
	// Mood is what the face of whoever did it shows.
	Mood  string   `json:"mood,omitempty"`
	Aimed []string `json:"aimed,omitempty"`
	// Deaf are those on stage who are known not to have perceived it.
	Deaf []string `json:"deaf,omitempty"`
	Text []Span   `json:"text,omitempty"`
	// Answers is what this replies to, if others have spoken since.
	Answers *Answered `json:"answers,omitempty"`
	Roll    *Roll     `json:"roll,omitempty"`
	// Why is what did somebody harm or good, Good which of those it was, and Falls
	// whether it was too much for them.
	Why   string `json:"why,omitempty"`
	Good  bool   `json:"good,omitempty"`
	Falls bool   `json:"falls,omitempty"`
	// Skill is what an attempt is tried with.
	Skill string `json:"skill,omitempty"`
	// Stage is who can be seen and where, when that has changed.
	Stage *Stage `json:"stage,omitempty"`
	// Met are people to draw from now on, or who are now called something else.
	Met []Person `json:"met,omitempty"`

	seq    int      // where it came from in the log, which the page is never told
	seenBy []string // nor this
	raw    string   // nor the words as they were written
}

// Answered is the part of what somebody said that a line replies to.
type Answered struct {
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Text     string `json:"text"`
}

// Roll is a throw of the dice. Whether it was enough is known only to the GM.
type Roll struct {
	What     string `json:"what"`
	Dice     []int  `json:"dice"`
	Kept     []int  `json:"kept"`
	Modifier int    `json:"modifier"`
	Total    int    `json:"total"`
	Sides    int    `json:"sides"`
}

// Stage is a place and the people in it.
type Stage struct {
	Place  string   `json:"place"`
	People []string `json:"people"`
	// Picture is a handle for what the place looks like, if it has been drawn.
	Picture string `json:"picture,omitempty"`
	// Night is whether that picture is a dark one.
	Night bool `json:"night,omitempty"`
}

// Person is somebody this viewer has met. ID is a handle that means nothing
// outside this run, because the log's own name for someone can be a name nobody
// has learnt.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Party  bool   `json:"party,omitempty"`
	Colour string `json:"colour"`
	Looks  string `json:"looks,omitempty"`
	// Line says who they are, for somebody choosing whom to play.
	Line    string   `json:"line,omitempty"`
	Numbers *Numbers `json:"numbers,omitempty"`
	// Conditions are what this viewer knows they have.
	Conditions []Condition `json:"conditions,omitempty"`
	// Down is whether they have been seen to fall, and Dead to die.
	Down bool `json:"down,omitempty"`
	Dead bool `json:"dead,omitempty"`
	// Head is where the head is in their picture, if they have one.
	Head *Head `json:"head,omitempty"`
	// Look is what they're wearing, as part of the address of their pictures.
	Look string `json:"look,omitempty"`
	// Moods are what else they have been drawn as.
	Moods []string `json:"moods,omitempty"`
}

// Head is a place in a picture, as parts of its width and height.
type Head struct {
	X   float64 `json:"x"`
	Top float64 `json:"top"`
}

// Numbers are what a character's own player has on their sheet.
type Numbers struct {
	Class     string         `json:"class,omitempty"`
	Level     string         `json:"level"`
	Armour    string         `json:"armour"`
	HitPoints game.Points    `json:"hitPoints"`
	Abilities map[string]int `json:"abilities"`
	Skills    map[string]int `json:"skills"`
}

// Condition is something that has hold of somebody.
type Condition struct {
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"`
	Lasts string `json:"lasts,omitempty"`
}

// view turns a game's events into one viewer's lines, taking each event once.
type view struct {
	Viewer
	campaign *campaign.Campaign
	look     *look
	state    game.State

	lines     []Line
	stage     Stage  // by the log's names
	told      *Stage // the stage as the page last had it
	people    []known
	seen      map[string]bool // people outside the party who have shown themselves where they are
	spellings []spelling
	backdrops map[string]string // files, by their handles
	how       map[string]wellbeing
}

// known is somebody this viewer has met, by what they last heard them called.
type known struct {
	id, name, colour string
	face             string // whose pictures show them
	party            bool
	look             string   // what they had on when last seen
	worn             []string // everything this viewer has seen them in, which older lines still show
}

func newView(v Viewer, c *campaign.Campaign, l *look) *view {
	return &view{Viewer: v, campaign: c, look: l, state: game.Begin(), seen: map[string]bool{}, backdrops: map[string]string{}, how: map[string]wellbeing{}}
}

// take adds the line an event makes for this viewer, if it makes one.
func (v *view) take(e game.Event) {
	v.state.Apply(e)
	v.loseSight(e)
	if !v.everyone() && !e.Witnessed(v.As) {
		return
	}
	line := Line{Kind: e.Kind, Skill: e.Skill, seq: e.Seq, seenBy: e.SeenBy, raw: e.Text}
	shown := v.shows(e)
	if shown {
		line.Met = v.meet(e)
	}
	v.notice(e, shown)
	if !shown {
		return
	}
	line.Met = append(append(append(line.Met, v.meetStage()...), v.redrawn()...), v.unwell(e)...)
	if v.told == nil || v.told.Place != v.stage.Place || v.told.Picture != v.stage.Picture || !slices.Equal(v.told.People, v.stage.People) {
		now := v.stage
		v.told, line.Stage = &now, &Stage{Place: v.placeName(now.Place), Picture: now.Picture, Night: now.Night, People: v.handles(now.People)}
	}
	v.word(e, &line)
	line.Answers = v.answers(e, line)
	line.N = len(v.lines) + 1
	v.lines = append(v.lines, line)
}

// shows says whether an event this viewer knows of makes a line.
func (v *view) shows(e game.Event) bool {
	switch e.Kind {
	case game.Narration, game.Speech, game.Action, game.Attempt, game.Session, game.Hurt, game.Dying:
		return true
	case game.Afflict:
		return !v.unmet(e.Actor) && (v.Private || slices.ContainsFunc(e.SeenBy, v.inParty))
	case game.Roll:
		return e.Roll != nil
	case game.Move:
		return v.secrets() || slices.ContainsFunc(e.SeenBy, v.inParty)
	case game.Dress:
		return !slices.ContainsFunc(e.Who, v.unmet)
	case game.Beat:
		return v.everyone()
	case game.Prologue:
		return e.Closed
	case game.Prompt, game.Inner, game.Journal, game.Nudge:
		return v.secrets()
	case game.Ruling, game.Note, game.Enter, game.Exit:
		return v.everyone() && v.Private
	}
	return false
}

// meet is what an event teaches this viewer about whoever acts in it. People
// outside the party are known only once they've been seen to do something, so
// that a name isn't given away and nobody hidden is.
func (v *view) meet(e game.Event) []Person {
	if e.Actor == "" || e.Actor == game.GM {
		return nil
	}
	name := v.called(e)
	c, party := v.campaign.Character(e.Actor)
	if party {
		name = c.Name
	}
	return v.learn(known{id: e.Actor, name: name, face: v.face(e.Actor), party: party})
}

// face is whose pictures show someone: their own, or an extra's.
func (v *view) face(id string) string {
	if _, drawn := v.look.gallery.Of(id, art.Usual, art.Neutral); drawn {
		return id
	}
	return cmp.Or(v.state.Faces[id], id)
}

// called is what this viewer knows someone outside the party as, by the end of
// what they're doing. The whole table knows whatever anyone in the party does.
func (v *view) called(e game.Event) string {
	viewers := []string{v.As}
	if v.everyone() {
		viewers = v.state.Present()
	}
	for _, who := range viewers {
		if e.Name != "" && e.Witnessed(who) {
			return e.Name
		}
		if name := e.Told[who]; name != "" {
			return name
		}
	}
	return e.Voice
}

func (v *view) meetStage() []Person {
	var met []Person
	for _, id := range v.stage.People {
		if c, ok := v.campaign.Character(id); ok {
			met = append(met, v.learn(known{id: id, name: c.Name, face: id, party: true})...)
		}
	}
	return met
}

// wears is what this viewer last saw someone in. Clothes changed out of sight
// aren't noticed until the two are together again.
func (v *view) wears(k known) string {
	together := v.placeOf(k.id) == v.placeOf(v.As) && slices.Contains(v.stage.People, k.id)
	if !v.everyone() && k.id != v.As && !together {
		return k.look
	}
	if _, here := v.state.Cast[k.id]; !here && !k.party {
		return k.look
	}
	return v.outfit(k)
}

// outfit is what someone really has on, as far as it has been drawn.
func (v *view) outfit(k known) string {
	wearing := v.state.Wearing[k.id]
	if v.state.Past == game.Telling {
		wearing = art.Before
	}
	if _, drawn := v.look.gallery.Of(k.face, wearing, art.Neutral); !drawn {
		return art.Usual
	}
	return wearing
}

// redrawn is everyone this viewer already knows whose picture has changed.
func (v *view) redrawn() []Person {
	var changed []Person
	for _, k := range slices.Clone(v.people) {
		if face, look := v.face(k.id), v.wears(k); face != k.face || look != k.look {
			k.face, k.look = face, look
			changed = append(changed, v.learn(k)...)
		}
	}
	return changed
}

func (v *view) learn(k known) []Person {
	i := slices.IndexFunc(v.people, func(p known) bool { return p.id == k.id })
	if i < 0 {
		k.colour, k.look = v.colour(k), art.Usual
		if v.state.Past == game.Telling {
			k.look = v.outfit(k)
		}
		v.people = append(v.people, k)
		i = len(v.people) - 1
	}
	before := v.people[i]
	k.colour, k.look, k.worn = before.colour, cmp.Or(k.look, before.look), before.worn
	fresh := len(k.worn) == 0
	if !slices.Contains(k.worn, k.look) {
		k.worn = append(slices.Clone(k.worn), k.look)
	}
	if !fresh && before.name == k.name && before.face == k.face && before.look == k.look {
		return nil
	}
	v.people[i] = k
	v.spellings = v.spell()
	return []Person{v.person(k)}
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
	p := Person{ID: v.look.handle(k.id), Name: k.name, Party: k.party, Colour: k.colour}
	if drawn, ok := v.look.gallery.Of(k.face, k.look, art.Neutral); ok {
		p.Look, p.Head = k.look, &Head{X: drawn.Head.X, Top: drawn.Head.Top}
		p.Moods = v.look.gallery.MoodsOf(k.face, k.look)
	}
	p.Down, p.Dead, p.Conditions = v.how[k.id].down, v.how[k.id].dead, v.how[k.id].conditions
	c, ok := v.campaign.Character(k.id)
	if !ok {
		return p
	}
	p.Looks = body(v.campaign.Appearance(k.id).Text)
	if v.everyone() || v.As == k.id {
		p.Numbers = numbers(c, v.state, v.secrets())
	}
	return p
}

// numbers leaves out the class unless its owner is looking, since it can be the
// secret itself: a deserter's says so.
func numbers(c campaign.Character, s game.State, private bool) *Numbers {
	points, changed := s.Points[c.ID]
	if !changed {
		points = game.Points{Left: c.Sheet.Left, Of: c.Sheet.HitPoints}
	}
	n := &Numbers{Level: c.Fact("Level"), Armour: c.Fact("Armor Class"), HitPoints: points, Abilities: c.Sheet.Abilities}
	if private {
		n.Class, n.Skills = c.Fact("Class"), c.Sheet.Skills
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

// notice is when this viewer finds out who is around. The log doesn't tell those
// left behind that someone has gone, so a character notices when the GM next
// describes something, or when they go somewhere themselves.
func (v *view) notice(e game.Event, shown bool) {
	if shown {
		v.sight(e)
	}
	moved := (e.Kind == game.Move || e.Kind == game.Arrival || e.Kind == game.Prologue) && slices.Contains(e.Who, v.As)
	switch {
	case v.everyone():
		if shown {
			v.lookAround(v.focus(e))
		}
	case moved || e.Kind == game.Session || e.Kind == game.Narration:
		v.lookAround(v.As)
	case e.Kind == game.Setting:
		v.stage.Picture, v.stage.Night = v.backdrop(v.stage.Place) // but not who is there, which they may not have noticed
	case v.appears(e):
		v.stage.People = append(slices.Clone(v.stage.People), e.Actor)
	}
}

// sight is who an event shows to be there, among people outside the party.
func (v *view) sight(e game.Event) {
	v.seen[e.Actor] = true
	if e.Kind != game.Move {
		return
	}
	for _, id := range e.Who {
		v.seen[id] = v.knows(id)
	}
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
	v.stage = Stage{Place: place, Picture: picture, Night: night, People: slices.DeleteFunc(v.state.Company(place), v.unseen)}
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
	place, _ := v.state.Where(id)
	return place
}

func (v *view) knows(id string) bool {
	return slices.ContainsFunc(v.people, func(k known) bool { return k.id == id })
}

func (v *view) inParty(id string) bool {
	_, ok := v.campaign.Character(id)
	return ok
}

// unmet is somebody outside the party who has never shown themselves, and unseen
// is one who hasn't since they got where they are.
func (v *view) unmet(id string) bool  { return !v.inParty(id) && !v.knows(id) }
func (v *view) unseen(id string) bool { return !v.inParty(id) && !v.seen[id] }

// thinker is who this viewer can tell is thinking. Anyone out of their sight is
// the Game Master's business, so it reads as that.
func (v *view) thinker(id string) string {
	if id == "" || id == game.GM {
		return id
	}
	if slices.Contains(v.stage.People, id) || (v.inParty(id) && v.everyone()) {
		return v.look.handle(id)
	}
	return game.GM
}

// around is who in the party this viewer could choose to be. Somebody looking
// through a character's eyes is offered only people that character has met, so
// that nobody's arrival is given away.
func (v *view) around() []string {
	present := v.state.Present()
	if len(present) == 0 { // a new game, about to begin
		present = v.campaign.Starting
	}
	if v.everyone() {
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
	if i := slices.IndexFunc(v.around(), func(id string) bool { return v.look.handle(id) == handle }); i >= 0 && look == art.Usual && v.everyone() {
		return v.around()[i], true
	}
	i := slices.IndexFunc(v.people, func(k known) bool { return v.look.handle(k.id) == handle })
	if i < 0 || !slices.Contains(v.people[i].worn, look) {
		return "", false
	}
	return v.people[i].face, true
}

func (v *view) handles(ids []string) []string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, v.look.handle(id))
	}
	return all
}
