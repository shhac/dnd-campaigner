package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
)

var four = []string{"drakkenne", "lasinne", "ossara", "verdakho"}

// opened is a table where everybody is in the square, and these things have
// happened since.
func opened(t *testing.T, events ...game.Event) *Table {
	t.Helper()
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	happen(t, table, events...)
	return table
}

func happen(t *testing.T, table *Table, events ...game.Event) {
	t.Helper()
	for _, e := range events {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
}

// talk is somebody saying this many things in front of these people.
func talk(who string, times int, to ...string) []game.Event {
	return slices.Repeat([]game.Event{{Kind: game.Speech, Actor: who, Text: "Well now.", SeenBy: withGM(append(to, who))}}, times)
}

func regard(who, about, text string) game.Event {
	return game.Event{Kind: game.Noted, Actor: who, Who: []string{about}, Text: text, SeenBy: []string{who}}
}

func TestPeopleAreAskedForNotesWhenThereIsSomethingToSay(t *testing.T) {
	over := game.Event{Kind: game.Beat, Actor: game.GM, Text: "Done.", SeenBy: withGM(nil)}
	gone := game.Event{Kind: game.Passing, Actor: game.GM, Who: []string{"drakkenne"}, Closed: true, SeenBy: withGM([]string{"ossara", "lasinne"})}
	table := opened(t, append(talk("drakkenne", manyDealings, four...), talk("lasinne", manyDealings-1, four...)...)...)
	if told := table.pondering("ossara"); told != "" {
		t.Errorf("asked in the middle of a scene: %q", told)
	}
	happen(t, table, gone)
	if who := table.occasion("ossara"); !slices.Equal(who, []string{"drakkenne"}) {
		t.Errorf("once Drakkenne had gone, asked about %v", who)
	}
	if who := table.occasion("verdakho"); len(who) > 0 {
		t.Errorf("who never saw her go was asked about %v", who)
	}
	if told := table.pondering("ossara"); !strings.Contains(told, "Drakkenne") {
		t.Errorf("told %q", told)
	}
	if told := table.pondering("ossara"); told != "" {
		t.Errorf("asked twice: %q", told)
	}
	happen(t, table, append(talk("lasinne", 1, four...), over)...)
	if who := table.occasion("ossara"); !slices.Equal(who, []string{"lasinne"}) {
		t.Errorf("once the scene was over, asked about %v", who)
	}
	happen(t, table, regard("ossara", "lasinne", "A friend."))
	if who := table.occasion("ossara"); len(who) > 0 {
		t.Errorf("having written, asked about %v", who)
	}
	table.played.seated["verdakho"] = true
	if told := table.pondering("verdakho"); told != "" {
		t.Errorf("a person was asked: %q", told)
	}
}

func TestSomebodyIsNeverStoppedFromGoingForTheirNotes(t *testing.T) {
	table := opened(t, talk("drakkenne", manyDealings, four...)...)
	if _, err := table.write(game.Event{Kind: game.Described, Actor: game.GM, Place: game.OpeningPlace, Text: "A square.", Ways: []string{"the yard"}, SeenBy: withGM(four)}); err != nil {
		t.Fatal(err)
	}
	if answer, err := table.walk(&turn{who: "ossara"}, "ossara", goArgs{Place: "the yard", How: "Ossara runs for the yard."}); err != nil {
		t.Errorf("Ossara was stopped: %q, %v", answer, err)
	}
	if told := table.pondering("ossara"); !strings.Contains(told, "Drakkenne") {
		t.Errorf("as her next turn started she was told %q", told)
	}
	if told := table.pondering("ossara"); told != "" {
		t.Errorf("asked twice: %q", told)
	}
}

func TestNotesAreShownWhenPeopleMeetAgain(t *testing.T) {
	table := opened(t, regard("ossara", "drakkenne", "I don't trust her."), regard("ossara", "drakkenne", "I trust her now."), regard("drakkenne", "ossara", "She's hiding something."))
	told := table.recollect("ossara")
	if !strings.Contains(told, "I trust her now") || strings.Contains(told, "don't trust") || strings.Contains(told, "hiding") {
		t.Errorf("told %q", told)
	}
	if again := table.recollect("ossara"); again != "" {
		t.Errorf("told again while nobody had moved: %q", again)
	}
	for _, place := range []string{"the loft", game.OpeningPlace} {
		if _, err := table.move(&turn{who: game.GM}, moveArgs{Who: []string{"Drakkenne"}, Place: place, Why: "Drakkenne is carried there.", Taken: true}); err != nil {
			t.Fatal(err)
		}
		if told := table.recollect("ossara"); strings.Contains(told, "I trust her now") != (place == game.OpeningPlace) {
			t.Errorf("with Drakkenne gone to %s, told %q", place, told)
		}
	}
	if told := table.context("ossara", nil, table.Log.Events()); !strings.Contains(told, "I trust her now") {
		t.Error("a conversation that starts afresh doesn't have her notes")
	}
}

// The GM has somebody outside the party in hand between one entrance and the
// next, so their notes are the GM's too. Nobody else's are.
func TestSomebodyOutsideThePartyWritesBeforeTheyGo(t *testing.T) {
	parting := ""
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case who == "Currodze" && strings.Contains(told, "leaving the story"):
			parting = told
			use("journal", m{"text": "I sold them rope.", "people": []m{{"who": "Ossara", "note": "She paid too much."}}})
			use("say", m{"text": "Wait!"})
		case who == "Currodze":
			for range manyDealings {
				use("say", m{"text": "Rope?"})
			}
		case who == "Ossara" && !closing(told):
			for range manyDealings {
				use("say", m{"text": "How much?"})
			}
		case who != game.GM || closing(told):
		case turn == 1:
			use("enter", m{"who": "Currodze", "as": "the rope seller", "known_for": "selling rope"})
			use("cue", m{"who": "the rope seller", "prompt": "Sell."})
			use("hand_over", handTo("Ossara"))
		case turn == 2:
			use("exit", m{"who": "the rope seller"})
			use("hand_over", handTo("Lasinne"))
		case turn == 3:
			use("enter", m{"who": "Currodze", "as": "the rope seller", "known_for": "selling rope"})
			use("cue", m{"who": "the rope seller", "prompt": "Sell more."})
			use("hand_over", handTo("Lasinne"))
		default:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	if !strings.Contains(parting, "Ossara") {
		t.Fatalf("the rope seller was told %q", parting)
	}
	if e := find(t, log, "paid too much"); e.Kind != game.Noted || !slices.Equal(slices.Sorted(slices.Values(e.SeenBy)), slices.Sorted(slices.Values(withGM(e.SeenBy[1:])))) || len(e.SeenBy) != 2 {
		t.Errorf("%s was seen by %v", e.Kind, e.SeenBy)
	}
	if n := strings.Count(fake.given["Currodze"].String(), "What you have on those who are newly with you"); n == 0 {
		t.Error("nobody reminded the rope seller of Ossara")
	}
	if !strings.Contains(fake.given[game.GM].String(), "paid too much") || strings.Contains(fake.given["Ossara"].String(), "paid too much") {
		t.Error("the note reached the wrong people")
	}
	for _, said := range spokenBy(log, game.CastID("currodze")) {
		if said == "Wait!" {
			t.Error("somebody who had gone went on talking")
		}
	}
}

func TestAJournalKeepsANoteOnlyOnPeopleWhoHaveMet(t *testing.T) {
	table := opened(t, talk("drakkenne", 1, "drakkenne", "ossara")...)
	now := &turn{who: "ossara"}
	for who, want := range map[string]bool{"Drakkenne": true, "Tsveri": false, "Ossara": false, "Nobody at all": false} {
		before := count(table.Log, game.Noted)
		answer, err := table.journal(now, "ossara", journalArgs{Text: "Dear me.", People: []regardArgs{{Who: who, Note: "Hm."}}})
		if kept := count(table.Log, game.Noted) > before; err != nil || kept != want || strings.Contains(answer, "haven't met") == want {
			t.Errorf("a note on %s: %q, %v", who, answer, err)
		}
	}
	if n := count(table.Log, game.Journal); n != 4 {
		t.Errorf("the entry itself was kept %d times", n)
	}
	if _, err := table.journal(now, "ossara", journalArgs{}); err == nil {
		t.Error("an empty journal was taken")
	}
	if _, err := table.journal(&turn{who: "ossara", purpose: toRecord}, "ossara", journalArgs{People: []regardArgs{{Who: "Drakkenne", Note: "Hm."}}}); err == nil {
		t.Error("a session ended without a journal")
	}
}

func TestWhatHappensIsCountedByWhoeverSawIt(t *testing.T) {
	kiss := func(to ...string) game.Event {
		return game.Event{Kind: game.Action, Actor: "drakkenne", Text: "Drakkenne kisses Ossara.", SeenBy: withGM(to)}
	}
	over := game.Event{Kind: game.Beat, Actor: game.GM, Text: "Done.", SeenBy: withGM(nil)}
	table := opened(t, kiss("drakkenne", "ossara"))
	happen(t, table, talk("lasinne", maxRetelling, four...)...)
	happen(t, table, kiss(four...), over, kiss(four...))
	broken := true
	table.life = t.Context()
	table.Tallies = func(_ context.Context, s remember.Scene) ([]remember.Deed, error) {
		if broken {
			return nil, errors.New("gone")
		}
		var deeds []remember.Deed
		for _, l := range s.Lines {
			if l.N > 0 && strings.Contains(l.Text, "kisses") {
				deeds = append(deeds, remember.Deed{Line: l.N, By: "Drakkenne", To: []string{"Ossara"}, What: "kissed", Together: true})
			}
		}
		return deeds, nil
	}
	for _, broken = range []bool{true, false} {
		table.sceneOver()
		ctx, done := context.WithTimeout(t.Context(), 5*time.Second)
		if err := table.settleUp(ctx); err != nil {
			t.Fatal(err)
		}
		done()
	}
	for who, want := range map[string]string{"ossara": "You kissed Drakkenne, twice", "lasinne": "Drakkenne kissed Ossara, once"} {
		if told := strings.Join(table.regarding(who, table.known(who), []string{"drakkenne"}), ""); !strings.Contains(told, want) {
			t.Errorf("%s was told %q", who, told)
		}
	}
	events := table.Log.Events()
	again := events[slices.IndexFunc(events, func(e game.Event) bool { return e.Kind == game.Counted && e.Witnessed("lasinne") })]
	if told := table.tell("ossara", again); !strings.Contains(told, "twice so far") {
		t.Errorf("Ossara was told %q of a second kiss", told)
	}
	if told := table.tell("lasinne", again); told != "" {
		t.Errorf("Lasinne was told %q of the first she'd seen", told)
	}
	before := len(table.Log.Events())
	table.sceneOver()
	if table.tallying.busy || len(table.Log.Events()) != before {
		t.Error("a scene was counted twice, or before it was over")
	}
}

func TestOneThingToldInTwoPartsIsCountedOnce(t *testing.T) {
	kissed := func(line int, by string, to ...string) game.Event {
		return game.Event{Kind: game.Counted, Who: []string{by}, To: []string{"ossara"}, Text: "kissed", Of: line, SeenBy: withGM(to)}
	}
	whole := kissed(10, "drakkenne", four...)
	for name, c := range map[string]struct {
		part game.Event
		want bool
	}{
		"whispered next":  {kissed(11, "drakkenne", "drakkenne", "ossara"), true},
		"an hour later":   {kissed(40, "drakkenne", "drakkenne", "ossara"), false},
		"by another":      {kissed(11, "lasinne", "drakkenne", "ossara"), false},
		"in front of all": {kissed(11, "drakkenne", four...), false},
	} {
		if got := retold(c.part, whole); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSomebodyThinksBackOverOnlyWhatTheySaw(t *testing.T) {
	var asked []remember.Line
	answers := map[string]string{}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		switch who {
		case "Drakkenne":
			use("say", m{"text": "Between us, I lied.", "to": []string{"Lasinne"}})
			use("say", m{"text": "Lovely weather."})
		case "Ossara":
			answers["first"] = use("think_back", m{"of": "How often has Drakkenne talked of the weather?"})
			answers["second"] = use("think_back", m{"of": "And of rope?"})
			use("pass", m{})
		}
		return around("Drakkenne", "Ossara")(who, turn, told, use)
	})
	table := ember(t, openLog(t), 1, fake)
	table.Search = func(_ context.Context, _ string, lines []remember.Line) ([]int, error) {
		asked = lines
		i := slices.IndexFunc(lines, func(l remember.Line) bool { return strings.Contains(l.Text, "weather") })
		return []int{lines[i].N}, nil
	}
	play(t, table)
	if !strings.Contains(answers["first"], "once") || !strings.Contains(answers["first"], "Lovely weather") {
		t.Errorf("Ossara remembered %q", answers["first"])
	}
	if !strings.Contains(answers["second"], "once already") {
		t.Errorf("a second time she was told %q", answers["second"])
	}
	if slices.ContainsFunc(asked, func(l remember.Line) bool { return strings.Contains(l.Text, "I lied") }) {
		t.Error("Ossara thought back over what she never heard")
	}
}

func TestPeopleGoInTheOrderTheyWereNudged(t *testing.T) {
	table := opened(t)
	for _, id := range []string{"verdakho", "drakkenne", "ossara", "verdakho"} {
		if err := table.Nudge(id, "Say something."); err != nil {
			t.Fatal(err)
		}
	}
	if err := table.Relent("drakkenne"); err != nil {
		t.Fatal(err)
	}
	if who := table.keen(nil); !slices.Equal(who, []string{"verdakho", "ossara"}) {
		t.Errorf("the order was %v", who)
	}
}

// Rewording a note when hardly anything has changed only gets in the way of a turn.
func TestANoteIsntAskedForAgainUntilThereIsMoreToSay(t *testing.T) {
	over := game.Event{Kind: game.Beat, Actor: game.GM, Text: "Done.", SeenBy: withGM(nil)}
	for dealt, want := range map[int]int{moreDealings - 1: 0, moreDealings: 1} {
		table := opened(t, append(append([]game.Event{regard("ossara", "lasinne", "A friend.")}, talk("lasinne", dealt, four...)...), over)...)
		if who := table.occasion("ossara"); len(who) != want {
			t.Errorf("after %d more things, asked about %v", dealt, who)
		}
	}
}

func TestNotesAreAskedForAfterATurnAndOnceMoreIfForgotten(t *testing.T) {
	over := game.Event{Kind: game.Beat, Actor: game.GM, Text: "Done.", SeenBy: withGM(nil)}
	table := opened(t, append(talk("drakkenne", manyDealings, four...), over)...)
	asks, _ := table.asks("ossara")
	if turn, notes := strings.Index(asks, playerBriefing), strings.Index(asks, "use journal"); notes < turn || !strings.Contains(asks, "and not before") {
		t.Errorf("she's asked for notes at %d, and to take her turn at %d", notes, turn)
	}
	table.unwritten("ossara")
	if asks, _ = table.asks("ossara"); !strings.Contains(asks, "use journal") {
		t.Error("she forgot, and wasn't asked again")
	}
	table.unwritten("ossara")
	if asks, _ = table.asks("ossara"); strings.Contains(asks, "use journal") {
		t.Error("she was asked a third time")
	}
	table = opened(t, append(talk("drakkenne", manyDealings, four...), over)...)
	table.asks("ossara")
	happen(t, table, game.Event{Kind: game.Journal, Actor: "ossara", Text: "Nothing new.", SeenBy: []string{"ossara"}})
	table.unwritten("ossara")
	if asks, _ = table.asks("ossara"); strings.Contains(asks, "use journal") {
		t.Error("she'd written, and was asked again")
	}
}
