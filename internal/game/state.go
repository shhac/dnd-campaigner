package game

import (
	"cmp"
	"maps"
	"slices"
)

// State is where a game stands, worked out from its log.
type State struct {
	Places   map[string]string // where each character in the game is
	Sessions int               // how many have begun
	Closed   int               // and how many have ended
	Open     bool              // a session is under way
	Beats    int               // beats closed this session
	Begun    bool              // the story has reached its opening
	Past     Past
	Parts    int // how much of the prologue is done
	// Cast is everyone outside the party who has a player of their own just now.
	Cast map[string]Role
	// Faces are the extras that people outside the party look like, whether or
	// not they're in play.
	Faces map[string]string
	// Wearing is the outfit of everyone who has ever changed their clothes.
	Wearing map[string]string
	// Settings are the places whose look the GM has chosen, and Light is day or
	// night, which falls on every place at once.
	Settings map[string]Look
	Light    string
	// Sights are what places are like.
	Sights map[string]Sight
	// About is who people are, and Aims what the party are trying to do.
	About map[string]About
	Aims  map[string]Aim
	// Secrets are what people have come to keep since play began, Told who has
	// learnt any secret, by whose it is and what
	// it's called. Keepings are how telling one has gone for those who roll for it.
	Secrets  map[string][]Secret
	Told     map[string]map[string][]string
	Keepings map[string]Keeping
	// Bodies are what play has done to people, and Dead whoever has died.
	Bodies map[string]Body
	Dead   []string
	// Tended is what each has been healed with since they last rested.
	Tended map[string][]string
	// Counts are what people have used up or that has built up in them, by whose
	// they are and what they're called. Whatever isn't here is as their sheet says.
	Counts map[string]map[string]Count
	// Things are what people have come by in play, Parting what they began with
	// and no longer have, and Purses their money once it has changed, by its
	// smallest coin.
	Things  map[string][]Thing
	Parting map[string][]string
	Purses  map[string]map[string]int
	// Sky is what the weather is, and Wet whoever that or anything else has left wet.
	Sky string
	Wet map[string]Wet
	// Clock is the time, in minutes from the start of the day before the first. It
	// is 0 until the story opens. Slept is when each last woke from a night's sleep.
	Clock     int
	Slept     map[string]int
	Needs     map[string]Need // what they've had to eat and drink, once it's counted
	Deadlines []Deadline
	Promises  []Promise
	// Wondering is what each was still wondering when they last wrote it down.
	Wondering map[string][]Question
	// Regards are the notes that each has written on others, oldest first. Deeds are
	// what has been counted, up to and including event Counted.
	Regards map[string]map[string][]Regard
	Deeds   []Deed
	Counted int
	// Grown is every level that somebody has gone up in play, oldest first, and
	// Lessons what they say they've learnt. Milestone is the latest one.
	Grown         map[string][]Growth
	Lessons       map[string][]string
	Milestone     *Milestone
	lastMilestone int
	// Pending are attempts the GM hasn't settled, oldest first.
	Pending []Event
	// Blow is an attack that is about to land, if one is.
	Blow *Blow
	// Foes are those the party might fight, by their keys, and Marks how anybody
	// with a player of their own was last seen to look after a fight.
	Foes  map[string]Foe
	Marks map[string]string
}

// Past is whether a game has had its campaign's prologue.
type Past int

const (
	Untold  Past = iota // it hasn't, and won't once it has begun
	Telling             // it is being played
	Told
)

// Look is the picture chosen for a place, and its light if that is its own: a
// cellar's darkness has nothing to do with the hour.
type Look struct{ Picture, Light string }

const (
	Day   = "day"
	Night = "night"
)

// Sight is what a place is like to anybody there, and what else some people know
// about it, by who they are.
type Sight struct {
	Open  string
	Sort  string
	Known map[string]string
	// Over is Sky or Roof once that has been said, and Air what's in the air there
	// besides the weather.
	Over, Air string
	// Ways are the places somebody could walk to from here, and Earshot those
	// where a shout is heard. Both hold in either direction.
	Ways, Earshot []string
}

// Unlike is the look of someone whom none of the extras resemble.
const Unlike = "none"

// Role is someone outside the party: who they are, what the party calls them,
// and where they are.
type Role struct{ Name, Called, Place string }

// Begin is a game in which nothing has happened.
func Begin() State {
	return State{Places: map[string]string{}, Cast: map[string]Role{}, Faces: map[string]string{}, Wearing: map[string]string{}, Settings: map[string]Look{}, Sights: map[string]Sight{}, About: map[string]About{}, Aims: map[string]Aim{},
		Secrets: map[string][]Secret{}, Told: map[string]map[string][]string{}, Keepings: map[string]Keeping{},
		Bodies: map[string]Body{}, Tended: map[string][]string{}, Counts: map[string]map[string]Count{},
		Things: map[string][]Thing{}, Parting: map[string][]string{}, Purses: map[string]map[string]int{}, Wondering: map[string][]Question{}, Slept: map[string]int{}, Needs: map[string]Need{}, Grown: map[string][]Growth{}, Lessons: map[string][]string{}, Regards: map[string]map[string][]Regard{}, Foes: map[string]Foe{}, Marks: map[string]string{}, Wet: map[string]Wet{}}
}

// Replay works out the state after some events.
func Replay(events []Event) State {
	s := Begin()
	for _, e := range events {
		s.Apply(e)
	}
	return s
}

// Apply takes in the next event.
func (s *State) Apply(e Event) {
	defer s.weather(e)
	s.tell(e)
	switch e.Kind {
	case Session:
		s.Open = !e.Closed
		s.Pending, s.Blow = nil, nil
		if e.Closed {
			s.Closed++
			return
		}
		s.Sessions++
		s.forget(func(Foe) bool { return true })
		s.loosen()
		s.drift()
		s.Beats = 0
	case Prologue:
		s.prologue(e)
	case Part:
		s.Parts++
	case Arrival, Move:
		s.Begun = s.Begun || e.Kind == Arrival
		for _, id := range e.Who {
			s.put(id, e.Place)
			if e.Kind == Arrival {
				s.revive(id)
			}
		}
	case Hurt:
		s.hurt(e)
	case Dying:
		s.fare(e.Actor, *e.Saves)
	case Afflict:
		s.condition(e)
	case Due:
		s.deadline(e)
	case Hand:
		s.exchange(*e.Exchange)
	case Tally:
		s.tally(e)
	case Tick:
		s.tick(e.Actor)
	case Enter:
		for _, id := range e.Who {
			s.Cast[id] = Role{Name: e.Name, Called: e.Voice, Place: e.Place}
			s.face(id, e.Look)
		}
	case Face:
		for _, id := range e.Who {
			s.face(id, e.Look)
		}
	case Dress:
		for _, id := range e.Who {
			s.Wearing[id] = e.Look
		}
	case Exit:
		for _, id := range e.Who {
			delete(s.Cast, id)
			delete(s.Wet, id)
		}
	case Setting:
		s.set(e)
	case Described:
		s.describe(e)
	case Introduced:
		s.introduce(e)
	case Aimed:
		s.aim(e)
	case Promised:
		s.promise(e)
	case Journal:
		if len(e.Wondering) > 0 {
			s.Wondering[e.Actor] = e.Wondering
		}
		if e.Lesson != "" {
			s.Lessons[e.Actor] = append(slices.Clone(s.Lessons[e.Actor]), e.Lesson)
		}
	case Noted:
		s.regard(e)
	case Counted:
		s.deed(e)
	case Reached:
		s.milestone(e)
	case Offered:
		s.offer(e)
	case Grew:
		s.grow(e)
	case Beat:
		s.Beats++
		s.forget(func(f Foe) bool { return f.Points.Left == 0 })
		s.loosen()
		s.drift()
	case Speech, Action:
		s.learn(e.Actor, e.Reveals, e.Others())
		if e.Had != "" {
			s.had(e.Actor, e.Had)
		}
	case Ate:
		for _, id := range e.Who {
			s.had(id, e.Had)
		}
	case Rest:
		for _, id := range e.Who {
			delete(s.Tended, id)
		}
		if e.Long {
			s.slept(e.Who)
		}
	case Learnt:
		s.learn(e.Owner, e.Reveals, e.Who)
	case Inner:
		if len(e.Reveals) > 0 {
			s.Keepings[e.Actor] = Keeping{Failed: s.Keepings[e.Actor].Failed + 1, Shut: true}
		}
	case Kept:
		s.Secrets[e.Actor] = With(s.Secrets[e.Actor], *e.Secret)
		s.learn(e.Actor, []string{e.Secret.Name}, e.Who)
	case Tough:
		s.foe(e)
	case Wounded:
		if Outside(e.Actor) {
			s.Marks[e.Actor] = e.Outcome
		}
	case Struck, Braced, Reacted, Roll:
		s.blow(e)
	case Attempt:
		s.Pending = append(s.Pending, e)
	case Ruling:
		s.Pending = slices.DeleteFunc(s.Pending, func(a Event) bool { return a.Seq == e.Settle })
	}
}

// prologue begins with one character somewhere, and leaves nobody about when it
// ends, because the story goes on another day.
func (s *State) prologue(e Event) {
	if e.Closed {
		s.Past, s.Light, s.Sky, s.Pending = Told, "", "", nil
		clear(s.Wet)
		clear(s.Cast)
		clear(s.Bodies) // everyone has had time to mend
		clear(s.Tended)
		return
	}
	s.Past, s.Light = Telling, e.Light
	for _, id := range e.Who {
		s.put(id, e.Place)
	}
}

func (s *State) face(id, look string) {
	switch look {
	case "":
	case Unlike:
		delete(s.Faces, id)
	default:
		s.Faces[id] = look
	}
}

func (s *State) set(e Event) {
	if e.Light == Day || e.Light == Night {
		s.Light = e.Light
		s.Settings[e.Place] = Look{Picture: e.Look}
		return
	}
	s.Settings[e.Place] = Look{Picture: e.Look, Light: e.Light}
}

func (s *State) describe(e Event) {
	sight := s.Sights[e.Place]
	if len(e.Who) == 0 {
		sight.Open, sight.Sort, sight.Ways, sight.Earshot = e.Text, cmp.Or(e.Sort, sight.Sort), e.Ways, e.Earshot
		sight.Over, sight.Air = cmp.Or(e.Over, sight.Over), e.Air
	}
	known := maps.Clone(sight.Known)
	for _, id := range e.Who {
		if known == nil {
			known = map[string]string{}
		}
		known[id] = e.Text
	}
	sight.Known = known
	s.Sights[e.Place] = sight
	if len(e.Who) == 0 {
		s.join(e.Place, e.Ways, e.Earshot)
	}
}

// join has the places near one agree with what was last said of it, so that a
// gate barred from inside is barred from outside too.
func (s *State) join(place string, ways, earshot []string) {
	for _, near := range slices.Concat(slices.Collect(maps.Keys(s.Sights)), ways, earshot) {
		if near == place {
			continue
		}
		sight := s.Sights[near]
		sight.Ways = joined(sight.Ways, place, slices.Contains(ways, near))
		sight.Earshot = joined(sight.Earshot, place, slices.Contains(earshot, near))
		s.Sights[near] = sight
	}
}

func joined(near []string, place string, is bool) []string {
	rest := slices.DeleteFunc(slices.Clone(near), func(p string) bool { return p == place })
	if is {
		rest = append(rest, place)
	}
	return rest
}

// Scenery is the picture chosen for a place, if one was, and the light there. The
// hour is the same everywhere, even for those who weren't there when it was set.
func (s State) Scenery(place string) Look {
	look := s.Settings[place]
	if look.Light == "" {
		look.Light = s.Light
	}
	return look
}

func (s *State) put(id, place string) {
	role, ok := s.Cast[id]
	if !ok {
		s.Places[id] = place
		return
	}
	role.Place = place
	s.Cast[id] = role
}

// Present is every party member in the game, in a steady order.
func (s State) Present() []string { return slices.Sorted(maps.Keys(s.Places)) }

// Beside is everyone in the same place as someone, in the party or not,
// themselves included.
func (s State) Beside(id string) []string {
	place, ok := s.Where(id)
	if !ok {
		return nil
	}
	return s.Company(place)
}

// Where is the place someone is in, and whether they are anywhere.
func (s State) Where(id string) (string, bool) {
	if place, ok := s.Places[id]; ok {
		return place, true
	}
	role, ok := s.Cast[id]
	return role.Place, ok
}

// Company is everyone in a place, the party first.
func (s State) Company(place string) []string {
	others := slices.DeleteFunc(s.Outsiders(), func(id string) bool { return s.Cast[id].Place != place })
	return append(s.At(place), others...)
}

// At is every party member in a place.
func (s State) At(place string) []string {
	return slices.DeleteFunc(s.Present(), func(id string) bool { return s.Places[id] != place })
}

// Together reports whether the whole party is in one place.
func (s State) Together() bool {
	present := s.Present()
	return len(present) > 0 && len(s.At(s.Places[present[0]])) == len(present)
}

// Outsiders is everyone outside the party who is in play.
func (s State) Outsiders() []string { return slices.Sorted(maps.Keys(s.Cast)) }

// InPlay is everyone in the game just now, the party first.
func (s State) InPlay() []string { return slices.Concat(s.Present(), s.Outsiders()) }
