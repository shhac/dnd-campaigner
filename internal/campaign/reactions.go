package campaign

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Reaction is something on a sheet that somebody can do just as an attack lands,
// and that changes whether it does, or how hard. Whatever hits back instead can wait
// for a turn of their own.
type Reaction struct {
	Name string
	// Uses is what it takes one of, if anything, by the name that's counted by, or
	// Slot the least spell slot.
	Uses string
	Slot int
	Does game.Effect
	Dice string
	Plus int
	// Own is whether it's for an attack on themselves, and Others for one on
	// somebody with them.
	Own, Others bool
	// Sight is whether they have to see who is attacking.
	Sight bool
}

const shieldSpell = "Shield"

var (
	shieldListed   = regexp.MustCompile(`(?m)(?:^|[^\w ]) *` + shieldSpell + ` *(?:[,;.()]|$)`)
	asReaction     = regexp.MustCompile(`(?i)\breaction\b`)
	reducesHarm    = regexp.MustCompile(`(?i)\breduces? (?:the )?damage by (\d*d\d+)(?:\s*\+\s*(\w+))?`)
	takesOffAttack = regexp.MustCompile(`(?i)\battack roll\b[^.]*\b(?:take|subtract)s? the (?:number|die)\b`)
	hindersAttack  = regexp.MustCompile(`(?i)\btargets (?:you|her|him|them)\b[^.]*\bimposes? disadvantage\b`)
	forSomebody    = regexp.MustCompile(`(?i)\b(?:somebody|someone) else\b|\banother\b|\b(?:an ally|a friend)\b`)
	needsSight     = regexp.MustCompile(`(?i)\bcan see\b`)
	anyDie         = regexp.MustCompile(`\bd\d+\b`)
)

// parseReactions finds everything on a sheet that could turn an attack or soften
// it, and what would if the sheet said with which die.
func parseReactions(text string, s Sheet) (all []Reaction, unclear []string) {
	known := features(text)
	for _, f := range known {
		if !asReaction.MatchString(f.text) {
			continue
		}
		r := Reaction{Name: f.name, Uses: s.spentBy(f), Own: true, Sight: needsSight.MatchString(f.text)}
		switch m := reducesHarm.FindStringSubmatch(f.text); {
		case m != nil:
			r.Does, r.Dice = game.Reduce, m[1]
			r.Plus, _ = s.worth(text, m[2])
			if forSomebody.MatchString(f.text) {
				r.Own, r.Others = false, true
			}
		case hindersAttack.MatchString(f.text):
			r.Does = game.Worsen
		case takesOffAttack.MatchString(f.text):
			r.Does, r.Others, r.Dice = game.Lower, true, dieOf(known, r.Uses)
			if r.Dice == "" {
				unclear = append(unclear, f.name)
				continue
			}
		default:
			continue
		}
		all = append(all, r)
	}
	if shieldListed.MatchString(section(text, "Spellcasting")) {
		all = append(all, Reaction{Name: shieldSpell, Slot: 1, Does: game.Raise, Plus: 5, Own: true})
	}
	return all, unclear
}

// dieOf is the die that something they count is worth, from the feature of that
// name.
func dieOf(known []feature, counted string) string {
	for _, f := range known {
		if counted != "" && same(f.name) == same(counted) {
			return anyDie.FindString(f.text)
		}
	}
	return ""
}

// Rolls is the dice it takes, with what is added to them.
func (r Reaction) Rolls() string {
	if r.Plus == 0 || r.Dice == "" {
		return r.Dice
	}
	return fmt.Sprintf("%s%+d", r.Dice, r.Plus)
}

// Reaction is the one they have by this name.
func (s Sheet) Reaction(name string) (Reaction, bool) {
	for _, r := range s.Reactions {
		if strings.EqualFold(r.Name, strings.TrimSpace(name)) {
			return r, true
		}
	}
	return Reaction{}, false
}
