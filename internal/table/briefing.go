package table

import (
	"fmt"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	// fewLeft is how many rounds a scene has left when the GM starts being told.
	fewLeft = 3

	playerBriefing = "It's your turn. What do you do?"
	playerReminder = "Nobody heard that: only your tools reach the table. Use say, act or try, or pass."
	castBriefing   = "It's your moment. %s What do you do?"
	castReminder   = "Nobody heard that: only your tools reach anyone. Use say or act, or pass."
	gmReminder     = "The table is waiting. Text outside your tools reaches nobody. Settle anything still open, then hand_over to someone."
	endingReminder = "The table is waiting. Text outside your tools reaches nobody. Play this part with narrate."
	lastWord       = "This is the last scene of the session and it has run its length. Settle anything still open, narrate one closing image, then use end_beat."
	lastWords      = lastWord + " If somebody of the party has to answer something first, hand over to them instead: there's time for one more turn each."
	nobodyLeft     = "The last of the party has died, so this is where the story ends. Narrate one closing image, to everyone, and stop there."
	journalPrompt  = "The session is over. Write one journal entry, as your character would write it tonight, in the past tense: what mattered, what you think of the others now, and what you're keeping to yourself. It is private, and it is what you'll remember next time."
	notePrompt     = "The session is over. Write one note to yourself for next time: where things stand, threads left open, what the people you play intend, and anything you promised or set up."
)

// gmBriefing is what the GM needs to run the next moment.
func (t *Table) gmBriefing(last bool) string {
	s := t.state()
	lines := append([]string{"[The table]", fmt.Sprintf("Scene %d of %d this session.", s.Beats+1, t.Settings.Beats)}, t.standing(s)...)
	if late := t.lagged(); len(late) > 0 {
		lines = append(append(lines, "What everyone goes by has fallen behind what happened. Put right whatever still matters:"), late...)
	}
	left := maxRounds - t.rounds
	switch {
	case last && t.lastScene():
		lines = append(lines, "This is the last scene of the session, and it has run its length. If somebody still has to have their turn, or to answer something, hand over to them, and start nothing new. They each get one last turn, and you have the last word after it. If nobody does, bring it to a close now with end_beat.")
	case last:
		lines = append(lines, "This scene has run long. Bring it to a close this turn with end_beat: give them a reason to go on to whatever comes next, and say what it is.")
	case t.lastScene():
		lines = append(lines, "This is the last scene of the session. Build it to a resting place, or to something that whoever is watching will want to come back for. If it's a question to one of the party, leave time for their answer. Settle anybody who's elsewhere before you get there, so that nothing is told after the moment it stops on.")
	}
	if !last && left <= 0 {
		return strings.Join(append(lines, t.windingUp()), "\n")
	}
	if t.rounds == 0 {
		lines = append(lines, fmt.Sprintf("There's room for about %d turns of yours in this scene.", maxRounds))
	}
	if !last && left <= fewLeft {
		lines = append(lines, fmt.Sprintf("There's room for about %s in this scene. Anybody of the party who still has something to do or answer in it should have their turn before then.", turnsLeft(left)))
	}
	return strings.Join(lines, "\n")
}

// nearlyOver is whether a scene is in its last turns.
func (t *Table) nearlyOver() bool { return maxRounds-t.rounds <= fewLeft }

func turnsLeft(n int) string {
	if n <= 1 {
		return "one more turn of yours"
	}
	return fmt.Sprintf("%d more turns of yours", n)
}

// standing is who is where, and what is waiting on the GM.
func (t *Table) standing(s game.State) []string {
	var lines []string
	if sat := t.sitting(s.Present()); len(sat) > 0 {
		lines = append(lines, "Played by a person, who is waiting while others talk: "+strings.Join(t.names(sat), ", ")+".")
	}
	for _, place := range places(s) {
		lines = append(lines, fmt.Sprintf("At %q: %s.%s", place, strings.Join(t.names(s.At(place)), ", "), t.sight(s, place)+t.scenery(s, place)))
	}
	for _, id := range s.Outsiders() {
		role := s.Cast[id]
		lines = append(lines, fmt.Sprintf("In play: %s, known as %s, at %q.", role.Name, t.knownAs(id), role.Place))
		if t.overheard(id, role) {
			lines = append(lines, fmt.Sprintf("The party has heard the name %s. If they'd know by now that it's %q, use enter again with the name in as.", role.Name, role.Called))
		}
	}
	if far := t.scattered(s); far != "" {
		lines = append(lines, far)
	}
	if away := t.leftWaiting(t.seated); len(away) > 0 && !(t.stays() && t.lingers(t.seated)) {
		lines = append(lines, fmt.Sprintf("Nothing has reached %s for a good while. Narrate what they see or hear where they are, and give them a turn.", strings.Join(t.names(away), " or ")))
	}
	lines = append(lines, t.takingUp()...)
	lines = append(lines, t.yetToCome()...)
	lines = append(lines, t.aims(s)...)
	lines = append(lines, t.promises(s)...)
	lines = append(lines, t.unsettled(s)...)
	lines = append(lines, t.hour(s)...)
	lines = append(lines, t.weather(s)...)
	lines = append(lines, t.ailments(s)...)
	lines = append(lines, t.foes(s)...)
	lines = append(lines, t.shortages(s)...)
	lines = append(lines, t.holdings(s)...)
	lines = append(lines, t.secrecy(s)...)
	lines = append(lines, t.worthDrawing(s)...)
	if odd := t.oddlyDressed(s.Present()); odd != "" {
		lines = append(lines, odd)
	}
	lines = append(lines, t.guised(s)...)
	lines = append(lines, t.unsaidLines()...)
	lines = append(lines, t.seeming()...)
	if worn := t.wornOut(game.GM); len(worn) > 0 {
		lines = append(lines, "You've used these so often lately that they've stopped meaning anything, so find other words: “"+strings.Join(worn, "”; “")+"”.")
	}
	lines = append(lines, t.outstanding()...)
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
		lines = append(lines, fmt.Sprintf("Waiting for you to settle: %s, %s", t.name(a.Actor), a.Trying()+t.reaching(game.GM, a)))
	}
	lines = append(lines, t.soughtLines()...)
	lines = append(lines, t.wantedLines(s)...)
	return lines
}

// outstanding is what the last round left undone when it stopped.
func (t *Table) outstanding() []string {
	var lines []string
	if len(t.unanswered) > 0 {
		lines = append(lines, "A conversation has gone back and forth, and is waiting on: "+strings.Join(t.names(t.unanswered), ", ")+". Hand over to them to let it go on, or move the story along.")
	}
	if len(t.owed) == 0 {
		return lines
	}
	lines = append(lines, "Still to have a turn, after whoever you hand over to: "+strings.Join(t.names(t.owed), ", ")+".")
	for _, id := range t.owed {
		if q, asked := t.questions[id]; asked {
			lines = append(lines, fmt.Sprintf("%s will hear what you asked when that turn comes: “%s” If it won't fit any more, hand over to them with something else.", t.name(id), q.Prompt))
		}
	}
	return lines
}

// addressing is what those around somebody outside the party call them, and whom they've
// told their name.
func (t *Table) addressing(id string) string {
	called, told := game.Names(t.Log.Events(), id)
	behind := t.state().Behind
	var others, knowing []string
	for _, other := range t.company(id) {
		if told[behind(other)] == "" {
			others = append(others, other)
			continue
		}
		knowing = append(knowing, fmt.Sprintf("%s knows you as %s.", capital(t.calling(id)(other)), told[behind(other)]))
	}
	if len(others) > 0 || len(knowing) == 0 {
		knowing = append([]string{fmt.Sprintf("People who haven't been told your name know you as %q.", called)}, knowing...)
	}
	return strings.Join(knowing, " ")
}

func (t *Table) asks(id string) (ask, reminder string) {
	if game.Outside(id) {
		return t.reminders(id) + fmt.Sprintf(castBriefing, t.addressing(id)) + t.pondering(id), castReminder
	}
	return t.reminders(id) + t.winding(id) + playerBriefing + t.pondering(id), playerReminder
}

// winding tells one of the party that a scene is nearly over, so that nothing they
// meant to do in it is lost. They're told once, because a scene stays open while
// anything in it is unfinished, and that's no time to hurry them.
func (t *Table) winding(id string) string {
	if t.rounds < maxRounds-1 || t.hurried[id] || t.state().Past == game.Telling {
		return ""
	}
	t.hurried[id] = true
	if t.lastScene() {
		return "This is the last scene of the session, and it may be over soon. If there's something you still want to say, ask or do, now is the time.\n\n"
	}
	return "This scene may be over soon. If there's something you still want to say, ask or do here, now is the time.\n\n"
}

// reminders are what somebody is told as their turn starts, whatever has happened.
func (t *Table) reminders(id string) string {
	return t.surroundings(id) + t.onTheWay(id) + t.isReady(id) + t.recollect(id) + t.bearings(id) + t.vows(id) + t.lessons(id) + t.time(id) + t.clothes(id) + t.health(id) + t.used(id) + t.possessions(id) + t.exposed(id) + t.secretive(id) + t.habits(id)
}
