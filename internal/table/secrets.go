package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file makes people think before they tell a secret, and remembers who has
// been told. Left alone, a model confesses to the first kind word.

const (
	// wouldTell and neverTells are what a d20 has to reach before somebody
	// outside the party gives a secret away, and easing how much easier it gets
	// each scene that they've nearly done it.
	wouldTell  = 12
	neverTells = 18
	easing     = 2

	earned = "you'd tell someone who'd earned it"
	never  = "you never tell"
	came   = "you've chosen to tell them what you were just told you could"

	maxSecret = 400
)

// movedBy are the reasons there can be to give a secret away. That somebody
// asked isn't one of them.
var movedBy = []string{
	"it serves something that matters more to you",
	"you trust whoever would hear, and it's worth the risk of their knowing",
	"they know already, and denying it would make things worse",
	"you aren't yourself: drunk, feverish or worn past caring",
	"you've been tricked into it",
	"you're being forced to",
}

type (
	// telling is the part of saying or doing something that's about what it
	// gives away.
	telling struct {
		Reveals []string `json:"reveals"`
		MovedBy string   `json:"moved_by"`
		Because string   `json:"because"`

		GivesAway string `json:"gives_away"`
		Tightly   string `json:"how_tightly"`
	}
	keepArgs struct {
		Name   string `json:"name"`
		What   string `json:"what"`
		Learnt string `json:"learnt"`
		Why    string `json:"why"`
		Above  string `json:"above_all"`
		Over   bool   `json:"over"`

		Told []string `json:"told"`
	}
	foundOutArgs struct {
		Who   []string `json:"who"`
		Whose string   `json:"whose"`
		Name  string   `json:"secret"`
		Aware bool     `json:"owner_knows"`
	}
)

// tellingFields are how somebody owns up to giving a secret away.
func tellingFields(id string) []seat.Field {
	if game.Outside(id) {
		return []seat.Field{
			seat.Maybe(seat.Text("gives_away", "Only when this tells somebody something you've been keeping, outright or so that they could work it out: what, in a few words. You may think better of it.")),
			seat.Maybe(seat.OneOf("how_tightly", "With gives_away: how closely you keep it.", earned, never, came)),
		}
	}
	return []seat.Field{
		seat.List("reveals", "The names of any of your secrets that this gives away to somebody who doesn't know them, whether you say it outright or they could work it out from this. An empty list if none, as when you deny it or lie."),
		seat.Maybe(seat.OneOf("moved_by", "Only with reveals: what's making you tell.", movedBy...)),
		seat.Maybe(seat.Text("because", "Only with reveals: what that is, in a sentence, and why now.")),
	}
}

func (t *Table) keepTool(id string) seat.Tool {
	return seat.NewTool("keep", "Note a secret that you've come by since the story began: something of your own, or something you've been trusted with. It's also how you add to one you already have, by its name. Nobody else is told.",
		seat.Object(
			seat.Text("name", "A few words you'd think of it by."),
			seat.Maybe(seat.Brief("what", maxSecret, "The secret itself, in a sentence or two. Needed for a new one. For one you already have, only what's new: it's added to the rest.")),
			seat.Maybe(seat.Brief("learnt", maxSecret, "How you came to know it.")),
			seat.Maybe(seat.Brief("why", maxSecret, "Why you're keeping it. Needed for a new one.")),
			seat.Maybe(seat.Text("above_all", "Who mustn't know most of all, by name, and why.")),
			seat.Maybe(seat.List("told", "Anyone who already knows it because you've told them, if the list you're given has left them out.")),
			seat.Maybe(seat.Flag("over", "true if it no longer matters who knows."))),
		during(t, id, recording, func(_ *turn, a keepArgs) (string, error) { return t.keep(id, a) }))
}

func (t *Table) keep(id string, a keepArgs) (string, error) {
	s := game.Secret{Name: strings.TrimSpace(a.Name), What: a.What, Learnt: a.Learnt, Why: a.Why, Above: a.Above, Over: a.Over}
	mine := t.secrets(id)
	i := slices.IndexFunc(mine, func(k game.Secret) bool { return game.SameSecret(k.Name, s.Name) })
	required := []string{s.Name}
	if i < 0 {
		required = append(required, s.What, s.Why)
	} else {
		s.Name = mine[i].Name
	}
	for _, text := range required {
		if err := needs(text); err != nil {
			return "", err
		}
	}
	if slices.ContainsFunc([]string{s.Name, s.What, s.Learnt, s.Why, s.Above}, func(text string) bool { return tooLong(text, maxSecret) }) {
		return "", seat.Refuse("Keep it to a sentence or two.")
	}
	var told []string
	for _, name := range a.Told {
		other, ok := t.meaning(id, name)
		if !ok {
			return "", seat.Refuse("%s isn't somebody you've met here. Name people as you know them.", name)
		}
		told = append(told, other)
	}
	return t.record(game.Event{Kind: game.Kept, Actor: id, Who: told, Secret: &s, Text: strings.TrimSpace(s.Name + ": " + s.What), SeenBy: []string{game.GM, id}}, "Noted.")
}

func (t *Table) foundOutTool() seat.Tool {
	return seat.NewTool("found_out", "Note that somebody has learnt one of a character's secrets without its owner telling them, such as from a letter, a witness or a good guess that was confirmed. It tells nobody anything: narrate how they learn it first.",
		seat.Object(
			seat.List("who", "Who knows it now."),
			seat.Text("whose", "Whose secret it is."),
			seat.Text("secret", "The name it has in the list you're given."),
			seat.Flag("owner_knows", "true if its owner saw that they've found out.")),
		gmTool(t, func(_ *turn, a foundOutArgs) (string, error) {
			who, err := t.people(a.Who)
			if err != nil {
				return "", err
			}
			owner, err := t.people([]string{a.Whose})
			if err != nil {
				return "", err
			}
			named, err := t.secretsNamed(owner[0], []string{a.Name})
			if err != nil {
				return "", err
			}
			e := game.Event{Kind: game.Learnt, Actor: game.GM, Who: who, Owner: owner[0], Reveals: named, SeenBy: []string{game.GM}}
			if a.Aware {
				e.SeenBy = withGM(owner)
			}
			return t.record(e, "Noted.")
		}))
}

// secrets is everything somebody is keeping, from their sheet and from play.
func (t *Table) secrets(id string) []game.Secret {
	s := t.state()
	all := t.Campaign.Secrets(id, s.Past)
	for _, k := range s.Secrets[id] {
		all = game.With(all, k)
	}
	return slices.DeleteFunc(slices.Clone(all), func(k game.Secret) bool { return k.Over })
}

// secretsNamed is what somebody's secrets are called, as they wrote them.
func (t *Table) secretsNamed(id string, names []string) ([]string, error) {
	all := t.secrets(id)
	var found []string
	for _, name := range names {
		i := slices.IndexFunc(all, func(k game.Secret) bool { return game.SameSecret(k.Name, name) })
		if i < 0 {
			return nil, seat.Refuse("There's no secret called %q. They are: %s.", name, strings.Join(called(all), ", "))
		}
		if !slices.Contains(found, all[i].Name) {
			found = append(found, all[i].Name)
		}
	}
	return found, nil
}

func called(all []game.Secret) []string {
	names := []string{}
	for _, k := range all {
		names = append(names, fmt.Sprintf("“%s”", k.Name))
	}
	return names
}

// letSlip is what secrets something gives away, once whoever says it has made up
// their mind to. A person has already done that, and so has a character whose
// owner has just told them which way to lean.
func (t *Table) letSlip(now *turn, id string, a telling, heard []string) ([]string, error) {
	if game.Outside(id) {
		return t.nearlyTells(now, id, a, heard)
	}
	if len(a.Reveals) == 0 {
		return nil, nil
	}
	named, err := t.secretsNamed(id, a.Reveals)
	if err != nil || now.person || now.freely {
		return named, err
	}
	told := t.confided(id)
	var out []outing
	for _, k := range t.secrets(id) {
		news := t.strangersTo(id, k.Name, k.Knows, heard, told)
		if slices.Contains(named, k.Name) && len(news) > 0 {
			names := t.namesTo(id, news)
			worst := slices.ContainsFunc(names, func(name string) bool { return campaign.Named(k.Above, name) })
			out = append(out, outing{k, strings.Join(names, ", "), worst})
		}
	}
	return named, t.weighs(now, id, out, a)
}

// outing is a secret, and the names of those who'd now hear it for the first time.
type outing struct {
	game.Secret
	news  string
	worst bool // one of them is whom it's kept from above all
}

// weighs makes one of the party think before secrets are out, and say what is
// moving them. What they then do is up to them. They're stopped once for all that
// something gives away, not once for each, and not at all if they've said why already,
// unless somebody would hear whom they keep it from above all.
func (t *Table) weighs(now *turn, id string, out []outing, a telling) error {
	saidWhy := a.MovedBy != "" && strings.TrimSpace(a.Because) != ""
	var stakes []string
	for _, o := range out {
		if (!saidWhy || o.worst) && now.once("telling "+o.news+" of "+o.Name) {
			stakes = append(stakes, o.stakes())
		}
	}
	if len(stakes) > 0 {
		if now.torn {
			stakes = append(stakes, "The roll you made doesn't decide this. You do.")
		}
		meant := "do this again and say why in moved_by and because"
		if saidWhy {
			meant = "do this again just as it was"
		}
		return seat.Refuse("Nobody has heard that yet, because of what it gives away.\n\n%s\n\nYou can't take it back, and being asked isn't a reason by itself. How well do you know them, how much do you trust them, and what happens if it goes wrong? With a stranger, or somebody you're at odds with, you'd deny it, lie or change the subject. With a friend it depends on the secret. Do any of those instead, or tell only half. If you do mean to tell them, %s.", strings.Join(stakes, "\n\n"), meant)
	}
	if len(out) > 0 && !saidWhy {
		return seat.Refuse("Say in moved_by and because what's making you tell “%s”, or keep it to yourself.", out[0].Name)
	}
	for _, o := range out {
		if _, err := t.write(game.Event{Kind: game.Inner, Actor: id, Text: fmt.Sprintf("Telling %s “%s”: %s. %s", o.news, o.Name, a.MovedBy, ended(a.Because)), SeenBy: []string{id}}); err != nil {
			return err
		}
	}
	return nil
}

// stakes is what somebody would be giving away, and to whom.
func (o outing) stakes() string {
	lines := []string{fmt.Sprintf("“%s”: %s", o.Name, ended(o.What)), "Why you keep it: " + ended(o.Why)}
	if o.Above != "" {
		lines = append(lines, "Above all from: "+ended(o.Above))
	}
	if o.Would != "" {
		lines = append(lines, "What might make you tell: "+ended(o.Would))
	}
	return strings.Join(append(lines, "Who'd hear, and doesn't know: "+o.news+"."), "\n")
}

// nearlyTells rolls for whether somebody outside the party gives away what
// they've been keeping. Only they learn of the roll.
func (t *Table) nearlyTells(now *turn, id string, a telling, heard []string) ([]string, error) {
	secret := strings.TrimSpace(a.GivesAway)
	if secret == "" {
		return nil, nil
	}
	if tooLong(secret, maxSecret) {
		return nil, seat.Refuse("Say what it gives away in a few words.")
	}
	named := []string{secret}
	if now.freely || (a.Tightly == came && (now.invited || t.state().Cast[id].Tells != "")) || len(t.strangersTo(id, secret, "", heard, t.confided(id))) == 0 {
		return named, nil
	}
	kept := t.state().Keepings[id]
	if kept.Shut {
		return nil, seat.Refuse("You've thought better of telling anybody anything you're keeping until this scene is over, so nobody heard that. Say or do something that gives nothing away. You can think again in another scene.")
	}
	need := wouldTell
	if a.Tightly == never {
		need = neverTells
	}
	need = max(need-easing*kept.Failed, 2)
	rolled := t.Roll.D20(0, dice.Normal)
	e := game.Event{Kind: game.Inner, Actor: id, Text: fmt.Sprintf("Telling “%s”, %d: it comes out.", secret, rolled.Total), Roll: &rolled, SeenBy: []string{id}}
	if rolled.Total < need {
		e.Text = fmt.Sprintf("Telling “%s”, %d: you keep it to yourself.", secret, rolled.Total)
		e.Reveals = named
	}
	if _, err := t.write(e); err != nil {
		return nil, err
	}
	if rolled.Total < need {
		return nil, seat.Refuse("You think better of it, so nobody heard any of that. Deny it, lie, tell them something that gives nothing away, or change the subject. It goes for anything else you're keeping too, until this scene is over.")
	}
	return named, nil
}

// strangersTo is who would hear a secret for the first time, as far as its owner
// can tell.
func (t *Table) strangersTo(owner, secret, knew string, heard []string, told game.State) []string {
	return slices.DeleteFunc(t.noticed(owner, t.state().BeheldAll(owner, heard)), func(who string) bool {
		return slices.Contains(told.Out(owner, secret), who) || campaign.Named(knew, t.namesTo(owner, []string{who})[0])
	})
}

// secretive is what somebody is keeping, as their turn starts.
func (t *Table) secretive(id string) string {
	if tells := t.cameToTell(id); tells != "" {
		return tells
	}
	full, names := t.keeping(id)
	if full != "" && t.heard.again(id, "secrets", full) {
		return "What you're keeping to yourself is as you were last told: " + strings.Join(names, "; ") + ". If anything you say or do would give one away, name it in reveals.\n\n"
	}
	return full
}

// cameToTell is what somebody has come to say, if their conversation hasn't had it
// yet. Whether they've said it since is for them to know: told it again every turn,
// they'd say it again. One that's about to begin has it from asThingsStand.
func (t *Table) cameToTell(id string) string {
	tells := t.state().Cast[id].Tells
	_, talking := t.chairs[id]
	if tells == "" || t.heard.again(id, "tells", tells) || !talking {
		return ""
	}
	return "What you've come here to tell them: " + cameFor(tells)
}

// sameNews is whether two accounts of something to be told are the same one, give or
// take the wording: most of the words in either are in the other.
func sameNews(one, other string) bool {
	these, those := game.Words(one), game.Words(other)
	if len(these) > len(those) {
		these, those = those, these
	}
	shared := 0
	for _, w := range these {
		if slices.Contains(those, w) {
			shared++
		}
	}
	return 3*shared >= 2*len(those) && shared > 0
}

// cameFor is what somebody outside the party came to say.
func cameFor(what string) string {
	return ended(what) + " How you say it, and when, is up to you, and so is what you ask for it." + withoutThinking
}

// couldTell is what the GM thinks somebody might say now. Whether they do is for them:
// told that it's no secret, they'd hand over the one thing they had to lose.
func couldTell(what string) string {
	return ended(what) + " You know that, and you decide whether they hear it. What would you lose by it, and what would you gain? You can tell them all of it or some, want something for it first, put them off or lie." + withoutThinking
}

const withoutThinking = " If you do tell them, and it counts as giving something away, how_tightly is “" + came + "”. Only that is. Whatever else you're keeping, you keep as closely as ever.\n\n"

// keeping is all that somebody is keeping to themselves, and what each thing is
// called.
func (t *Table) keeping(id string) (full string, names []string) {
	all := t.secrets(id)
	if len(all) == 0 {
		return "", nil
	}
	s, told := t.state(), t.confided(id)
	lines := []string{"What you're keeping to yourself. Nobody has to be told any of it. If a stranger gets near one, you put them off, lie, or say something smaller. With a friend, it depends on the secret and what's at stake. If anything you say or do would give one away, name it in reveals:"}
	for _, k := range all {
		names = append(names, "“"+k.Name+"”")
		line := "- “" + k.Name + "”."
		if slices.ContainsFunc(s.Secrets[id], func(mine game.Secret) bool { return game.SameSecret(mine.Name, k.Name) }) {
			line += " " + ended(k.What) + " " + ended(k.Why)
		}
		if k.Above != "" {
			line += " Above all from " + ended(k.Above)
		}
		if out := told.Out(id, k.Name); len(out) > 0 {
			line += " As far as you know, these have learnt it: " + strings.Join(t.namesTo(id, out), ", ") + "."
		} else {
			line += " Nobody is noted as having learnt it from you."
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n") + "\n\n", names
}

func ended(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") {
		return text
	}
	return text + "."
}

// secrecy lists for the GM who is keeping what, and who has learnt it.
func (t *Table) secrecy(s game.State) []string {
	var lines []string
	for _, id := range append(s.Present(), s.Outsiders()...) {
		var parts []string
		for _, k := range t.secrets(id) {
			part := "“" + k.Name + "”"
			if out := s.Out(id, k.Name); len(out) > 0 {
				part += " (" + strings.Join(t.names(out), ", ") + " found out in play)"
			}
			parts = append(parts, part)
		}
		if len(parts) > 0 {
			lines = append(lines, "Kept by "+t.name(id)+": "+strings.Join(parts, "; ")+".")
		}
	}
	return lines
}
