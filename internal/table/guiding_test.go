package table

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/overhear"
)

func TestWhatIsToldElsewhereWaitsUntilPlayGetsThere(t *testing.T) {
	heard := map[string][]string{}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		heard[who] = append(heard[who], told)
		switch {
		case closing(told):
		case who != game.GM:
			use("act", m{"text": who + " waits."})
		case turn == 1:
			use("move", m{"who": []string{"Ossara"}, "place": "the yard"})
			use("narrate", m{"text": "The square is empty.", "to": []string{"Drakkenne", "Lasinne", "Verdakho"}})
			if answer := use("narrate", m{"text": "The yard is dark.", "to": []string{"Ossara"}}); !strings.Contains(answer, "when play gets to them") {
				t.Errorf("the GM was told %q", answer)
			}
			use("hand_over", handTo("Drakkenne"))
		case turn == 2:
			for range 2 {
				use("hand_over", handTo("Ossara"))
			}
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	var order []string
	for _, e := range log.Events() {
		if e.Kind == game.Narration || e.Kind == game.Action {
			order = append(order, e.Text)
		}
	}
	if want := []string{"The square is empty.", "Drakkenne waits.", "The yard is dark.", "Ossara waits."}; !slices.Equal(order, want) {
		t.Errorf("%q", order)
	}
	if !strings.Contains(heard["Ossara"][0], "The yard is dark.") {
		t.Errorf("Ossara was told %q", heard["Ossara"][0])
	}
	if !strings.Contains(heard[game.GM][1], "Told to Ossara, and they'll have it when play gets to them: The yard is dark.") {
		t.Errorf("the GM was told %q", heard[game.GM][1])
	}
}

func TestNothingHeldBackIsLostWhenPlayStops(t *testing.T) {
	log := openLog(t)
	table := ember(t, log, 1, newFake(t, func(string, int, string, call) error { return nil }))
	ctx, stop := context.WithCancel(t.Context())
	table.Hold = func(context.Context) error {
		table.held.waits = []game.Event{{Kind: game.Narration, Actor: game.GM, Text: "The yard is dark.", SeenBy: []string{game.GM, "ossara"}}}
		stop()
		return ctx.Err()
	}
	_ = table.Play(ctx)
	if count(log, game.Narration) != 1 {
		t.Error("it was never told")
	}
}

func TestTheGMIsStoppedOnceFromTellingWhatOnlyOthersKnow(t *testing.T) {
	var answers, read []string
	var reading sync.Mutex
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who != game.GM:
			use("pass", m{})
		case turn == 1:
			use("narrate", m{"text": "It's morning.", "to": []string{"everyone"}}) // everyone knows everything so far
			use("narrate", m{"text": "Her glove is empty.", "to": []string{"Ossara"}})
			leak := m{"text": "The glove again.", "to": []string{"Drakkenne"}}
			answers = append(answers, use("narrate", leak), use("narrate", leak))
			turns := handTo("Ossara", "Drakkenne")
			turns["turns"].([]m)[1]["prompt"] = "Do you ask about the glove?"
			answers = append(answers, use("hand_over", turns), use("hand_over", turns))
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Overhear = func(_ context.Context, lately []string, to, passage string) (overhear.Slip, bool) {
		reading.Lock()
		read = append(read, to+": "+passage)
		reading.Unlock()
		if !slices.ContainsFunc(lately, func(l string) bool {
			return strings.HasPrefix(l, "[known to Ossara") && strings.Contains(l, "Her glove is empty.")
		}) {
			t.Errorf("the reader wasn't told who knows: %q", lately)
		}
		return overhear.Slip{Who: "Drakkenne", Words: "glove"}, strings.Contains(passage, "glove")
	}
	play(t, table)
	for i, stopped := range []bool{true, false, true, false} {
		if strings.Contains(answers[i], "Drakkenne wouldn't know this") != stopped {
			t.Errorf("answer %d: %q", i, answers[i])
		}
	}
	if slices.ContainsFunc(read, func(r string) bool { return strings.Contains(r, "morning") }) {
		t.Errorf("nobody had missed anything, but it was read: %q", read)
	}
	told := 0
	for _, e := range log.Events() {
		if e.Text == "The glove again." {
			told++
		}
	}
	if told != 1 {
		t.Errorf("told %d times", told)
	}
}

func TestAPhraseIsWornOutOnceSomebodyHasUsedItALot(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	for _, text := range []string{
		"Forgive me, Drakkenne. I went to the well in the square.", "I was slow, forgive me.", "Forgive me. It's late.", "Ah. Forgive me, Drakkenne.",
		"I don't know the way.", "I went to the inn, Drakkenne.", "Is it by the well?",
	} {
		if _, err := table.write(game.Event{Kind: game.Speech, Actor: "ossara", Text: text, SeenBy: []string{game.GM, "ossara"}}); err != nil {
			t.Fatal(err)
		}
	}
	if worn := table.wornOut("ossara"); !slices.Equal(worn, []string{"forgive me"}) {
		t.Errorf("%q", worn)
	}
	if worn := table.wornOut("drakkenne"); len(worn) != 0 {
		t.Errorf("Drakkenne hasn't said anything, but has worn out %q", worn)
	}
}

func TestWhatHasToBeSaidEarlyIsAskedForUntilItIs(t *testing.T) {
	var answers, told []string
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		if closing(heard) || who != game.GM {
			if who != game.GM && !closing(heard) {
				use("pass", m{})
			}
			return nil
		}
		told = append(told, heard)
		if turn == 1 {
			use("hand_over", handTo("Ossara"))
			return nil
		}
		end := m{"summary": "Done.", "took": 1}
		answers = append(answers, use("end_beat", end))
		answers = append(answers, use("made_plain", m{"what": "The bell means"}), use("made_plain", m{"what": "Something else entirely"}))
		answers = append(answers, use("end_beat", end))
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Campaign.Early = []campaign.Early{{What: "The bell means that the gates are shut", Scene: 1}, {What: "Who built the tower", Scene: 3}}
	play(t, table)
	if !strings.Contains(told[0], "The bell means") || strings.Contains(told[0], "the tower") {
		t.Errorf("the GM was told %q", told[0])
	}
	for i, want := range []string{"The bell means", "Good.", "isn't one of them", "last scene"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d should say %q: %q", i, want, answers[i])
		}
	}
	for _, e := range log.Events() {
		if e.Kind == game.Plain && len(e.SeenBy) != 1 {
			t.Errorf("only the GM keeps count: %v", e.SeenBy)
		}
	}
}

func TestANudgeCanBeTakenBackUntilItsHeard(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	if err := table.Relent("lasinne"); err == nil {
		t.Error("there was nothing to take back")
	}
	if err := table.Nudge("lasinne", "Go home."); err != nil {
		t.Fatal(err)
	}
	if err := table.Relent("lasinne"); err != nil {
		t.Fatal(err)
	}
	if err := table.stir(&turn{who: "lasinne"}); err != nil || count(table.Log, game.Nudge) != 0 {
		t.Errorf("she was nudged after all: %v", err)
	}
	for _, text := range []string{"Go to bed.", "Go home."} {
		if err := table.Nudge("lasinne", text); err != nil {
			t.Fatal(err)
		}
	}
	if got := table.Nudged(); len(got) != 1 || got["lasinne"] != "Go home." {
		t.Errorf("what waits for her is %v", got)
	}
	if _, err := table.write(game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"lasinne"}, Place: "the yard", SeenBy: []string{game.GM, "lasinne"}}); err != nil {
		t.Fatal(err)
	}
	if err := table.stir(&turn{who: "lasinne"}); err != nil {
		t.Fatal(err)
	}
	if told := table.news("lasinne", 0); !strings.Contains(told, "Go home. [You were at where the story opens") {
		t.Errorf("she was told %q", told)
	}
}

func TestSomebodyWhoCutsInHasHeardWhatWasHeldForThem(t *testing.T) {
	var table *Table
	first := ""
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Ossara" && first == "":
			first = told
			use("pass", m{})
		case who != game.GM:
			use("pass", m{})
		case turn == 1:
			use("move", m{"who": []string{"Ossara"}, "place": "the yard"})
			use("narrate", m{"text": "The square is empty.", "to": []string{"Drakkenne"}})
			use("narrate", m{"text": "The yard is dark.", "to": []string{"Ossara"}})
			use("hand_over", handTo("Drakkenne"))
			if err := table.Ask("ossara"); err != nil {
				t.Error(err)
			}
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	table = ember(t, openLog(t), 1, fake)
	play(t, table)
	if !strings.Contains(first, "The yard is dark.") {
		t.Errorf("Ossara was told %q", first)
	}
}

func TestPeopleOutsideThePartyArentToldWhoAnybodyIs(t *testing.T) {
	log := openLog(t)
	table := ember(t, log, 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Mardvex", "Currodze"} {
		if _, err := table.write(game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{game.CastID(name)}, Name: name, Voice: name, Place: game.OpeningPlace, SeenBy: []string{game.GM, game.CastID(name)}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := table.introduce(nil, introduceArgs{Who: "Mardvex", introArgs: introArgs{Known: "the one who took her place"}}); err != nil {
		t.Fatal(err)
	}
	said := log.Events()[len(log.Events())-1]
	if !said.Witnessed("ossara") || said.Witnessed(game.CastID("Currodze")) {
		t.Errorf("told to %v", said.SeenBy)
	}
	if _, err := table.introduce(nil, introduceArgs{Who: "Mardvex", introArgs: introArgs{Known: "a thief"}, To: []string{"Currodze"}}); err == nil {
		t.Error("somebody outside the party was introduced to somebody")
	}
}

func TestADoubtIsSettledByWhatTheyHaveBeenGiven(t *testing.T) {
	table := opened(t,
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "The glove is empty.", SeenBy: withGM([]string{"drakkenne"})},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "The bell has a crack in it.", SeenBy: withGM([]string{"ossara"})},
	)
	table.Overhear = func(_ context.Context, _ []string, _, passage string) (overhear.Slip, bool) {
		return overhear.Slip{Who: "Drakkenne and Ossara", Words: passage}, true
	}
	var asked sync.Mutex
	var given []string
	table.Had = func(_ context.Context, has string, slip overhear.Slip, _ string) bool {
		asked.Lock()
		defer asked.Unlock()
		given = append(given, slip.Who)
		if strings.Contains(has, "glove is empty") != (slip.Who == "Drakkenne") || strings.Contains(has, "a crack in it") != (slip.Who == "Ossara") {
			t.Errorf("%s was taken to have what isn't theirs, or not what is", slip.Who)
		}
		return strings.Contains(has, slip.Words)
	}
	for _, c := range []struct {
		text string
		to   []string
		fine bool
	}{{"glove is empty", []string{game.GM, "drakkenne"}, true}, {"glove is empty", []string{game.GM, "drakkenne", "ossara"}, false}, {"a dog barks", []string{game.GM, "ossara"}, false}} {
		table.turn, given = &turn{who: game.GM}, nil
		if err := table.vet(t.Context(), []passage{{text: c.text, to: c.to}}); (err == nil) != c.fine || len(given) != len(c.to)-1 {
			t.Errorf("telling %v of %q, having asked about %v: %v", c.to, c.text, given, err)
		}
	}
}
