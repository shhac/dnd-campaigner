package campaign

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestWhatCanBeDoneAboutAnAttack(t *testing.T) {
	for _, c := range []struct {
		why, features, counts, spells string
		want                          Reaction
	}{
		{"softening one of their own", "- **Tough Hide**: Reaction, reduce damage by 1d12+3 (CON mod). Once per rest.", "| Tough Hide | 1 | short rest |", "",
			Reaction{Name: "Tough Hide", Uses: "Tough Hide", Does: game.Reduce, Dice: "1d12", Plus: 3, Own: true}},
		{"softening a friend's, for nothing", "- **Step Between**: As a reaction, when an attacker she can see hits somebody else within 5 ft, reduce the damage by 1d10+2", "", "",
			Reaction{Name: "Step Between", Does: game.Reduce, Dice: "1d10", Plus: 2, Others: true, Sight: true}},
		{"spoiling their aim", "- **Odd Face**: When a creature you can see targets you with an attack, use reaction to impose disadvantage. Once per rest.", "| Odd Face | 1 | short rest |", "",
			Reaction{Name: "Odd Face", Uses: "Odd Face", Does: game.Worsen, Own: true, Sight: true}},
		{"a word that puts them off", "- **Luck**: d6, 3 a day\n- **Sharp Words**: As a reaction, when somebody she can see makes an attack roll, spend a Luck die and take the number off it", "| Luck | 3 | long rest |", "",
			Reaction{Name: "Sharp Words", Uses: "Luck", Does: game.Lower, Dice: "d6", Own: true, Others: true, Sight: true}},
		{"a spell", "", "| 1st-level spell slots | 2 | long rest |", "**1st Level**: Shield of Faith, Shield, Alarm",
			Reaction{Name: "Shield", Slot: 1, Does: game.Raise, Plus: 5, Own: true}},
	} {
		if got := sheetOf(t, c.features, c.counts, c.spells).Sheet.Reactions; len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: %+v, want %+v", c.why, got, c.want)
		}
	}
	for why, features := range map[string]string{
		"hitting back":            "- **Riposte**: When a creature misses you, use reaction to attack and add a die to the damage",
		"what isn't a reaction":   "- **Tough**: At dawn, reduce damage by 1d6",
		"a friend's own reaction": "- **Order**: A friend who can hear you uses their reaction to make an attack roll, adding the die",
	} {
		if got := sheetOf(t, features, "", "**1st Level**: Shield of Faith").Sheet.Reactions; len(got) > 0 {
			t.Errorf("%s: %+v", why, got)
		}
	}
	c := sheetOf(t, "- **Sharp Words**: As a reaction, when somebody makes an attack roll, spend some luck and take the number off it", "", "")
	if !strings.Contains(strings.Join(c.Sheet.problems, ""), "Sharp Words as a reaction") {
		t.Errorf("%q", c.Sheet.problems)
	}
}

// Everybody has an armour class, and whoever has a reaction the table can carry
// out has one it understands.
func TestEveryCampaignsReactionsAreUnderstood(t *testing.T) {
	want := map[string]string{"ruska-pellervo": "Stone's Endurance", "vieno-kettunen": "Shield", "kavitha-nair": "Unsettling Visage", "abeni-okuro": "Cutting Words", "loveday-angove": "Interception", "gwenifer-rosewarne": "Shield"}
	for _, id := range []string{"banked-fires", "the-dimming", "the-ember-tithe", "the-gilded-accord", "the-rot-beneath", "the-starving-reach", "the-vault-of-echoes"} {
		c, err := Load("../../campaigns/" + id)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range c.Party {
			var names []string
			for _, r := range m.Sheet.Reactions {
				names = append(names, r.Name)
				if r.Slot == 0 && r.Name != "Interception" && r.Uses == "" {
					t.Errorf("%s's %s costs nothing", m.ID, r.Name)
				}
			}
			if got := strings.Join(names, ", "); got != want[m.ID] {
				t.Errorf("%s: %q, want %q", m.ID, got, want[m.ID])
			}
			if m.Sheet.Armour < 9 {
				t.Errorf("%s has an armour class of %d", m.ID, m.Sheet.Armour)
			}
		}
	}
}
