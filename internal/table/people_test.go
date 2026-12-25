package table

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// takenBy has a person take every turn a table gives them, on another goroutine
// as a page would.
func takenBy(table *Table, id string, take func(journal bool, use call)) {
	table.Asking = func(who string, only game.Kind) {
		if who != id {
			return
		}
		go take(only == game.Journal, func(tool string, with any) string {
			raw, _ := json.Marshal(with)
			answer, err := table.Use(table.life, id, tool, raw)
			if err != nil {
				return err.Error()
			}
			return answer
		})
	}
}

// around is a GM who hands over to these people once, then ends the scene.
func around(names ...string) script {
	return func(who string, turn int, told string, use call) error {
		if who != game.GM || closing(told) {
			return nil
		}
		if turn == 1 {
			use("hand_over", handTo(names...))
			return nil
		}
		use("end_beat", m{"summary": "Done."})
		return nil
	}
}

func spokenBy(log *game.Log, id string) []string {
	var said []string
	for _, e := range log.Events() {
		if e.Kind == game.Speech && e.Actor == id {
			said = append(said, e.Text)
		}
	}
	return said
}

func TestAPersonPlaysByTheSameRules(t *testing.T) {
	fake := newFake(t, around("Ossara"))
	log := openLog(t)
	table := ember(t, log, 1, fake)
	var refusals []string
	played := false
	takenBy(table, "ossara", func(journal bool, use call) {
		if journal {
			refusals = append(refusals, use("say", m{"text": "One more thing."}))
			use("journal", m{"text": "A long day."})
			return
		}
		if played {
			use("pass", m{})
			return
		}
		played = true
		use("say", m{"text": "One."})
		refusals = append(refusals, use("say", m{"text": "*she looks at the door* Two."}), use("hand_over", handTo("Lasinne")), use("say", m{"text": "Two.", "loud": true}))
		use("say", m{"text": "Two."})
		use("say", m{"text": "Three."})
		refusals = append(refusals, use("say", m{"text": "Four."}))
		use("try", m{"skill": "stealth", "doing": "Slips out."})
		refusals = append(refusals, use("say", m{"text": "Bye."}))
	})
	if err := table.Sit("ossara"); err != nil {
		t.Fatal(err)
	}
	if err := table.Sit("ayantu"); err == nil {
		t.Error("a person was given somebody who isn't in the game")
	}
	play(t, table)
	if got := spokenBy(log, "ossara"); !slices.Equal(got, []string{"One.", "Two.", "Three."}) {
		t.Errorf("Ossara said %q", got)
	}
	for i, want := range []string{"only the words spoken", "Nobody can do that", "wasn't called correctly", "plenty for one turn", "isn't your turn", "session is over"} {
		if i >= len(refusals) || !strings.Contains(refusals[i], want) {
			t.Errorf("refusals %q, want one with %q", refusals, want)
		}
	}
	if fake.turns["Ossara"] != 0 {
		t.Errorf("a model played Ossara %d times as well", fake.turns["Ossara"])
	}
	if count(log, game.Journal) != 1 { // the others wrote nothing
		t.Errorf("%d journals", count(log, game.Journal))
	}
}

func TestSittingDownTakesOverATurnNothingHasComeOf(t *testing.T) {
	for _, spoke := range []bool{false, true} {
		t.Run(fmt.Sprintf("spoke %v", spoke), func(t *testing.T) {
			var table *Table
			var late string
			fake := newFake(t, nil)
			fake.play = func(who string, turn int, told string, use call) error {
				if who != "Ossara" {
					return around("Ossara")(who, turn, told, use)
				}
				if spoke {
					use("say", m{"text": "First."})
				}
				if err := table.Sit("ossara"); err != nil {
					t.Error(err)
				}
				late = use("say", m{"text": "Second."})
				return nil
			}
			log := openLog(t)
			table = ember(t, log, 1, fake)
			takenBy(table, "ossara", func(_ bool, use call) {
				use("say", m{"text": "Mine."})
				use("pass", m{})
			})
			play(t, table)
			want := []string{"Mine."}
			if spoke {
				want = []string{"First.", "Second."} // the person's turn is the next one
			}
			if got := spokenBy(log, "ossara"); !slices.Equal(got, want) {
				t.Errorf("Ossara said %q, want %q", got, want)
			}
			if !spoke && !strings.Contains(late, "isn't your turn") {
				t.Errorf("the model was told %q", late)
			}
		})
	}
}

func TestStandingUpGivesTheTurnBack(t *testing.T) {
	for _, spoke := range []bool{false, true} {
		t.Run(fmt.Sprintf("spoke %v", spoke), func(t *testing.T) {
			fake := newFake(t, nil)
			fake.play = func(who string, turn int, told string, use call) error {
				if who == "Ossara" && !closing(told) {
					use("say", m{"text": "The model's."})
				}
				return around("Ossara")(who, turn, told, use)
			}
			log := openLog(t)
			table := ember(t, log, 1, fake)
			takenBy(table, "ossara", func(_ bool, use call) {
				if spoke {
					use("say", m{"text": "Mine."})
				}
				if err := table.Rise("ossara"); err != nil {
					t.Error(err)
				}
			})
			if err := table.Sit("ossara"); err != nil {
				t.Fatal(err)
			}
			play(t, table)
			want := []string{"The model's."}
			if spoke {
				want = []string{"Mine."}
			}
			if got := spokenBy(log, "ossara"); !slices.Equal(got, want) {
				t.Errorf("Ossara said %q, want %q", got, want)
			}
			if spoke && !strings.Contains(fake.given["Ossara"].String(), "Mine.") {
				t.Error("the model wasn't told what the person did as Ossara")
			}
		})
	}
}

func TestANudgeBringsATurnForward(t *testing.T) {
	var table *Table
	fake := newFake(t, nil)
	fake.play = func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Verdakho":
			if err := table.Nudge("lasinne", "Leave the inn."); err != nil {
				t.Error(err)
			}
			use("say", m{"text": "Hm."})
		case who == "Lasinne" && strings.Contains(told, "Leave the inn."):
			use("say", m{"text": told[strings.Index(told, "[Which"):strings.Index(told, "Leave the inn.")] + "heard"})
		case who == "Drakkenne":
			use("say", m{"text": "Hah."})
		}
		return around("Verdakho", "Drakkenne")(who, turn, told, use)
	}
	log := openLog(t)
	table = ember(t, log, 1, fake)
	if err := table.Nudge("lasinne", "  "); err == nil {
		t.Error("an empty nudge was taken")
	}
	play(t, table)
	if got := order(log); got != "verdakho lasinne drakkenne" {
		t.Errorf("the order was %s", got)
	}
}

func TestAskingBringsATurnForward(t *testing.T) {
	var table *Table
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if who != game.GM && !closing(told) {
			if err := table.Ask("lasinne"); who == "Verdakho" && err != nil {
				t.Error(err)
			}
			use("say", m{"text": "Hm."})
		}
		return around("Verdakho", "Drakkenne")(who, turn, told, use)
	})
	log := openLog(t)
	table = ember(t, log, 1, fake)
	play(t, table)
	if got := order(log); !strings.HasPrefix(got, "verdakho lasinne") {
		t.Errorf("the order was %s", got)
	}
}

// A page can only move the character it looks through, once somebody has sat
// down as them.
func TestThePagePlaysOnlyWhoeverItLooksThrough(t *testing.T) {
	log := openLog(t)
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events})
	fake := newFake(t, around("Ossara"))
	table := ember(t, log, 1, fake)
	asked := make(chan bool, 2)
	table.Asking = func(who string, only game.Kind) {
		page.Asking(who, only)
		if who != "" {
			asked <- only == game.Journal
		}
	}
	_, watching := look(t, page.URL()+"events")
	ids := map[string]string{}
	for _, eyes := range watching.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	sent, ossara := look(t, page.URL()+"events?as="+ids["Ossara"])
	other, lasinne := look(t, page.URL()+"events?as="+ids["Lasinne"])
	if !strings.Contains(sent, `"self"`) || strings.Contains(other, table.Campaign.ForPlayer("ossara", game.Untold)[2].Text[:200]) {
		t.Error("a player's page has the wrong sheet")
	}
	move := func(from openPage, text string) int {
		return tell(t, page, "move", fmt.Sprintf(`{"page":%q,"tool":"say","with":{"text":%q}}`, from.Page, text))
	}
	sit := fmt.Sprintf(`{"page":%q,"who":%q,"do":"sit"}`, ossara.Page, ids["Ossara"])
	if code := tell(t, page, "seat", sit); code != http.StatusConflict {
		t.Errorf("sitting down with no game on: %d", code)
	}
	page.Seat(table)
	if code := move(ossara, "Too soon."); code != http.StatusForbidden {
		t.Errorf("playing without sitting down: %d", code)
	}
	if code := tell(t, page, "seat", sit); code != http.StatusNoContent {
		t.Errorf("sitting down: %d", code)
	}
	over := make(chan error, 1)
	go func() { over <- table.Play(t.Context()) }()
	<-asked
	for name, from := range map[string]openPage{"the whole table's page": watching, "Lasinne's page": lasinne} {
		if code := move(from, "Not mine."); code != http.StatusForbidden {
			t.Errorf("%s played Ossara: %d", name, code)
		}
	}
	if code := move(ossara, "Mine."); code != http.StatusOK {
		t.Errorf("playing Ossara from her page: %d", code)
	}
	if code := move(ossara, "*quietly to the others* Mine."); code != http.StatusConflict {
		t.Errorf("a refusal: %d", code)
	}
	if _, reopened := look(t, page.URL()+"events?as="+ids["Ossara"]); !slices.Equal(reopened.Live.Played, []string{ids["Ossara"]}) {
		t.Errorf("a page opened again has %v being played", reopened.Live.Played)
	}
	tell(t, page, "move", fmt.Sprintf(`{"page":%q,"tool":"pass"}`, ossara.Page))
	if !<-asked {
		t.Error("the last turn wasn't for a journal")
	}
	tell(t, page, "move", fmt.Sprintf(`{"page":%q,"tool":"pass"}`, ossara.Page))
	if err := <-over; err != nil {
		t.Fatal(err)
	}
	if got := spokenBy(log, "ossara"); !slices.Equal(got, []string{"Mine."}) {
		t.Errorf("Ossara said %q", got)
	}
	if code := tell(t, page, "seat", strings.Replace(sit, `"sit"`, `"rise"`, 1)); code != http.StatusNoContent {
		t.Errorf("standing up: %d", code)
	}
	if _, reopened := look(t, page.URL()+"events?as="+ids["Ossara"]); len(reopened.Live.Played) > 0 {
		t.Error("the page still has Ossara being played")
	}
	if code := move(ossara, "Still here."); code != http.StatusForbidden {
		t.Errorf("playing after standing up: %d", code)
	}
}

// The words of a nudge are for whoever wrote it and those who'd be shown it once
// it was heard. Anyone else finds out only that there is one.
func TestAWaitingNudgeIsReadOnlyByThoseItsFor(t *testing.T) {
	const secret = "Tell them about the map."
	log := openLog(t)
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events})
	log.Recorded = page.Recorded
	table := ember(t, log, 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	page.Seat(table)
	_, watching := look(t, page.URL()+"events?private=false")
	ids := map[string]string{}
	for _, eyes := range watching.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	as := func(name, more string) (string, openPage) { return look(t, page.URL()+"events?as="+ids[name]+more) }
	_, lasinne := as("Lasinne", "")
	for _, text := range []string{"Sit down.", secret} {
		if code := tell(t, page, "seat", fmt.Sprintf(`{"page":%q,"who":%q,"do":"nudge","text":%q}`, lasinne.Page, ids["Ossara"], text)); code != http.StatusNoContent {
			t.Fatalf("nudging: %d", code)
		}
	}
	check := func(who, want, sent string, p openPage) {
		t.Helper()
		if got, waiting := p.Live.Nudged[ids["Ossara"]]; !waiting || got != want || (want == "") == strings.Contains(sent, secret) {
			t.Errorf("%s was shown %q (%v), not %q", who, got, waiting, want)
		}
	}
	sent, p := as("Lasinne", "")
	check("whoever wrote it", secret, sent, p)
	sent, p = as("Ossara", "")
	check("Ossara's page", secret, sent, p)
	sent, p = as("Drakkenne", "")
	check("somebody else", "", sent, p)
	sent, p = as("Drakkenne", "&was="+lasinne.Page)
	check("whoever wrote it, through other eyes", secret, sent, p)
	sent, p = look(t, page.URL()+"events?private=false")
	check("somebody watching", "", sent, p)
	sent, p = look(t, page.URL()+"events?private=true")
	check("somebody watching with secrets on", secret, sent, p)

	if err := table.stir(&turn{who: "ossara"}); err != nil {
		t.Fatal(err)
	}
	if _, p = as("Lasinne", ""); len(p.Live.Nudged) != 0 {
		t.Errorf("once she's heard it, %v still waits", p.Live.Nudged)
	}
}
