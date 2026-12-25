package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// A question can be asked at any time by anybody, so each is put to a finished
// game in which everything says who may know of it.
func TestAQuestionIsAnsweredFromWhatTheyHaveSeen(t *testing.T) {
	shown, _ := plantedGame(t)
	log := openLog(t)
	for _, e := range shown.Events() {
		if _, err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	table := New(Config{Campaign: shown.Campaign, Log: log, Answer: echoed})
	all := len(log.Events())
	for _, c := range []struct{ who, name, knows string }{
		{"lasinne", "Lasinne", "O-whisper1=GLO"}, {"ossara", "Ossara", "power=GO"}, {"verdakho", "Verdakho", "V-journal1=V"}, {watching, "", "O-aloud1=" + everyoneHere},
	} {
		got, err := table.AskGM(t.Context(), c.who, "What did I miss?", all)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "<<"+c.knows+">>") {
			t.Errorf("%q wasn't given %s", c.name, c.knows)
		}
		for _, found := range marker.FindAllStringSubmatch(got, -1) {
			if c.who == watching {
				if _, may, _ := strings.Cut(found[1], "="); !strings.ContainsAny(may, "DLOTV") {
					t.Errorf("somebody watching was given %s, which nobody in the party knows", found[1])
				}
			} else if !allowed(c.name, found[1]) {
				t.Errorf("%s was given %s", c.name, found[1])
			}
		}
		if c.who == watching && (strings.Contains(got, "-journal") || strings.Contains(got, " DC ") || !strings.Contains(got, "[Roll]")) {
			t.Error("somebody watching was given a journal or a DC, or wasn't given the dice")
		}
	}
	early, err := table.AskGM(t.Context(), "ossara", "And now?", 30)
	if err != nil || strings.Contains(early, "2=") {
		t.Errorf("somebody who had read 30 events was told of later ones: %v", err)
	}
}

func asker(t *testing.T, gm func(use call)) (trial, []string, *Table) {
	t.Helper()
	got := trial{log: openLog(t), told: map[string][]string{}}
	var answers []string
	var table *Table
	table = ember(t, got.log, 1, newFake(t, func(who string, turn int, words string, use call) error {
		if closing(words) {
			return nil
		}
		got.told[who] = append(got.told[who], words)
		if who != game.GM {
			use("say", m{"text": "Well."})
			return nil
		}
		if turn == 1 {
			use("hand_over", handTo("Drakkenne"))
			if _, err := table.AskGM(t.Context(), "drakkenne", "Shouldn't I be better?", 5); err != nil {
				t.Error(err)
			}
			return nil
		}
		gm(use)
		for range 2 {
			answers = append(answers, use("end_beat", m{"summary": "Done."}))
		}
		return nil
	}))
	table.Answer = func(_ context.Context, q explain.Question) (explain.Answer, error) {
		return explain.Answer{Text: "The Game Master will look.", Look: "They were bandaged."}, nil
	}
	play(t, table)
	return got, answers, table
}

func TestTheGMIsToldWhatToPutRightAndAnswers(t *testing.T) {
	p, answers, _ := asker(t, func(use call) {
		if got := use("answer_player", m{"text": "You're right, and it's done."}); !strings.Contains(got, "They've been told") {
			t.Errorf("answering: %q", got)
		}
		if got := use("answer_player", m{"text": "Again."}); !strings.Contains(got, "Nobody has asked") {
			t.Errorf("answering twice: %q", got)
		}
	})
	if got := p.told[game.GM][1]; !strings.Contains(got, "[Outside the story, whoever is looking through Drakkenne asks: “Shouldn't I be better?” They were bandaged.]") {
		t.Errorf("the GM was told %q", got)
	}
	if strings.Contains(answers[0], "asked this") {
		t.Errorf("the GM was asked again: %q", answers[0])
	}
	for who, told := range p.told {
		if who != game.GM && strings.Contains(strings.Join(told, ""), "bandaged") {
			t.Errorf("%s heard of it", who)
		}
	}
	for _, e := range p.log.Events() {
		if e.Kind != game.Aside {
			continue
		}
		if want := map[bool][]string{true: {"gm", "drakkenne"}, false: {"gm"}}[e.Actor == game.GM]; !slices.Equal(e.SeenBy, want) {
			t.Errorf("%q was for %v", e.Text, e.SeenBy)
		}
	}
	if n := count(p.log, game.Aside); n != 2 {
		t.Errorf("%d asides", n)
	}
}

func TestTheGMIsStoppedOnceForNotAnswering(t *testing.T) {
	_, answers, _ := asker(t, func(call) {})
	if !strings.Contains(answers[0], "You were asked this") || strings.Contains(answers[1], "You were asked this") {
		t.Errorf("%q", answers)
	}
}

func TestAQuestionNobodyCanAnswerGoesToTheGM(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	for _, answer := range []func(context.Context, explain.Question) (explain.Answer, error){
		nil, func(context.Context, explain.Question) (explain.Answer, error) {
			return explain.Answer{}, errors.New("it broke")
		},
	} {
		table.Answer, table.asides = answer, asides{}
		if got, err := table.AskGM(t.Context(), watching, "Who's that?", 0); err != nil || got != passedOn || len(table.asides.waiting) != 1 {
			t.Errorf("%q, %v, %+v", got, err, table.asides.waiting)
		}
	}
	for _, bad := range []string{" ", strings.Repeat("a", maxAside+1)} {
		if _, err := table.AskGM(t.Context(), watching, bad, 0); err == nil {
			t.Errorf("%d letters were taken", len(bad))
		}
	}
}

func TestWhatTheyAskedBeforeIsRemembered(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	var last explain.Question
	table.Answer = func(_ context.Context, q explain.Question) (explain.Answer, error) {
		last = q
		return explain.Answer{Text: "Because it rained."}, nil
	}
	ask := func(who string, upTo int) int {
		if _, err := table.AskGM(t.Context(), who, "Why?", upTo); err != nil {
			t.Fatal(err)
		}
		return len(last.Earlier)
	}
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	if a, b, c, d := ask("ossara", 1), ask("ossara", 1), ask("lasinne", 1), ask("ossara", 0); a != 0 || b != 1 || c != 0 || d != 0 {
		t.Errorf("%d, %d, %d, %d", a, b, c, d)
	}
}

// Somebody can be on the page before the story has said a word about them.
func TestSomebodyNewIsKnownToWhoeverAnswers(t *testing.T) {
	log := openLog(t)
	table := ember(t, log, 1, nil)
	var given explain.Question
	table.Answer = func(_ context.Context, q explain.Question) (explain.Answer, error) {
		given = q
		return explain.Answer{Text: "There."}, nil
	}
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	line := func(who, name string) string {
		if _, err := table.AskGM(t.Context(), who, "Who's that?", len(log.Events())); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(given.Now, func(l string) bool { return strings.HasPrefix(l, name) })
		if i < 0 {
			return ""
		}
		return given.Now[i]
	}
	for _, who := range []string{watching, "drakkenne"} {
		if got := line(who, "Ossara"); !strings.Contains(got, justCome) {
			t.Errorf("%q: %q in %q", who, got, given.Now)
		}
	}
	if got := line("ossara", "Ossara"); got != "" {
		t.Errorf("she's told about herself: %q", got)
	}
	table.write(game.Event{Kind: game.Introduced, Actor: game.GM, Who: []string{"ossara"}, Text: "a trader", SeenBy: []string{game.GM, "drakkenne"}})
	table.write(game.Event{Kind: game.Speech, Actor: "ossara", Text: "Morning.", SeenBy: []string{game.GM, "ossara", "drakkenne"}})
	if got := line("drakkenne", "Ossara"); !strings.Contains(got, "a trader") || strings.Contains(got, justCome) {
		t.Errorf("once they've met: %q", got)
	}
	if got := line("lasinne", "Ossara"); strings.Contains(got, "a trader") || !strings.Contains(got, justCome) {
		t.Errorf("to somebody who hasn't met her: %q", got)
	}
}
