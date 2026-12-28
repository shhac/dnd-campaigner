package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has somebody who looks for something hear what they find. What nobody else
// notices is easily missed by the GM too, and they'd be left not knowing whether there
// was nothing there or nobody had looked.

const maxSought = 160

// seeks is words for finding something out, for whoever doesn't say that that's what
// they're doing.
var seeks = regexp.MustCompile(`(?i)\b(?:search(?:es|ing)?|(?:look|check|listen|feel|scan|hunt)(?:s|ing)? (?:[\w’'-]+ ){0,4}?for|(?:see|find)(?:s|ing)? (?:out )?(?:if|whether|what|who|where))\b`)

func soughtField() seat.Field {
	return seat.Maybe(seat.Brief("to_find_out", maxSought, "Only when you do this to find something out, such as by going through a drawer or having somebody followed: what you want to know. Only the Game Master is told, and lets you know what you find, even if it's nothing. If it's hard, or could go wrong, use try instead."))
}

// seeking is whether somebody did something to find something out. Of those who don't
// say so it goes by their words, but only where nobody else noticed.
func seeking(e game.Event) bool {
	return e.Kind == game.Action && (e.Hope != "" || (len(e.Others()) == 0 && seeks.MatchString(e.Text)))
}

// sought is whatever the party have looked for in this scene without having been told
// anything since, even if they'll only have it when play gets to them. What nobody else
// noticed has to be answered to them alone.
func (t *Table) sought() []game.Event {
	var all []game.Event
	for _, e := range slices.Concat(t.Log.Events(), t.heldBack()) {
		switch {
		case e.Kind == game.Beat, e.Kind == game.Session:
			all = nil
		case seeking(e) && t.Campaign.InParty(e.Actor):
			all = append(all, e)
		case e.Kind == game.Narration:
			all = slices.DeleteFunc(all, func(was game.Event) bool {
				return e.Witnessed(was.Actor) && !slices.ContainsFunc(e.SeenBy, func(id string) bool { return !was.Witnessed(id) })
			})
		}
	}
	present := t.able(t.state().Present())
	return slices.DeleteFunc(all, func(e game.Event) bool { return !slices.Contains(present, e.Actor) })
}

func (t *Table) soughtLines() []string {
	var lines []string
	for _, e := range t.sought() {
		line := fmt.Sprintf("%s is waiting to hear what they find: “%s”", t.name(e.Actor), e.Text)
		if e.Hope != "" {
			line += " They want to know: " + ended(e.Hope)
		}
		if len(e.Others()) == 0 {
			line += " Nobody else noticed, so narrate it only to them."
		}
		lines = append(lines, line+" If there's nothing to find, tell them that. If it might fail, use check.")
	}
	return lines
}

// unfound stops the GM once from passing on without telling them.
func (t *Table) unfound(now *turn) error {
	lines := t.soughtLines()
	if len(lines) == 0 || !now.once("what somebody finds") {
		return nil
	}
	return seat.Refuse("%s\nThen hand over again. If they know already, or can't yet, hand over again just as you did.", strings.Join(lines, "\n"))
}
