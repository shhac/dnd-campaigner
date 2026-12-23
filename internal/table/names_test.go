package table

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// A new character called Voss Marren joins a party that has a Corwin Voss.
func TestAnAmbiguousNameReachesNobody(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the-rot-beneath")
	if err := os.CopyFS(dir, os.DirFS("../../campaigns/the-rot-beneath")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, "party/voss-marren"), os.DirFS(filepath.Join(dir, "party/corwin-voss"))); err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(dir, "party/voss-marren/sheet.md")
	text, _ := os.ReadFile(sheet)
	if err := os.WriteFile(sheet, []byte(strings.Replace(string(text), "# Corwin Voss", "# Voss Marren", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	campaign := load(t, dir)
	if problems := strings.Join(campaign.Problems(), "\n"); !strings.Contains(problems, "voss-marren") {
		t.Errorf("the check missed it: %q", problems)
	}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who == game.GM {
			use("narrate", m{"text": "SECRET-ONE", "to": []string{"Voss"}})
			use("narrate", m{"text": "FOR-MARREN", "to": []string{"Voss Marren"}})
			use("hand_over", handTo("Gideon"))
			return nil
		}
		if who == "Gideon" {
			use("say", m{"text": "SECRET-TWO", "to": []string{"Voss"}})
		}
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	table.Campaign = campaign
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	corwin, marren := fake.given["Corwin"].String(), fake.given["Voss"].String()
	if strings.Contains(corwin+marren, "SECRET") || strings.Contains(corwin, "FOR-MARREN") {
		t.Error("an ambiguous name reached somebody")
	}
	if !strings.Contains(marren, "FOR-MARREN") {
		t.Error("a full name should still work")
	}
}

// Only Verdakho is told the innkeeper's name. Ossara stands beside them both for
// the rest of the scene, and nothing she is given, in play or on her page, may
// have it in it.
func TestANameIsKnownOnlyToThoseToldIt(t *testing.T) {
	const name = "Zebulka" // in none of the files
	gmTurns := 0
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == name && turn == 1:
			use("act", m{"text": "The innkeeper puts down a cup."})
			if refused := use("say", m{"text": "I'm " + name + ".", "to": []string{"Verdakho"}}); !strings.Contains(refused, "known_as") {
				t.Errorf("somebody said their name without deciding whether they were telling it: %s", refused)
			}
			if refused := use("say", m{"text": "I'm " + name + ".", "known_as": name + " Vael"}); !strings.Contains(refused, "no fuller") {
				t.Errorf("a name was given that nobody said: %s", refused)
			}
			use("say", m{"text": "I'm " + name + ".", "to": []string{"Verdakho"}, "known_as": name})
		case who == name:
			if refused := use("act", m{"text": name + " shrugs."}); !strings.Contains(refused, "Not everyone") {
				t.Errorf("Ossara was told the name by what they did: %s", refused)
			}
			use("act", m{"text": "The innkeeper pours for them both."})
			use("say", m{"text": "Drink up."})
		case who == game.GM:
			if gmTurns++; gmTurns > 1 {
				use("end_beat", m{"summary": "Done."})
				return nil
			}
			use("enter", m{"who": name, "as": "the innkeeper", "brief": "You keep the inn."})
			use("cue", m{"who": name, "prompt": "They sit down."})
			use("cue", m{"who": name, "prompt": "They wait."})
			use("hand_over", handTo("Ossara", "Verdakho"))
		case who == "Verdakho" && turn == 1:
			use("say", m{"text": "Thank you.", "to": []string{name}})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	story := func(who string) string {
		_, after, _ := strings.Cut(fake.given[who].String(), "puts down a cup")
		return after
	}
	if given := story("Verdakho"); !strings.Contains(given, name+": “Drink up.”") {
		t.Errorf("Verdakho was told the name, but then not who spoke:\n%s", given)
	}
	if given := story("Ossara"); strings.Contains(given, name) || !strings.Contains(given, "the innkeeper: “Drink up.”") {
		t.Errorf("Ossara was given:\n%s", given)
	}
	if !strings.Contains(fake.given[game.GM].String(), `"Zebulka" to Verdakho`) {
		t.Error("the GM wasn't told who knows the name")
	}

	page, err := web.Start(web.Config{Campaign: table.Campaign, Theme: theme(t), Scenes: 1, Events: log.Events, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	called := func(as string) string {
		_, shown := look(t, page.URL()+"events?as="+as)
		for _, l := range shown.Lines {
			if len(l.Text) > 0 && l.Text[0].T == "Drink up." {
				return l.FromName
			}
		}
		return "nobody"
	}
	_, everyone := look(t, page.URL()+"events")
	want := map[string]string{"Verdakho": name, "Ossara": "the innkeeper"}
	for _, eyes := range everyone.Eyes {
		if w := want[eyes.Name]; w != "" && called(eyes.ID) != w {
			t.Errorf("on %s's page the innkeeper is %q, not %q", eyes.Name, called(eyes.ID), w)
		}
	}
	if called("") != name {
		t.Errorf("the whole table's page has %q, though one of them knows better", called(""))
	}
	for _, eyes := range everyone.Eyes {
		if given, _ := look(t, page.URL()+"events?as="+eyes.ID); eyes.Name == "Ossara" && strings.Contains(given, name) {
			t.Error("Ossara's page has the name in it")
		}
	}
}

// A disguise is a new thing to be called, so what people knew before stops
// giving them away.
func TestBeingCalledSomethingNewForgetsTheName(t *testing.T) {
	enter := func(as string) game.Event {
		return game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{"cast/tane"}, Name: "Corris Tane", Voice: as}
	}
	events := []game.Event{enter("the man outside"), {Kind: game.Speech, Actor: "cast/tane", Name: "Tane", SeenBy: []string{game.GM, "ossara"}}, enter("the man outside")}
	if _, told := game.Names(events, "cast/tane"); told["ossara"] != "Tane" {
		t.Error("telling someone more made people forget their name")
	}
	if called, told := game.Names(append(events, enter("a hooded woman")), "cast/tane"); called != "a hooded woman" || told["ossara"] != "" {
		t.Errorf("a disguise is seen through: %q, %v", called, told)
	}
}

// Someone may give their own name even though a page is written under it, but not
// one that a companion goes by.
func TestSomeoneWithAPageGivesTheirOwnName(t *testing.T) {
	asked := false
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Currodze" && !asked:
			asked = true
			if refused := use("say", m{"text": "I'm Ossara.", "known_as": "Ossara"}); !strings.Contains(refused, "already") {
				t.Errorf("a companion's name was taken: %s", refused)
			}
			use("say", m{"text": "Currodze. I keep the stores.", "known_as": "Currodze"})
		case who == game.GM && turn == 1:
			use("enter", m{"who": "Currodze", "as": "the woman at the crates"})
			use("cue", m{"who": "Currodze", "prompt": "They ask who you are."})
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	if err := ember(t, log, 1, fake).Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, told := game.Names(log.Events(), "cast/currodze"); told["ossara"] != "Currodze" {
		t.Errorf("Ossara was told, but knows them as %q", told["ossara"])
	}
}
