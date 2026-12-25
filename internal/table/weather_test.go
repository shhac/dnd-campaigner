package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func gathered(t *testing.T) *Table {
	t.Helper()
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	return table
}

func TestOnlyWhoeverIsThereSeesHowWetSomebodyIs(t *testing.T) {
	table := gathered(t)
	all := table.state().Present()
	for _, e := range []game.Event{
		{Kind: game.Move, Who: []string{"ossara"}, Place: "the loft", SeenBy: withGM(all)},
		{Kind: game.Narration, Actor: game.GM, Text: "Quiet.", SeenBy: withGM(all)},
	} {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := table.changeWeather(nil, weatherArgs{Soaked: []string{"Lasinne"}}); err != nil {
		t.Fatal(err)
	}
	for who, want := range map[string]string{"lasinne": "You're still wet through.", "drakkenne": "Wet through: Lasinne.", "ossara": ""} {
		told := table.surroundings(who)
		if want == "" && strings.Contains(strings.ToLower(told), "wet") || !strings.Contains(told, want) {
			t.Errorf("%s was told %q", who, told)
		}
	}
}

func TestTheGMIsAskedWhereTheRainFalls(t *testing.T) {
	table := gathered(t)
	answer, err := table.changeWeather(nil, weatherArgs{Sky: game.Rain})
	if err != nil || !strings.Contains(answer, "You haven't said whether it falls on whoever is at") {
		t.Fatalf("%q, %v", answer, err)
	}
	if last := table.Log.Events()[len(table.Log.Events())-1]; !slices.Equal(last.SeenBy, []string{game.GM}) {
		t.Errorf("before anybody was out in it, it was known to %v", last.SeenBy)
	}
	if _, err := table.describe(nil, describeArgs{Place: game.OpeningPlace, What: "A square."}); err == nil {
		t.Error("the GM can leave out whether it rains on them")
	}
	if _, err := table.describe(nil, describeArgs{Place: game.OpeningPlace, What: "A square.", Over: game.OpenSky}); err != nil {
		t.Fatal(err)
	}
	if told := table.surroundings("ossara"); !strings.Contains(told, "It's raining.") {
		t.Errorf("out in the rain, Ossara was told %q", told)
	}
	if told := strings.Join(table.weather(table.state()), " "); strings.Contains(told, "You haven't said") {
		t.Errorf("the GM is still asked: %q", told)
	}
}

func TestNothingChangesIfSomebodySoakedIsNotThere(t *testing.T) {
	table := gathered(t)
	before := len(table.Log.Events())
	if _, err := table.changeWeather(nil, weatherArgs{Sky: game.Rain, Soaked: []string{"Nobody Atall"}}); err == nil {
		t.Error("somebody who isn't there got wet")
	}
	if after := len(table.Log.Events()); after != before {
		t.Errorf("%d things were recorded", after-before)
	}
}
