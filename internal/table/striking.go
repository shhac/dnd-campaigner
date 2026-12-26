package table

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has attacks on the party. The table rolls one, and if it's about to
// land asks whoever could do something about it, before it takes any hit points.
// They're asked after the GM's turn has ended, because its time is limited and a
// person's isn't. Then the GM goes on.

const (
	// maxWaits is how many of the GM's attacks in a row can wait for an answer,
	// before somebody has a turn of their own.
	maxWaits  = 2
	maxStrike = 60

	coming = seat.Refusal("An attack is about to land, and somebody could do something about it. End your turn here. You'll have another as soon as it's settled.")
)

type strikeArgs struct {
	Who    string    `json:"who"`
	By     string    `json:"by"`
	Hit    int       `json:"to_hit"`
	Damage string    `json:"damage"`
	Mode   dice.Mode `json:"mode"`
	Armour int       `json:"armour"`
	Halved bool      `json:"halved"`
	Unseen bool      `json:"unseen"`
	To     []string  `json:"to"`
}

func (t *Table) strikeTool() seat.Tool {
	return seat.NewTool("strike", "Have somebody or something attack a party member. The table rolls it against their armour class and, if it lands, takes the hit points. If anyone can do something about it first, the table asks them. Use it once for each attack, before narrating it, because you don't know how it goes.",
		seat.Object(
			seat.Text("who", "The party member who is attacked."),
			seat.Brief("by", maxStrike, "What attacks them: somebody you've brought in, by name, or a few words that those who see it would use, such as \"the dog's teeth\"."),
			seat.Number("to_hit", "Its bonus to hit, such as 4. Untrained is 2, a soldier 3 or 4, something fearsome 5 to 7."),
			seat.Text("damage", "What it does if it lands: dice such as 1d6+2, or a number."),
			seat.Maybe(seat.OneOf("mode", "Leave out for a normal roll.", string(dice.Normal), string(dice.Advantage), string(dice.Disadvantage))),
			seat.Maybe(seat.Number("armour", "Their armour class, only if it isn't what their sheet says first: with their coat off, or a spell on them.")),
			seat.Maybe(seat.Flag("halved", "true if they take only half of this kind of harm just now.")),
			seat.Maybe(seat.Flag("unseen", "true if they can't see what attacks them.")),
			seat.List("to", "Who else can tell: names, or \"everyone\". Whoever is attacked always knows. If nobody else could, name only them.")),
		vetted(t, t.struckBy, gmTool(t, t.strike)))
}

// struckBy is what an attack tells the party, before it's made.
func (t *Table) struckBy(a strikeArgs) []passage {
	known, err := t.audience(a.To)
	if err != nil || a.Unseen {
		return nil
	}
	return []passage{{text: a.By, to: known}}
}

func (t *Table) strike(now *turn, a strikeArgs) (string, error) {
	blow, err := t.swing(now, a)
	if err != nil {
		return "", err
	}
	who := t.name(blow.Who[0])
	waiting := t.waitingOn(blow)
	trained := slices.ContainsFunc(waiting, func(b bracer) bool { return b.trained })
	if now.purpose == toPart || t.state().Past == game.Telling || len(waiting) == 0 || (now.waits >= maxWaits && !trained) {
		told, harmed, err := t.lands(blow)
		now.struck = append(harmed, except(now.struck, harmed)...)
		return told, err
	}
	if now.waits >= maxWaits {
		return "", seat.Refuse("That's a lot of attacks in a row, and somebody could still do something about this one. Narrate what has happened, then hand over, so that they have a turn before the next.")
	}
	return t.record(blow.Event, "It's about to land on "+who+", and somebody could do something about it. End your turn here. You'll have another as soon as it's settled.")
}

// swing rolls an attack, or says why it can't be made.
func (t *Table) swing(now *turn, a strikeArgs) (game.Blow, error) {
	c, err := t.member(a.Who)
	if err != nil {
		return game.Blow{}, err
	}
	a.By = strings.TrimSuffix(strings.TrimSpace(a.By), ".")
	if err := needs(a.By); err != nil {
		return game.Blow{}, err
	}
	known, err := t.audience(a.To)
	if err != nil {
		return game.Blow{}, err
	}
	known = adding(c.ID, known)
	switch {
	case tooLong(a.By, maxStrike):
		return game.Blow{}, seat.Refuse("Say what attacks them in a few words.")
	case a.Hit < -5 || a.Hit > 20:
		return game.Blow{}, seat.Refuse("A bonus to hit runs from -5 to 20.")
	case a.Armour != 0 && (a.Armour < 5 || a.Armour > 30):
		return game.Blow{}, seat.Refuse("An armour class runs from 5 to 30. Leave armour out if it's what their sheet says.")
	}
	if err := harmful(a.Damage); err != nil {
		return game.Blow{}, err
	}
	if err := t.tooSoon(now, c.ID); err != nil {
		return game.Blow{}, err
	}
	t.cutTo(c.ID)
	if err := t.oriented(c.ID); err != nil {
		return game.Blow{}, err
	}
	if err := t.unopened(); err != nil {
		return game.Blow{}, err
	}
	attacker, by, err := t.attacker(a, known)
	if err != nil {
		return game.Blow{}, err
	}
	armour := c.Sheet.Armour
	if a.Armour != 0 {
		armour = a.Armour
	}
	rolled := t.Roll.D20(a.Hit, a.Mode)
	return game.Blow{Event: game.Event{Kind: game.Struck, Actor: attacker, Who: []string{c.ID}, Text: by, Roll: &rolled, Need: armour + t.guards[c.ID].raised, Attack: true,
		Strike: &game.Strike{Damage: a.Damage, Halved: a.Halved, Unseen: a.Unseen, To: known}, SeenBy: []string{game.GM}}}, nil
}

// harmful refuses an amount that can't be rolled, before anything has been.
func harmful(text string) error {
	if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
		return atLeastOne(n)
	}
	if err := dice.Check(text); err != nil {
		return seat.Refuse("%v", err)
	}
	return nil
}

// attacker is who an attack comes from, and what those who see it would call that.
// Somebody the GM has brought in goes by whatever each of them knows.
func (t *Table) attacker(a strikeArgs, known []string) (id, by string, err error) {
	if a.Unseen {
		return game.GM, "something you can't see", nil
	}
	if f, ok := t.foe(a.By); ok && f.Points.Left == 0 {
		return "", "", seat.Refuse("%s is down.", capital(t.foeName(f)))
	}
	if id, ok := t.inCast(a.By); ok {
		return id, "", nil
	}
	for id, role := range t.state().Cast {
		if t.lost(id, a.By, known) {
			return "", "", seat.Refuse("Not everyone who sees this knows that name. Put %q in by.", role.Called)
		}
	}
	return game.GM, a.By, nil
}

// exchange is the GM's turn, and whatever the party does about its attacks. The GM
// goes on after each that had to wait.
func (t *Table) exchange(ctx context.Context, briefing string) (*turn, error) {
	var harmed []string
	for waits := 0; ; waits++ {
		now := &turn{who: game.GM, waits: waits, struck: harmed}
		done, err := t.next(ctx, now, briefing, gmReminder)
		if err != nil || t.state().Blow == nil {
			return done, err
		}
		var how string
		if how, harmed, err = t.brace(ctx); err != nil {
			return done, err
		}
		briefing = "[The table] " + how + "\n\nGo on with your turn. Narrate how that went, then hand over."
	}
}

// brace asks whoever could do something about an attack that is about to land, one
// at a time, and then settles it. It returns what the GM is told of that, and whom
// it harmed.
func (t *Table) brace(ctx context.Context) (told string, harmed []string, err error) {
	for {
		blow := t.state().Blow
		if blow == nil {
			return "", nil, nil
		}
		t.mu.Lock()
		waiting := t.waitingOn(*blow)
		t.mu.Unlock()
		if len(waiting) == 0 {
			t.mu.Lock()
			defer t.mu.Unlock()
			return t.lands(*blow)
		}
		if err := t.braces(ctx, *blow, waiting[0]); err != nil {
			return "", nil, err
		}
	}
}

// lands settles an attack, now that everyone has had their chance, and takes
// whatever harm it does. It returns what the GM is told, and whom it harmed. The
// caller holds mu.
func (t *Table) lands(b game.Blow) (told string, harmed []string, err error) {
	after, less := b.Comes()
	c, _ := t.Campaign.Character(b.Who[0])
	damage := b.Strike.Damage
	natural, _ := after.Roll.Natural()
	if natural == 20 {
		damage = dice.Twice(damage)
	}
	lost, rolled, err := t.amount(damage)
	if err != nil {
		return "", nil, err
	}
	lost = max(0, lost-less)
	if b.Strike.Halved {
		lost /= 2
	}
	outcome := landing(c.Name, b, after, lost)
	thrown := t.voiced(game.Event{Kind: game.Roll, Actor: b.Actor, Who: b.Who, Text: game.RollText(t.aimedAt(b), *after.Roll), Roll: after.Roll, Need: after.Need, Attack: true, Outcome: outcome, Helped: t.hindrance(b), Of: b.Seq, SeenBy: b.Strike.To})
	if _, err := t.write(thrown); err != nil {
		return "", nil, err
	}
	told = fmt.Sprintf("%s (%d, needing %d.)", outcome, after.Roll.Total, after.Need)
	if !after.Made() || lost == 0 {
		return told + narrateIt, nil, nil
	}
	from := b.Text
	if b.Actor != game.GM {
		from = t.name(b.Actor)
	}
	how, err := t.harm(c, b.Strike.To, from, lost, rolled)
	return told + " " + how, []string{c.ID}, err
}

// landing is how an attack went for somebody, once what came off it is counted.
func landing(name string, b game.Blow, after game.Event, lost int) string {
	natural, _ := after.Roll.Natural()
	switch {
	case !after.Made() && b.Made():
		return "It would have caught " + name + ", and doesn't."
	case !after.Made():
		return "It misses " + name + "."
	case lost == 0:
		return "It catches " + name + ", and does no harm."
	case natural == 20:
		return "It catches " + name + " as badly as it could."
	}
	return "It catches " + name + "."
}

// aimedAt is what an attack's roll was for. Whoever makes it is beside it, if
// they're somebody.
func (t *Table) aimedAt(b game.Blow) string {
	if b.Actor != game.GM {
		return "Attack on " + t.name(b.Who[0])
	}
	return capital(b.Text) + ", at " + t.name(b.Who[0])
}

// hindrance is what came off an attack, and thanks to whom, but not what they did.
func (t *Table) hindrance(b game.Blow) string {
	var all []string
	for _, a := range b.Answers {
		if a.Effect == game.Lower {
			all = append(all, fmt.Sprintf("%d less, thanks to %s", a.Roll.Total, t.name(a.Actor)))
		}
	}
	return strings.Join(all, ", ")
}
