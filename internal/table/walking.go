package table

import (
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

type goArgs struct {
	Place  string `json:"place"`
	How    string `json:"how"`
	Hidden bool   `json:"hidden"`
	Unmet  bool   `json:"unnoticed_there"`
	Mood   string `json:"mood"`
}

func (t *Table) goTool(id string) seat.Tool {
	return seat.NewTool("go", "Go somewhere close by. Do it before you say or do anything there: until you've gone, nobody there can hear you. You're told what's there and who, and can then go on with your turn.",
		seat.Object(
			seat.Text("place", "Where, by one of the names you were given as your turn started."),
			seat.Text("how", "How you go, as a full sentence that names your character, third person, present tense. Those you leave and those you come to both see it."),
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
	if now.went {
		return "", seat.Refuse("You've already gone somewhere this turn. Do what you came to do.")
	}
	s := t.state()
	from, _ := s.Where(id)
	ways := s.Sights[from].Ways
	i := slices.IndexFunc(ways, func(way string) bool { return strings.EqualFold(way, strings.TrimSpace(a.Place)) })
	if i < 0 {
		return "", seat.Refuse("%s To go anywhere else, say with act that you set off, and end your turn: the Game Master will take you there.", walkable(ways))
	}
	place := t.samePlace(ways[i])
	seenBy := t.sees(id, a.Hidden)
	if !a.Unmet {
		for _, other := range perceiving(s, s.Company(place), id, game.Blinded) {
			if !slices.Contains(seenBy, other) {
				seenBy = append(seenBy, other)
			}
		}
	}
	if err := t.unknown(id, a.How, seenBy); err != nil {
		return "", err
	}
	e := t.voiced(game.Event{Kind: game.Move, Actor: id, Who: []string{id}, Place: place, Text: a.How, Mood: a.Mood, SeenBy: seenBy})
	answer, err := t.does(e, a.Hidden || a.Unmet, price{}, "")
	if err != nil {
		return "", err
	}
	now.went = true
	if t.blank([]string{id}) != "" {
		now.lost = true
		return string(undescribed), nil
	}
	return strings.TrimSpace(t.surroundings(id) + t.recollect(id) + answer), nil
}

func walkable(ways []string) string {
	if len(ways) == 0 {
		return "There's nowhere you can simply walk to from here."
	}
	return "From here you can walk to: " + strings.Join(ways, "; ") + "."
}

// among is who is with somebody and where they could go, as their turn starts.
func (t *Table) among(id string, s game.State) string {
	place, _ := s.Where(id)
	told := " Nobody else is here with you."
	if with := t.company(id); len(with) > 0 {
		told = " Here with you: " + strings.Join(t.namesTo(id, with), ", ") + "."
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
		if slices.Contains(with, other) || (a.Loud && slices.Contains(t.carries(id), other)) {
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
// isn't there.
func (t *Table) tellAbsent(now *turn, id string, a sayArgs) error {
	if a.Toward != "" {
		return nil
	}
	name := t.missing(id, a)
	if name == "" || !now.once("talking to somebody who isn't there") {
		return nil
	}
	place, _ := t.state().Where(id)
	return seat.Refuse("%s isn't here with you, and won't hear that. %s If you're on your way to them, use go first. If you've come to find them, say so with act and end your turn, and the Game Master will bring them. If you didn't mean them to hear, say it again just as you did.", name, walkable(t.state().Sights[place].Ways))
}

// scattered has the GM give everybody their share of play when the party is in
// several places. It's for them to say whether they come back together.
func (t *Table) scattered(s game.State) string {
	if len(places(s)) < 3 {
		return ""
	}
	return fmt.Sprintf("The party is in %d places at once. Give each place its share, stay long enough in one to get somewhere, and say plainly where we are each time that changes. Whether they come back together is up to them.", len(places(s)))
}
