package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file has people who've been apart know that they have. Somebody who came back
// into a room had no idea that the talk had moved on, and nobody there thought to say.
// What each does about it is up to them: the table never tells one what the other saw.

// maxQuoted is how much of the first thing the other missed is said again.
const maxQuoted = 100

// absence is somebody of the party having been away from somebody else, as far as the
// second can tell, and what the second saw and heard in the meantime.
type absence struct {
	who    string
	missed []game.Event
	over   bool // they're together again
	stale  bool // and the second has said or done something since
}

// reunions goes only by what somebody perceived, so whoever slipped off unseen was with
// them all along, and whoever crept back isn't there. Nor does it say what else the
// other may have heard, which they can't tell either.
func (t *Table) reunions(id string) []absence {
	var before []string
	since := map[string]*absence{}
	t.companyThrough(id, func(e game.Event, with []string) {
		for _, who := range except(before, with) {
			if p := since[who]; p != nil && p.over && !p.stale { // back for a moment, and nothing was said
				p.over = false
				continue
			}
			since[who] = &absence{who: who}
		}
		for who, p := range since {
			switch here := slices.Contains(with, who); {
			case here && p.over:
				p.stale = p.stale || (e.Actor == id && e.Played())
			case here:
				p.over = true
			case e.Played() && !e.Loud && e.Actor != who:
				p.missed = append(p.missed, e)
			}
		}
		before = slices.Clone(with)
	})
	var all []absence
	for _, who := range before {
		if p := since[who]; p != nil && p.over && !p.stale && len(p.missed) > 0 && t.Campaign.InParty(who) {
			all = append(all, *p)
		}
	}
	return all
}

// unshared tells somebody who of those newly with them doesn't know what they've seen
// and heard since they parted, or the other way about.
func (t *Table) unshared(id string, fresh []string) string {
	if t.state().Past == game.Telling {
		return ""
	}
	apart := map[int][]string{} // who has missed the same things, by the first of them
	var firsts []game.Event
	for _, p := range t.reunions(id) {
		if !slices.Contains(fresh, p.who) {
			continue
		}
		first := p.missed[0]
		if len(apart[first.Seq]) == 0 {
			firsts = append(firsts, first)
		}
		apart[first.Seq] = append(apart[first.Seq], p.who)
	}
	told := ""
	for _, first := range firsts {
		who := strings.Join(t.namesTo(id, apart[first.Seq]), " and ")
		told += fmt.Sprintf("You and %s have been apart. As far as you know, nobody has told %s what you've seen and heard since, from this on: %s Whether you say is up to you, and a sentence or two is enough. You don't know what they did meanwhile, and you can ask.\n\n", who, who, shortly(t.tell(id, first)))
	}
	return told
}

// shortly is the start of something, up to the end of a word.
func shortly(text string) string {
	letters := []rune(strings.Join(strings.Fields(text), " "))
	if len(letters) <= maxQuoted {
		return string(letters)
	}
	cut := string(letters[:maxQuoted])
	return cut[:strings.LastIndex(cut, " ")] + " …"
}
