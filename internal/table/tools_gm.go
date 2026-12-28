package table

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// spoken is speech inside narration: three words or more between quotation marks.
// Fewer are usually a name or a turn of phrase.
var spoken = regexp.MustCompile(`["“][^"“”]*\S\s+\S+\s+\S[^"“”]*["”]`)

// d20 is a roll that decides something, such as an attack.
var d20 = regexp.MustCompile(`(?i)\b\d*d20\b`)

type (
	narrateArgs struct {
		Text string   `json:"text"`
		To   []string `json:"to"`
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
		Who    []string `json:"who"`
		Place  string   `json:"place"`
		Why    string   `json:"why"`
		Unseen bool     `json:"unseen"`
		Taken  bool     `json:"taken"`
		Agreed []string `json:"agreed"`
	}
	arriveArgs struct {
		Who   string `json:"who"`
		Place string `json:"place"`
		introArgs
	}
	readArgs struct {
		File string `json:"file"`
	}
)

func (t *Table) gmTools() []seat.Tool {
	to := seat.List("to", "Who perceives this: names, or \"everyone\". If it's said quietly, or only some are close enough or sharp enough to catch it, name them.")
	seenBy := seat.Maybe(seat.List("seen_by", "Other party members who would see the roll. The one rolling always does."))
	return t.inOrder(append(slices.Concat(t.castGMTools(), []seat.Tool{t.describeTool(), t.alterTool(), t.foundOutTool(), t.plainTool(), t.promiseTool(), t.outcomeTool()}, t.footingTools(), t.sceneryTools(), t.healthTools(), []seat.Tool{t.dressTool(), t.recogniseTool(), t.strikeTool(), t.foeTool(), t.attackTool(seenBy)}, t.countingTools(), t.belongingTools(), t.clockTools(), []seat.Tool{t.weatherTool(), t.eatTool()}, t.momentTools()),
		seat.NewTool("narrate", "Describe what the party perceives. People speak for themselves, so don't write their words here: cue them.",
			seat.Object(seat.Text("text", "Prose for the players. No DCs, no numbers, nothing they couldn't perceive."), to),
			narrating(t, vetted(t, t.narrated, gmTool(t, func(now *turn, a narrateArgs) (string, error) {
				if err := t.putsWords(now, a.Text); err != nil {
					return "", err
				}
				if err := t.unmasking(now, t.narrated(a)); err != nil {
					return "", err
				}
				if err := t.unheardOf(now, a); err != nil {
					return "", err
				}
				return t.gmSays(game.Event{Kind: game.Narration, Text: a.Text}, a.To)
			})))),
		t.checkTool(seenBy),
		seat.NewTool("no_roll", "Settle what somebody last tried without dice, because it plainly works or plainly can't. It also answers somebody who wants to go somewhere, rest or wait, when that can't be, or not yet.",
			seat.Object(seat.Text("who", "Whoever is waiting on you."), seat.Text("why", "How it goes and why. Only you see this, so narrate it too.")),
			gmTool(t, t.noRoll)),
		seat.NewTool("roll", "Roll dice that no other tool rolls. For an attack on a party member use strike, for one of theirs attack, for any other harm hurt, and for anything else a party member tries check.",
			seat.Object(seat.Text("dice", "Such as 2d6+3."), seat.Text("for", "What it is for."), seenBy),
			gmTool(t, t.rollFor)),
		seat.NewTool("move", "Put people in a different place from the others, or bring them back. The party go where they like on their own, and you're told when one of them wants to go somewhere further. So move one of them only to give them that, when they've agreed to go, or when they're taken or carried. They hear and see only what happens where they are. Those they leave are told that they've gone, though not where, and those they come to that they're there.",
			seat.Object(seat.List("who", "Everyone who moves, in the party or brought in with enter."), seat.Text("place", "A short name for where they are now. Use the same name to bring people together."),
				seat.Maybe(seat.Text("why", "Why they go, in a sentence with their name in it, such as \"Ossara has gone back for the lamp.\" Only those who move are told. Give it whenever you start a scene somewhere they weren't. Leave out if they've just said so themselves.")),
				seat.List("agreed", "For each of the party who has agreed to go, a few of the exact words they said, or of what they did that showed it. Leave it empty if nobody has, if they're taken, or if this only sets a scene."),
				seat.Maybe(seat.Flag("taken", "true if somebody of the party goes whether they like it or not: dragged off, carried, or swept away. Say how in why.")),
				seat.Maybe(seat.Flag("unseen", "true if nobody they leave, or come to, should notice."))),
			vetted(t, t.moved, gmTool(t, t.move))),
		seat.NewTool("arrive", "Bring someone into the party who hasn't been in the game yet. You'll be given their sheet.",
			seat.Object(append([]seat.Field{seat.Text("who", "Their name."), seat.Text("place", "Where they are.")}, introFields()...)...),
			gmTool(t, t.arrive)),
		seat.NewTool("read", "Open one of the campaign's files.",
			seat.Object(seat.Text("file", "A path from the list you were given.")),
			during(t, game.GM, wondering, func(now *turn, a readArgs) (string, error) {
				d, err := t.Campaign.ReadForGM(a.File, t.Settings.Act)
				if err != nil {
					return "", seat.Refuse("%v", err)
				}
				now.read = append(now.read, d.Path)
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
		t.milestoneTool(),
		t.answerTool(),
		seat.NewTool("end_beat", "Close this scene. Narrate how it ends first. If the session goes on, set the next scene and hand over.",
			seat.Object(seat.Text("summary", "What changed, in a sentence or two. Only you see this."),
				seat.Number("took", "How many minutes the scene took from start to end, besides any you've moved on with pass_time or rest. Talk around a table is 10 or 20. Don't take off what the clock has crept on by itself: the table does that.")),
			gmTool(t, t.endBeat)),
		t.handOverTool(),
	))
}

// putsWords stops the GM from speaking for people. Once it has been asked, it can still
// give the words of somebody who isn't in play, such as a voice in somebody's head or a
// shout from a crowd.
func (t *Table) putsWords(now *turn, text string) error {
	if !spoken.MatchString(text) {
		return nil
	}
	const instead = "Someone speaks in that. Leave their words out and cue them instead. If it's something written, put it in *asterisks*."
	s := t.state()
	if slices.ContainsFunc(s.Outsiders(), func(id string) bool { return campaign.Named(text, s.Cast[id].Name, t.knownAs(id)) }) {
		return seat.Refuse(instead)
	}
	if now.once("words of nobody's") {
		return seat.Refuse("%s If they aren't the words of anybody in play, such as a voice in somebody's head or a shout from a crowd, do it again just as it was.", instead)
	}
	return nil
}

// gmTool is one that moves the game on, which stops once the GM has handed over
// or the last scene is closed.
func gmTool[T any](t *Table, do func(*turn, T) (string, error)) func(context.Context, T) (string, error) {
	return during(t, game.GM, playing, func(now *turn, a T) (string, error) {
		if len(now.handed) > 0 {
			return "", handedOver
		}
		if t.finished() {
			return "", allOver
		}
		if t.state().Blow != nil {
			return "", coming
		}
		return do(now, a)
	})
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
	if t.later(e) {
		return fmt.Sprintf("%s will have this when play gets to them. It's at %q now.", strings.Join(t.names(seenBy[1:]), ", "), t.view.place), nil
	}
	return t.record(e, "Told to "+strings.Join(t.names(seenBy[1:]), ", ")+".")
}

func (t *Table) noRoll(_ *turn, a noRollArgs) (string, error) {
	ids, err := t.people([]string{a.Who})
	if err != nil {
		return "", err
	}
	id := ids[0]
	if t.pending(id) > 0 {
		return t.rule(id, fmt.Sprintf("%s: no roll. %s", t.name(id), a.Why))
	}
	w, wishing := t.state().Wishes[id]
	if !wishing {
		return "", seat.Refuse("%s isn't waiting on you.", t.name(id))
	}
	return t.record(game.Event{Kind: game.Ruling, Actor: game.GM, Text: fmt.Sprintf("%s %s: not now. %s", t.name(id), t.wanting(w), a.Why), Of: w.Seq, SeenBy: []string{game.GM}}, "Answered. Narrate it.")
}

// rule records the GM's side of a result, and answers whatever that character
// was waiting on.
func (t *Table) rule(id, ruling string) (string, error) {
	return t.record(game.Event{Kind: game.Ruling, Actor: game.GM, Text: ruling, Of: t.pending(id), SeenBy: []string{game.GM}}, ruling)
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

func (t *Table) rollFor(now *turn, a rollArgs) (string, error) {
	if d20.MatchString(a.Dice) && now.once("a d20 that could be an attack") {
		return "", seat.Refuse("If this is an attack on one of the party, use strike, so that they can do something about it and the table can take the harm from them. If it's something else, send it again just as it was.")
	}
	seenBy, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	rolled, err := t.Roll.Roll(a.Dice)
	if err != nil {
		return "", seat.Refuse("%v", err)
	}
	return t.record(game.Event{Kind: game.Roll, Actor: game.GM, Text: game.RollText(a.For, rolled), Roll: &rolled, SeenBy: withGM(seenBy)}, rolled.String())
}

func (t *Table) move(now *turn, a moveArgs) (string, error) {
	ids, err := t.people(a.Who)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 || strings.TrimSpace(a.Place) == "" {
		return "", seat.Refuse("Say who moves, and where to.")
	}
	if err := t.unheard(now, splitting(ids)); err != nil {
		return "", err
	}
	a.Place = t.samePlace(a.Place)
	if err := t.willing(now, ids, a); err != nil {
		return "", err
	}
	left := map[string][]string{}
	for _, id := range ids {
		if from, _ := t.state().Where(id); from != a.Place {
			left[from] = append(left[from], id)
		}
	}
	text := fmt.Sprintf("%s: now at %s", strings.Join(t.names(ids), ", "), a.Place)
	if _, err := t.write(game.Event{Kind: game.Move, Actor: game.GM, Who: ids, Place: a.Place, Text: text, Here: strings.TrimSpace(a.Why), SeenBy: withGM(ids)}); err != nil {
		return "", err
	}
	if a.Unseen {
		return text + ". Nobody else noticed.", nil
	}
	for from, who := range left {
		if err := t.passing(who, from, true); err != nil {
			return "", err
		}
		if err := t.passing(who, a.Place, false); err != nil {
			return "", err
		}
	}
	return text + ". Narrate what the others see.", nil
}

func (t *Table) arrive(_ *turn, a arriveArgs) (string, error) {
	s := t.state()
	if s.Past == game.Telling {
		return "", seat.Refuse("Nobody else in the party is in the prologue.")
	}
	c, ok := t.Campaign.Resolve(a.Who)
	if !ok || slices.Contains(s.Present(), c.ID) || strings.TrimSpace(a.Place) == "" {
		return "", seat.Refuse("Name a party member who isn't in the game yet, and a place.")
	}
	if err := t.introducible(c.ID, c.Name, a.introArgs); err != nil {
		return "", err
	}
	a.Place = t.samePlace(a.Place)
	seenBy := withGM(with(c.ID, perceiving(s, s.At(a.Place), c.ID, game.Blinded)))
	if _, err := t.write(game.Event{Kind: game.Arrival, Actor: game.GM, Who: []string{c.ID}, Place: a.Place, SeenBy: seenBy}); err != nil {
		return "", err
	}
	if err := t.introduced(c.ID, a.introArgs, t.introducedTo(c.ID, nil)); err != nil {
		return "", err
	}
	var sheets []string
	for _, d := range t.Campaign.CharacterForGM(c.ID, t.state().Past) {
		sheets = append(sheets, t.document(game.GM, d))
	}
	return c.Name + " is in the game. Narrate their arrival.\n\n" + strings.Join(sheets, "\n\n"), nil
}

func (t *Table) nothingPending() error {
	pending := t.state().Pending
	if len(pending) == 0 {
		return nil
	}
	return seat.Refuse("%s is still waiting to hear how this went: %s. Use check, or no_roll if it needs no dice, then narrate it.", t.name(pending[0].Actor), pending[0].Text)
}

func (t *Table) endBeat(now *turn, a struct {
	Summary string `json:"summary"`
	Took    int    `json:"took"`
}) (string, error) {
	if t.state().Past == game.Telling {
		return "", movesByItself
	}
	if t.rounds == 0 {
		return "", seat.Refuse("Nobody has played in this scene yet. Hand over first.")
	}
	if err := t.nothingPending(); err != nil {
		return "", err
	}
	if err := t.ungranted(); err != nil {
		return "", err
	}
	if err := t.unpaid(now); err != nil {
		return "", err
	}
	if err := t.unreplied(); err != nil {
		return "", err
	}
	if err := t.leftUnsaid(now); err != nil {
		return "", err
	}
	if err := now.stillUnsaid(); err != nil {
		return "", err
	}
	over := game.Event{Kind: game.Beat, Actor: game.GM, Text: a.Summary, SeenBy: []string{game.GM}}
	asked := t.unanswering(allBehind)
	if stops := t.stopsOn(over, asked); stops.Of > 0 {
		now.stopsOn = stops
	}
	over.Of, over.Who = now.stopsOn.Of, now.stopsOn.Who
	if err := t.unheard(now, allBehind); err != nil {
		if t.lastScene() && !slices.ContainsFunc(asked, t.sits) {
			return "", seat.Refuse("%s Doing it again stops the session there on purpose, and they answer first thing in the next.", err)
		}
		return "", err
	}
	if err := t.passedOver(now); err != nil {
		return "", err
	}
	if err := t.unread(now); err != nil {
		return "", err
	}
	if err := t.unasked(now, a.Took); err != nil {
		return "", err
	}
	if a.Took < 0 || a.Took > longestScene {
		return "", seat.Refuse("Say in took how many minutes this scene took. If a long time passes after it, use pass_time in the next one.")
	}
	before := t.state().Clock
	if _, err := t.write(t.taking(over, max(0, a.Took-t.crept(opensScene)))); err != nil {
		return "", err
	}
	if err := t.lapse(); err != nil {
		return "", err
	}
	t.sceneOver()
	if t.finished() {
		return "That was the last scene of the session. End your turn here.", nil
	}
	return "Closed." + t.passed(before) + " Set the next scene, then hand over.", nil
}
