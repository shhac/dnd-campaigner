package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file is the weather. The GM says what the sky is doing, and which places
// are under it. Who gets wet, and when they're dry again, follows from that.

type weatherArgs struct {
	Sky    string   `json:"sky"`
	Under  []string `json:"under"`
	Soaked []string `json:"soaked"`
}

// doing is the weather as somebody out in it would say it.
var doing = map[string]string{
	game.Clear:    "Nothing is falling from the sky.",
	game.Rain:     "It's raining.",
	game.Storm:    "It's pouring, with a strong wind.",
	game.Snow:     "It's snowing.",
	game.Blizzard: "There's a blizzard.",
}

var filling = map[string]string{
	game.Drips: "Water drips from overhead.",
	game.Spray: "There's spray in the air.",
	game.Steam: "The air is full of steam.",
	game.Dust:  "The air is full of dust.",
}

func (t *Table) weatherTool() seat.Tool {
	return seat.NewTool("weather", "Say when the weather changes, such as rain starting or a snowfall ending. It's the same everywhere under the sky. The table shows it, keeps track of who gets wet and dries them, so narrate how it feels and leave the rest.",
		seat.Object(
			seat.Maybe(seat.OneOf("sky", "What it's doing from now on.", game.Skies...)),
			seat.Maybe(seat.List("under", "Any places that you haven't said are under the open sky. People elsewhere are sheltered.")),
			seat.Maybe(seat.List("soaked", "Anybody who has just been wet through by something else, such as a fall into the river."))),
		gmTool(t, t.changeWeather))
}

func (t *Table) changeWeather(_ *turn, a weatherArgs) (string, error) {
	if a.Sky == "" && len(a.Soaked) == 0 {
		return "", seat.Refuse("Say in sky what the weather is doing, or in soaked who got wet.")
	}
	ids, err := t.drenched(a.Soaked)
	if err != nil {
		return "", err
	}
	var told []string
	if a.Sky != "" {
		under := t.nearby("", a.Under)
		if _, err := t.write(game.Event{Kind: game.Weather, Actor: game.GM, Sky: a.Sky, Ways: under, SeenBy: withGM(underSky(t.state(), under))}); err != nil {
			return "", err
		}
		told = append(told, doing[a.Sky])
	}
	if len(ids) > 0 {
		if _, err := t.write(game.Event{Kind: game.Soaked, Actor: game.GM, Who: ids, SeenBy: withGM(onlookers(t.state(), ids))}); err != nil {
			return "", err
		}
		told = append(told, "Soaked: "+strings.Join(t.names(ids), ", ")+".")
	}
	return strings.Join(append(told, t.unsheltered(t.state())...), " "), nil
}

func (t *Table) drenched(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	return t.people(names)
}

// underSky is everybody under the sky who can feel what it does, with these places
// now said to be under it.
func underSky(s game.State, under []string) []string {
	out := slices.DeleteFunc(slices.Concat(s.Present(), s.Outsiders()), func(id string) bool {
		place, _ := s.Where(id)
		return s.Sights[place].Over != game.OpenSky && !slices.Contains(under, place)
	})
	return perceiving(s, out, "", "")
}

// onlookers is some people and whoever is where they can see them.
func onlookers(s game.State, ids []string) []string {
	seen := slices.Clone(ids)
	for _, id := range ids {
		for _, other := range perceiving(s, s.Beside(id), id, game.Blinded) {
			if !slices.Contains(seen, other) {
				seen = append(seen, other)
			}
		}
	}
	return seen
}

// weather reminds the GM of what the sky is doing, which nothing else ends.
func (t *Table) weather(s game.State) []string {
	if s.Sky == "" {
		return []string{"Nobody has said what the weather is. Use weather, even if it's clear."}
	}
	lines := append([]string{doing[s.Sky]}, t.unsheltered(s)...)
	wet := s.Drenched(slices.Concat(s.Present(), s.Outsiders()))
	for _, how := range []string{game.Wetted, game.Damp, game.Snowy} {
		if len(wet[how]) > 0 {
			lines = append(lines, seems[how]+strings.Join(t.names(wet[how]), ", ")+".")
		}
	}
	return lines
}

// seems is how people look who are wet, before their names.
var seems = map[string]string{
	game.Wetted: "Wet through: ",
	game.Damp:   "A bit wet: ",
	game.Snowy:  "With snow on them: ",
}

// unsheltered is where people are without it having been said whether what falls
// from the sky falls on them.
func (t *Table) unsheltered(s game.State) []string {
	if !s.Falling() {
		return nil
	}
	var unsaid []string
	for _, id := range slices.Concat(s.Present(), s.Outsiders()) {
		if place, _ := s.Where(id); s.Sights[place].Over == "" && !slices.Contains(unsaid, fmt.Sprintf("%q", place)) {
			unsaid = append(unsaid, fmt.Sprintf("%q", place))
		}
	}
	if len(unsaid) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("You haven't said whether it falls on whoever is at %s. If it does, use weather again with that in under. If it doesn't, describe it with over.", strings.Join(unsaid, " or "))}
}

// overhead is whether a place is under the sky, for the GM.
func overhead(s game.State, place string) string {
	return map[string]string{game.OpenSky: " It's under the open sky.", game.Roof: " It's under a roof."}[s.Sights[place].Over]
}

// weathered is what somebody can feel of the weather, and see of what it has done
// to the people with them. In the rain it goes without saying that they're wet.
func (t *Table) weathered(id string, s game.State) string {
	place, _ := s.Where(id)
	falls := s.Falls(place)
	if falls != "" {
		return " " + doing[falls] + filling[falls]
	}
	told := map[string]string{
		game.Wetted: " You're still wet through.",
		game.Damp:   " Your clothes are still a bit wet.",
		game.Snowy:  " There's still snow on you.",
	}[s.Wet[id].How]
	if s.Has(id, game.Blinded) {
		return told
	}
	wet := s.Drenched(t.company(id))
	for _, how := range []string{game.Wetted, game.Snowy} { // nobody would remark on damp
		if len(wet[how]) > 0 {
			told += " " + seems[how] + strings.Join(t.namesTo(id, wet[how]), ", ") + "."
		}
	}
	return told
}
