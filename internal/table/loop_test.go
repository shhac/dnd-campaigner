package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// closing is whether somebody is being asked, or reminded, to write their private
// record.
func closing(told string) bool {
	return strings.Contains(told, "The session is over") || strings.HasPrefix(told, "Write it with")
}

func TestASessionEndsEvenIfNobodyDoesAnything(t *testing.T) {
	fake := newFake(t, func(string, int, string, call) error { return nil })
	log := openLog(t)
	play(t, ember(t, log, 3, fake))
	s := game.Replay(log.Events())
	if s.Open || s.Beats != 3 {
		t.Errorf("open %v after %d beats", s.Open, s.Beats)
	}
	if fake.turns[game.GM] > 60 {
		t.Errorf("the GM was asked %d times", fake.turns[game.GM])
	}
	for _, name := range []string{"Verdakho", "Drakkenne", "Lasinne", "Ossara"} {
		if fake.turns[name] < 4 {
			t.Errorf("%s was only asked %d times", name, fake.turns[name])
		}
	}
}

func TestTheGMMustSettleWhatPlayersTry(t *testing.T) {
	var refusals []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who == "Lasinne" {
			use("try", m{"skill": "medicine", "doing": "Binds the wound."})
			refusals = append(refusals, use("say", m{"text": "It worked!"}))
			return nil
		}
		if who == game.GM {
			if turn == 2 {
				refusals = append(refusals, use("hand_over", handTo("Ossara")), use("end_beat", m{"summary": "Done."}))
				use("check", m{"who": "Lasinne", "skill": "medicine", "dc": 12, "why": "blood", "works": "It holds.", "fails": "It bleeds on."})
			}
			use("end_beat", m{"summary": "Done."})
			use("hand_over", handTo("Lasinne"))
			refusals = append(refusals, use("narrate", m{"text": "And another thing.", "to": []string{"everyone"}}))
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	want := []string{"has to settle", "still waiting to hear", "still waiting to hear", "handed over"}
	for _, w := range want {
		if !slices.ContainsFunc(refusals, func(r string) bool { return strings.Contains(r, w) }) {
			t.Errorf("nothing was refused with %q: %q", w, refusals)
		}
	}
	if count(log, game.Beat) != 1 || len(game.Replay(log.Events()).Pending) != 0 {
		t.Errorf("%d beats", count(log, game.Beat))
	}
}

func TestADecisionComesWithAPrivateRoll(t *testing.T) {
	var told string
	fake := newFake(t, func(who string, turn int, news string, use call) error {
		if who == game.GM && !closing(news) {
			use("hand_over", m{"turns": []m{hand("Ossara", true)}})
		}
		if who == "Ossara" && turn == 1 {
			told = news
			use("pass", m{})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Roll = func(int) int { return 2 }
	play(t, table)
	if !strings.Contains(told, "Going along with a plan (going in by the cellar), 2: objects") {
		t.Errorf("Ossara was told: %s", told)
	}
}

func TestBeingSpokenToEarnsAReply(t *testing.T) {
	var order []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who == game.GM {
			use("hand_over", handTo("Drakkenne"))
			return nil
		}
		order = append(order, who)
		other := map[string]string{"Drakkenne": "Lasinne", "Lasinne": "Drakkenne"}[who]
		use("say", m{"text": "And you, " + other + "?"})
		return nil
	})
	play(t, ember(t, openLog(t), 1, fake))
	// Each speaks twice, and then someone else may cut in before the round is over,
	// however much they still have to say.
	if want := []string{"Drakkenne", "Lasinne", "Drakkenne", "Lasinne", "Ossara", "Drakkenne"}; !slices.Equal(order[:6], want) {
		t.Errorf("%v", order)
	}
}

func TestABrokenSessionStartsAgainFromTheLog(t *testing.T) {
	broken := map[string]bool{}
	var took []string
	fake := newFake(t, nil)
	fake.play = func(who string, _ int, told string, use call) error {
		took = append(took, who)
		if closing(told) {
			return nil
		}
		if who == game.GM {
			use("hand_over", handTo("Ossara", "Lasinne"))
			return nil
		}
		// Ossara breaks before acting and Lasinne after.
		if who == "Lasinne" {
			use("act", m{"text": "Lights a lamp."})
		}
		if !broken[who] {
			broken[who] = true
			return errors.New("the engine fell over")
		}
		use("act", m{"text": "Counts the money."})
		return nil
	}
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	if fake.opened["Ossara"] != 2 || fake.opened["Lasinne"] != 2 {
		t.Errorf("opened %v", fake.opened)
	}
	var first []string
	for _, e := range log.Events() {
		if e.Kind == game.Action && len(first) < 2 {
			first = append(first, e.Actor+" "+e.Text)
		}
	}
	if want := []string{"ossara Counts the money.", "lasinne Lights a lamp."}; !slices.Equal(first, want) {
		t.Errorf("%v", first)
	}
	if i := slices.Index(took, "Lasinne"); took[i+1] != game.GM {
		t.Errorf("Lasinne had already acted, and was asked again: %v", took[:i+2])
	}
}

func TestASessionThatKeepsBreakingStopsWithTheGameSaved(t *testing.T) {
	fake := newFake(t, func(string, int, string, call) error { return errors.New("signed out") })
	log := openLog(t)
	err := ember(t, log, 1, fake).Play(t.Context())
	if err == nil || !strings.Contains(err.Error(), "The game is saved") || !strings.Contains(err.Error(), "signed out") {
		t.Errorf("%v", err)
	}
	if !game.Replay(log.Events()).Open {
		t.Error("the session should still be open to continue")
	}
}

func TestStoppingAndContinuingIsOneSession(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stops := func(who string, _ int, told string, use call) error {
		if who == game.GM && !closing(told) {
			use("hand_over", handTo("Ossara"))
			return nil
		}
		use("act", m{"text": "Waits."})
		stop()
		return ctx.Err()
	}
	log := openLog(t)
	if err := ember(t, log, 1, newFake(t, stops)).Play(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	quiet := newFake(t, func(string, int, string, call) error { return nil })
	play(t, ember(t, log, 1, quiet))
	s := game.Replay(log.Events())
	if s.Sessions != 1 || s.Open {
		t.Errorf("%d sessions, open %v", s.Sessions, s.Open)
	}
	if !strings.Contains(quiet.given["Ossara"].String(), "You: Waits.") {
		t.Error("Ossara forgot what they did before the stop")
	}
}

func TestNobodyWritesTwoJournalsForOneSession(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	written := 0
	writes := func(who string, turn int, told string, use call) error {
		switch {
		case closing(told) && who == game.GM:
			use("note", m{"text": "What happened."})
		case closing(told):
			use("journal", m{"text": "Dear diary."})
			if written++; written == 2 {
				stop()
			}
		default:
			return around("Ossara")(who, turn, told, use)
		}
		return ctx.Err()
	}
	log := openLog(t)
	if err := ember(t, log, 1, newFake(t, writes)).Play(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx = t.Context()
	play(t, ember(t, log, 1, newFake(t, writes)))
	by := map[string]int{}
	for _, e := range log.Events() {
		if e.Kind == game.Journal {
			by[e.Actor]++
		}
	}
	if len(by) != 4 || written != 4 {
		t.Errorf("%d journals: %v", written, by)
	}
}

func TestLongHistoryKeepsTheNewestEvents(t *testing.T) {
	story := []string{"first", strings.Repeat("x", maxHistory-4), "last"}
	got := recent(story)
	if strings.Contains(got, "first") || !strings.Contains(got, "last") || !strings.Contains(got, "Earlier events are left out") {
		t.Errorf("%.80s", got)
	}
}

func TestTheGMsLastSummaryIsKept(t *testing.T) {
	fake := newFake(t, func(who string, _ int, told string, use call) error {
		if strings.Contains(told, "closing image") {
			use("end_beat", m{"summary": "The gate held."})
			return nil
		}
		if who == game.GM && !closing(told) {
			use("hand_over", handTo("Ossara"))
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	var summaries []string
	for _, e := range log.Events() {
		if e.Kind == game.Beat {
			summaries = append(summaries, e.Text)
		}
	}
	if !slices.Equal(summaries, []string{"The gate held."}) {
		t.Errorf("%q", summaries)
	}
}

func TestLookingSomethingUpIsNotARecord(t *testing.T) {
	fake := newFake(t, func(who string, _ int, told string, use call) error {
		switch {
		case strings.Contains(told, "Write it with journal"):
			use("journal", m{"text": "Remember this."})
		case strings.Contains(told, "Write it with note"):
			use("note", m{"text": "Remember this."})
		case closing(told) && who == game.GM:
			use("read", m{"file": "ayantu.md"})
		case closing(told):
			use("torn", m{"over": "Going along with a plan"})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	if count(log, game.Journal) != 4 || count(log, game.Note) != 1 {
		t.Errorf("%d journals and %d notes", count(log, game.Journal), count(log, game.Note))
	}
}

func TestACampaignWithNobodyInItIsRefused(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	table.Campaign.Party, table.Campaign.Starting = nil, nil
	if err := table.Play(t.Context()); err == nil || !strings.Contains(err.Error(), "nobody to play") {
		t.Errorf("%v", err)
	}
}

func TestAReplyFollowsWhatItIsAReplyTo(t *testing.T) {
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM && turn == 1:
			use("hand_over", handTo("Ossara", "Drakkenne"))
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		case who == "Ossara" && turn == 1:
			use("say", m{"text": "Verdakho, you're quiet."})
			use("say", m{"text": "Do you trust her, Lasinne?"})
		default:
			use("say", m{"text": "Perhaps."})
		}
		return nil
	})
	log := openLog(t)
	play(t, ember(t, log, 1, fake))
	if got := order(log); got != "ossara ossara lasinne verdakho drakkenne" {
		t.Errorf("%s", got)
	}
}

func TestWhatNobodyElseSeesIsSettledBeforeTheyGoOn(t *testing.T) {
	for _, hidden := range []bool{true, false} {
		waiting := ""
		fake := newFake(t, func(who string, turn int, told string, use call) error {
			switch {
			case closing(told):
			case who == game.GM && turn == 1:
				use("hand_over", handTo("Ossara", "Drakkenne"))
			case who == game.GM && turn == 2:
				waiting = told
				use("narrate", m{"text": "The back door bangs.", "to": []string{"everyone"}})
				use("hand_over", handTo("Verdakho"))
			case who == game.GM:
				use("end_beat", m{"summary": "Done."})
			case who == "Ossara" && turn == 1:
				use("try", m{"skill": "stealth", "doing": "Ossara slips out of the back door.", "hidden": hidden})
			default:
				use("say", m{"text": "Perhaps."})
			}
			return nil
		})
		log := openLog(t)
		play(t, ember(t, log, 1, fake))
		events := log.Events()
		bang := slices.IndexFunc(events, func(e game.Event) bool { return strings.Contains(e.Text, "bangs") })
		answer := slices.IndexFunc(events, func(e game.Event) bool { return e.Actor == "drakkenne" })
		if answer < 0 || (bang < answer) != hidden {
			t.Errorf("hidden %v: Drakkenne went at %d and the GM settled it at %d", hidden, answer, bang)
		}
		if strings.Contains(waiting, "Still to have a turn, after whoever you hand over to: Drakkenne.") != hidden {
			t.Errorf("hidden %v: the GM wasn't told the truth about who is waiting", hidden)
		}
	}
}
