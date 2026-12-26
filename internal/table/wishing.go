package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file lets people ask for what only the Game Master can give them: to go
// somewhere far off, or for time to go by. How it looks is an ordinary action, for
// whoever sees them. What they want is only for them, the Game Master and whoever
// they ask along.

const (
	forTheGM = "The Game Master will say how that goes. End your turn here."

	maxPlace = 80
)

type waitArgs struct {
	For   string `json:"for"`
	How   string `json:"how"`
	Until string `json:"until"`
	Mood  string `json:"mood"`
}

func (t *Table) waitTool(id string) seat.Tool {
	return seat.NewTool("wait", "Settle down to rest, to sleep, or to let time go by. The Game Master settles how that goes, so end your turn afterwards. It's only for you: anybody else says so for themselves."+sayAlong,
		seat.Object(
			seat.OneOf("for", "\"rest\" is an hour or so off your feet, \"sleep\" is a whole night, and \"wait\" is anything else that takes time.", game.Pauses...),
			seat.Text("how", "What you do, as a full sentence that names your character, third person, present tense."),
			seat.Maybe(seat.Brief("until", maxPlace, "Until when, or for how long, or what you're waiting for, in a few words.")), moodField()),
		during(t, id, playing, func(now *turn, a waitArgs) (string, error) { return t.bide(now, id, a) }))
}

func (t *Table) bide(now *turn, id string, a waitArgs) (string, error) {
	if err := now.allows(a.How); err != nil {
		return "", err
	}
	s := t.state()
	if s.Past == game.Telling {
		return "", seat.Refuse("There's no time for that in this part of the story. Do something else, or pass.")
	}
	if a.For == game.ToSleep {
		if err := t.sleeps(s, id); err != nil {
			return "", err
		}
	}
	if tooLong(a.Until, maxPlace) {
		return "", seat.Refuse("Say until when in a few words.")
	}
	how := game.Event{Kind: game.Action, Actor: id, Text: a.How, Mood: a.Mood, SeenBy: t.sees(id, false)}
	return t.wishes(now, how, false, game.Event{Wants: a.For, Text: strings.TrimSpace(a.Until), SeenBy: withGM([]string{id})})
}

// wishes records what somebody does as they ask for something, and then what it is.
func (t *Table) wishes(now *turn, how game.Event, hidden bool, w game.Event) (string, error) {
	if spoken.MatchString(how.Text) {
		return "", seat.Refuse("Use say for the words, before you do this.")
	}
	how.Text = t.modestly(how.Actor, how.Text, how.SeenBy)
	answer, err := t.does(t.voiced(how), hidden, price{}, forTheGM)
	if err != nil {
		return "", err
	}
	w.Kind, w.Actor = game.Wish, how.Actor
	if _, err := t.write(w); err != nil {
		return "", err
	}
	now.tried = true
	return answer, nil
}

// wanting is what somebody wants, in words that go after their name.
func (t *Table) wanting(e game.Event) string {
	until := ""
	if e.Text != "" {
		until = " (" + e.Text + ")"
	}
	along := ""
	if len(e.Who) > 0 {
		along = ", and has asked " + strings.Join(t.names(e.Who), " and ") + " along"
	}
	switch e.Wants {
	case game.ToRest:
		return "wants a rest" + until
	case game.ToSleep:
		return "wants to sleep the night" + until
	case game.ToWait:
		return "wants to let time go by" + until
	case game.OnTheWay:
		return fmt.Sprintf("is on the way to %q", e.Place)
	case game.Company:
		return fmt.Sprintf("is going to %q%s", e.Place, along)
	}
	return fmt.Sprintf("wants to go to %q%s", e.Place, along)
}

// grants is how the GM can give each of them what they want.
var grants = map[string]string{
	game.ToGo:    "Take them there with move, and let the time it takes go by with pass_time. Or have something meet them on the way, and move them only that far. If something's in the way, such as a locked gate or having to go by somewhere else first, narrate that and use no_roll.",
	game.ToRest:  "Use rest for whoever is having one, once anybody else has had their say.",
	game.ToSleep: "Use rest, with long, for whoever is sleeping, once anybody else has had their say.",
	game.ToWait:  "Use pass_time, once anybody else has had their say, or have something happen first.",
}

// wantedLines is what people are waiting for the GM to give them, and where those who
// stopped on their way are going.
func (t *Table) wantedLines(s game.State) []string {
	var lines []string
	for _, w := range s.Wished() {
		lines = append(lines, fmt.Sprintf("%s %s, and is waiting for you to say how that goes. %s If it can't be, or not yet, say why with no_roll and narrate it.", t.name(w.Actor), t.wanting(w), grants[w.Wants]))
	}
	for _, id := range s.InPlay() {
		if place := s.Bound[id]; place != "" {
			lines = append(lines, fmt.Sprintf("%s was on the way to %q and stopped here. Whether they go on is up to them.", t.name(id), place))
		}
	}
	return lines
}

// putOff stops the GM once in a turn from handing over with a wish unanswered.
func (t *Table) putOff(now *turn) error {
	wished := t.state().Wished()
	if len(wished) == 0 || !now.once("a wish that hasn't been answered") {
		return nil
	}
	return seat.Refuse("%s %s, and is waiting for you. %s If it can't be, or not yet, use no_roll and narrate why. If somebody should have their say about it first, hand over again just as you did.", t.name(wished[0].Actor), t.wanting(wished[0]), grants[wished[0].Wants])
}

// stillHere stops the GM once in a turn from letting a long time go by while somebody
// who has set off is standing where they were.
func (t *Table) stillHere(now *turn, minutes int) error {
	wished := slices.DeleteFunc(t.state().Wished(), func(w game.Event) bool { return w.Wants != game.ToGo })
	if len(wished) == 0 || minutes < longWait || !now.once("time going by before somebody goes") {
		return nil
	}
	return seat.Refuse("%s %s, and hasn't gone yet. If they go, use move first, or all that time goes by with them standing here. If something keeps them, narrate what, and use no_roll. If they do stand here all that time, do this again just as you did.", t.name(wished[0].Actor), t.wanting(wished[0]))
}

// settingOff is whoever, of these, somebody has seen set off for somewhere, and who
// hasn't gone yet because the GM has still to say how that goes.
func (t *Table) settingOff(id string, these []string) []string {
	wishes := t.state().Wishes
	return slices.DeleteFunc(slices.Clone(these), func(other string) bool {
		other = t.state().Behind(other)
		w, wants := wishes[other]
		if !wants || w.Wants != game.ToGo {
			return true
		}
		for _, e := range slices.Backward(t.Log.Events()) {
			if e.Seq < w.Seq && e.Actor == other && e.Kind == game.Action {
				return !e.Witnessed(id)
			}
		}
		return true
	})
}

// ungranted stops a scene from ending on a wish that nobody has answered.
func (t *Table) ungranted() error {
	wished := t.state().Wished()
	if len(wished) == 0 {
		return nil
	}
	return seat.Refuse("%s %s, and hasn't been answered. %s If it can't be, or not yet, use no_roll and narrate why.", t.name(wished[0].Actor), t.wanting(wished[0]), grants[wished[0].Wants])
}

// tellWish is what somebody wants, for those who may know.
func (t *Table) tellWish(to, who string, e game.Event) string {
	switch {
	case to == e.Actor && e.Wants == game.OnTheWay:
		return "[You were on your way to " + e.Place + ".]"
	case to == e.Actor && e.Wants != game.Company:
		return "[You're waiting for the Game Master to say how that goes.]"
	case to == e.Actor:
		return ""
	case to == game.GM:
		return "[" + who + " " + t.wanting(e) + "]"
	}
	others := t.namesTo(to, except(e.Who, []string{to}))
	return fmt.Sprintf("[%s asks you%s along, to %s. If you'd go too, use go to the same place. If not, stay, or say why.]", who, besides(others), e.Place)
}

func besides(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return " and " + strings.Join(names, " and ")
}

// invited finds the people somebody would like to go with them. It goes by who
// they think is there, and says nothing of anybody who has slipped away.
func (t *Table) invited(id string, names []string) (asked, hear []string, err error) {
	with := t.company(id)
	s := t.state()
	there := perceiving(s, s.Beside(id), id, "")
	for _, name := range names {
		other, ok := t.meaning(id, name)
		if !ok || !slices.Contains(with, other) {
			return nil, nil, seat.Refuse("%s isn't here with you to be asked.", name)
		}
		other = s.Behind(other)
		if slices.Contains(asked, other) {
			continue
		}
		asked = append(asked, other)
		if slices.Contains(there, other) {
			hear = append(hear, other)
		}
	}
	return asked, hear, nil
}

// asking is whoever a person has just asked along and who can still answer in this
// round.
func (t *Table) asking(id string, o lineup) bool {
	return slices.ContainsFunc(t.able(t.state().InPlay()), func(other string) bool {
		return t.spokenTo[other] == id && o.turns[other] < turnsEach(other)
	})
}
