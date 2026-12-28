package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// tell puts one event into words for someone who witnessed it.
func (t *Table) tell(to string, e game.Event) string {
	e = e.For(to)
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
		return fmt.Sprintf("%s%s: “%s”", t.speaker(to, who, e), looking(e), e.Text) + privately(to, e) + introduced(to, e) + givingAway(to, e)
	case game.Action:
		return t.deed(e, who) + looking(e) + hidden(to, e) + wondered(to, e) + givingAway(to, e) + costless(to, e)
	case game.Attempt:
		return t.deed(e, who) + costless(to, e) + triedWith(to, e) + looking(e) + hidden(to, e) + hoped(to, e) + " [This might fail. How it goes isn't settled yet.]" + t.reaching(to, e)
	case game.Roll:
		return fmt.Sprintf("[Roll] %s, %s", who, e.Text) + helped(e) + cameOf(e)
	case game.Wounded:
		return t.tellWounded(who, e)
	case game.Reacted:
		return t.tellReacted(to, who, e)
	case game.Passing:
		return t.tellPassing(to, e)
	case game.Swayed:
		return t.tellSwayed(to, e)
	case game.Introduced, game.Aimed:
		return t.tellFooting(to, e)
	case game.Promised:
		return t.tellPromise(to, e)
	case game.Described, game.Altered:
		return t.placed(to, e)
	case game.Ruling:
		return "[Your ruling] " + e.Text
	case game.Prompt:
		if to == game.GM {
			return fmt.Sprintf("[You asked %s] %s", strings.Join(t.names(e.Who), ", "), e.Text)
		}
		return "[The Game Master asks you] " + e.Text
	case game.Inner:
		if e.Roll == nil {
			return "[Known only to you] " + e.Text
		}
		return "[Private roll, known only to you] " + e.Text
	case game.Kept:
		return "[" + strings.TrimSpace(who+": a secret to keep") + "] " + e.Text + " " + ended(e.Secret.Why)
	case game.Learnt:
		return fmt.Sprintf("[%s found out “%s”]", strings.Join(t.names(e.Who), ", "), e.Reveals[0])
	case game.Aside:
		if to != game.GM || e.Actor == game.GM {
			return ""
		}
		asker := "somebody watching"
		if e.Actor != watching {
			asker = "whoever is looking through " + t.name(e.Actor)
		}
		return "[Outside the story, " + asker + " asks: " + e.Text + "]"
	case game.Nudge:
		return "[Which way you're leaning] " + e.Text + t.since(e)
	case game.Noted:
		if to != game.GM {
			return "" // they're shown it when they meet
		}
		return "[What " + who + " makes of " + strings.Join(t.names(e.Who), ", ") + ": " + e.Text + "]"
	case game.Counted:
		return t.tellCounted(to, e)
	case game.Journal, game.Note, game.Beat:
		if e.Kind == game.Journal && to != e.Actor {
			return "[" + who + " wants to remember: " + e.Text + "]"
		}
		return e.Text
	case game.Move:
		if !e.Walked() {
			if e.Here == "" || !e.Witnessed(to) { // whoever is watching sees the move, and not why
				return "[" + e.Text + "]"
			}
			return "[" + e.Text + "] " + e.Here
		}
		told := t.deed(e, who) + looking(e) + hidden(to, e)
		if to == game.GM || to == e.Actor {
			told += " [" + be(who) + " " + game.NowAt(e.Place) + ".]"
		}
		return told
	case game.Wish:
		return t.tellWish(to, who, e)
	case game.HeldOut:
		return t.tellHeldOut(to, who, e)
	case game.Ready:
		return tellReady(to, who, e)
	case game.Recognised:
		return t.tellRecognised(to, e)
	case game.Dress:
		return t.changed(to, e)
	case game.Hurt:
		return t.tellHurt(to, who, e)
	case game.Dying:
		return tellDying(who, *e.Saves)
	case game.Afflict:
		return t.tellCondition(to, who, e)
	case game.Tally:
		return "[" + who + ": " + changing(e.Counts) + "]" + t.sheetSays(to, e)
	case game.Time:
		if e.Text != "" {
			return "[" + e.Text + ". It's " + t.Campaign.Time.Say(e.Clock) + "]"
		}
	case game.Due:
		if e.Deadline.Over {
			return "[Dealt with: " + e.Deadline.What + "]"
		}
		return "[To remember: " + e.Deadline.What + ", by " + t.Campaign.Time.Say(e.Deadline.Due) + "]"
	case game.Hand:
		return t.tellHand(to, e)
	case game.Rest:
		return "[" + t.resting(to, e) + "]"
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

// triedWith is the skill something is tried with. Whoever is being lied to isn't
// told that it's a lie.
func triedWith(to string, e game.Event) string {
	skill := (game.Eyes{As: to}).TriedWith(e)
	if skill == "" {
		return ""
	}
	return " (" + skill + ")"
}

// hoped is what somebody wants to come of what they're trying, for them and the GM.
func hoped(to string, e game.Event) string {
	if e.Hope == "" || !(game.Eyes{As: to}).Means(e.Actor) {
		return ""
	}
	return " [What they hope for, which nobody there is told: " + e.Hope + "]"
}

// wondered is what somebody wants to find out by what they're doing, for the same two.
func wondered(to string, e game.Event) string {
	if e.Hope == "" || !(game.Eyes{As: to}).Means(e.Actor) {
		return ""
	}
	return " [What they want to find out, which nobody there is told: " + e.Hope + "]"
}

// since reminds somebody that they've gone elsewhere since they were nudged.
func (t *Table) since(e game.Event) string {
	if e.Place == "" || e.Place == t.whereabouts(e.Actor) {
		return ""
	}
	return " [You were at " + e.Place + " when this came to you.]"
}

// introduced says that someone now has a name for the speaker.
func introduced(to string, e game.Event) string {
	if e.Name == "" || to == e.Actor || e.Called(to) == e.Name {
		return ""
	}
	return fmt.Sprintf(" [To those who heard, they are %s from now on.]", e.Name)
}

// givingAway names the secrets in something, to the only two who may know that
// they are secrets.
func givingAway(to string, e game.Event) string {
	if len(e.Reveals) == 0 || (to != game.GM && to != e.Actor) {
		return ""
	}
	return " [This gives away: " + strings.Join(e.Reveals, ", ") + "]"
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
	if e.Loud {
		who += ", shouting"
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

// privately reminds the GM who didn't hear something, or the next thing asked of
// the others is about it.
func privately(to string, e game.Event) string {
	if to != game.GM || len(e.To) == 0 {
		return ""
	}
	return " [Nobody else heard this.]"
}

// be is somebody and the verb that goes with them.
func be(who string) string {
	if who == "You" {
		return "You are"
	}
	return who + " is"
}

// costless tells the GM of healing that did nothing, so that it isn't paid for.
func costless(to string, e game.Event) string {
	if to != game.GM || e.Spared == "" {
		return ""
	}
	return " [" + e.Spared + "]"
}
