package table

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets people get about by themselves, and has them know who's with
// them. When only the GM could move anyone, they'd cross a yard and speak in one
// turn, and be put there afterwards: whoever they'd gone to never heard it.

const undescribed = seat.Refusal("You're there, but nobody has said yet what you find. End your turn here, and the Game Master will.")

// maxLegs is how many places somebody can walk through in one turn.
const maxLegs = 8

type goArgs struct {
	Place  string   `json:"place"`
	How    string   `json:"how"`
	Along  []string `json:"along"`
	Hidden bool     `json:"hidden"`
	Unmet  bool     `json:"unnoticed_there"`
	Mood   string   `json:"mood"`
}

func (t *Table) goTool(id string) seat.Tool {
	return seat.NewTool("go", "Go somewhere: anywhere at all. If it's close by, you're there at once, and are told what's there and who. Do it before you say or do anything there: until you've gone, nobody there can hear you. If it's further by a way you know, you keep walking until you come to somebody or something. If it's far off, or you don't know the way, the Game Master says how that goes.",
		seat.Object(
			seat.Brief("place", maxPlace, "Where. For somewhere close by, use one of the names you were given as your turn started. Otherwise say it in a few words, such as \"the harbour\", or \"wherever Ossara has gone\"."),
			seat.Text("how", "How you go, as a full sentence that names your character, third person, present tense. Those you leave and those you come to both see it."),
			seat.Maybe(seat.List("along", "Anybody here you'd like to come with you. They're asked, and each decides for themselves.")),
			seat.Maybe(seat.Flag("hidden", "true if nobody you leave should notice you go. Those you come to still see you.")),
			seat.Maybe(seat.Flag("unnoticed_there", "true if nobody where you're going should notice you come.")), moodField()),
		during(t, id, playing, func(now *turn, a goArgs) (string, error) { return t.walk(now, id, a) }))
}

func (t *Table) walk(now *turn, id string, a goArgs) (string, error) {
	if err := now.allows(a.How); err != nil {
		return "", err
	}
	if spoken.MatchString(a.How) {
		return "", seat.Refuse("Use say for the words, before you go or once you're there.")
	}
	if now.met && now.once("hurrying past") {
		return "", seat.Refuse("There's somebody here, who'll see you hurry past without a word. If you mean to, do this again just as it was. Otherwise do what you came to do.")
	}
	if now.legs >= maxLegs {
		return "", seat.Refuse("That's far enough for one turn.")
	}
	a.Place = strings.TrimSuffix(strings.TrimSpace(a.Place), ".")
	if err := needs(a.Place); err != nil {
		return "", err
	}
	s := t.state()
	if s.Has(id, game.Restrained) {
		return "", seat.Refuse("You're restrained, and can't get away from here until you're free. %s", freeing(id))
	}
	from, _ := s.Where(id)
	if strings.EqualFold(from, a.Place) {
		return "", seat.Refuse("You're there already.")
	}
	asked, hear, err := t.invited(id, a.Along)
	if err != nil {
		return "", err
	}
	if unseen, err := t.sneaks(now, id, a.Hidden || a.Unmet); err != nil {
		return "", err
	} else if !unseen {
		a.Hidden, a.Unmet = false, false
	}
	route := t.route(id, a.Place)
	if len(route) == 0 {
		return t.setOff(now, id, a, asked, hear)
	}
	if len(asked) > 0 {
		a.How = t.modestly(id, a.How, t.sees(id, a.Hidden))
		if _, err := t.write(t.voiced(game.Event{Kind: game.Wish, Actor: id, Wants: game.Company, Place: route[len(route)-1], Who: asked, SeenBy: append([]string{game.GM, id}, hear...)})); err != nil {
			return "", err
		}
	}
	answer, err := t.walkOn(now, id, a, route)
	if err != nil || len(asked) == 0 {
		return answer, err
	}
	return answer + t.undecided(id, asked), nil
}

// undecided tells somebody that those they asked along are still where they were. They'd
// otherwise take it that whoever they asked had come, and lock the door behind them.
func (t *Table) undecided(id string, asked []string) string {
	var who []string
	for _, other := range asked {
		who = append(who, t.calling(id)(other))
	}
	return fmt.Sprintf(" You asked %s to come. Each decides on their own turn, so they aren't with you yet: don't say that they are. If you're carrying or dragging somebody, the Game Master says whether they've come with you, so end your turn.", strings.Join(who, " and "))
}

func freeing(id string) string {
	if game.Outside(id) {
		return "Say with act how you try to get loose, and the Game Master will settle it."
	}
	return "Use try to get loose."
}

// setOff is somebody wanting to be somewhere that they can't simply walk to.
func (t *Table) setOff(now *turn, id string, a goArgs, asked, hear []string) (string, error) {
	s := t.state()
	from, _ := s.Where(id)
	ways := s.Sights[from].Ways
	switch {
	case s.Past == game.Telling:
		return "", seat.Refuse("%s To go anywhere else in this part of the story, say with act that you set off, and end your turn: the Game Master will take you there.", walkable(ways))
	case tooLong(a.Place, maxPlace):
		return "", seat.Refuse("Say where in a few words.")
	case !t.played.seated[id] && slices.ContainsFunc(ways, func(way string) bool { return alike(way, a.Place) }) && now.once("going to "+a.Place):
		return "", seat.Refuse("%s If you mean one of those, use its name as it is here. If you mean somewhere else, do this again just as it was, and the Game Master will say how that goes.", walkable(ways))
	}
	how := game.Event{Kind: game.Action, Actor: id, Text: a.How, Mood: a.Mood, SeenBy: t.sees(id, a.Hidden)}
	return t.wishes(now, how, a.Hidden, t.voiced(game.Event{Actor: id, Wants: game.ToGo, Place: t.samePlace(a.Place), Who: asked, SeenBy: append([]string{game.GM, id}, hear...)}))
}

// alike is whether two names could well be for the same place.
func alike(one, other string) bool {
	a, b := game.Words(one), game.Words(other)
	return game.Within(a, b) || game.Within(b, a)
}

// route is the places somebody would go through to get somewhere, by the ways
// they've been told of. Whether each is still open they find out when they get to
// it. It's empty if they know of no way there.
func (t *Table) route(id, to string) []string {
	from, _ := t.state().Where(id)
	ways := t.waysKnown(id)
	before := map[string]string{from: ""}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if at != from && strings.EqualFold(at, to) {
			var legs []string
			for ; at != from; at = before[at] {
				legs = append([]string{at}, legs...)
			}
			return legs
		}
		for _, next := range ways[at] {
			if _, seen := before[next]; !seen {
				before[next] = at
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// waysKnown is where each place leads as far as somebody has been told, which they
// are whenever they're in one. A way that has opened or shut since is news to them.
func (t *Table) waysKnown(id string) map[string][]string {
	s, known, last := game.Begin(), map[string][]string{}, ""
	for _, e := range t.Log.Events() {
		s.Apply(e)
		at, _ := s.Where(id)
		if at == last && e.Kind != game.Described && e.Kind != game.Altered {
			continue
		}
		last = at
		for _, near := range known[at] {
			known[near] = except(known[near], []string{at})
		}
		known[at] = slices.Clone(s.Sights[at].Ways)
		for _, near := range known[at] {
			known[near] = append(except(known[near], []string{at}), at)
		}
	}
	return known
}

// walkOn takes somebody from place to place until they're there, or they come to
// somebody, or somewhere that nobody has described, or a way that's shut.
func (t *Table) walkOn(now *turn, id string, a goArgs, route []string) (string, error) {
	to, answer := route[len(route)-1], ""
	for i, place := range route {
		s := t.state()
		from, _ := s.Where(id)
		if !slices.Contains(s.Sights[from].Ways, place) {
			return t.stopped(id, to, fmt.Sprintf("The way to %s is shut now.", place))
		}
		if i > 0 {
			if now.legs >= maxLegs {
				return t.stopped(id, to, "That's far enough for one turn.")
			}
			a.How = t.name(id) + " goes on."
		}
		told, err := t.leg(now, id, a, place)
		var refused seat.Refusal
		if i > 0 && errors.As(err, &refused) {
			return t.stopped(id, to, string(refused))
		}
		if err != nil {
			return "", err
		}
		answer = told
		if place == to {
			continue
		}
		if now.lost {
			return t.stopped(id, to, string(undescribed))
		}
		if now.met {
			return t.stopped(id, to, "There's somebody here.")
		}
	}
	if now.lost {
		return string(undescribed), nil
	}
	return strings.TrimSpace(t.surroundings(id) + t.recollect(id) + answer), nil
}

// leg is somebody walking to the next place.
func (t *Table) leg(now *turn, id string, a goArgs, place string) (string, error) {
	place = t.samePlace(place)
	s, seenBy := t.state(), t.sees(id, a.Hidden)
	if !a.Unmet {
		for _, other := range perceiving(s, s.Company(place), id, game.Blinded) {
			if !slices.Contains(seenBy, other) {
				seenBy = append(seenBy, other)
			}
		}
	}
	a.How = t.modestly(id, a.How, seenBy)
	e := t.voiced(game.Event{Kind: game.Move, Actor: id, Who: []string{id}, Place: place, Text: a.How, Mood: a.Mood, SeenBy: seenBy})
	answer, err := t.does(e, a.Hidden || a.Unmet, price{}, "")
	if err != nil {
		return "", err
	}
	now.legs++
	now.met = !a.Unmet && len(t.company(id)) > 0
	now.lost = t.blank([]string{id}) != ""
	return answer, nil
}

// stopped is somebody short of where they were going, which they and the GM keep
// in mind.
func (t *Table) stopped(id, to, why string) (string, error) {
	if _, err := t.write(game.Event{Kind: game.Wish, Actor: id, Wants: game.OnTheWay, Place: to, SeenBy: []string{game.GM, id}}); err != nil {
		return "", err
	}
	if why == string(undescribed) {
		return why, nil
	}
	return strings.TrimSpace(fmt.Sprintf("%s You haven't got to %s yet.\n\n%s", why, to, t.surroundings(id)+t.recollect(id))), nil
}

// onTheWay reminds somebody that they were going somewhere.
func (t *Table) onTheWay(id string) string {
	place := t.state().Bound[id]
	if place == "" {
		return ""
	}
	return fmt.Sprintf("You were on your way to %s. Use go to carry on, or stay if there's something here.\n\n", place)
}

// walkable is where somebody could walk to at once.
func walkable(ways []string) string {
	if len(ways) == 0 {
		return "There's nowhere right by here that you've been told of."
	}
	return "From here you can walk to: " + strings.Join(ways, "; ") + "."
}

// among is who is with somebody and where they could go, as their turn starts.
func (t *Table) among(id string, s game.State) string {
	place, _ := s.Where(id)
	told := " Nobody else is here with you."
	if with := t.company(id); len(with) > 0 {
		off := t.settingOff(id, with)
		told = ""
		if staying := except(with, off); len(staying) > 0 {
			told = " Here with you: " + strings.Join(t.namesTo(id, staying), ", ") + "."
		}
		if len(off) > 0 {
			told += " On the way out, though they'd still hear you: " + strings.Join(t.namesTo(id, off), ", ") + "."
		}
	}
	sight := s.Sights[place]
	if len(sight.Ways) > 0 {
		told += " " + walkable(sight.Ways)
	}
	if len(sight.Earshot) > 0 {
		told += " If you shouted, you'd be heard at: " + strings.Join(sight.Earshot, "; ") + "."
	}
	return told
}

// carries is everyone in other places who hears somebody shout.
func (t *Table) carries(id string) []string {
	s := t.state()
	place, _ := s.Where(id)
	var heard []string
	for _, near := range s.Sights[place].Earshot {
		heard = append(heard, perceiving(s, s.Company(near), id, game.Deafened)...)
	}
	return heard
}

// spokenTo is a name set apart from the words around it, as when it's whom they
// are said to and not whom they're about.
func spokenTo(text, name string) bool {
	for _, form := range append(strings.Fields(name), name) {
		if !regexp.MustCompile(`^\p{Lu}\p{L}+`).MatchString(form) || slices.Contains([]string{"The", "Mrs", "Mr", "Miss"}, form) {
			continue
		}
		called := regexp.MustCompile(`(?:^|[.,!?…;—]\s*)(?:(?:Mrs|Mr|Miss|Dr|Captain|Prover)\.? )?` + regexp.QuoteMeta(form) + `(?:[.,!?…;—]|$)`)
		if called.MatchString(text) {
			return true
		}
	}
	return false
}

// missing is somebody they know whom these words are meant for and who isn't
// there, as far as they can tell. It says nothing of anyone hidden or gone
// unnoticed.
func (t *Table) missing(id string, a sayArgs) string {
	with := t.company(id)
	for _, other := range t.acquaintance(id) {
		if slices.Contains(with, other) {
			continue
		}
		name := t.namesTo(id, []string{other})[0]
		if slices.ContainsFunc(a.To, func(to string) bool { return campaign.Goes(to, name) }) || (len(a.To) == 0 && spokenTo(a.Text, name)) {
			return name
		}
	}
	return ""
}

// tellAbsent warns somebody, once in a turn, that whoever they're talking to
// isn't there. Anybody can shout for somebody, and being told that it won't reach them
// would say where they aren't.
func (t *Table) tellAbsent(now *turn, id string, a sayArgs) error {
	if a.Toward != "" || a.Loud {
		return nil
	}
	name := t.missing(id, a)
	if name == "" || !now.once("talking to somebody who isn't there") {
		return nil
	}
	place, _ := t.state().Where(id)
	return seat.Refuse("%s isn't here with you, and won't hear that. %s If you're on your way to them, use go first. If you don't know where they are, use go with whom you're looking for as the place, and the Game Master will say how that goes. If you didn't mean them to hear, say it again just as you did.", name, walkable(t.state().Sights[place].Ways))
}

// scattered has the GM give everybody their share of play when the party is in
// several places. It's for them to say whether they come back together.
func (t *Table) scattered(s game.State) string {
	if len(places(s)) < 3 {
		return ""
	}
	return fmt.Sprintf("The party is in %d places at once. Give each place its share, stay long enough in one to get somewhere, and say plainly where we are each time that changes. Whether they come back together is up to them.", len(places(s)))
}
