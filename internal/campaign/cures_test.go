package campaign

import (
	"slices"
	"strings"
	"testing"
)

func sheetOf(t *testing.T, features, counts, spells string) Character {
	t.Helper()
	text := "# Somebody\n\n## Basic Information\n| **Level** | 3 |\n\n## Ability Scores\n| +0 | +1 | +2 | +0 | +3 | -1 |\n\n## Combat Stats\n| **Hit Points** | 9/9 |\n| **Armor Class** | 11 |\n| **Hit Dice** | 3d8 |\nSTR +0, DEX +1, CON +2, INT +0, WIS +3, CHA -1\n\n## Features & Traits\n" + features + "\n\n## Spellcasting\n" + spells + "\n\n## What Runs Out\n| What | How many | Comes back after a |\n|---|---|---|\n" + counts + "\n"
	s, err := ParseSheet(text)
	if err != nil {
		t.Fatal(err)
	}
	return Character{ID: "somebody", Sheet: s, sheet: Doc{Text: text}}
}

func TestWhatGivesHitPointsBack(t *testing.T) {
	for _, c := range []struct {
		why, features, counts, spells string
		want                          Cure
	}{
		{"a kit, used by a feat", "- **Healer** (feat): With a healer's kit, one use of the kit restores 1d6+4 HP plus the person's number of Hit Dice. Each person benefits once per rest", "| Healer's kit | 10 | - |", "",
			Cure{Name: "Healer's kit", Uses: "Healer's kit", Dice: "1d6", Plus: 4, Theirs: true, Once: true, Most: 1}},
		{"their own breath, by level", "- **Second Wind**: As a bonus action, regain 1d10 + Fighter level HP. Usable once per short rest.", "| Second Wind | 1 | short rest |", "",
			Cure{Name: "Second Wind", Uses: "Second Wind", Dice: "1d10", Plus: 3, Self: true, Most: 1}},
		{"somebody's own remedy, by ability", "- **Tend the Living**: Once per long rest, can spend 10 minutes tending a creature to restore 1d6+WIS modifier hit points.", "| Tend the Living | 1 | long rest |", "",
			Cure{Name: "Tend the Living", Uses: "Tend the Living", Dice: "1d6", Plus: 3, Most: 1}},
		{"one that costs nothing", "- **Herbal Remedy**: A poultice, restoring 1d4 hit points to one creature.", "", "",
			Cure{Name: "Herbal Remedy", Dice: "1d4", Once: true, Most: 1}},
		{"a pool", "- **Lay on Hands**: 15 HP a day", "| Lay on Hands | 15 | long rest |", "",
			Cure{Name: "Lay on Hands", Uses: "Lay on Hands", Pool: true, Most: 1}},
		{"a spell", "", "| 1st-level spell slots | 2 | long rest |", "**Spellcasting Ability**: Wisdom\n**1st Level**: Bane, Cure Wounds",
			Cure{Name: "Cure Wounds", Slot: 1, Dice: "1d8", Plus: 3, Most: 1}},
	} {
		if got := sheetOf(t, c.features, c.counts, c.spells).Sheet.Cures; len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: %+v, want %+v", c.why, got, c.want)
		}
	}
}

func TestAMassSpellIsNotTheOneInItsName(t *testing.T) {
	c := sheetOf(t, "", "", "**Spellcasting Ability**: Wisdom\n**3rd Level**: Mass Healing Word")
	if len(c.Sheet.Cures) != 1 || c.Sheet.Cures[0].Name != "Mass Healing Word" {
		t.Errorf("%+v", c.Sheet.Cures)
	}
}

func TestHealingTheTableCannotDoIsAProblem(t *testing.T) {
	c := sheetOf(t, "- **Warm Hands**: Touch somebody to restore a few hit points", "", "")
	if len(c.Sheet.problems) != 1 || !strings.Contains(c.Sheet.problems[0], "Warm Hands") {
		t.Errorf("%q", c.Sheet.problems)
	}
}

// Every campaign here has to be one the table can do the healing for.
func TestEveryCampaignsHealingIsUnderstood(t *testing.T) {
	want := map[string]string{"kunle-adeyo": "Healer's kit", "loveday-angove": "Second Wind", "sidwell-nance": "Cure Wounds, Lay on Hands", "abeni-okuro": "Healing Word", "wenna-carthew": "Cure Wounds, Healing Word",
		"lasinne": "Healer's kit, Herbal Remedy", "velenne": "Tend the Living", "drakkenne": "Second Wind", "tilda-brannock": "Second Wind", "seraphine-duskhollow": "Healing Word", "toivo-rautavaara": "Cure Wounds, Lay on Hands",
		"tamar-dzvelishvili": "Healing Word", "arulchelvan-maran": "Healing Word", "dawit-tessem": "Second Wind", "kes-dolenne": "Healing Word", "goitxarri-zumarratz-errialde": "Second Wind", "eamon-lightward": "Second Wind", "korimeth": "Cure Wounds", "silani-shen": "Healing Word"}
	for _, id := range []string{"banked-fires", "the-dimming", "the-ember-tithe", "the-gilded-accord", "the-rot-beneath", "the-starving-reach", "the-vault-of-echoes"} {
		c, err := Load("../../campaigns/" + id)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range c.Party {
			var names []string
			for _, cure := range m.Sheet.Cures {
				names = append(names, cure.Name)
			}
			slices.Sort(names)
			if got := strings.Join(names, ", "); got != want[m.ID] {
				t.Errorf("%s: %q, want %q", m.ID, got, want[m.ID])
			}
			if len(m.Sheet.problems) > 0 {
				t.Errorf("%s: %q", m.ID, m.Sheet.problems)
			}
		}
	}
}

func TestAdvantagesOnTheSheet(t *testing.T) {
	c := sheetOf(t, "- **Hide**: Advantage on Stealth checks when still\n- **Hardy**: Advantage on Constitution saving throws against poison\n- **Elfin**: Advantage on saves against being charmed; can't be put to sleep\n- **Rage**: Lasts a minute. Advantage on STR checks/saves. No spells\n- **Reckless**: attacks against you have disadvantage on Tuesdays", "", "")
	for check, want := range map[string]string{
		"stealth": "Hide", "constitution save": "Hardy Elfin", "wisdom saving throw": "Elfin", "athletics": "Rage", "strength": "Rage", "strength save": "Elfin Rage", "persuasion": "",
	} {
		var got []string
		for _, e := range c.Edges(check) {
			name, _, _ := strings.Cut(e, ":")
			got = append(got, name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
}

func TestWhatElseASheetSays(t *testing.T) {
	c := sheetOf(t, "- **Grit**: Once per long rest, when reduced to 0 hit points, can choose to drop to 1 hit point instead.\n- **Superiority Dice**: Four d8\n  - *Rally*: a friend gains the die\n- **Song of Rest** (d6): an ally who spends Hit Dice regains an extra d6 HP", "| Grit | 1 | long rest |\n| Superiority Dice | 4 | short rest |", "")
	if what, ok := c.Stands(); !ok || what.Name != "Grit" {
		t.Errorf("%+v", what)
	}
	if got := c.Soothes(); got != "d6" {
		t.Errorf("soothes %q", got)
	}
	if got := c.Says("superiority die"); got != "" {
		t.Errorf("%q", got)
	}
	if got := c.Says("Superiority Dice"); got != "Superiority Dice: Four d8 *Rally*: a friend gains the die" && got != "Superiority Dice: Four d8 - *Rally*: a friend gains the die" {
		t.Errorf("%q", got)
	}
	if len(c.Sheet.Cures) != 0 || len(c.Sheet.problems) != 0 {
		t.Errorf("%+v %q", c.Sheet.Cures, c.Sheet.problems)
	}
}
