package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestWhoeverLooksForSomethingHearsWhatTheyFind(t *testing.T) {
	alone, all := []string{game.GM, "ossara"}, withGM(four)
	looks := func(hope string, seen []string) game.Event {
		return game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara goes through the drawers.", Hope: hope, SeenBy: seen}
	}
	searches := game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara sends the owl to search the loft for a lamp.", SeenBy: alone}
	openly := searches
	openly.SeenBy = all
	said := func(seen []string) game.Event {
		return game.Event{Kind: game.Narration, Actor: game.GM, Text: "Dust.", SeenBy: seen}
	}
	for name, c := range map[string]struct {
		events  []game.Event
		waiting bool
	}{
		"unnoticed, and nobody has answered":    {[]game.Event{looks("Is there a letter?", alone)}, true},
		"told something that everybody heard":   {[]game.Event{looks("Is there a letter?", alone), said(all)}, true},
		"told something meant for them":         {[]game.Event{looks("Is there a letter?", alone), said(alone)}, false},
		"in front of everybody, and answered":   {[]game.Event{looks("Is there a letter?", all), said(all)}, false},
		"in front of everybody, and unanswered": {[]game.Event{looks("Is there a letter?", all)}, true},
		"answered to somebody else":             {[]game.Event{looks("Is there a letter?", all), said([]string{game.GM, "lasinne"})}, true},
		"without saying so, unnoticed":          {[]game.Event{searches}, true},
		"without saying so, in front of others": {[]game.Event{openly}, false},
		"doing something else unnoticed":        {[]game.Event{{Kind: game.Action, Actor: "ossara", Text: "Ossara pockets the spoon.", SeenBy: alone}}, false},
		"in a scene that's over":                {[]game.Event{looks("Is there a letter?", alone), {Kind: game.Beat, Actor: game.GM, Text: "Over.", SeenBy: []string{game.GM}}}, false},
	} {
		table := opened(t, c.events...)
		now := &turn{who: game.GM}
		if err := table.unfound(now); (err != nil) != c.waiting {
			t.Errorf("%s: %v", name, err)
		} else if err != nil && !strings.Contains(err.Error(), "Ossara is waiting to hear") {
			t.Errorf("%s: the GM was told %v", name, err)
		}
		if err := table.unfound(now); err != nil {
			t.Errorf("%s: stopped twice", name)
		}
		if told := strings.Join(table.standing(table.state()), "\n"); strings.Contains(told, "is waiting to hear") != c.waiting {
			t.Errorf("%s: as their turn starts, the GM is told %q", name, told)
		}
	}
}

func TestWhatSomebodyMakesIsTheirs(t *testing.T) {
	table := opened(t)
	writes := actArgs{Text: "Ossara letters the board, and stands back from it.", Makes: "the painted sign"}
	if _, err := table.act(&turn{who: "ossara"}, "ossara", writes); err != nil {
		t.Fatal(err)
	}
	if _, has := table.state().Holds("ossara", "painted sign"); !has {
		t.Fatal("she hasn't got it")
	}
	made := table.Log.Events()[len(table.Log.Events())-1]
	if gm, by := table.tell(game.GM, made), table.tell("lasinne", made); !strings.Contains(gm, "just made it") || strings.Contains(by, "just made it") {
		t.Errorf("the GM was told %q, and Lasinne %q", gm, by)
	}
	if _, err := table.act(&turn{who: "ossara"}, "ossara", writes); err != nil || len(table.state().Things["ossara"]) != 1 {
		t.Errorf("going on with it made another: %v, %v", table.state().Things["ossara"], err)
	}
	if _, err := table.give(&turn{who: "ossara"}, "ossara", giveArgs{What: "painted sign", To: "Lasinne"}); err != nil {
		t.Errorf("she couldn't hand it over: %v", err)
	}
	coins := actArgs{Text: "Ossara strikes a coin.", Makes: "3 " + table.Campaign.Money.First()}
	if _, err := table.act(&turn{who: "ossara"}, "ossara", coins); err == nil {
		t.Error("she made money")
	}
}

func TestAThingIsntPutOnRecordTwice(t *testing.T) {
	table := opened(t, game.Event{Kind: game.Hand, Actor: "ossara", Exchange: &game.Exchange{To: "ossara", Thing: game.Thing{Name: "brass key"}}, SeenBy: withGM(four)})
	now := &turn{who: game.GM}
	again := handArgs{What: "the brass key", Into: "Ossara", To: []string{"everyone"}}
	if _, err := table.changeHands(now, again); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("the GM was told %v", err)
	}
	if _, err := table.changeHands(now, again); err != nil || len(table.state().Things["ossara"]) != 2 {
		t.Errorf("there can't be another: %v", err)
	}
}

func TestOnlyTheWordsOfNobodyInPlayCanBeNarrated(t *testing.T) {
	const id = "cast/currodze"
	table := opened(t, game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{id}, Name: "Currodze", Voice: "the innkeeper", Place: game.OpeningPlace, SeenBy: []string{game.GM, id}})
	for text, want := range map[string][]bool{
		"The owl thinks at her: “Nobody has been here lately.”": {true, false},
		"The innkeeper says: “Nobody has been here lately.”":    {true, true},
		"The street is empty.": {false, false},
	} {
		now := &turn{who: game.GM}
		for i, stopped := range want {
			if err := table.putsWords(now, text); (err != nil) != stopped {
				t.Errorf("%q, time %d: %v", text, i+1, err)
			}
		}
	}
}

func TestOneOfSeveralCanBeHandedOver(t *testing.T) {
	table := opened(t, game.Event{Kind: game.Hand, Actor: "ossara", Exchange: &game.Exchange{To: "ossara", Thing: game.Thing{Name: "three stamped passes"}}, SeenBy: withGM(four)})
	for _, to := range []string{"Lasinne", "Drakkenne", "Verdakho"} {
		if _, err := table.give(&turn{who: "ossara"}, "ossara", giveArgs{What: "a stamped pass", To: to}); err != nil {
			t.Errorf("%s couldn't be given one: %v", to, err)
		}
	}
	for id, want := range map[string]int{"lasinne": 1, "drakkenne": 1, "verdakho": 1, "ossara": 0} {
		if got := len(table.state().Things[id]); got != want {
			t.Errorf("%s has %v", id, table.state().Things[id])
		}
	}
}

func TestOneOfWhatSomebodyBeganWithCanBeHandedOver(t *testing.T) {
	table := opened(t)
	c, _ := table.Campaign.Character("lasinne")
	if !slices.Contains(c.Lots(), "Two clay pots of salve") {
		t.Fatalf("her sheet says she has %q", c.Lots())
	}
	for i := range 3 {
		_, err := table.give(&turn{who: "lasinne"}, "lasinne", giveArgs{What: "a clay pot of salve", To: "Ossara"})
		if (err != nil) != (i == 2) {
			t.Errorf("handing over number %d: %v", i+1, err)
		}
	}
	if got := table.state().Things["ossara"]; len(got) != 2 {
		t.Errorf("Ossara has %v", got)
	}
}

func TestAnAnswerThatsOnItsWayIsAnAnswer(t *testing.T) {
	table := opened(t, game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara goes through the drawers.", Hope: "Where the key is.", SeenBy: []string{game.GM, "ossara"}})
	if len(table.sought()) != 1 {
		t.Fatal("nobody is waiting")
	}
	table.held.waits = []game.Event{{Kind: game.Narration, Actor: game.GM, Text: "Empty.", SeenBy: []string{game.GM, "ossara"}}}
	if got := table.sought(); len(got) != 0 {
		t.Errorf("still waiting for %v", got)
	}
}
