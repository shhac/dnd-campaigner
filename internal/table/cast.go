package table

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxCues is how often the GM can cue people in one turn, so that two of
	// them don't play a scene at the party.
	maxCues = 5
	// cueLimit is how long someone outside the party may take. The GM is kept
	// waiting meanwhile.
	cueLimit = 90 * time.Second
)

type (
	enterArgs struct {
		Who     string   `json:"who"`
		As      string   `json:"as"`
		Brief   string   `json:"brief"`
		Place   string   `json:"place"`
		Unaware []string `json:"hasnt_noticed"`
		Tells   string   `json:"here_to_tell"`
		introArgs
		looksArgs
	}
	cueArgs struct {
		Who    string `json:"who"`
		Prompt string `json:"prompt"`
		Won    bool   `json:"won_over"`
		Tells  string `json:"here_to_tell"`
	}
	exitArgs struct {
		Who string `json:"who"`
	}
)

// castGMTools let the GM bring in people who then speak for themselves.
func (t *Table) castGMTools() []seat.Tool {
	whom := []seat.Field{
		seat.Text("who", "Who they are, by name if they have one. Only you and their player see this."),
		seat.Maybe(seat.Text("as", "What the party would call them now. Use a description until they've learnt the name.")),
		seat.Maybe(seat.Text("brief", "What they know, want, hide and sound like, spoken to them as \"you\". This, what everyone knows, and their own page in cast/ if they have one, is all they have. Required for someone without a page.")),
		seat.Maybe(seat.Text("place", "Where they are. Leave out if they are with the party.")),
		seat.Maybe(seat.List("hasnt_noticed", "Anyone of the party who is there without this person having noticed. Leave out if there's nobody.")),
		seat.Maybe(seat.Text("here_to_tell", "What they've come to tell the party, in a few words, if that's why they're in the scene: the job, the warning, the bad news. They can say it without thinking twice. Anything else they're keeping, they may think better of telling.")),
	}
	return []seat.Tool{
		seat.NewTool("enter", "Bring someone outside the party into play, with a player of their own who speaks and acts for them. Use it again to tell them more, or when the party learns what to call them.",
			seat.Object(slices.Concat(whom, introFields(), t.looksFields())...),
			gmTool(t, t.enter)),
		seat.NewTool("cue", "Give someone you've brought in a moment to speak or act, and hear what they do. They've seen and heard what happened around them.",
			seat.Object(
				seat.Text("who", "Who."),
				seat.Text("prompt", "What is in front of them, in a sentence. Only they see this. Say what they notice or feel, not what to say."),
				seat.Maybe(seat.Flag("won_over", "true if the party has earned or forced the truth out of them, as with a check that went well. Otherwise they may think better of telling a secret.")),
				seat.Maybe(seat.Text("here_to_tell", "Something they could tell now, in a few words, if the party doesn't have to earn it. It's put to them as their choice: they may tell it, want something for it, or hold it back, so listen for what they do say. Nothing else they're keeping comes any easier."))),
			vetted(t, t.cued, t.cue)),
		seat.NewTool("exit", "Let someone you brought in go, once they've left the story for now.",
			seat.Object(seat.Text("who", "Who.")),
			gmTool(t, t.exit)),
	}
}

func (t *Table) castTools(id string) []seat.Tool {
	return append(t.thinkTools(id),
		t.sayTool(id),
		t.goTool(id),
		t.actTool(id, "Do something. One or two sentences, third person, present tense. If it might fail, describe only the attempt, and the Game Master says how it goes.", tellingFields(id)...),
		t.giveTool(id),
		t.takeTool(id),
		t.journalTool(id),
		t.passTool(id),
	)
}

func (t *Table) enter(now *turn, a enterArgs) (string, error) {
	n, err := t.newcomer(strings.TrimSpace(a.Who), strings.TrimSpace(a.As), strings.TrimSpace(a.Brief))
	if err != nil {
		return "", err
	}
	place, err := t.placeFor(a.Place, n.before, t.state())
	if err != nil {
		return "", err
	}
	unnoticed, err := t.people(a.Unaware)
	if err != nil {
		return "", err
	}
	if err := t.introducible(n.id, n.as, a.introArgs); err != nil {
		return "", err
	}
	looks, err := t.appearance(n.id, n.name, a.looksArgs, !n.returning && len(n.pages) == 0)
	if err != nil {
		return "", err
	}
	if looks.self != "" {
		n.brief = strings.TrimSpace(n.brief + "\n\nHow you look: " + looks.self + ".")
	}
	if _, err := t.write(game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{n.id}, Name: n.name, Voice: n.as, Place: place, Look: looks.look, Text: n.brief, Tells: cmp.Or(strings.TrimSpace(a.Tells), n.before.Tells), Unnoticed: unnoticed, SeenBy: []string{game.GM, n.id}}); err != nil {
		return "", err
	}
	if err := t.introduced(n.id, a.introArgs, t.introducedTo(n.id, nil)); err != nil {
		return "", err
	}
	if looks.draw {
		t.commission(n.id)
	}
	if n.returning {
		return strings.TrimSpace(fmt.Sprintf("%s is known as %q, at %s. %s", n.name, n.as, place, looks.news)), nil
	}
	parts := []string{fmt.Sprintf("%s is in play, known as %q, at %s. Narrate what the party sees, then cue them.", n.name, n.as, place)}
	if looks.news != "" {
		parts = append(parts, looks.news)
	}
	for _, d := range n.pages {
		if slices.Contains(now.read, d.Path) {
			continue
		}
		parts = append(parts, t.document(game.GM, d))
	}
	return strings.Join(parts, "\n\n"), nil
}

// newcomer is somebody the GM is bringing into play, or bringing back.
type newcomer struct {
	id, name  string
	as, brief string
	before    game.Role // what they were, if they're returning
	returning bool
	pages     []campaign.Doc
}

// newcomer refuses anybody who can't come in like this.
func (t *Table) newcomer(who, as, brief string) (newcomer, error) {
	if campaign.Slug(who) == "" {
		return newcomer{}, seat.Refuse("Say who.")
	}
	for _, name := range []string{who, as} {
		if t.Campaign.Answers(name) {
			return newcomer{}, seat.Refuse("Someone in the party goes by %s, and only their player speaks for them. If this is someone else, use a fuller name.", name)
		}
	}
	id, name, err := t.identify(who)
	if err != nil {
		return newcomer{}, err
	}
	s := t.state()
	inner, _ := game.InCast(id)
	before, returning := s.Cast[id]
	n := newcomer{id: id, name: name, as: cmp.Or(as, before.Called), brief: brief, before: before, returning: returning, pages: t.Campaign.PersonForGM(inner, s.Past)}
	if n.as == "" {
		return n, seat.Refuse("Say in as what the party would call them.")
	}
	if s.Past == game.Telling && !t.Campaign.InPrologue(inner) {
		return n, seat.Refuse("%s isn't in the prologue. Their page knows what comes later.", name)
	}
	if brief == "" && !returning && len(n.pages) == 0 {
		return n, seat.Refuse("%s has no page in cast/, so say in brief who they are, what they know and what they want.", who)
	}
	for other, role := range s.Cast {
		if other != id && strings.EqualFold(role.Called, n.as) {
			return n, seat.Refuse("%s is already called %q. Tell them apart.", role.Name, n.as)
		}
	}
	return n, nil
}

// identify matches a name with someone already in play or a page in cast/, and
// otherwise makes someone new of it.
func (t *Table) identify(who string) (id, name string, err error) {
	if id, ok := t.inCast(who); ok {
		return id, t.state().Cast[id].Name, nil
	}
	switch people := t.Campaign.People(who); len(people) {
	case 0:
		return game.CastID(campaign.Slug(who)), who, nil
	case 1:
		return game.CastID(people[0].ID), people[0].Name, nil
	default:
		var all []string
		for _, p := range people {
			all = append(all, p.Name)
		}
		return "", "", seat.Refuse("%s could be any of: %s", who, strings.Join(all, ", "))
	}
}

func (t *Table) placeFor(asked string, before game.Role, s game.State) (string, error) {
	if strings.TrimSpace(asked) != "" {
		return t.samePlace(asked), nil
	}
	if before.Place != "" {
		return before.Place, nil
	}
	if !s.Together() {
		return "", seat.Refuse("The party is split up, so say in place who they are with: %s.", strings.Join(places(s), ", or "))
	}
	return places(s)[0], nil
}

// cueable is whom the GM means to cue, or why they can't be cued just now.
func (t *Table) cueable(now *turn, a cueArgs) (string, error) {
	id, ok := t.inCast(a.Who)
	if !ok {
		return "", seat.Refuse("%s isn't in play. Bring them in with enter first.", a.Who)
	}
	if err := needs(a.Prompt); err != nil {
		return "", err
	}
	if err := now.stillUnsaid(); err != nil {
		return "", err
	}
	if now.cues == maxCues {
		return "", seat.Refuse("That's plenty from them for now. Hand over, so the party can answer.")
	}
	if t.state().Helpless(id) {
		return "", seat.Refuse("%s can't do anything just now.", t.name(id))
	}
	if !t.withinHearing(id) {
		if err := t.tooSoon(now, id); err != nil {
			return "", err
		}
		t.cutTo(id)
	}
	if err := t.oriented(id); err != nil {
		return "", err
	}
	if err := t.unheard(now, fromThem(id)); err != nil {
		return "", err
	}
	return id, t.unopened()
}

// cue gives someone outside the party a turn inside the GM's own, so that what
// they do can be answered in the same breath.
func (t *Table) cue(ctx context.Context, a cueArgs) (string, error) {
	var gm *turn
	id, err := gmTool(t, func(now *turn, a cueArgs) (string, error) {
		id, err := t.cueable(now, a)
		if err != nil {
			return "", err
		}
		now.cues++
		now.nested.Add(1)
		gm = now
		return t.record(game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{id}, Text: a.Prompt, SeenBy: []string{game.GM, id}}, id)
	})(ctx, a)
	if gm == nil {
		return "", err
	}
	defer gm.nested.Done()
	if err != nil {
		return "", err
	}
	before := len(t.Log.Events())
	asks, reminder := t.asks(id)
	tells := strings.TrimSpace(a.Tells)
	switch {
	case tells == "":
	case sameNews(tells, t.state().Cast[id].Tells): // which they have already, or are about to
		asks = "This could be your moment to tell them what you came here to.\n\n" + asks
	default:
		asks = "Something you could tell them now: " + couldTell(tells) + asks
	}
	t.Thinking(id)
	defer t.Thinking(game.GM)
	if _, err := t.take(gm.ctx, &turn{who: id, freely: a.Won, invited: tells != ""}, asks, reminder); err != nil {
		t.fail(gm, err)
		return "", err
	}
	var done []string
	for _, e := range t.Log.Events()[before:] {
		if told := t.tell(game.GM, e); told != "" && e.Witnessed(game.GM) {
			done = append(done, told)
		}
	}
	if len(done) == 0 {
		return t.name(id) + " lets the moment go by.", nil
	}
	return strings.Join(done, "\n\n"), nil
}

func (t *Table) exit(now *turn, a exitArgs) (string, error) {
	id, ok := t.inCast(a.Who)
	if !ok {
		return "", seat.Refuse("%s isn't in play.", a.Who)
	}
	if err := t.unheard(now, fromThem(id)); err != nil {
		return "", err
	}
	name := t.name(id)
	place, _ := t.state().Where(id)
	if err := t.passing([]string{id}, place, true); err != nil {
		return "", err
	}
	if _, err := t.write(game.Event{Kind: game.Exit, Actor: game.GM, Who: []string{id}, Voice: name, SeenBy: []string{game.GM, id}}); err != nil {
		return "", err
	}
	t.going = append(t.going, id)
	return name + " is out of play. They will remember this if you bring them back.", nil
}
