package campaign

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func real(t *testing.T) []*Campaign {
	t.Helper()
	entries, err := os.ReadDir("../../campaigns")
	if err != nil {
		t.Fatal(err)
	}
	var all []*Campaign
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := Load(filepath.Join("../../campaigns", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, c)
	}
	return all
}

func TestEveryRealCampaignIsPlayable(t *testing.T) {
	characters := 0
	for _, c := range real(t) {
		if problems := c.Problems(); len(problems) > 0 {
			t.Errorf("%s:\n  %s", c.ID, strings.Join(problems, "\n  "))
		}
		characters += len(c.Party)
		if _, err := os.Stat(filepath.Join("../../campaigns", c.ID, "art", "style.txt")); err != nil {
			t.Errorf("nobody made up during play can be drawn: %v", err)
		}
	}
	if characters != 36 {
		t.Errorf("found %d characters, want 36", characters)
	}
}

func character(t *testing.T, campaign, id string) Character {
	t.Helper()
	c, err := Load(filepath.Join("../../campaigns", campaign))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := c.Character(id)
	if !ok {
		t.Fatalf("no %s", id)
	}
	return m
}

func TestModifiersComeFromTheSheet(t *testing.T) {
	for _, c := range []struct {
		campaign, id, check string
		want                int
	}{
		{"the-ember-tithe", "ossara", "Persuasion", 7}, // expertise, listed twice
		{"the-ember-tithe", "ossara", "Investigation", 5},
		{"the-ember-tithe", "ossara", "stealth", 0}, // not proficient: Dexterity
		{"the-ember-tithe", "ossara", "wisdom", 2},
		{"the-ember-tithe", "ossara", "CHA save", 5},
		{"the-ember-tithe", "ossara", "charisma saving throw", 5},
		{"the-vault-of-echoes", "fikru", "Thieves' Tools", 7},
		{"the-rot-beneath", "corwin-voss", "athletics", -2},
		{"the-rot-beneath", "tilda-brannock", "Longsword", 4},
		{"banked-fires", "jory-tallack", "long file", 4},
		{"banked-fires", "jory-tallack", "Hammer (light)", 2},
		{"banked-fires", "jory-tallack", "hammer", 2},
	} {
		got, err := character(t, c.campaign, c.id).Sheet.Modifier(c.check)
		if err != nil || got != c.want {
			t.Errorf("%s %s = %d, %v; want %d", c.id, c.check, got, err, c.want)
		}
	}
	if _, err := character(t, "the-ember-tithe", "ossara").Sheet.Modifier("vibes"); err == nil {
		t.Error("vibes is not a check")
	}
	for _, name := range character(t, "banked-fires", "jory-tallack").Sheet.Everything() {
		if strings.ContainsAny(name, "*|") {
			t.Errorf("%q isn't something to try", name)
		}
	}
}

func TestSheetsWithoutATableStillPushBack(t *testing.T) {
	plan := character(t, "the-dimming", "korimeth").Sheet.Plan()
	if plan.For(1) != "objects" || plan.For(20) != "on board" {
		t.Errorf("%+v", plan)
	}
}

func TestConflictRowsMustCoverTheDie(t *testing.T) {
	for _, row := range []string{
		"| A | 1-8: x | | 10-20: y | why |",
		"| A | 1-8: x | | 9-19: y | why |",
		"| A | low: x | | 9-20: y | why |",
	} {
		if _, err := parseConflicts(row); err == nil {
			t.Errorf("accepted %s", row)
		}
	}
}

func TestNamesPeopleAnswerTo(t *testing.T) {
	gilded, _ := Load("../../campaigns/the-gilded-accord")
	for _, name := range []string{"Théodarrhe", "theodarrhe", "Théodarrhe Nocenne", "Nocenne"} {
		if m, ok := gilded.Resolve(name); !ok || m.ID != "theodarrhe-nocenne" {
			t.Errorf("%q found %q", name, m.ID)
		}
	}
	sparks := character(t, "the-vault-of-echoes", "fikru")
	if sparks.Name != "Fikru" || !sparks.Mentioned("What's Sparks' plan?") || sparks.Mentioned("Sparkling wine") {
		t.Errorf("%+v", sparks.answersTo)
	}
}

func TestLaterActsCannotBeReached(t *testing.T) {
	c, _ := Load("../../campaigns/the-ember-tithe")
	for _, name := range []string{"gm/story-arcs/act-2.md", "act-2.md", "story-arcs/act-3.md", "../../go.mod", "/etc/passwd", ""} {
		if d, err := c.ReadForGM(name, 1); err == nil {
			t.Errorf("%q opened %s", name, d.Path)
		}
	}
	if d, _ := c.ReadForGM("../../../README.md", 1); d.Path != "gm/mechanics/README.md" {
		t.Errorf("a path out of the campaign reached %q", d.Path)
	}
	for _, name := range []string{"story-arcs/act-1.md", "ayantu.md", "gm/npcs/ayantu.md", "the-mark/gm-guide.md"} {
		if _, err := c.ReadForGM(name, 1); err != nil {
			t.Error(err)
		}
	}
	if slices.Contains(c.GMFiles(1), "gm/story-arcs/act-2.md") || !slices.Contains(c.GMFiles(2), "gm/story-arcs/act-2.md") {
		t.Error("act 2 should open with act 2")
	}
}

func TestOnlyTheStartingPartyStarts(t *testing.T) {
	c, _ := Load("../../campaigns/the-ember-tithe")
	if len(c.Party) != 9 || !slices.Equal(c.Starting, []string{"verdakho", "drakkenne", "lasinne", "ossara"}) {
		t.Errorf("%d in the party, starting %v", len(c.Party), c.Starting)
	}
}

func TestSkillsKeepTheHigherBonusAndNoticeAMissingOne(t *testing.T) {
	bonuses, unscored := parseSkills("**Proficient**:\n- Persuasion (CHA) +5\n- Stealth (DEX)\n- Arcana (INT) -1\n**Expertise**:\n- Persuasion (CHA) +7\n- None\n")
	if bonuses["persuasion"] != 7 || bonuses["arcana"] != -1 || !slices.Equal(unscored, []string{"Stealth"}) {
		t.Errorf("%v, %v", bonuses, unscored)
	}
}
