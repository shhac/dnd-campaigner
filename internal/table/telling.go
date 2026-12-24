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

const (
	playerBriefing = "It's your turn. What do you do?"
	playerReminder = "Nobody heard that: only your tools reach the table. Use say, act or try, or pass."
	castBriefing   = "It's your moment. The people around you know you as %q, unless you've told them a name. What do you do?"
	castReminder   = "Nobody heard that: only your tools reach anyone. Use say or act, or pass."
	gmReminder     = "The table is waiting. Text outside your tools reaches nobody. Settle anything still open, then hand_over to someone."
	endingReminder = "The table is waiting. Text outside your tools reaches nobody. Play this part with narrate."
	lastWord       = "This is the last scene of the session and it has run its length. Narrate one closing image, then use end_beat."
	nobodyLeft     = "The last of the party has died, so this is where the story ends. Narrate one closing image, to everyone, and stop there."
	journalPrompt  = "The session is over. Write one journal entry, as your character would write it tonight, in the past tense: what mattered, what you think of the others now, and what you're keeping to yourself. It is private, and it is what you'll remember next time."
	notePrompt     = "The session is over. Write one note to yourself for next time: where things stand, threads left open, what the people you play intend, and anything you promised or set up."
)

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
		case line == "":
		case e.Kind == game.Journal || e.Kind == game.Note || e.Kind == game.Beat || (e.Kind == game.Enter && id != game.GM):
			records = append(records, line)
		default:
			story = append(story, line)
		}
	}
	if len(records) > 0 {
		parts = append(parts, "<your-own-record>\n"+strings.Join(records, "\n\n")+"\n</your-own-record>")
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

// met is every party member someone has shared a place with, except themselves.
func met(events []game.Event, id string) []string {
	var known []string
	s := game.Begin()
	for _, e := range events {
		s.Apply(e)
		if e.Kind != game.Arrival && e.Kind != game.Move && e.Kind != game.Enter {
			continue
		}
		for _, other := range s.Beside(id) {
			if _, member := s.Places[other]; member && other != id && !slices.Contains(known, other) {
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

// tell puts one event into words for someone who witnessed it.
func (t *Table) tell(to string, e game.Event) string {
	who := t.name(e.Actor)
	if e.Voice != "" {
		who = e.Called(to)
	}
	if e.Actor == to && to != game.GM {
		who = "You"
	}
	switch e.Kind {
	case game.Narration:
		return e.Text
	case game.Speech:
		return fmt.Sprintf("%s%s: “%s”", t.speaker(to, who, e), looking(e), e.Text) + introduced(to, e)
	case game.Action:
		return t.deed(e, who) + looking(e) + hidden(to, e)
	case game.Attempt:
		return fmt.Sprintf("%s (%s)", t.deed(e, who), e.Skill) + looking(e) + hidden(to, e) + " [This might fail. How it goes isn't settled yet.]"
	case game.Roll:
		return fmt.Sprintf("[Roll] %s, %s", who, e.Text)
	case game.Ruling:
		return "[Your ruling] " + e.Text
	case game.Prompt:
		if to == game.GM {
			return fmt.Sprintf("[You asked %s] %s", strings.Join(t.names(e.Who), ", "), e.Text)
		}
		return "[The Game Master asks you] " + e.Text
	case game.Inner:
		return "[Private roll, known only to you] " + e.Text
	case game.Nudge:
		return "[Which way you're leaning] " + e.Text
	case game.Journal, game.Note, game.Beat:
		return e.Text
	case game.Move:
		return "[" + e.Text + "]"
	case game.Dress:
		return t.changed(to, e)
	case game.Hurt:
		return t.tellHurt(to, who, e)
	case game.Dying:
		return tellDying(who, *e.Saves)
	case game.Afflict:
		return t.tellCondition(to, who, e)
	case game.Enter:
		return entrance(to, e)
	case game.Prologue:
		if e.Closed {
			return "[" + e.Text + "]"
		}
	case game.Exit:
		if to == game.GM {
			return "[" + who + " is out of play]"
		}
	}
	return "" // sessions and arrivals are shown by what they change
}

// introduced says that someone now has a name for the speaker.
func introduced(to string, e game.Event) string {
	if e.Name == "" || to == e.Actor || e.Called(to) == e.Name {
		return ""
	}
	return fmt.Sprintf(" [To those who heard, they are %s from now on.]", e.Name)
}

// looking is what someone's face showed as they did it.
func looking(e game.Event) string {
	if e.Mood == "" {
		return ""
	}
	return " (" + e.Mood + ")"
}

func entrance(to string, e game.Event) string {
	if to != game.GM {
		return e.Text
	}
	return strings.TrimSpace(fmt.Sprintf("[%s is in play, known as %q, at %s] %s", e.Name, e.Voice, e.Place, e.Text))
}

// deed is something done, saying who did it if the words don't.
func (t *Table) deed(e game.Event, who string) string {
	if c, ok := t.Campaign.Character(e.Actor); ok && c.Mentioned(e.Text) {
		return e.Text
	}
	if e.Voice != "" && campaign.Named(e.Text, who) {
		return e.Text
	}
	return who + ": " + e.Text
}

func (t *Table) speaker(to, who string, e game.Event) string {
	if e.Sung {
		who += ", singing"
	}
	if e.Toward != "" {
		return who + ", to " + e.Toward
	}
	if len(e.To) == 0 {
		return who
	}
	if to == game.GM || to == e.Actor {
		return fmt.Sprintf("%s, quietly, to %s", who, strings.Join(e.To, " and "))
	}
	return who + ", quietly, to " + strings.Join(append([]string{"you"}, t.namesTo(to, others(e, to))...), " and ")
}

// others is every character besides the speaker and the listener who heard.
func others(e game.Event, listener string) []string {
	return slices.DeleteFunc(e.Others(), func(id string) bool { return id == listener })
}

func hidden(to string, e game.Event) string {
	if len(e.Others()) > 0 || (to != game.GM && to != e.Actor) {
		return ""
	}
	return " [Nobody else sees this.]"
}

// gmBriefing is what the GM needs to run the next moment.
func (t *Table) gmBriefing(last bool) string {
	s := t.state()
	lines := append([]string{"[The table]", fmt.Sprintf("Scene %d of %d this session.", s.Beats+1, t.Settings.Beats)}, t.standing(s)...)
	switch {
	case last:
		lines = append(lines, "This scene has run long. Bring it to a close this turn with end_beat.")
	case s.Beats+1 >= t.Settings.Beats:
		lines = append(lines, "This is the last scene of the session. Build it to a resting place, or a question worth coming back for.")
	}
	return strings.Join(lines, "\n")
}

// standing is who is where, and what is waiting on the GM.
func (t *Table) standing(s game.State) []string {
	var lines []string
	if sat := t.sitting(s.Present()); len(sat) > 0 {
		lines = append(lines, "Played by a person, who is waiting while others talk: "+strings.Join(t.names(sat), ", ")+".")
	}
	for _, place := range places(s) {
		lines = append(lines, fmt.Sprintf("At %q: %s.%s", place, strings.Join(t.names(s.At(place)), ", "), t.scenery(s, place)))
	}
	for _, id := range s.Outsiders() {
		role := s.Cast[id]
		lines = append(lines, fmt.Sprintf("In play: %s, known as %s, at %q.", role.Name, t.knownAs(id), role.Place))
		if t.overheard(id, role) {
			lines = append(lines, fmt.Sprintf("The party has heard the name %s. If they'd know by now that it's %q, use enter again with the name in as.", role.Name, role.Called))
		}
	}
	lines = append(lines, t.ailments(s)...)
	if odd := t.oddlyDressed(s.Present()); odd != "" {
		lines = append(lines, odd)
	}
	if len(t.unanswered) > 0 {
		lines = append(lines, "A conversation has gone back and forth, and is waiting on: "+strings.Join(t.names(t.unanswered), ", ")+". Hand over to them to let it go on, or move the story along.")
	}
	if len(t.owed) > 0 {
		lines = append(lines, "Still to have a turn, after whoever you hand over to: "+strings.Join(t.names(t.owed), ", ")+".")
	}
	var quiet []string
	for _, id := range t.able(s.Present()) {
		if t.quiet[id] > 1 {
			quiet = append(quiet, t.name(id))
		}
	}
	if len(quiet) > 0 {
		lines = append(lines, "Quiet for a while: "+strings.Join(quiet, ", ")+".")
	}
	for _, a := range s.Pending {
		lines = append(lines, fmt.Sprintf("Waiting for you to settle: %s, %s", t.name(a.Actor), a.Trying()))
	}
	return lines
}

// occupied is everywhere that anyone is, the party's places first.
func occupied(s game.State) []string {
	all := places(s)
	for _, id := range s.Outsiders() {
		if place := s.Cast[id].Place; !slices.Contains(all, place) {
			all = append(all, place)
		}
	}
	return all
}

func places(s game.State) []string {
	var all []string
	for _, id := range s.Present() {
		if !slices.Contains(all, s.Places[id]) {
			all = append(all, s.Places[id])
		}
	}
	return all
}

// be is somebody and the verb that goes with them.
func be(who string) string {
	if who == "You" {
		return "You are"
	}
	return who + " is"
}
