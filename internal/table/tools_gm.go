package table

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const handedOver = seat.Refusal("You've handed over. End your turn here and let them play.")

type (
	narrateArgs struct {
		Text string   `json:"text"`
		To   []string `json:"to"`
	}
	speakArgs struct {
		As   string   `json:"as"`
		Text string   `json:"text"`
		To   []string `json:"to"`
	}
	checkArgs struct {
		Who    string    `json:"who"`
		Skill  string    `json:"skill"`
		DC     int       `json:"dc"`
		Why    string    `json:"why"`
		Mode   dice.Mode `json:"mode"`
		SeenBy []string  `json:"seen_by"`
	}
	noRollArgs struct {
		Who string `json:"who"`
		Why string `json:"why"`
	}
	rollArgs struct {
		Dice   string   `json:"dice"`
		For    string   `json:"for"`
		SeenBy []string `json:"seen_by"`
	}
	moveArgs struct {
		Who   []string `json:"who"`
		Place string   `json:"place"`
	}
	arriveArgs struct {
		Who   string `json:"who"`
		Place string `json:"place"`
	}
	readArgs struct {
		File string `json:"file"`
	}
	handOverArgs struct {
		Turns []handOverTurn `json:"turns"`
	}
	handOverTurn struct {
		Who      string `json:"who"`
		Prompt   string `json:"prompt"`
		Decision *bool  `json:"decision"`
	}
)

func (t *Table) gmTools() []seat.Tool {
	to := seat.List("to", "Who perceives this: the names of party members, or \"everyone\". If it's said quietly, or only some are close enough or sharp enough to catch it, name them.")
	seenBy := seat.Maybe(seat.List("seen_by", "Other party members who would see the roll. The one rolling always does."))
	return []seat.Tool{
		seat.NewTool("narrate", "Describe what the party perceives.",
			seat.Object(seat.Text("text", "Prose for the players. No DCs, no numbers, nothing they couldn't perceive."), to),
			gmTool(t, func(_ *turn, a narrateArgs) (string, error) {
				return t.gmSays(game.Event{Kind: game.Narration, Text: a.Text}, a.To)
			})),
		seat.NewTool("speak_as", "Speak aloud as someone who isn't in the party.",
			seat.Object(
				seat.Text("as", "What the listeners would call the speaker. Use a description until they've learnt the name."),
				seat.Text("text", "Only the words spoken, without quotation marks."), to),
			gmTool(t, t.speakAs)),
		seat.NewTool("check", "Have a party member roll against a DC. The bonus comes from their sheet. This settles what they last tried, if they are waiting on you.",
			seat.Object(
				seat.Text("who", "The party member rolling."),
				seat.Text("skill", campaign.Checks()+"."),
				seat.Number("dc", "What they need. 10 to 12 routine, 13 to 14 hard, 15 or more very hard."),
				seat.Text("why", "What is at stake. Only you see this."),
				seat.Maybe(seat.OneOf("mode", "Leave out for a normal roll.", string(dice.Normal), string(dice.Advantage), string(dice.Disadvantage))), seenBy),
			gmTool(t, t.check)),
		seat.NewTool("no_roll", "Settle what a party member last tried without dice, because it plainly works or plainly can't.",
			seat.Object(seat.Text("who", "The party member waiting on you."), seat.Text("why", "How it goes and why. Only you see this, so narrate it too.")),
			gmTool(t, t.noRoll)),
		seat.NewTool("roll", "Roll other dice, such as damage or an enemy's attack.",
			seat.Object(seat.Text("dice", "Such as 2d6+3."), seat.Text("for", "What it is for."), seenBy),
			gmTool(t, t.rollFor)),
		seat.NewTool("move", "Put party members in a different place from the others, or bring them back. They hear and see only what happens where they are. Only those who move are told, so narrate what anyone left behind sees.",
			seat.Object(seat.List("who", "The party members who move."), seat.Text("place", "A short name for where they are now. Use the same name to bring people together.")),
			gmTool(t, t.move)),
		seat.NewTool("arrive", "Bring someone into the party who hasn't been in the game yet. You'll be given their sheet.",
			seat.Object(seat.Text("who", "Their name."), seat.Text("place", "Where they are.")),
			gmTool(t, t.arrive)),
		seat.NewTool("read", "Open one of the campaign's files.",
			seat.Object(seat.Text("file", "A path from the list you were given.")),
			during(t, game.GM, wondering, func(_ *turn, a readArgs) (string, error) {
				d, err := t.Campaign.ReadForGM(a.File, t.Settings.Act)
				if err != nil {
					return "", seat.Refuse("%v", err)
				}
				return d.Text, nil
			})),
		seat.NewTool("note", "Write a private note to yourself. You'll have it in later sessions.",
			seat.Object(seat.Text("text", "What to remember.")),
			during(t, game.GM, recording, func(_ *turn, a textArgs) (string, error) {
				if err := needs(a.Text); err != nil {
					return "", err
				}
				return t.record(game.Event{Kind: game.Note, Actor: game.GM, Text: a.Text, SeenBy: []string{game.GM}}, "Noted.")
			})),
		seat.NewTool("end_beat", "Close this scene. Narrate how it ends first. If the session goes on, set the next scene and hand over.",
			seat.Object(seat.Text("summary", "What changed, in a sentence or two. Only you see this.")),
			gmTool(t, t.endBeat)),
		seat.NewTool("hand_over", "Give party members the next turn, in order, and end yours. Choose whoever has most at stake, and don't leave anyone out for long.",
			seat.Object(seat.Each("turns", "One entry for each character who should go next.",
				seat.Text("who", "The party member."),
				seat.Text("prompt", "What is in front of them, in a sentence. Only they see this."),
				seat.Flag("decision", "true if they are being asked to agree to, commit to or go along with something."))),
			gmTool(t, t.handOver)),
	}
}

// gmTool is one that moves the game on, which stops once the GM has handed over
// or the last scene is closed.
func gmTool[T any](t *Table, do func(*turn, T) (string, error)) func(context.Context, T) (string, error) {
	return during(t, game.GM, playing, func(now *turn, a T) (string, error) {
		if len(now.handed) > 0 {
			return "", handedOver
		}
		if t.finished() {
			return "", seat.Refuse("That was the last scene. End your turn here.")
		}
		return do(now, a)
	})
}

// party turns names into characters who are in the game. The GM knows everyone,
// so unlike a player it can be told who it got wrong.
func (t *Table) party(names []string) ([]string, error) {
	present := t.state().Present()
	var ids []string
	for _, name := range names {
		c, ok := t.Campaign.Resolve(name)
		if !ok || !slices.Contains(present, c.ID) {
			return nil, seat.Refuse("%s isn't one party member in the game. Use a full name from: %s", name, strings.Join(t.fullNames(present), ", "))
		}
		if !slices.Contains(ids, c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids, nil
}

func (t *Table) fullNames(ids []string) []string {
	var all []string
	for _, id := range ids {
		c, _ := t.Campaign.Character(id)
		all = append(all, c.FullName)
	}
	return all
}

func (t *Table) member(name string) (campaign.Character, error) {
	ids, err := t.party([]string{name})
	if err != nil {
		return campaign.Character{}, err
	}
	c, _ := t.Campaign.Character(ids[0])
	return c, nil
}

// everyone is how the GM says that the whole party perceives something. It has
// to be said: given a default, a GM describes a murmur and lets the room hear.
const everyone = "everyone"

// audience is who perceives something. "Everyone" isn't an answer while the
// party is split, so that nothing carries to another room.
func (t *Table) audience(to []string) ([]string, error) {
	if len(to) == 0 {
		return nil, seat.Refuse("Say who perceives this in to.")
	}
	if !slices.ContainsFunc(to, func(name string) bool { return strings.EqualFold(name, everyone) }) {
		ids, err := t.party(to)
		return withGM(ids), err
	}
	s := t.state()
	if !s.Together() {
		return nil, seat.Refuse("The party is split up, so name who perceives this.")
	}
	return withGM(s.Present()), nil
}

func (t *Table) gmSays(e game.Event, to []string) (string, error) {
	if err := needs(e.Text); err != nil {
		return "", err
	}
	seenBy, err := t.audience(to)
	if err != nil {
		return "", err
	}
	e.Actor, e.SeenBy = game.GM, seenBy
	return t.record(e, "Told to "+strings.Join(t.names(seenBy[1:]), ", ")+".")
}

func (t *Table) speakAs(_ *turn, a speakArgs) (string, error) {
	if c, ok := t.Campaign.Resolve(a.As); ok {
		return "", seat.Refuse("%s is in the party, so only their player speaks for them.", c.Name)
	}
	return t.gmSays(game.Event{Kind: game.Speech, Voice: a.As, Text: a.Text}, a.To)
}

func (t *Table) check(_ *turn, a checkArgs) (string, error) {
	c, err := t.member(a.Who)
	if err != nil {
		return "", err
	}
	modifier, err := c.Sheet.Modifier(a.Skill)
	if err != nil {
		return "", seat.Refuse("%v", err)
	}
	if a.DC < 1 || a.DC > 30 {
		return "", seat.Refuse("A DC runs from 1 to 30.")
	}
	others, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	rolled := t.Roll.D20(modifier, a.Mode)
	outcome := "succeeds"
	if rolled.Total < a.DC {
		outcome = "fails"
	}
	if _, err := t.Log.Record(game.Event{Kind: game.Roll, Actor: c.ID, Text: a.Skill + ", " + rolled.String(), Roll: &rolled, SeenBy: withGM(with(c.ID, others))}); err != nil {
		return "", err
	}
	ruling := fmt.Sprintf("%s's %s check %s: %d against DC %d. At stake: %s", c.Name, a.Skill, outcome, rolled.Total, a.DC, a.Why)
	return t.rule(c.ID, ruling)
}

func (t *Table) noRoll(_ *turn, a noRollArgs) (string, error) {
	c, err := t.member(a.Who)
	if err != nil {
		return "", err
	}
	if t.pending(c.ID) == 0 {
		return "", seat.Refuse("%s isn't waiting on you.", c.Name)
	}
	return t.rule(c.ID, fmt.Sprintf("%s: no roll. %s", c.Name, a.Why))
}

// rule records the GM's side of a result, and answers whatever that character
// was waiting on.
func (t *Table) rule(id, ruling string) (string, error) {
	return t.record(game.Event{Kind: game.Ruling, Actor: game.GM, Text: ruling, Settle: t.pending(id), SeenBy: []string{game.GM}}, ruling)
}

// pending is the event number of a character's oldest unsettled attempt.
func (t *Table) pending(id string) int {
	for _, a := range t.state().Pending {
		if a.Actor == id {
			return a.Seq
		}
	}
	return 0
}

func (t *Table) rollFor(_ *turn, a rollArgs) (string, error) {
	seenBy, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	rolled, err := t.Roll.Roll(a.Dice)
	if err != nil {
		return "", seat.Refuse("%v", err)
	}
	return t.record(game.Event{Kind: game.Roll, Actor: game.GM, Text: a.For + ", " + rolled.String(), Roll: &rolled, SeenBy: withGM(seenBy)}, rolled.String())
}

func (t *Table) move(_ *turn, a moveArgs) (string, error) {
	ids, err := t.party(a.Who)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 || strings.TrimSpace(a.Place) == "" {
		return "", seat.Refuse("Say who moves, and where to.")
	}
	a.Place = t.samePlace(a.Place)
	text := fmt.Sprintf("%s: now at %s", strings.Join(t.names(ids), ", "), a.Place)
	return t.record(game.Event{Kind: game.Move, Actor: game.GM, Who: ids, Place: a.Place, Text: text, SeenBy: withGM(ids)}, text+". Narrate what the others see.")
}

// samePlace is the name already in use for a place, so that a capital letter
// doesn't leave two people in one room unable to hear each other.
func (t *Table) samePlace(name string) string {
	name = strings.TrimSpace(name)
	for _, known := range places(t.state()) {
		if strings.EqualFold(known, name) {
			return known
		}
	}
	return name
}

func (t *Table) arrive(_ *turn, a arriveArgs) (string, error) {
	s := t.state()
	c, ok := t.Campaign.Resolve(a.Who)
	if !ok || slices.Contains(s.Present(), c.ID) || strings.TrimSpace(a.Place) == "" {
		return "", seat.Refuse("Name a party member who isn't in the game yet, and a place.")
	}
	a.Place = t.samePlace(a.Place)
	seenBy := withGM(with(c.ID, s.At(a.Place)))
	if _, err := t.Log.Record(game.Event{Kind: game.Arrival, Actor: game.GM, Who: []string{c.ID}, Place: a.Place, SeenBy: seenBy}); err != nil {
		return "", err
	}
	var sheets []string
	for _, d := range t.Campaign.CharacterForGM(c.ID) {
		sheets = append(sheets, t.document(game.GM, d))
	}
	return c.Name + " is in the game. Narrate their arrival.\n\n" + strings.Join(sheets, "\n\n"), nil
}

func (t *Table) endBeat(_ *turn, a struct {
	Summary string `json:"summary"`
}) (string, error) {
	if t.rounds == 0 {
		return "", seat.Refuse("Nobody has played in this scene yet. Hand over first.")
	}
	if err := t.nothingPending(); err != nil {
		return "", err
	}
	if _, err := t.Log.Record(game.Event{Kind: game.Beat, Actor: game.GM, Text: a.Summary, SeenBy: []string{game.GM}}); err != nil {
		return "", err
	}
	t.rounds = 0
	if t.finished() {
		return "That was the last scene of the session. End your turn here.", nil
	}
	return "Closed. Set the next scene, then hand over.", nil
}

func (t *Table) nothingPending() error {
	pending := t.state().Pending
	if len(pending) == 0 {
		return nil
	}
	return seat.Refuse("%s is still waiting to hear how this went: %s. Use check, or no_roll if it needs no dice, then narrate it.", t.name(pending[0].Actor), pending[0].Text)
}

func (t *Table) handOver(now *turn, a handOverArgs) (string, error) {
	if err := t.nothingPending(); err != nil {
		return "", err
	}
	var ids []string
	for _, next := range a.Turns {
		c, err := t.member(next.Who)
		if err != nil {
			return "", err
		}
		if slices.Contains(ids, c.ID) {
			return "", seat.Refuse("%s is there twice.", c.Name)
		}
		if next.Decision == nil {
			return "", seat.Refuse("Say whether this is a decision for %s.", c.Name)
		}
		ids = append(ids, c.ID)
	}
	if len(ids) == 0 {
		return "", seat.Refuse("Name at least one party member.")
	}
	for i, id := range ids {
		if err := t.askCharacter(id, a.Turns[i]); err != nil {
			return "", err
		}
	}
	now.handed = ids
	return "Over to " + strings.Join(t.names(ids), ", ") + ". End your turn here.", nil
}

// askCharacter puts the GM's question to one character. A decision comes with a
// private roll for how willing they are, which the GM never learns of.
func (t *Table) askCharacter(id string, next handOverTurn) error {
	if _, err := t.Log.Record(game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{id}, Text: next.Prompt, SeenBy: withGM([]string{id})}); err != nil {
		return err
	}
	if !*next.Decision {
		return nil
	}
	c, _ := t.Campaign.Character(id)
	_, err := t.settleConflict(id, c.Sheet.Plan())
	return err
}

func with(id string, others []string) []string {
	if slices.Contains(others, id) {
		return others
	}
	return append([]string{id}, others...)
}
