// Package game is the record of play: an append-only log of what happened and
// who witnessed it. Everything else about a game in progress is worked out from
// that log.
package game

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/dice"
)

// GM is the Game Master's name in an event's audience. Characters use their
// folder names, which are never this.
const GM = "gm"

// OpeningPlace is where the party is until the GM moves someone.
const OpeningPlace = "where the story opens"

// NowAt says that people have gone somewhere.
func NowAt(place string) string {
	if place == OpeningPlace {
		return "back where the story began"
	}
	return "now at " + place
}

// Resting says what people having a rest do.
func Resting(people int, long bool) string {
	switch {
	case long && people == 1:
		return "sleeps the night"
	case long:
		return "sleep the night"
	case people == 1:
		return "rests for a while"
	}
	return "rest for a while"
}

// castPrefix marks someone outside the party. No folder's name has a slash in it.
const castPrefix = "cast/"

// CastID is how the log refers to someone outside the party.
func CastID(name string) string { return castPrefix + name }

// InCast is the name inside a CastID, and whether it was one.
func InCast(id string) (string, bool) { return strings.CutPrefix(id, castPrefix) }

// Outside is whether an id is of somebody outside the party.
func Outside(id string) bool { return strings.HasPrefix(id, castPrefix) }

// Unquoted is what somebody said, without the quotation marks a model may have put
// round it.
func Unquoted(text string) string { return strings.Trim(text, "“”\"") }

// Kind is what sort of thing happened.
type Kind string

const (
	Narration  Kind = "narration" // the GM describes something
	Speech     Kind = "speech"
	Action     Kind = "action"
	Attempt    Kind = "attempt" // an action whose outcome the GM must settle
	Roll       Kind = "roll"
	Ruling     Kind = "ruling"  // why a roll was made, its DC and how it went
	Swayed     Kind = "swayed"  // how a check went, for whoever outside the party it was tried on
	Prompt     Kind = "prompt"  // the GM asking one character what they do
	Inner      Kind = "inner"   // a private roll, or a choice to tell a secret and why
	Journal    Kind = "journal" // a character's private record
	Note       Kind = "note"    // the GM's private record
	Move       Kind = "move"
	Arrival    Kind = "arrival"
	Beat       Kind = "beat"       // the GM closed a scene
	Session    Kind = "session"    // a session opened or closed
	Enter      Kind = "enter"      // the GM gave someone outside the party a player, or told them more
	Exit       Kind = "exit"       // that player isn't needed any more
	Setting    Kind = "setting"    // the GM chose how a place looks
	Described  Kind = "described"  // what a place is like, or what only those in Who know about it
	Altered    Kind = "altered"    // one thing about a place is different now, or those in Who know that it is
	Introduced Kind = "introduced" // who somebody is, and why they're here
	Promised   Kind = "promised"   // somebody gave their word, or this is what came of it
	Aimed      Kind = "aim"        // what some of the party are trying to do
	Plain      Kind = "plain"      // something the story can't be followed without has been said
	Kept       Kind = "kept"       // somebody has a secret that isn't on their sheet
	Learnt     Kind = "learnt"     // people found out somebody's secret without being told
	Nudge      Kind = "nudge"      // the owner telling one character's model which way to lean
	Dress      Kind = "dress"      // someone changed their clothes
	Face       Kind = "face"       // someone outside the party has been drawn since they came in
	Prologue   Kind = "prologue"   // a scene from before the opening began or ended
	Part       Kind = "part"       // a part of it is done
	Hurt       Kind = "hurt"       // the actor lost or regained hit points
	Dying      Kind = "dying"      // how the actor is faring with none left
	Afflict    Kind = "condition"  // the actor has a condition, or no longer does
	Tally      Kind = "tally"      // the actor used up something that's counted, or got it back
	Sorted     Kind = "sorted"     // what some names are the names of, which only changes how they look
	Time       Kind = "time"       // the clock moves on
	Due        Kind = "due"        // something will happen by a time, or is dealt with
	Hand       Kind = "hand"       // a thing or some money changed hands
	HeldOut    Kind = "held out"   // the actor is holding something out for somebody, or anybody, to take
	Rest       Kind = "rest"       // people had a rest
	Aside      Kind = "aside"      // outside the story: the GM is asked something, or answers whoever asked
	Recap      Kind = "recap"      // one of the party, or whoever is watching, was reminded of the last session
	Changed    Kind = "changed"    // what some choices in this session changed, for one of the party or whoever is watching
	Reached    Kind = "milestone"  // what the party came through, for which they all go up a level
	Offered    Kind = "offered"    // what somebody could become, for whoever plays them
	Grew       Kind = "grew"       // what they became, and why in their own words
	Pictured   Kind = "pictured"   // a picture of something that happened is finished
	Passing    Kind = "passing"    // somebody was seen to go or, if they're there now, to come, by those who didn't go with them
	Ate        Kind = "ate"        // the GM had some people eat or drink, or the table began to count it
	Noted      Kind = "noted"      // what somebody makes of somebody else, in a note of their own
	Counted    Kind = "counted"    // somebody did something worth counting, for those who saw it, or a scene has been gone through
	Struck     Kind = "struck"     // an attack on one of the party is about to land, which only the GM is told
	Braced     Kind = "braced"     // what the actor could do about it, for them alone
	Reacted    Kind = "reacted"    // what they did about it, by its name on their sheet, or that they let it come
	Tough      Kind = "tough"      // how much a foe can take, or has left, which only the GM is told
	Wounded    Kind = "wounded"    // how a foe looks now, to whoever sees it
	Weather    Kind = "weather"    // what the sky is doing now, everywhere that's open to it
	Soaked     Kind = "soaked"     // people got wet through by something besides the weather
	Wish       Kind = "wish"       // what somebody wants that only the GM can give them, for them, the GM and whoever they asked along
	Ready      Kind = "ready"      // what the actor means to do as soon as something happens, for them and the GM, or that it has or that they've had their turn
	Fitted     Kind = "fitted"     // a picture of somebody in clothes of their own choosing is finished
	Recognised Kind = "recognised" // some people have seen who the owner really is, under whatever they pass for
	Tick       Kind = "tick"       // one of the actor's turns has gone, for conditions that are counted
)

// Event is one thing that happened. SeenBy lists everyone who knows of it, the
// GM included, and is fixed when the event is recorded. There is no implicit
// audience: someone who isn't listed never learns of it.
type Event struct {
	Seq   int       `json:"seq"`
	At    time.Time `json:"at"`
	Kind  Kind      `json:"kind"`
	Actor string    `json:"actor,omitempty"` // a character, or GM
	Voice string    `json:"voice,omitempty"` // what the party calls the actor, or the one entering, if they are outside it
	// Told is who had been given a name for the actor by then, and what it was.
	Told   map[string]string `json:"told,omitempty"`
	Text   string            `json:"text"`
	To     []string          `json:"to,omitempty"`     // for a whisper: who it was meant for
	Toward string            `json:"toward,omitempty"` // for speech: what it was said to, if that can't answer
	Sung   bool              `json:"sung,omitempty"`   // for speech
	Loud   bool              `json:"loud,omitempty"`   // for speech: shouted, so that places nearby heard it too
	Unseen []string          `json:"unseen,omitempty"` // for speech: who heard it without seeing who said it, and so neither their face nor what they did meanwhile
	SeenBy []string          `json:"seen_by"`

	Roll      *dice.Result `json:"roll,omitempty"`
	Need      int          `json:"need,omitempty"`      // what a roll had to reach, if whoever sees it may know
	Untold    bool         `json:"untold,omitempty"`    // it had to reach something, but knowing what would give something away
	Had       string       `json:"had,omitempty"`       // for an action, or people who ate: what they ate or drank
	Attack    bool         `json:"attack,omitempty"`    // for a roll: it's an attack, on Who if that's one of the party
	Strike    *Strike      `json:"strike,omitempty"`    // and what it does if it lands
	Effect    Effect       `json:"effect,omitempty"`    // for a reaction: what it does to the attack. Need is how much more that has to reach, or all it has to if it goes for the actor instead, and Roll the new roll or what comes off
	Options   []Option     `json:"options,omitempty"`   // for an attack somebody could answer: how
	Skill     string       `json:"skill,omitempty"`     // for an attempt, or whoever it was tried on: what it is tried with
	Hope      string       `json:"hope,omitempty"`      // for an attempt: what they want to come of it, or for an action: what they want to find out by it. Only they and the GM may know
	Who       []string     `json:"who,omitempty"`       // for a move, an arrival, an entrance, an exit, a change of clothes, a rest, a session or a prologue
	Here      string       `json:"here,omitempty"`      // for an introduction: why they're here. For a move by the GM: why they go, if it said
	Place     string       `json:"place,omitempty"`     // for a move, an arrival, an entrance or a prologue
	Ways      []string     `json:"ways,omitempty"`      // for a place's description: where somebody there could walk to
	Stale     string       `json:"stale,omitempty"`     // for something different about a place: a sentence of its description that this takes the place of
	Shut      []string     `json:"shut,omitempty"`      // for something different about a place: where they can't walk to any more. Ways is where they now can
	Earshot   []string     `json:"earshot,omitempty"`   // and where a shout from there is heard
	Sort      string       `json:"sort,omitempty"`      // and what sort of place it is, naming nobody
	Over      string       `json:"over,omitempty"`      // and what's over it: Sky or Roof, if that was said
	Air       string       `json:"air,omitempty"`       // and what's in the air there besides the weather
	Sky       string       `json:"sky,omitempty"`       // for the weather
	Name      string       `json:"name,omitempty"`      // for an entrance: who they really are. For speech: the name it tells people to know the speaker by
	Of        int          `json:"settle,omitempty"`    // the event that this one is about. For a ruling: the attempt it answers. For a promise: where it was said. For what came of one: the promise. For something counted, or a picture: where it happened. For a reaction and what it used up, or an attack's roll: the attack. For a scene that stopped a session on a question to Who: the question
	Changes   []Change     `json:"changes,omitempty"`   // what some choices changed
	Growth    *Growth      `json:"growth,omitempty"`    // for a level offered or reached: what comes with it
	Choices   []Way        `json:"choices,omitempty"`   // for a level offered: what they can choose between
	Lesson    string       `json:"lesson,omitempty"`    // for a journal: what they say it taught them
	Outcome   string       `json:"outcome,omitempty"`   // what came of a promise or, if whoever sees it may know, of a roll. For a wounded foe: how they look
	Worked    bool         `json:"worked,omitempty"`    // for somebody it was tried on: the check succeeded
	Unnoticed []string     `json:"unnoticed,omitempty"` // for an entrance: who is there without their having noticed
	Seems     string       `json:"seems,omitempty"`     // for an introduction: how they seem towards whoever is told
	Wondering []Question   `json:"wondering,omitempty"` // for a journal
	Wants     string       `json:"wants,omitempty"`     // for a wish: what kind. Place is where to, Who is asked along, and Text is until when. For somebody who's ready: what they mean to do. Text is what they're waiting for, and Of what set it off
	Together  bool         `json:"together,omitempty"`  // for something counted: they did it with each other
	When      int          `json:"when,omitempty"`      // and what the time was
	Closed    bool         `json:"closed,omitempty"`    // for a session, a prologue or a condition: this ended it. For somebody seen to pass: they've gone
	Points    *Points      `json:"points,omitempty"`    // for a change of hit points
	Cure      string       `json:"cure,omitempty"`      // and what gave them back, as it's called on the sheet of whoever used it. Only the table needs it
	Helped    string       `json:"helped,omitempty"`    // for a roll: what else counted towards it, such as "5 from a friend's word"
	Saves     *Saves       `json:"saves,omitempty"`     // for someone dying
	Condition *Condition   `json:"condition,omitempty"`
	Clock     int          `json:"clock,omitempty"` // what the time is after this, if this takes any
	Names     []Name       `json:"names,omitempty"`
	Secret    *Secret      `json:"secret,omitempty"`
	Reveals   []string     `json:"reveals,omitempty"` // which of the owner's secrets this gives away or, for a private roll, that they couldn't tell. Only they and the GM may know it does
	Tells     string       `json:"tells,omitempty"`   // what somebody brought into play has come to say, so that they needn't think twice about it
	Owner     string       `json:"owner,omitempty"`   // whose secret was found out, if not the actor's, or who was recognised
	// Guise is for a change of clothes: who they pass for in them. Guises is everybody
	// who was passing for somebody else at the time, for telling this to whoever didn't
	// know: see For.
	Guise    *Guise           `json:"guise,omitempty"`
	Guises   map[string]Guise `json:"guises,omitempty"`
	Deadline *Deadline        `json:"deadline,omitempty"`
	Exchange *Exchange        `json:"exchange,omitempty"`
	Counts   []Count          `json:"counts,omitempty"` // for a tally
	Long     bool             `json:"long,omitempty"`   // for a rest: it was a night's sleep
	Spared   string           `json:"spared,omitempty"` // for something done to heal: why it cost nothing, for the GM alone
	Mood     string           `json:"mood,omitempty"`   // how the actor looks as they do it, to whoever sees them
	Look     string           `json:"look,omitempty"`   // for a setting: which picture shows the place. For an entrance or a face: which extra they look like, or Unlike. For a change of clothes: the outfit
	Clad     string           `json:"clad,omitempty"`   // for a change of clothes that nobody had drawn, or once somebody has: what they are, in words
	Light    string           `json:"light,omitempty"`  // for a setting or a prologue: day, night or another light it has been drawn in
}

// Change is a choice and what came of it, in words, and which events they were.
type Change struct {
	Choice int    `json:"choice"`
	Did    string `json:"did"`
	Later  int    `json:"later"`
	After  string `json:"after"`
}

// Witnessed reports whether someone knows of the event.
func (e Event) Witnessed(by string) bool { return slices.Contains(e.SeenBy, by) }

// Played is whether somebody said or did something, or the GM described it: the
// story itself, and not what the table keeps of it.
func (e Event) Played() bool {
	return slices.Contains([]Kind{Narration, Speech, Action, Attempt}, e.Kind)
}

// Crept is whether the clock moved without anybody being told so.
func (e Event) Crept() bool { return e.Kind == Time && e.Text == "" }

// Walked is whether somebody went somewhere by themselves, in words of their own,
// and not because the GM put them there.
func (e Event) Walked() bool { return e.Kind == Move && e.Actor != "" && e.Actor != GM }

// Puts is whether this brought one of the party to where they then were.
func (e Event) Puts(id string) bool {
	return slices.Contains(e.Who, id) && slices.Contains([]Kind{Move, Arrival, Prologue}, e.Kind)
}

// Others is everyone who knows of the event besides the GM, who always does, and
// whoever did it.
func (e Event) Others() []string {
	return slices.DeleteFunc(slices.Clone(e.SeenBy), func(id string) bool { return id == GM || id == e.Actor })
}

// Trying is an attempt in words, with the skill it is tried with.
func (e Event) Trying() string {
	if e.Skill == "" {
		return e.Text
	}
	return e.Text + " (" + e.Skill + ")"
}

// skillAtEnd is where attempts kept their skill before it had a field.
var skillAtEnd = regexp.MustCompile(`(?s)^(.*) \(([^()]+)\)$`)

func (e Event) upgraded() Event {
	if e.Kind != Attempt || e.Skill != "" {
		return e
	}
	if parts := skillAtEnd.FindStringSubmatch(e.Text); parts != nil {
		e.Text, e.Skill = parts[1], parts[2]
	}
	return e
}

// RollText is how a roll is written down, and RolledFor takes it apart again.
func RollText(what string, r dice.Result) string { return what + ", " + r.String() }

// RolledFor is what a roll was for, without its result.
func (e Event) RolledFor() string {
	if e.Roll == nil {
		return e.Text
	}
	return strings.TrimSuffix(e.Text, RollText("", *e.Roll))
}

// Witnessed is every event one person knows of, in order, as they perceived it.
func Witnessed(events []Event, by string) []Event {
	var known []Event
	for _, e := range events {
		if e.Witnessed(by) {
			known = append(known, e.For(by))
		}
	}
	return known
}
