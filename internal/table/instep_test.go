package table

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/continuity"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

func TestTheRecordIsPutRightBeforePlayPassesOn(t *testing.T) {
	var (
		answers, records, stories []string
		mu                        sync.Mutex
	)
	fake := newFake(t, func(who string, turn int, now string, use call) error {
		switch {
		case closing(now):
		case who != game.GM:
			if strings.Contains(now, "On record") {
				t.Errorf("%s was told how the record is kept: %q", who, now)
			}
			use("pass", m{})
		case turn == 1:
			use("describe", m{"place": game.OpeningPlace, "what": "A long room. The shutters are closed.", "ways": []string{"the yard"}})
			use("narrate", m{"text": "The shutters swing open.", "to": []string{"Ossara"}})
			answers = append(answers, use("hand_over", handTo("Ossara", "Drakkenne")), use("hand_over", handTo("Ossara", "Drakkenne")))
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	table.Compare = func(_ context.Context, record string, story []string) []continuity.Lag {
		mu.Lock()
		defer mu.Unlock()
		records, stories = append(records, record), append(stories, strings.Join(story, "\n"))
		return []continuity.Lag{
			{About: continuity.Place, Where: game.OpeningPlace, Words: "The shutters swing open", Still: "the shutters are closed"},
			{About: continuity.Ways, Where: game.OpeningPlace, Words: "The shutters swing open", Still: "nobody can climb out"},
		}
	}
	play(t, table)
	if len(answers) != 2 || !strings.Contains(answers[0], "the shutters are closed") || !strings.Contains(answers[0], "Use alter") || !strings.Contains(answers[1], "Over to") {
		t.Fatalf("the GM was told %q", answers)
	}
	if !strings.Contains(answers[0], "Drakkenne") || !strings.Contains(answers[0], "known_to") || strings.Contains(answers[0], "Ossara, ") {
		t.Errorf("the GM wasn't told who mustn't hear of it: %q", answers[0])
	}
	if len(records) != 1 || !strings.Contains(records[0], "the yard") || !strings.Contains(records[0], "Ossara") || !strings.Contains(stories[0], "The shutters swing open. [seen by Ossara]") {
		t.Errorf("the reader was given %q and %q", records, stories)
	}
}

func TestOnlyWhatIsNewIsComparedWithTheRecord(t *testing.T) {
	table := opened(t)
	all := withGM([]string{"ossara"})
	records(t, table,
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Long ago.", SeenBy: all},
		game.Event{Kind: game.Beat, Actor: game.GM, Text: "Over.", SeenBy: []string{game.GM}},
		game.Event{Kind: game.Speech, Actor: "ossara", Text: "It's open.", SeenBy: all},
	)
	if got := table.sinceCompared(0); len(got) != 0 {
		t.Errorf("talk, or another scene, is no reason to look: %+v", got)
	}
	records(t, table, game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara shuts the gate.", SeenBy: all})
	if got := table.sinceCompared(0); len(got) != 1 || got[0].Text != "Ossara shuts the gate." {
		t.Errorf("it would read %+v", got)
	}
	if got := table.sinceCompared(len(table.Log.Events())); len(got) != 0 {
		t.Errorf("it would read again %+v", got)
	}
}

func TestAPlaceIsDescribedInFullOnlyWhenItsNews(t *testing.T) {
	table := opened(t)
	place := table.state().Places["ossara"]
	describe := func(text string) {
		t.Helper()
		records(t, table, game.Event{Kind: game.Described, Actor: game.GM, Place: place, Text: text, SeenBy: withGM(table.state().Present())})
	}
	is := func(when string, full, again, since bool) {
		t.Helper()
		told := table.surroundings("ossara")
		if strings.Contains(told, "A bare yard") != full || strings.Contains(told, "as you were last told") != again || strings.Contains(told, "counts for more") != since {
			t.Errorf("%s: %q", when, told)
		}
	}
	describe("A bare yard.")
	is("at first", true, false, false)
	is("the next time", false, true, false)
	records(t, table, game.Event{Kind: game.Narration, Actor: game.GM, Text: "A cart comes in.", SeenBy: []string{game.GM, "drakkenne"}})
	is("after something they didn't see", false, true, false)
	records(t, table, game.Event{Kind: game.Narration, Actor: game.GM, Text: "A cart comes in.", SeenBy: []string{game.GM, "ossara"}})
	is("after something they saw", false, true, true)
	describe("A bare yard with a cart in it.")
	is("once it has changed", true, false, false)
	if now := table.asThingsStand("ossara"); !strings.Contains(now, "with a cart in it") {
		t.Errorf("a conversation that starts again has %q", now)
	}
	table.chairs["ossara"] = &chair{id: "ossara", seat: person{table, "ossara"}}
	table.stand("ossara")
	is("in a new conversation", true, false, false)
	records(t, table,
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "The cart goes.", SeenBy: []string{game.GM, "ossara"}},
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"ossara"}, Place: place, Text: "Ossara: back", SeenBy: withGM([]string{"ossara"})},
	)
	is("on coming back after something elsewhere", false, true, false)
}

func TestTheHourIsALittleOutOnceALotHasHappened(t *testing.T) {
	table := opened(t)
	records(t, table, game.Event{Kind: game.Time, Actor: game.GM, Clock: table.state().Clock + 5, SeenBy: withGM(table.state().Present())})
	seen := func(by string) []game.Event {
		return slices.Repeat([]game.Event{{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: []string{game.GM, by}}}, aWhile)
	}
	records(t, table, seen("drakkenne")...)
	if told := table.time("ossara"); strings.Contains(told, "since") {
		t.Errorf("Ossara was told of time going by for what somebody else saw: %q", told)
	}
	records(t, table, seen("ossara")...)
	if told := table.time("ossara"); !strings.Contains(told, "a little time has gone by since") {
		t.Errorf("Ossara was told %q", told)
	}
}

func TestSomebodyWhoHasAgreedAloudCanBeMovedAtOnce(t *testing.T) {
	table := opened(t)
	table.rounds = 1
	heard := withGM(table.state().Present())
	records(t, table,
		game.Event{Kind: game.Speech, Actor: "drakkenne", Text: "The mill, then. I'll get my coat.", SeenBy: heard},
		game.Event{Kind: game.Speech, Actor: "ossara", Text: "You should all go.", SeenBy: heard},
	)
	to := func(words ...string) error {
		return table.willing(&turn{who: game.GM}, []string{"drakkenne"}, moveArgs{Place: "the mill", Agreed: words})
	}
	if err := to("“The mill, then.”"); err != nil {
		t.Errorf("they'd agreed: %v", err)
	}
	if to() == nil || to("You should all go") == nil || to("I will") == nil {
		t.Error("they were moved on words that aren't theirs")
	}
	records(t, table, game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"drakkenne"}, Place: "the lane", Text: "Drakkenne: now at the lane", SeenBy: heard})
	if to("The mill, then.") == nil {
		t.Error("they were moved on what they said somewhere else")
	}
}

func TestWhatWasSentWithARefusedStepIsHeldUp(t *testing.T) {
	table := opened(t)
	table.turn = &turn{who: game.GM}
	var ran []string
	tool := func(name string, err error) seat.Tool {
		return seat.Tool{Name: name, Run: func(context.Context, json.RawMessage) (string, error) {
			ran = append(ran, name)
			return "Done.", err
		}}
	}
	use := func(refusal error) []string {
		ran = nil
		for _, tool := range table.inOrder([]seat.Tool{tool("move", refusal), tool("describe", nil), tool("narrate", nil), tool("note", nil), tool("hand_over", nil)})[:5] {
			if _, err := tool.Run(t.Context(), nil); err != nil && tool.Name != "move" && !strings.Contains(err.Error(), "move was refused") {
				t.Errorf("%s: %v", tool.Name, err)
			}
		}
		return ran
	}
	everything := []string{"move", "describe", "narrate", "note", "hand_over"}
	if got := use(seat.Refuse("No.")); !slices.Equal(got, everything) {
		t.Errorf("somebody who had read each answer could use only %q", got)
	}
	table.Reflex = time.Hour
	if got := use(seat.Refuse("No.")); !slices.Equal(got, []string{"move", "note"}) {
		t.Errorf("these ran: %q", got)
	}
	if !table.turn.unsaid {
		t.Error("nothing remembers that the narration wasn't heard")
	}
	for _, fine := range []error{nil, handedOver, coming} {
		if got := use(fine); !slices.Equal(got, everything) {
			t.Errorf("after %v these ran: %q", fine, got)
		}
	}
}

func TestWhatIsInTheSameMessageAsARefusalIsHeldUpHoweverLateItComes(t *testing.T) {
	table := opened(t) // with no Reflex, so by the time alone everything would have been read
	table.turn = &turn{who: "ossara"}
	var ran []string
	tool := func(name string, err error) seat.Tool {
		return seat.Tool{Name: name, Run: func(context.Context, json.RawMessage) (string, error) {
			ran = append(ran, name)
			return "Done.", err
		}}
	}
	tools := table.inStep([]seat.Tool{tool("say", seat.Refuse("Nobody has heard that yet.")), tool("act", nil)})
	for _, c := range []struct{ tool, message int }{{0, 4}, {1, 4}, {1, 5}} {
		_, _ = tools[c.tool].Run(seat.InMessage(t.Context(), c.message), json.RawMessage(fmt.Sprint(c.message)))
	}
	if want := []string{"say", "act"}; !slices.Equal(ran, want) {
		t.Errorf("these ran: %q, and only the one in the next message should have", ran)
	}
}

func TestWhatWasHeldUpCanBeGoneOnWith(t *testing.T) {
	table := opened(t)
	table.turn, table.Reflex = &turn{who: game.GM}, time.Hour
	var ran []string
	refuse := map[string]bool{}
	var tools []seat.Tool
	for _, name := range []string{"move", "narrate", "cue", "hand_over"} {
		tools = append(tools, seat.Tool{Name: name, Run: func(_ context.Context, arguments json.RawMessage) (string, error) {
			if refuse[name] {
				return "", seat.Refuse("No.")
			}
			ran = append(ran, name+string(arguments))
			return "Done.", nil
		}})
	}
	tools = table.inOrder(tools)
	later := func() { table.Reflex = 0 }
	use := func(name, arguments string) string {
		i := slices.IndexFunc(tools, func(t seat.Tool) bool { return t.Name == name })
		answer, _ := tools[i].Answer(t.Context(), json.RawMessage(arguments))
		table.Reflex = time.Hour
		return answer
	}
	refuse["move"] = true
	use("move", "1")
	use("narrate", "2")
	use("cue", "3")
	use("hand_over", "4")
	if got := use("go_on", ""); !strings.Contains(got, "move was refused") {
		t.Errorf("it went on past the refusal: %q", got)
	}
	refuse["move"], refuse["cue"] = false, true
	later()
	use("move", "1")
	if got := use("go_on", ""); !strings.Contains(got, "narrate: Done.") || !strings.Contains(got, "cue: No.") || !strings.Contains(got, "still held up") {
		t.Errorf("going on answered %q", got)
	}
	refuse["cue"] = false
	later()
	use("cue", "5")
	use("go_on", "")
	if want := []string{"move1", "narrate2", "cue5", "hand_over4"}; !slices.Equal(ran, want) {
		t.Errorf("these ran: %q", ran)
	}
	later()
	if got := use("go_on", ""); !strings.Contains(got, "Nothing is held up") {
		t.Errorf("it went on twice: %q", got)
	}
	refuse["move"] = true
	later()
	use("move", "6")
	use("narrate", "old")
	later()
	use("move", "6")
	use("narrate", "new")
	refuse["move"] = false
	later()
	use("move", "7")
	use("go_on", "")
	if slices.Contains(ran, "narrateold") || !slices.Contains(ran, "narratenew") {
		t.Errorf("what was sent again was told twice: %q", ran)
	}
	refuse["move"] = true
	later()
	use("move", "8")
	use("narrate", "9")
	table.turn = &turn{who: game.GM}
	if got := use("go_on", ""); !strings.Contains(got, "Nothing is held up") {
		t.Errorf("another turn went on with the last one's: %q", got)
	}
}

func TestNothingIsDoneOnTheStrengthOfWordsNobodyHeard(t *testing.T) {
	table := opened(t)
	table.turn = &turn{who: "ossara"}
	var ran []string
	tool := func(name string, err error) seat.Tool {
		return seat.Tool{Name: name, Run: func(context.Context, json.RawMessage) (string, error) {
			ran = append(ran, name)
			return "Done.", err
		}}
	}
	table.Reflex = time.Hour
	for refusal, want := range map[error][]string{
		seat.Refuse("Nobody has heard that yet."): {"say", "torn"},
		saidPlenty: {"say", "torn", "act", "pass"},
		nil:        {"say", "torn", "act", "pass"},
	} {
		ran = nil
		for _, tool := range table.inStep([]seat.Tool{tool("say", refusal), tool("torn", nil), tool("act", nil), tool("pass", nil)}) {
			_, _ = tool.Run(t.Context(), nil)
		}
		if !slices.Equal(ran, want) {
			t.Errorf("after %v these ran: %q", refusal, ran)
		}
	}
}

func TestTheLastTurnsOfASceneAskBeforeItsEndingIsTold(t *testing.T) {
	table := watched(t)
	table.Campaign.Early = []campaign.Early{{What: "What the bell is for", Scene: 1}}
	heard := withGM([]string{"cast/watcher", "ossara"})
	records(t, table, slices.Repeat([]game.Event{{Kind: game.Speech, Actor: "cast/watcher", Text: "Mind the step.", SeenBy: heard}}, manyWords)...)
	for rounds, asked := range map[int]bool{1: false, maxRounds - fewLeft: true, maxRounds: true} {
		table.rounds = rounds
		told := table.gmBriefing(false)
		if strings.Contains(told, "How does the party find") != asked || strings.Contains(told, "before you tell how this scene ends") != asked || !strings.Contains(told, "What the bell is for") {
			t.Errorf("after %d rounds the GM is told %q", rounds, told)
		}
		now := &turn{who: game.GM}
		if unsaid, unread := table.leftUnsaid(now) != nil, table.unread(now) != nil; unsaid == asked || unread == asked {
			t.Errorf("after %d rounds, ending the scene is stopped: %v, %v", rounds, unsaid, unread)
		}
	}
}

func TestAnOutfitSomebodyWasDrawnInIsUsedBeforeAnotherIsDrawn(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	table := opened(t)
	table.Gallery, table.life = gallery, t.Context()
	drawn := gallery.Drawn("verdakho")
	i := slices.IndexFunc(drawn, func(o art.Outfit) bool { return o.Look != art.Usual })
	if i < 0 {
		t.Fatalf("they've only been drawn in %+v", drawn)
	}
	suits, compared, sewn := i, 0, 0
	table.Suits = func(_ context.Context, _ string, all []string) (int, error) {
		compared++
		if len(all) != len(drawn) || all[i] != drawn[i].Clothes {
			t.Errorf("the choice was from %q", all)
		}
		return suits, nil
	}
	wear := func(clad, want string) {
		t.Helper()
		if err := table.change(&turn{}, "verdakho", []string{"verdakho"}, wearArgs{Into: clad}); err != nil {
			t.Fatal(err)
		}
		table.work.Wait()
		if err := table.hang(); err != nil {
			t.Fatal(err)
		}
		if got := table.state(); !strings.HasPrefix(got.Wearing["verdakho"], want) || got.Clad["verdakho"] != clad {
			t.Errorf("in %s they're shown in %q, and said to have on %q", clad, got.Wearing["verdakho"], got.Clad["verdakho"])
		}
	}
	wear("much the same", drawn[i].Look)
	if len(table.portraits.sewn) != 0 {
		t.Error("it counts as drawn")
	}
	table.DrawOutfit = func(context.Context, art.Fitting) error { sewn++; return nil }
	wear("the same again", drawn[i].Look)
	if sewn != 0 || len(table.portraits.sewn) != 0 {
		t.Errorf("%d were drawn, though a picture would do", sewn)
	}
	suits = -1
	wear("something quite different", art.Worn)
	if sewn != 1 || compared != 3 {
		t.Errorf("drawn %d times, after looking %d times", sewn, compared)
	}
	wear(strings.ToUpper(drawn[i].Clothes), drawn[i].Look)
	if compared != 3 {
		t.Error("the very same clothes needed looking for")
	}
}

// Of what the record gets wrong, most is a bucket that's empty by now. Stopping for each
// cost the GM a turn that was finished.
func TestSmallThingsWaitForTheGMsNextTurn(t *testing.T) {
	for about, stops := range map[string]bool{continuity.Place: false, continuity.Time: false, continuity.People: true, continuity.Ways: true} {
		table := opened(t)
		table.turn = &turn{who: game.GM}
		records(t, table, game.Event{Kind: game.Narration, Actor: game.GM, Text: "The bucket is empty.", SeenBy: withGM(four)})
		table.Compare = func(context.Context, string, []string) []continuity.Lag {
			return []continuity.Lag{{About: about, Where: game.OpeningPlace, Words: "The bucket is empty", Still: "the bucket is full"}}
		}
		if err := table.behind(t.Context()); (err != nil) != stops {
			t.Errorf("%s: %v", about, err)
		}
		if told := table.gmBriefing(false); strings.Contains(told, "the bucket is full") == stops {
			t.Errorf("%s: at the next turn, the GM is told %q", about, told)
		}
		if told := table.gmBriefing(false); strings.Contains(told, "the bucket is full") {
			t.Errorf("%s: and again", about)
		}
		table.turn = &turn{who: game.GM}
		records(t, table, game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara kicks it.", SeenBy: withGM(four)})
		_ = table.behind(t.Context())
		records(t, table, game.Event{Kind: game.Altered, Actor: game.GM, Place: game.OpeningPlace, Text: "The bucket is empty.", SeenBy: withGM(four)})
		if told := table.gmBriefing(false); strings.Contains(told, "the bucket is full") {
			t.Errorf("%s: told of what somebody has seen to since", about)
		}
	}
}
