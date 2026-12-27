package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// pleading has Drakkenne try something on a guard in front of Lasinne, and
// returns what the GM was told, and what everybody else heard.
func pleading(t *testing.T, tried m, checks ...m) (answers []string, heard map[string]string, log *game.Log) {
	t.Helper()
	heard, log = map[string]string{}, openLog(t)
	asked := false
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who == "Drakkenne" && !asked {
			asked = true
			use("try", tried)
			return nil
		}
		if who != game.GM {
			use("say", m{"text": "Well."})
			return nil
		}
		switch turn {
		case 1:
			use("narrate", m{"text": "A gate.", "to": []string{"everyone"}})
			use("enter", m{"who": "Bram", "as": "the guard", "brief": "You keep the gate.", "known_for": "keeps the gate", "here_because": "it's his post"})
			use("hand_over", handTo("Drakkenne"))
		case 2:
			for _, c := range checks {
				answers = append(answers, use("check", c))
			}
			use("cue", m{"who": "the guard", "prompt": "They're looking at you."})
			use("narrate", m{"text": "Rain.", "to": []string{"everyone"}})
			use("end_beat", m{"summary": "Done.", "took": 1})
			use("hand_over", handTo("Lasinne"))
		}
		return nil
	})
	play(t, ember(t, log, 2, fake))
	for who, given := range fake.given { // with what a session opens on
		heard[who] = given.String()
	}
	return answers, heard, log
}

func trying(skill string) m {
	return m{"skill": skill, "doing": "Drakkenne asks to be let through."}
}

func onTheGuard(skill string, dc int) m {
	return m{"who": "Drakkenne", "skill": skill, "dc": dc, "why": "The gate.", "works": "The gate opens.", "fails": "The gate stays shut.", "on": []string{"the guard"}}
}

const certain, impossible = 1, 30

func TestWhoeverACheckIsTriedOnIsToldHowItWent(t *testing.T) {
	for _, c := range []struct {
		skill string
		dc    int
		want  []string
	}{
		{"persuasion", impossible, []string{"hasn't persuaded you", "The gate stays shut.", "aren't getting"}},
		{"persuasion", certain, []string{"has persuaded you", "The gate opens."}},
		{"intimidation", impossible, []string{"hasn't cowed you", "The gate stays shut."}},
		{"deception", impossible, []string{"You don't believe what Drakkenne just told you", "The gate stays shut."}},
		{"deception", certain, []string{"You believe what Drakkenne just told you", "The gate opens."}},
	} {
		answers, heard, _ := pleading(t, trying(c.skill), onTheGuard(c.skill, c.dc))
		for _, want := range c.want {
			if !strings.Contains(heard["Bram"], want) {
				t.Errorf("%s at %d: the guard wasn't told %q: %s", c.skill, c.dc, want, heard["Bram"])
			}
		}
		for _, never := range map[int][]string{certain: {"stays shut", "aren't getting"}, impossible: {"gate opens"}}[c.dc] {
			if strings.Contains(heard["Bram"], never) {
				t.Errorf("%s at %d: the guard was told %q", c.skill, c.dc, never)
			}
		}
		if strings.Contains(heard["Bram"], "(deception)") {
			t.Error("the guard was told that it was a lie")
		}
		if !strings.Contains(answers[0], "Cue them") {
			t.Errorf("the GM wasn't reminded: %q", answers[0])
		}
	}
}

func TestWhoeverSawItTriedSeesHowItWent(t *testing.T) {
	for skill, sees := range map[string]bool{"persuasion": true, "deception": false} {
		_, heard, log := pleading(t, trying(skill), onTheGuard(skill, impossible))
		i := slices.IndexFunc(log.Events(), func(e game.Event) bool { return e.Kind == game.Roll })
		roll := log.Events()[i]
		if roll.Witnessed("lasinne") != sees || !roll.Witnessed("drakkenne") || roll.Witnessed(game.CastID("bram")) {
			t.Errorf("%s was seen by %v", skill, roll.SeenBy)
		}
		if strings.Contains(heard["Lasinne"], "It fails: The gate stays shut.") != sees {
			t.Errorf("%s: Lasinne heard %s", skill, heard["Lasinne"])
		}
		if strings.Contains(heard["Drakkenne"]+heard["Lasinne"], "The gate opens.") {
			t.Error("somebody was told what would have come of it")
		}
	}
	hidden := trying("persuasion")
	hidden["hidden"] = true
	if _, _, log := pleading(t, hidden, onTheGuard("persuasion", impossible)); slices.ContainsFunc(log.Events(), func(e game.Event) bool { return e.Kind == game.Roll && e.Witnessed("lasinne") }) {
		t.Error("Lasinne saw the dice for something nobody noticed")
	}
}

func TestARollThatIsUntoldLeavesItToWhoeverItWasTriedOn(t *testing.T) {
	check := onTheGuard("persuasion", impossible)
	check["untold"] = true
	_, heard, log := pleading(t, trying("persuasion"), check)
	if slices.ContainsFunc(log.Events(), func(e game.Event) bool { return e.Kind == game.Roll && e.Witnessed("lasinne") }) {
		t.Error("Lasinne saw how high it was")
	}
	if !strings.Contains(heard["Bram"], "it's up to you whether you let them") {
		t.Errorf("the guard heard %s", heard["Bram"])
	}
	if strings.Contains(heard["Drakkenne"]+heard["Lasinne"], "stays shut") {
		t.Error("the party was told")
	}
}

func TestTheGMSaysWhatACheckMeansAndForWhom(t *testing.T) {
	without := func(key string) m {
		c := onTheGuard("persuasion", 10)
		delete(c, key)
		return c
	}
	long, crowd := onTheGuard("persuasion", 10), onTheGuard("persuasion", 10)
	long["fails"] = strings.Repeat("no ", 40)
	crowd["on"] = []string{"the crowd"}
	answers, _, log := pleading(t, trying("persuasion"), without("works"), without("fails"), long, without("on"), crowd)
	for i, want := range []string{"works and in fails", "works and in fails", "a few words", "the guard", "Nobody plays the crowd"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("%d: %q doesn't say %q", i, answers[i], want)
		}
	}
	if count(log, game.Roll) != 1 || count(log, game.Swayed) != 0 {
		t.Errorf("%d rolls, %d told", count(log, game.Roll), count(log, game.Swayed))
	}
}

func TestAShoutOrATrickReachesTheNextPlace(t *testing.T) {
	for _, near := range []bool{true, false} {
		sight := game.Event{Kind: game.Described, Actor: game.GM, Place: game.OpeningPlace, Text: "A square.", SeenBy: withGM(four)}
		if near {
			sight.Earshot = []string{"the cellar"}
		}
		who := game.CastID("the watchman")
		table := opened(t, sight, game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{who}, Name: "Voss", Voice: "the watchman", Place: "the cellar", SeenBy: []string{game.GM, who}})
		on, _, err := table.triedOn("drakkenne", checkArgs{Skill: "deception", On: []string{"Voss"}})
		if slices.Contains(on, who) != near || (err == nil) != near {
			t.Errorf("a shout is heard there: %v, but it reached %v, %v", near, on, err)
		}
	}
}

// A trick doesn't work on somebody who has been told that it's one, or what for.
func TestOnlyTheGameMasterLearnsWhatATrickIsFor(t *testing.T) {
	const hope = "The guard takes her for the cook."
	tried := trying("deception")
	tried["hoping"] = hope
	_, heard, _ := pleading(t, tried, onTheGuard("deception", 10))
	for who, told := range heard {
		knows := who == game.GM || who == "Drakkenne"
		if strings.Contains(told, hope) != knows || strings.Contains(told, "asks to be let through. (deception)") != knows {
			t.Errorf("%s was told what she hopes for, or that it's a trick, or she and the GM weren't", who)
		}
	}
}

func TestATrickThatExplainsItselfIsStoppedOnce(t *testing.T) {
	for _, c := range []struct {
		doing, hoping, skill string
		alone, stopped       bool
	}{
		{"She juggles three apples, so that he forgets the gate.", "", "Deception", false, true},
		{"She drops a glove. She means the old man to pick it up.", "", "sleight of hand", false, true},
		{"She juggles three apples, so that he forgets the gate.", "He forgets it.", "deception", false, false},
		{"She juggles three apples.", "", "deception", false, false},
		{"She juggles three apples, so that he forgets the gate.", "", "deception", true, false},
		{"She oils the hinge, so that it stops squeaking.", "", "tinker's tools", false, false},
	} {
		e := game.Event{Kind: game.Attempt, Actor: "drakkenne", Text: c.doing, Hope: c.hoping, Skill: c.skill, SeenBy: withGM([]string{"drakkenne", "lasinne"})}
		if c.alone {
			e.SeenBy = withGM([]string{"drakkenne"})
		}
		if got := givesItselfAway(e); got != c.stopped {
			t.Errorf("%+v: stopped %v", c, got)
		}
	}
}
