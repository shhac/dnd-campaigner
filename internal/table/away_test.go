package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// apart has Ossara and Verdakho at the mill while so much is said in the square,
// where play is and has been for a while.
func apart(t *testing.T, said int, more ...game.Event) *Table {
	t.Helper()
	table := opened(t, slices.Concat([]game.Event{placedAt("ossara", "the mill"), placedAt("verdakho", "the mill")}, talk("lasinne", said, "drakkenne"), more)...)
	table.view = view{place: game.OpeningPlace, turns: minStay}
	table.rounds = 1
	return table
}

func TestPlayGoesBackToWhoeverHasWaitedTooLong(t *testing.T) {
	reached := func(k game.Event) game.Event {
		k.Actor, k.Text, k.SeenBy = game.GM, "A wheel turns.", withGM([]string{"ossara", "verdakho"})
		return k
	}
	for why, c := range map[string]struct {
		said    int
		more    []game.Event
		person  bool
		waiting bool
	}{
		"not for long":             {maxAway - 1, nil, false, false},
		"too long":                 {maxAway, nil, false, true},
		"sooner for a person":      {maxAlone, nil, true, true},
		"though not at once":       {maxAlone - 1, nil, true, false},
		"something reached them":   {maxAway, []game.Event{reached(game.Event{Kind: game.Narration})}, false, false},
		"a face is not much":       {maxAway, []game.Event{reached(game.Event{Kind: game.Aimed, Who: []string{"ossara"}})}, false, true},
		"another scene has begun":  {maxAway, []game.Event{{Kind: game.Beat, Actor: game.GM, SeenBy: []string{game.GM}}}, false, false},
		"they have only just come": {maxAway, []game.Event{placedAt("ossara", "the loft"), placedAt("verdakho", "the loft")}, false, false},
	} {
		table := apart(t, c.said, c.more...)
		if c.person {
			seating("ossara")(table)
		}
		if got := slices.Contains(table.leftWaiting(table.seated), "ossara"); got != c.waiting {
			t.Errorf("%s: waiting too long is %v", why, got)
		}
		if told := table.gmBriefing(false); strings.Contains(told, "Nothing has reached Ossara") != c.waiting {
			t.Errorf("%s: the GM was told %q", why, told)
		}
		gm := &turn{who: game.GM}
		if err := table.forgotten(gm, []string{"drakkenne"}); (err != nil) != c.waiting {
			t.Errorf("%s: leaving her out: %v", why, err)
		}
		if err := table.forgotten(gm, []string{"drakkenne"}); err != nil {
			t.Errorf("%s: the GM can't insist: %v", why, err)
		}
		if err := table.forgotten(&turn{who: game.GM}, []string{"drakkenne", "ossara"}); err != nil {
			t.Errorf("%s: with her: %v", why, err)
		}
	}
}

func TestSomebodyLeftWaitingGoesBeforeThoseWherePlayIs(t *testing.T) {
	for why, c := range map[string]struct {
		said, turns int
		queue       []string
		persons     []string
		more        []game.Event
		at          string
	}{
		"she has waited":              {maxAway, minStay, []string{"drakkenne", "ossara"}, nil, nil, "the mill"},
		"she hasn't":                  {maxAway - 1, minStay, []string{"drakkenne", "ossara"}, nil, nil, game.OpeningPlace},
		"she has no turn coming":      {maxAway, minStay, []string{"drakkenne"}, nil, nil, game.OpeningPlace},
		"play has only just got here": {maxAway, 1, []string{"drakkenne", "ossara"}, nil, nil, game.OpeningPlace},
		"a person goes first":         {maxAway, minStay, []string{"drakkenne", "ossara"}, []string{"drakkenne"}, nil, game.OpeningPlace},
		"unless she's one too":        {maxAway, minStay, []string{"drakkenne", "ossara"}, []string{"drakkenne", "ossara"}, nil, "the mill"},
		"a person is never kept long": {maxAlone, 1, []string{"drakkenne", "ossara"}, []string{"ossara"}, nil, "the mill"},
		"something is up in the air":  {maxAway, minStay, []string{"drakkenne", "ossara"}, nil, []game.Event{{Kind: game.Attempt, Actor: "drakkenne", Text: "Drakkenne jumps.", SeenBy: withGM([]string{"drakkenne", "lasinne"})}}, game.OpeningPlace},
	} {
		table := apart(t, c.said, c.more...)
		table.view.turns, table.view.from = c.turns, len(table.Log.Events())
		for _, id := range c.persons {
			seating(id)(table)
		}
		if table.goBack(c.queue); table.view.place != c.at {
			t.Errorf("%s: play is at %q", why, table.view.place)
		}
	}
}

func TestNobodyIsNamedToSomebodyWhoHasNeverHeardOfThem(t *testing.T) {
	goes := narrateArgs{Text: "Wren runs out into the rain.", To: []string{"Ossara", "Drakkenne"}}
	knows := func(who ...string) game.Event {
		return game.Event{Kind: game.Introduced, Actor: game.GM, Who: []string{wrenID}, Text: "a boy who runs errands", SeenBy: withGM(who)}
	}
	for why, c := range map[string]struct {
		before []game.Event
		text   string
		lost   string
	}{
		"neither has":      {nil, goes.Text, "Ossara or Drakkenne who the boy is"},
		"one has":          {[]game.Event{knows("ossara")}, goes.Text, "told Drakkenne who the boy is"},
		"both have":        {[]game.Event{knows("ossara", "drakkenne")}, goes.Text, ""},
		"they've seen him": {[]game.Event{{Kind: game.Action, Actor: wrenID, Text: "He sneezes.", SeenBy: withGM([]string{wrenID, "ossara", "drakkenne"})}}, goes.Text, ""},
		"he isn't named":   {nil, "A boy runs out into the rain.", ""},
	} {
		table := opened(t, append([]game.Event{wren}, c.before...)...)
		gm, a := &turn{who: game.GM}, goes
		a.Text = c.text
		switch err := table.unheardOf(gm, a); {
		case c.lost == "" && err != nil, c.lost != "" && err == nil:
			t.Errorf("%s: %v", why, err)
		case err != nil && !strings.Contains(err.Error(), c.lost):
			t.Errorf("%s: %v", why, err)
		}
		if err := table.unheardOf(gm, a); err != nil {
			t.Errorf("%s: the GM can't insist: %v", why, err)
		}
	}
}

// Somebody who has set off is still there until the GM says how that goes, and
// whoever saw them do it is told so. Nobody is told of anybody who slipped away.
func TestWhoeverHasSetOffIsOnTheirWayOut(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		table := lane(t)
		if _, err := table.walk(&turn{who: "drakkenne", sneaked: hidden}, "drakkenne", goArgs{Place: "the harbour", How: "Drakkenne sets off.", Hidden: hidden}); err != nil {
			t.Fatal(err)
		}
		told := table.surroundings("ossara")
		if off := strings.Contains(told, "On the way out, though they'd still hear you: Drakkenne."); off == hidden || strings.Contains(told, "harbour") {
			t.Errorf("hidden %v: Ossara was told %q", hidden, told)
		}
		if here := strings.Contains(told, "Here with you: Lasinne, Verdakho."); here == hidden {
			t.Errorf("hidden %v: Ossara was told %q", hidden, told)
		}
		if err := table.stillHere(&turn{who: game.GM}, longWait); err == nil || !strings.Contains(err.Error(), "Drakkenne wants to go") {
			t.Errorf("time goes by with him standing there: %v", err)
		}
		if err := table.stillHere(&turn{who: game.GM}, longWait-1); err != nil {
			t.Errorf("a short time can't go by: %v", err)
		}
		happen(t, table, placedAt("drakkenne", "the harbour"))
		if err := table.stillHere(&turn{who: game.GM}, longWait); err != nil {
			t.Errorf("he has gone, and still: %v", err)
		}
	}
}

// The GM is stopped by all of these in the middle of a turn, and can insist.
func TestTheGameMasterIsStoppedOverWhoeverIsLeftBehind(t *testing.T) {
	setOff := func(t *Table) {
		_, _ = t.write(game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara sets off.", SeenBy: withGM([]string{"ossara", "drakkenne"})})
		_, _ = t.write(game.Event{Kind: game.Wish, Actor: "ossara", Wants: game.ToGo, Place: "the harbour", SeenBy: withGM([]string{"ossara"})})
	}
	says(t, waits(t, setOff, func(use call) []string {
		later := m{"minutes": longWait}
		answers := []string{use("pass_time", later), use("pass_time", later)}
		use("no_roll", m{"who": "Ossara", "why": "The gate is shut."})
		return answers
	}), "Ossara wants to go", "30 minutes later")

	away := func(t *Table) {
		for _, e := range append([]game.Event{placedAt("ossara", "the mill")}, talk("lasinne", maxAway, "drakkenne")...) {
			_, _ = t.write(e)
		}
		t.view = view{place: game.OpeningPlace, turns: minStay}
	}
	says(t, waits(t, away, func(use call) []string {
		return []string{use("hand_over", handTo("Drakkenne")), use("hand_over", handTo("Drakkenne"))}
	}), "Nothing has reached Ossara for a good while, at \"the mill\"", "Over to Drakkenne")

	meets := func(t *Table) { _, _ = t.write(wren) }
	says(t, waits(t, meets, func(use call) []string {
		runs := m{"text": "Wren runs by.", "to": []string{"Ossara"}}
		answers := []string{use("narrate", runs), use("narrate", runs)}
		use("exit", m{"who": "Wren"})
		return answers
	}), "Nobody has told Ossara who the boy is", "Told to Ossara")
}

func TestARoundStartsWithWhoeverHasWaitedTooLong(t *testing.T) {
	var order []string
	table := apart(t, maxAway)
	table.Opener = newFake(t, func(who string, _ int, _ string, use call) error {
		order = append(order, who)
		use("pass", m{})
		return nil
	})
	table.life = t.Context()
	if _, err := table.round(t.Context(), []string{"drakkenne", "ossara"}); err != nil {
		t.Fatal(err)
	}
	if len(order) == 0 || order[0] != "Ossara" {
		t.Errorf("they went %q", order)
	}
}

// Whoever the GM has just read about doesn't have to be read about again.
func TestAPageIsGivenOnceInATurn(t *testing.T) {
	table := opened(t)
	page := table.Campaign.Cast[0]
	for read, want := range map[bool]bool{false: true, true: false} {
		now := &turn{who: game.GM}
		for _, d := range table.Campaign.PersonForGM(page.ID, table.state().Past) {
			if read {
				now.read = append(now.read, d.Path)
			}
		}
		told, err := table.enter(now, enterArgs{Who: page.Name, As: "a stranger", introArgs: introArgs{Known: "a stranger", Here: "passing by"}})
		if err != nil {
			t.Fatal(err)
		}
		if given := strings.Contains(told, "<document"); given != want {
			t.Errorf("read %v: given again is %v", read, given)
		}
		table = opened(t)
	}
}

// With the party in several places, whoever is last in the queue mustn't be last for
// ever.
func TestWhoeverIsPutOffTooOftenGoesNext(t *testing.T) {
	var order []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if order = append(order, who); who != game.GM {
			use("act", m{"text": "Nods."})
			return nil
		}
		if turn == 1 {
			for _, one := range []string{"Ossara", "Lasinne", "Verdakho"} {
				use("move", m{"who": []string{one}, "place": "by " + one, "agreed": []string{}, "why": one + " has gone there."})
			}
		}
		use("hand_over", handTo("Drakkenne", "Ossara", "Verdakho", "Lasinne"))
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	gm := 0
	for _, who := range order {
		if who == "Lasinne" {
			break
		}
		if who == game.GM {
			gm++
		}
	}
	if gm > 2*maxPutOff {
		t.Errorf("Lasinne went after %d of the GM's turns: %v", gm, order)
	}
}
