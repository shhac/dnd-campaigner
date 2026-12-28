package table

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// maxOutcome is how long what came of a roll can be, since it's shown on the dice.
const maxOutcome = 90

type checkArgs struct {
	Who    string   `json:"who"`
	Skill  string   `json:"skill"`
	DC     int      `json:"dc"`
	Why    string   `json:"why"`
	Works  string   `json:"works"`
	Fails  string   `json:"fails"`
	On     []string `json:"on"`
	SeenBy []string `json:"seen_by"`
	Untold bool     `json:"untold"`
	Bonus  int      `json:"bonus"`
	odds
}

// odds is whatever tells on a roll besides the bonus on somebody's sheet.
type odds struct {
	Mode      dice.Mode `json:"mode"`
	Extra     string    `json:"extra"`
	ExtraFrom string    `json:"extra_from"`
}

// quiet is whether whoever rolls mustn't be told how it went.
func (a checkArgs) quiet() bool { return a.Untold || campaign.Uncertain(a.Skill) }

// plain is whether whoever saw it tried can tell how it went. They may have
// believed a lie themselves.
func (a checkArgs) plain() bool {
	return !a.quiet() && !strings.EqualFold(strings.TrimSpace(a.Skill), "deception")
}

func (a checkArgs) sways() bool {
	_, ok := swaying[strings.ToLower(strings.TrimSpace(a.Skill))]
	return ok
}

// swayed is how somebody is told what an attempt to move them did. What a
// stealthy or a searching character did is never put to anybody like this,
// because they'd learn that there was something to notice.
type swayed struct{ worked, failed string }

var swaying = map[string]swayed{
	"persuasion":   {"%s has persuaded you.", "%s hasn't persuaded you."},
	"intimidation": {"%s has got to you, and you're cowed.", "%s hasn't cowed you."},
	"deception":    {"You believe what %s just told you.", "You don't believe what %s just told you."},
}

func (t *Table) checkTool(seenBy seat.Field) seat.Tool {
	return seat.NewTool("check", "Have a party member roll against a DC. The bonus comes from their sheet. This settles what they last tried, if they are waiting on you.",
		seat.Object(
			seat.Text("who", "The party member rolling, or somebody outside the party who is trying to take something."),
			seat.Text("skill", campaign.Checks()+"."),
			seat.Number("dc", "What they need. 10 to 12 routine, 13 to 14 hard, 15 or more very hard."),
			seat.Text("why", "What is at stake. Only you see this."),
			seat.Maybe(seat.Brief("works", maxOutcome, "What anybody there will see come of it if it works, in a few plain words, such as: Vane lets them through. Whichever of the two happens is shown with the dice, so leave out reasons they couldn't know.")),
			seat.Maybe(seat.Brief("fails", maxOutcome, "The same if it fails, such as: Vane sends for the captain. Say what they don't get.")),
			seat.Maybe(seat.List("on", "For persuasion, intimidation or deception: whoever it's tried on. They're told how it went, so that they answer to match.")),
			seat.Maybe(seat.OneOf("mode", "Leave out for a normal roll.", string(dice.Normal), string(dice.Advantage), string(dice.Disadvantage))),
			seat.Maybe(seat.Number("bonus", "Only for somebody outside the party: theirs, such as 2, or 5 for somebody who does this for a living.")),
			seat.Maybe(seat.Text("extra", "Dice that count towards it as well, such as 1d8 for a friend's inspiration, or -1d6 for something that hinders them.")),
			seat.Maybe(seat.Brief("extra_from", maxOutcome, "With extra: what it comes from, in a few words that anybody who sees the roll may know, such as: Vane's word in their ear.")),
			seat.Maybe(seat.Flag("untold", "true if seeing how it went would tell them something they couldn't know, such as that there was anything to find. Otherwise it's shown with the roll.")), seenBy),
		vetted(t, t.foretold, gmTool(t, t.check)))
}

func (t *Table) check(_ *turn, a checkArgs) (string, error) {
	if a.DC < 1 || a.DC > 30 {
		return "", seat.Refuse("A DC runs from 1 to 30.")
	}
	if err := a.foretells(); err != nil {
		return "", err
	}
	if id, ok := t.inCast(a.Who); ok {
		return t.grabs(id, a)
	}
	c, err := t.member(a.Who)
	if err != nil {
		return "", err
	}
	if w, ok := c.Sheet.Attack(a.Skill); ok {
		return "", seat.Refuse("%s is one of %s's attacks. Use attack, which rolls it and counts the harm it does.", w.Name, c.Name)
	}
	if strings.EqualFold(strings.TrimSpace(a.Skill), campaign.Improvised) {
		return "", seat.Refuse("That's an attack with whatever they've got hold of. Use attack, and say in with what it is.")
	}
	modifier, err := c.Bonus(a.Skill, t.state().Gained(c.ID))
	if err != nil {
		return "", seat.Refuse("%v", err)
	}
	on, crowd, err := t.triedOn(c.ID, a)
	if err != nil {
		return "", err
	}
	others, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	why := t.hampered(c.ID, a.Skill)
	rolled, helped, err := t.throw(c, a.Skill, modifier, a.odds, why)
	if err != nil {
		return "", err
	}
	ruling, err := t.settle(c.ID, a, rolled, helped, why, others)
	if err != nil || len(on) == 0 {
		return ruling + t.toAnswer(on, crowd), err
	}
	worked, outcome := a.cameTo(rolled)
	if _, err := t.write(game.Event{Kind: game.Swayed, Actor: c.ID, Who: on, Skill: a.Skill, Worked: worked, Untold: a.quiet(), Outcome: outcome, SeenBy: withGM(on)}); err != nil {
		return "", err
	}
	return ruling + t.toAnswer(on, crowd), nil
}

// cameTo is whether a roll was enough, and what comes of that.
func (a checkArgs) cameTo(rolled dice.Result) (worked bool, outcome string) {
	if rolled.Total >= a.DC {
		return true, a.Works
	}
	return false, a.Fails
}

// settle records a roll against a DC and what the GM is told of it, and answers
// whatever that person was waiting on.
func (t *Table) settle(id string, a checkArgs, rolled dice.Result, helped, why string, others []string) (string, error) {
	var tried game.Event
	if n := t.pending(id); n > 0 {
		tried = t.Log.Events()[n-1]
	}
	worked, outcome := a.cameTo(rolled)
	verdict := map[bool]string{true: "succeeds", false: "fails"}[worked]
	thrown := t.voiced(game.Event{Kind: game.Roll, Actor: id, Text: game.RollText(a.Skill, rolled), Roll: &rolled, Need: a.DC, Outcome: outcome, Helped: helped, SeenBy: withGM(t.canTell(id, a.plain(), others))})
	if a.quiet() {
		thrown.Need, thrown.Outcome, thrown.Untold = 0, "", true
	}
	if _, err := t.write(thrown); err != nil {
		return "", err
	}
	ruling := fmt.Sprintf("%s's %s check %s: %d against DC %d. At stake: %s", t.name(id), a.Skill, verdict, rolled.Total, a.DC, ended(a.Why))
	if outcome != "" {
		ruling += " What comes of it: " + ended(outcome)
	}
	ruling += because(helped, why)
	if _, err := t.rule(id, ruling); err != nil {
		return "", err
	}
	moved, err := t.snatched(tried, worked)
	return ruling + moved, err
}

// throw rolls a d20 for a check or an attack of somebody's, with whatever else
// counts towards it, and says what helped. They may be hampered by something.
func (t *Table) throw(c campaign.Character, what string, bonus int, o odds, hampered string) (rolled dice.Result, helped string, err error) {
	if o.Mode == "" {
		if err := t.edge(c, what); err != nil {
			return rolled, "", err
		}
	}
	more, helped, err := t.lent(o)
	if err != nil {
		return rolled, "", err
	}
	if hampered != "" {
		o.Mode = worse(o.Mode)
	}
	return t.Roll.D20(bonus+more, o.Mode), helped, nil
}

// worse is a roll made at a disadvantage, which an advantage cancels.
func worse(m dice.Mode) dice.Mode {
	if m == dice.Advantage {
		return dice.Normal
	}
	return dice.Disadvantage
}

// because is what else counted in a roll, for the GM.
func because(helped, why string) string {
	said := ""
	if helped != "" {
		said += " That's with " + helped + "."
	}
	if why != "" {
		said += " They had disadvantage for being " + why + "."
	}
	return said
}

// foretells refuses a roll that nobody would know the meaning of.
func (a checkArgs) foretells() error {
	for _, said := range []string{a.Works, a.Fails} {
		if strings.TrimSpace(said) == "" && !a.quiet() {
			return seat.Refuse("Say in works and in fails what they'd see come of it, so that the dice mean something. If seeing how it went would give something away, set untold.")
		}
		if utf8.RuneCountInString(said) > maxOutcome {
			return seat.Refuse("Keep works and fails to a few words each, because they're shown on the dice. Tell the rest with narrate.")
		}
	}
	return nil
}

// triedOn is who outside the party somebody is trying to move, and any of those
// named who have no player to be told. A shout or a trick can reach somebody in the
// next place as well.
func (t *Table) triedOn(id string, a checkArgs) (on, crowd []string, err error) {
	if !a.sways() {
		return nil, nil, nil
	}
	there := slices.DeleteFunc(t.state().Beside(id), func(other string) bool { return !game.Outside(other) })
	if len(a.On) == 0 && len(there) > 0 {
		return nil, nil, seat.Refuse("Say in on who this is tried on, so that they can be told how it went. Here with them: %s.", strings.Join(t.names(there), ", "))
	}
	for _, name := range a.On {
		who, ok := t.inCast(name)
		switch {
		case !ok:
			crowd = append(crowd, name)
		case !slices.Contains(there, who) && !t.shoutCarries(t.whereabouts(id), t.whereabouts(who)):
			return nil, nil, seat.Refuse("%s isn't there with them, or anywhere that a shout is heard.", t.name(who))
		case !slices.Contains(on, who):
			on = append(on, who)
		}
	}
	return on, crowd, nil
}

// toAnswer reminds the GM of whoever has still to show how they took it.
func (t *Table) toAnswer(on, crowd []string) string {
	said := ""
	if len(on) > 0 {
		said += "\n\n" + strings.Join(t.names(on), " and ") + " will be told how it went. Cue them, so that it shows."
	}
	if len(crowd) > 0 {
		said += "\n\nNobody plays " + strings.Join(crowd, " or ") + ", so narrate how they take it."
	}
	return said
}

// canTell is who in the party sees how a roll went. If it's plain to see, that's
// whoever saw it tried as well.
func (t *Table) canTell(id string, plain bool, others []string) []string {
	known := with(id, others)
	if !plain {
		return known
	}
	s := t.state()
	for _, tried := range s.Pending {
		if tried.Actor != id {
			continue
		}
		for _, other := range perceiving(s, s.Beside(id), id, "") {
			if !game.Outside(other) && tried.Witnessed(other) && !slices.Contains(known, other) {
				known = append(known, other)
			}
		}
		break
	}
	return known
}

// foretold is what a roll could tell the party, before it's thrown.
func (t *Table) foretold(a checkArgs) []passage {
	ids, err := t.people([]string{a.Who})
	if err != nil || a.quiet() {
		return nil
	}
	others, _ := t.party(a.SeenBy)
	to := withGM(t.canTell(ids[0], a.plain(), others))
	return []passage{{text: a.Works, to: to}, {text: a.Fails, to: to}, {text: a.ExtraFrom, to: to}}
}

// tellSwayed puts how a check went to somebody it was tried on, who would
// otherwise know only that it was tried, and answer as if they'd agreed.
func (t *Table) tellSwayed(to string, e game.Event) string {
	if to == game.GM {
		return "" // it's in the ruling
	}
	how := swaying[strings.ToLower(strings.TrimSpace(e.Skill))]
	verdict, show := how.failed, "Make that plain in what you say or do next. If they asked for something, say what they aren't getting. Repeating their terms sounds like agreeing to them."
	if e.Worked {
		verdict, show = how.worked, "Let it show in what you say or do next. How you come round, and how far beyond that you go, is up to you."
	}
	if e.Untold {
		show = "They can't tell yet, and it's up to you whether you let them."
	}
	told := "[This is settled] " + fmt.Sprintf(verdict, t.namesTo(to, []string{e.Actor})[0])
	if e.Outcome != "" {
		told += " What comes of it: " + ended(e.Outcome)
	}
	return told + " " + show
}

// cameOf is what came of a roll, for whoever saw it thrown.
func cameOf(e game.Event) string {
	if e.Outcome == "" {
		return ""
	}
	if e.Attack {
		return " [" + ended(e.Outcome) + "]"
	}
	if e.Made() {
		return " [It works: " + ended(e.Outcome) + "]"
	}
	return " [It fails: " + ended(e.Outcome) + "]"
}

// edge reminds the GM, once for each, of an advantage on somebody's sheet that
// this roll could have.
func (t *Table) edge(c campaign.Character, what string) error {
	var says []string
	for _, line := range c.Edges(what) {
		if key := c.ID + " " + line; !t.edged[key] {
			t.edged[key] = true
			says = append(says, "“"+line+"”")
		}
	}
	if len(says) == 0 {
		return nil
	}
	return seat.Refuse("%s's sheet has something to say about this: %s. If that holds here, send it again with advantage as the mode. If it doesn't, send it again just as it was.", c.Name, strings.Join(says, " "))
}

// lent rolls whatever else counts towards a roll, and says what it came to.
func (t *Table) lent(o odds) (int, string, error) {
	text := strings.TrimSpace(o.Extra)
	if text == "" {
		return 0, "", nil
	}
	from := strings.TrimSuffix(strings.TrimSpace(o.ExtraFrom), ".")
	if from == "" || tooLong(from, maxOutcome) {
		return 0, "", seat.Refuse("Say in extra_from what the extra dice come from, in a few words.")
	}
	plain, against := strings.CutPrefix(text, "-")
	n, _, err := t.amount(strings.TrimPrefix(plain, "+"))
	if err != nil {
		return 0, "", err
	}
	if against {
		n = -n
	}
	return n, fmt.Sprintf("%+d from %s", n, from), nil
}

// helped is what else counted towards a roll.
func helped(e game.Event) string {
	if e.Helped == "" {
		return ""
	}
	return " (with " + e.Helped + ")"
}
