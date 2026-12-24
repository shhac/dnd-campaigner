package table

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

const (
	nightSecret = "<<the-night>>"
	jorySecret  = "<<what-jory-did>>"
)

// night plays a prologue in which everything said carries a secret, and then one
// short scene.
func night(who string, _ int, told string, use call) error {
	switch {
	case closing(told):
		return nil
	case who == game.GM && strings.Contains(told, "This is the prologue"):
		use("arrive", m{"who": "Wenna Carthew", "place": "the workshop"})
		use("end_beat", m{"summary": "Too soon."})
		use("narrate", m{"text": "It is dark. " + nightSecret, "to": []string{"everyone"}})
		use("hand_over", handTo("Jory"))
	case who == game.GM && strings.Contains(told, "Waiting"):
		use("end_beat", m{"summary": "Done."})
	case who == game.GM:
		use("narrate", m{"text": "Breakfast.", "to": []string{"everyone"}})
		use("hand_over", handTo("Jory", "Loveday", "Kunle"))
		use("end_beat", m{"summary": "Done."})
	case strings.Contains(who, "Jory"):
		use("say", m{"text": "It's nothing. " + jorySecret})
	default:
		use("say", m{"text": "Morning."})
	}
	return nil
}

func banked(t *testing.T, dir string, log *game.Log, f *fakeOpener) *Table {
	t.Helper()
	return New(Config{Campaign: load(t, dir), Log: log, Opener: f, Roll: dice.Fair, TurnLimit: time.Minute, Settings: game.Settings{Beats: 1, Act: 1}})
}

func kinds(log *game.Log, kind game.Kind) []game.Event {
	return slices.DeleteFunc(slices.Clone(log.Events()), func(e game.Event) bool { return e.Kind != kind })
}

func TestAPrologueIsKnownOnlyToWhoeverWasThere(t *testing.T) {
	fake, log, dir := newFake(t, night), openLog(t), plantedFiles(t, "banked-fires")
	table := banked(t, dir, log, fake)
	// Only the log says who was told what: the script says the same in every scene.
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	parts := table.Campaign.Prologue.Parts()
	if got := len(kinds(log, game.Part)); got != len(parts) || len(parts) < 3 {
		t.Errorf("%d parts were played, of %d", got, len(parts))
	}
	gm := fake.given[game.GM].String()
	from := 0
	for i, part := range parts {
		at := strings.Index(gm[from:], part)
		if at < 0 {
			t.Fatalf("the GM was never given part %d, or not in its turn", i+1)
		}
		from += at
	}
	for _, name := range []string{"Loveday", "Kunle"} {
		given := fake.given[name].String()
		for _, secret := range []string{nightSecret, "file:party/jory-tallack/prologue.md", "file:party/jory-tallack/before.md", "file:gm/prologue.md", "Two weeks later", "prologue"} {
			if strings.Contains(given, secret) {
				t.Errorf("%s was given %s", name, secret)
			}
		}
	}
	jory := fake.given["Jory"].String()
	then := strings.LastIndex(jory, "who you are tonight")
	if then < 0 || !strings.Contains(jory[then:], "Two weeks later") {
		t.Fatal("Jory was never told who they were that night, or that time had passed")
	}
	for _, later := range []string{"<<file:party/jory-tallack/sheet.md>>", "<<file:party/opening.md>>"} {
		if !strings.Contains(jory, later) || strings.Contains(jory[:then], later) {
			t.Errorf("Jory had %s too soon, or never", later)
		}
	}
	for _, never := range []string{"<<file:party/jory-tallack/before.md>>", "<<file:gm/prologue.md>>"} {
		if strings.Contains(jory, never) {
			t.Errorf("Jory was given %s", never)
		}
	}
	if strings.Contains(gm, "<<file:party/jory-tallack/before.md>>") {
		t.Error("the GM was given an account of a night that was played otherwise")
	}

	config := web.Config{Campaign: table.Campaign, Theme: theme(t), Events: log.Events, Finished: true}
	page, err := web.Start(config)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	watched, open := look(t, page.URL()+"events")
	if !strings.Contains(watched, "the-night") || !strings.Contains(watched, "Two weeks later") {
		t.Error("whoever watches everyone wasn't shown the prologue")
	}
	for _, eyes := range open.Live.Eyes {
		through, _ := look(t, page.URL()+"events?as="+eyes.ID)
		if saw := strings.Contains(through, "the-night") || strings.Contains(through, "Two weeks later"); saw != (eyes.Name == "Jory") {
			t.Errorf("through %s's eyes the prologue is shown: %v", eyes.Name, saw)
		}
	}
}

func TestAPrologueIsLeftOutForSomebodyElsesPlayer(t *testing.T) {
	for _, c := range []struct {
		sits   string
		played bool
	}{{"", true}, {"jory-tallack", true}, {"loveday-angove", false}} {
		t.Run(c.sits, func(t *testing.T) {
			t.Parallel()
			fake, log := newFake(t, night), openLog(t)
			table := banked(t, plantedFiles(t, "banked-fires"), log, fake)
			if c.sits != "" {
				if err := table.Sit(c.sits); err != nil {
					t.Fatal(err)
				}
				takenBy(table, c.sits, func(journal bool, use call) {
					if journal {
						use("journal", m{"text": "A long day."})
						return
					}
					use("pass", m{})
				})
			}
			if err := table.Play(t.Context()); err != nil {
				t.Fatal(err)
			}
			if played := len(kinds(log, game.Prologue)) > 0; played != c.played {
				t.Errorf("the prologue was played: %v", played)
			}
			if c.sits == "jory-tallack" {
				return // a person has the page, not what a model is given
			}
			for _, who := range []string{"Jory", game.GM} {
				if told := strings.Contains(fake.given[who].String(), "<<file:party/jory-tallack/before.md>>"); told == c.played {
					t.Errorf("%s was given how the night went: %v", who, told)
				}
			}
			if strings.Contains(fake.given["Kunle"].String(), "before.md") {
				t.Error("Kunle was given Jory's night")
			}
		})
	}
}

func TestAPrologueIsPickedUpWhereItStopped(t *testing.T) {
	fake, log, dir := newFake(t, night), openLog(t), plantedFiles(t, "banked-fires")
	ctx, stop := context.WithCancel(t.Context())
	first := banked(t, dir, log, fake)
	first.Hold = func(context.Context) error {
		if len(kinds(log, game.Part)) == 2 {
			stop()
		}
		return ctx.Err()
	}
	if err := first.Play(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("it didn't stop: %v", err)
	}
	if err := banked(t, dir, log, fake).Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, all := len(kinds(log, game.Part)), len(first.Campaign.Prologue.Parts()); n != all {
		t.Errorf("%d parts were played, of %d", n, all)
	}
	if n := len(kinds(log, game.Prologue)); n != 2 {
		t.Errorf("the prologue began or ended %d times", n)
	}
	if s := game.Replay(log.Events()); s.Beats != 1 || s.Open {
		t.Errorf("the session after it had %d scenes", s.Beats)
	}
}

func TestAGameWaitsToBeToldHowItIsPlayed(t *testing.T) {
	log, design := openLog(t), load(t, "../../campaigns/banked-fires")
	page, err := web.Start(web.Config{Campaign: design, Theme: theme(t), Events: log.Events})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	table := New(Config{Campaign: design, Log: log, Opener: newFake(t, night), Roll: dice.Fair, TurnLimit: time.Minute, Settings: game.Settings{Beats: 1, Act: 1}})
	page.Seat(table)
	told := make(chan error, 1)
	go func() { told <- page.Choose(t.Context()) }()

	given, watching := look(t, page.URL()+"events")
	if len(watching.Live.Eyes) != 3 {
		t.Fatalf("%d can be chosen", len(watching.Live.Eyes))
	}
	if !strings.Contains(given, `"lines":[]`) {
		t.Error("a page can't read a game with no lines yet")
	}
	if strings.Contains(strings.ToLower(given), "prologue") || strings.Contains(given, "Lot 61") {
		t.Error("the choice gives away what is coming")
	}
	select {
	case err := <-told:
		t.Fatalf("it didn't wait: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	kunle := watching.Live.Eyes[slices.IndexFunc(watching.Live.Eyes, func(p struct{ ID, Name string }) bool { return p.Name == "Kunle" })]
	begin := func(who string) int {
		return tell(t, page, "begin", fmt.Sprintf(`{"page":%q,"who":%q}`, watching.Page, who))
	}
	if code := begin("nobody"); code != 404 {
		t.Errorf("a stranger could be played: %d", code)
	}
	if code := begin(kunle.ID); code != 204 {
		t.Fatalf("answered %d", code)
	}
	if err := <-told; err != nil {
		t.Fatal(err)
	}
	if !table.seated("kunle-adeyo") || table.wantsPrologue() {
		t.Error("the game isn't played as they asked")
	}
	if code := begin(""); code != 409 {
		t.Errorf("a game that had begun could be begun again: %d", code)
	}
}

func TestOnlyWhatAppliesOfThePrologueIsForTheGM(t *testing.T) {
	design := load(t, "../../campaigns/banked-fires")
	for _, file := range design.GMFiles(1) {
		if strings.HasSuffix(file, "prologue.md") || strings.HasSuffix(file, "before.md") {
			t.Errorf("the GM could open %s at any time", file)
		}
	}
	if docs := design.ForPlayer("jory-tallack", game.Telling); slices.ContainsFunc(docs, func(d campaign.Doc) bool { return strings.HasSuffix(d.Path, "sheet.md") }) {
		t.Error("whoever plays the prologue has the sheet, which knows how it ends")
	}
}

// parting plays a prologue with somebody who has a page of their own, and then
// brings them back in the story.
func parting(who string, _ int, told string, use call) error {
	switch {
	case closing(told):
		return nil
	case who == game.GM && strings.Contains(told, "This is the prologue"):
		use("enter", m{"who": "Old Pentti", "as": "the old man"})
		use("enter", m{"who": "Eero Pellervo", "as": "Eero"})
		use("cue", m{"who": "Eero Pellervo", "prompt": "Your sister has come."})
		use("hand_over", handTo("Ruska"))
	case who == game.GM && strings.Contains(told, "Waiting"):
		use("end_beat", m{"summary": "Done."})
	case who == game.GM:
		use("enter", m{"who": "Eero Pellervo", "as": "Eero"})
		use("cue", m{"who": "Eero Pellervo", "prompt": "Somebody has found you."})
		use("hand_over", handTo("Ruska"))
	case strings.Contains(who, "Eero"):
		use("say", m{"text": "Hello."})
	case strings.Contains(who, "Ruska"):
		use("say", m{"text": "Harakka."})
	default:
		use("pass", m{})
	}
	return nil
}

func TestSomebodyInThePrologueKnowsNothingOfWhatComesLater(t *testing.T) {
	const then, later = "<<file:cast/eero-pellervo/prologue.md>>", "<<file:cast/eero-pellervo.md>>"
	fake, log, dir := newFake(t, parting), openLog(t), plantedFiles(t, "the-starving-reach")
	table := banked(t, dir, log, fake)
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if entered := kinds(log, game.Enter); slices.ContainsFunc(entered, func(e game.Event) bool { return strings.Contains(e.Name, "Pentti") }) {
		t.Error("somebody whose page knows what comes later was brought into the prologue")
	}
	eero := fake.given["Eero Pellervo"].String()
	first, second := strings.Index(eero, then), strings.Index(eero, later)
	if first < 0 || second < first {
		t.Errorf("Eero had who they were then at %d, and who they are now at %d", first, second)
	}
	if strings.LastIndex(eero, then) > second {
		t.Error("Eero was given who they had been again, after the prologue")
	}
	for _, d := range table.Campaign.GMFiles(3) {
		if strings.HasSuffix(d, "/prologue.md") {
			t.Errorf("the GM is offered %s to look up", d)
		}
	}

	plantOutfit(t, dir, "cast/eero-pellervo", "before", "G")
	gallery, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	page, err := web.Start(web.Config{Campaign: table.Campaign, Theme: theme(t), Gallery: gallery, Events: log.Events, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	_, all := look(t, page.URL()+"events")
	var worn []string
	for _, l := range all.Lines {
		for _, p := range l.Met {
			if p.Name == "Eero" {
				worn = append(worn, p.Look)
			}
		}
	}
	if !slices.Equal(worn, []string{"before", "usual"}) {
		t.Errorf("Eero was shown as %q", worn)
	}
}
