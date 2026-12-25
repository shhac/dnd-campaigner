package table

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// spoken is speech inside narration: three words or more between quotation marks.
// Fewer are usually a name or a turn of phrase.
var spoken = regexp.MustCompile(`["“][^"“”]*\S\s+\S+\s+\S[^"“”]*["”]`)

// d20 is a roll that decides something, such as an attack.
var d20 = regexp.MustCompile(`(?i)\b\d*d20\b`)

const handedOver = seat.Refusal("You've handed over. End your turn here and let them play.")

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
	}
	arriveArgs struct {
		Who   string `json:"who"`
		Place string `json:"place"`
		introArgs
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
		Plan     string `json:"plan"`
	}
)

func (t *Table) gmTools() []seat.Tool {
	to := seat.List("to", "Who perceives this: names, or \"everyone\". If it's said quietly, or only some are close enough or sharp enough to catch it, name them.")
	seenBy := seat.Maybe(seat.List("seen_by", "Other party members who would see the roll. The one rolling always does."))
	return inOrder(append(slices.Concat(t.castGMTools(), []seat.Tool{t.describeTool(), t.foundOutTool(), t.plainTool(), t.promiseTool(), t.outcomeTool()}, t.footingTools(), t.sceneryTools(), t.dressingTools(), t.healthTools(), []seat.Tool{t.strikeTool(), t.foeTool(), t.attackTool(seenBy)}, t.countingTools(), t.belongingTools(), t.clockTools(), []seat.Tool{t.weatherTool(), t.eatTool()}, t.momentTools()),
		seat.NewTool("narrate", "Describe what the party perceives. People speak for themselves, so don't write their words here: cue them.",
			seat.Object(seat.Text("text", "Prose for the players. No DCs, no numbers, nothing they couldn't perceive."), to),
			narrating(t, vetted(t, t.narrated, gmTool(t, func(_ *turn, a narrateArgs) (string, error) {
				if spoken.MatchString(a.Text) {
					return "", seat.Refuse("Someone speaks in that. Leave their words out and cue them instead. If it's something written, put it in *asterisks*.")
				}
				return t.gmSays(game.Event{Kind: game.Narration, Text: a.Text}, a.To)
			})))),
		t.checkTool(seenBy),
		seat.NewTool("no_roll", "Settle what a party member last tried without dice, because it plainly works or plainly can't.",
			seat.Object(seat.Text("who", "The party member waiting on you."), seat.Text("why", "How it goes and why. Only you see this, so narrate it too.")),
			gmTool(t, t.noRoll)),
		seat.NewTool("roll", "Roll dice that no other tool rolls. For an attack on a party member use strike, for one of theirs attack, for any other harm hurt, and for anything else a party member tries check.",
			seat.Object(seat.Text("dice", "Such as 2d6+3."), seat.Text("for", "What it is for."), seenBy),
			gmTool(t, t.rollFor)),
		seat.NewTool("move", "Put people in a different place from the others, or bring them back. People walk to places close by on their own, with go, so use this for anywhere further, for somebody who is taken or led, or to follow what they said they'd do. They hear and see only what happens where they are. Those they leave are told that they've gone, though not where, and those they come to that they're there.",
			seat.Object(seat.List("who", "Everyone who moves, in the party or brought in with enter."), seat.Text("place", "A short name for where they are now. Use the same name to bring people together."),
				seat.Maybe(seat.Text("why", "Why they go, in a sentence with their name in it, such as \"Ossara has gone back for the lamp.\" Only those who move are told. Leave out if they've just said so themselves.")),
				seat.Maybe(seat.Flag("unseen", "true if nobody they leave, or come to, should notice."))),
			vetted(t, t.moved, gmTool(t, t.move))),
		seat.NewTool("arrive", "Bring someone into the party who hasn't been in the game yet. You'll be given their sheet.",
			seat.Object(append([]seat.Field{seat.Text("who", "Their name."), seat.Text("place", "Where they are.")}, introFields()...)...),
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
		t.milestoneTool(),
		t.answerTool(),
		seat.NewTool("end_beat", "Close this scene. Narrate how it ends first. If the session goes on, set the next scene and hand over.",
			seat.Object(seat.Text("summary", "What changed, in a sentence or two. Only you see this."),
				seat.Number("took", "How many minutes the scene took, besides any you've moved on with pass_time or rest. Talk around a table is 10 or 20.")),
			gmTool(t, t.endBeat)),
		seat.NewTool("hand_over", "Give party members the next turn, and end yours. Choose whoever has most at stake, and don't leave anyone out for long. The table rolls for who goes first, and each hears whoever went before, so ask each about something of their own, that makes sense whatever the others do.",
			seat.Object(seat.Each("turns", "One entry for each character who should go next.",
				seat.Text("who", "The party member."),
				seat.Text("prompt", "What is in front of them, in a sentence. Only they see this."),
				seat.Flag("decision", "true if they are being asked to agree to, commit to or go along with something."),
				seat.Maybe(seat.Text("plan", "With decision: what they'd be going along with, in a few words to them, such as \"going in by the cellar\". Name one thing, since several can be in the air at once.")))),
			vetted(t, t.asked, gmTool(t, t.handOver))),
	))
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

// worse is a roll made at a disadvantage, which an advantage cancels.
func worse(m dice.Mode) dice.Mode {
	if m == dice.Advantage {
		return dice.Normal
	}
	return dice.Disadvantage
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
	if err := t.unheard(now, splitting(ids), true); err != nil {
		return "", err
	}
	a.Place = t.samePlace(a.Place)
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
	if err := t.unheard(now, anyone, true); err != nil {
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
	if _, err := t.write(t.taking(game.Event{Kind: game.Beat, Actor: game.GM, Text: a.Summary, SeenBy: []string{game.GM}}, a.Took)); err != nil {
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

func (t *Table) nothingPending() error {
	pending := t.state().Pending
	if len(pending) == 0 {
		return nil
	}
	return seat.Refuse("%s is still waiting to hear how this went: %s. Use check, or no_roll if it needs no dice, then narrate it.", t.name(pending[0].Actor), pending[0].Text)
}

func (t *Table) handOver(now *turn, a handOverArgs) (string, error) {
	if now.purpose == toEnd {
		return "", seat.Refuse("This is how it ends, so nobody answers. End your turn here.")
	}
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
		if t.state().Helpless(c.ID) {
			return "", seat.Refuse("%s can't do anything just now, so hand over to someone who can.", c.Name)
		}
		if next.Decision == nil {
			return "", seat.Refuse("Say whether this is a decision for %s.", c.Name)
		}
		if *next.Decision && strings.TrimSpace(next.Plan) == "" {
			return "", seat.Refuse("Say in plan what %s would be going along with.", c.Name)
		}
		ids = append(ids, c.ID)
	}
	if len(ids) == 0 {
		return "", seat.Refuse("Name at least one party member.")
	}
	if err := now.stillUnsaid(); err != nil {
		return "", err
	}
	if err := t.unpaid(now); err != nil {
		return "", err
	}
	if err := t.unreplied(); err != nil {
		return "", err
	}
	if err := t.tooSoon(now, ids...); err != nil {
		return "", err
	}
	if err := t.oriented(ids...); err != nil {
		return "", err
	}
	for i, id := range ids {
		t.questions[id] = question{a.Turns[i], len(t.Log.Events())}
	}
	t.drawLots(ids)
	now.handed = ids
	return "Over to " + strings.Join(t.names(ids), ", ") + ". End your turn here.", nil
}
