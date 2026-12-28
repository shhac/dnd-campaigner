package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// maxHistory is how much of the story a new or compacted conversation is given
// word for word. Older events are left out, oldest first.
const maxHistory = 120_000

// playerContext is what one player's conversation starts from: the files their
// character may read, who they have met, and what they witnessed.
func (t *Table) playerContext(id string, upTo int) string {
	return t.contextWith(id, t.Campaign.ForPlayer(id, t.state().Past), upTo)
}

func (t *Table) contextWith(id string, docs []campaign.Doc, upTo int) string {
	events := t.Log.Events()[:upTo]
	for _, other := range met(events, id) {
		docs = append(docs, t.Campaign.Appearance(other))
	}
	return t.context(id, docs, events)
}

// asThingsStand is what's told in full only once in a conversation, so that
// somebody who is told that it's as it was has it, however the conversation began.
func (t *Table) asThingsStand(id string) string {
	s := t.state()
	var parts []string
	if place, there := s.Where(id); there {
		if like := t.likeness(id, s); like != "" {
			parts = append(parts, "You're "+standingAt(place)+"."+like+t.differences(id, s))
		}
	}
	if aim := s.Aims[id].What; aim != "" {
		parts = append(parts, inFront(aim))
	}
	if tells := s.Cast[id].Tells; tells != "" {
		parts = append(parts, "What you came here to tell them, once and no more: "+strings.TrimSpace(freelyTold(tells)))
	}
	if secrets, _ := t.keeping(id); secrets != "" {
		parts = append(parts, strings.TrimSpace(secrets))
	}
	if promises := t.owes(id); promises != "" {
		parts = append(parts, strings.TrimSpace(promises))
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n\n<as-things-stand>\n" + strings.Join(parts, "\n\n") + "\n</as-things-stand>"
}

func (t *Table) gmContext(upTo int) string {
	events := t.Log.Events()[:upTo]
	docs := t.Campaign.ForGM(game.Replay(events).Present(), t.Settings.Act, t.state().Past)
	index := campaign.Doc{Path: "Files you can open with read", Text: "- " + strings.Join(t.Campaign.GMFiles(t.Settings.Act), "\n- ")}
	return t.context(game.GM, append(docs, index), events)
}

func (t *Table) context(id string, docs []campaign.Doc, events []game.Event) string {
	var parts []string
	for _, d := range docs {
		parts = append(parts, t.document(id, d))
	}
	var records, story []string
	for _, e := range game.Witnessed(events, id) {
		line := t.tell(id, e)
		switch {
		case line == "", e.Kind == game.Counted: // it's with what they have on people
		case (e.Kind == game.Journal && e.Actor == id) || e.Kind == game.Note || e.Kind == game.Beat || (e.Kind == game.Enter && id != game.GM):
			records = append(records, line)
		default:
			story = append(story, line)
		}
	}
	if len(records) > 0 {
		parts = append(parts, "<your-own-record>\n"+strings.Join(records, "\n\n")+"\n</your-own-record>")
	}
	if people := t.acquainted(id, events); people != "" && id != game.GM {
		parts = append(parts, "<what-you-have-on-people>\n"+people+"\n</what-you-have-on-people>")
	}
	if len(story) > 0 {
		parts = append(parts, "<the-story-so-far>\n"+recent(story)+"\n</the-story-so-far>")
	}
	return strings.Join(parts, "\n\n")
}

// document labels a file by what it is. The GM needs paths, because files refer
// to each other by them; a player's are only a description.
func (t *Table) document(id string, d campaign.Doc) string {
	label := d.Path
	if id != game.GM {
		label = playerLabel(d.Path)
	}
	return fmt.Sprintf("<document name=%q>\n%s\n</document>", label, d.Text)
}

func playerLabel(path string) string {
	switch {
	case strings.HasSuffix(path, "/sheet.md"):
		return "your character sheet"
	case strings.HasSuffix(path, "/prologue.md"):
		return "who you are tonight"
	case strings.HasSuffix(path, "/before.md"):
		return "what happened to you before your story opens"
	case path == "party/opening.md":
		return "how your story opens"
	case strings.HasPrefix(path, "cast/"):
		return "who you are"
	case strings.HasSuffix(path, "/appearance.md"):
		return "someone you have met"
	}
	return "what everyone knows"
}

func recent(story []string) string {
	size, from := 0, len(story)
	for from > 0 && size+len(story[from-1]) <= maxHistory {
		from--
		size += len(story[from])
	}
	text := strings.Join(story[from:], "\n\n")
	if from == 0 {
		return text
	}
	return "(Earlier events are left out. Your own record is what you have of them.)\n\n" + text
}

// met is every party member someone has knowingly shared a place with, except
// themselves.
func met(events []game.Event, id string) []string {
	var known []string
	s := game.Begin()
	for _, e := range events {
		s.Apply(e)
		switch e.Kind {
		case game.Arrival, game.Move, game.Enter, game.Dress, game.Recognised, game.Speech:
		default:
			continue
		}
		for _, other := range s.Beside(id) {
			if _, member := s.Places[other]; member && other != id && s.Beheld(id, other) == other && !slices.Contains(known, other) {
				known = append(known, other)
			}
		}
	}
	return known
}

// news is what someone has witnessed since they last heard.
func (t *Table) news(id string, since int) string {
	events := t.Log.Events()
	var parts []string
	for _, e := range game.Witnessed(events[since:], id) {
		if line := t.tell(id, e); line != "" {
			parts = append(parts, line)
		}
	}
	if id == game.GM {
		return strings.Join(parts, "\n\n")
	}
	before := met(events[:since], id)
	for _, other := range met(events, id) {
		if !slices.Contains(before, other) {
			parts = append(parts, t.document(id, t.Campaign.Appearance(other)))
		}
	}
	return strings.Join(parts, "\n\n")
}

func (t *Table) castContext(id string, upTo int) string {
	inner, _ := game.InCast(id)
	return t.contextWith(id, t.Campaign.ForPerson(inner, t.state().Past), upTo)
}
