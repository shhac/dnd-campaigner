package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// A turn is a moment at the table, not a chapter.
const (
	maxSaid   = 3
	maxDid    = 3
	maxToward = 60
)

const (
	plenty     = seat.Refusal("That's plenty for one turn. Let the moment land.")
	saidPlenty = seat.Refusal("That's plenty for one turn. Let someone answer.")

	waiting = seat.Refusal("The Game Master has to settle what you just tried. End your turn here.")
)

// sayAlong is for tools that end a turn.
const sayAlong = " To say something as you do it, send say along with this, in the same message: nothing more is heard once you've read the answer."

type (
	sayArgs struct {
		Text    string   `json:"text"`
		To      []string `json:"to"`
		Mood    string   `json:"mood"`
		KnownAs string   `json:"known_as"`
		ItsMe   bool     `json:"its_me"`
		Toward  string   `json:"talking_to"`
		Sung    bool     `json:"sung"`
		Loud    bool     `json:"shouted"`
		vowing
		telling
	}
	actArgs struct {
		Text   string    `json:"text"`
		Hidden bool      `json:"hidden"`
		Mood   string    `json:"mood"`
		Using  []useArgs `json:"using"`
		Having string    `json:"having"`
		Leaves string    `json:"leaves"`
		Makes  string    `json:"makes"`
		Seeks  string    `json:"to_find_out"`

		Healing []healArgs `json:"healing"`
		telling
	}
	tryArgs struct {
		Skill  string    `json:"skill"`
		Doing  string    `json:"doing"`
		Hoping string    `json:"hoping"`
		Hidden bool      `json:"hidden"`
		Mood   string    `json:"mood"`
		Using  []useArgs `json:"using"`

		Healing []healArgs `json:"healing"`
	}
	tornArgs struct {
		Over string `json:"over"`
	}
	textArgs struct {
		Text string `json:"text"`
	}
	noArgs struct{}
)

func (t *Table) playerTools(id string) []seat.Tool {
	character, _ := t.Campaign.Character(id)
	var conflicts []string
	for _, c := range character.Sheet.Conflicts {
		conflicts = append(conflicts, c.When)
	}
	uses := append(usingField(spendable(character)), healingField(character)...)
	more := append(append(slices.Clone(uses), soughtField()), tellingFields(id)...)
	return append(slices.Concat(t.thinkTools(id), t.readyTools(id)),
		t.wardrobe(id),
		t.sayTool(id),
		t.goTool(id),
		t.waitTool(id),
		t.actTool(id, "Do something that can't fail. One or two sentences, third person, present tense.", more...),
		t.giveTool(id),
		t.takeTool(id),
		seat.NewTool("try", "Attempt something that might fail. The Game Master settles how it goes, so end your turn afterwards."+sayAlong,
			seat.Object(append([]seat.Field{
				seat.Text("skill", "The skill, ability, saving throw, tool or attack that fits best: "+campaign.Checks()+"."),
				seat.Text("doing", "What you are attempting and how, never how it turns out. Everybody there is given these words, so put only what they could see or hear."),
				seat.Maybe(seat.Text("hoping", "What you want to come of it, such as what somebody is to believe. Only the Game Master is told.")), hiddenFlag(), moodField()}, uses...)...),
			during(t, id, playing, func(now *turn, a tryArgs) (string, error) { return t.try(now, id, a) })),
		seat.NewTool("torn", "Roll privately when you honestly can't decide what to do. Nobody else learns that you rolled. Not for whether to tell a secret: only you can decide that.",
			seat.Object(seat.OneOf("over", "Which of your inner conflicts this is.", conflicts...)),
			during(t, id, wondering, func(now *turn, a tornArgs) (string, error) {
				row, ok := character.Sheet.Conflict(a.Over)
				if !ok {
					return "", seat.Refuse("That isn't on your sheet. Choose from: %s", strings.Join(conflicts, "; "))
				}
				now.torn = true
				return t.settleConflict(id, row, "")
			})),
		t.keepTool(id),
		t.journalTool(id),
		t.growTool(id),
		t.reactTool(id),
		t.passTool(id),
	)
}

func hiddenFlag() seat.Field {
	return seat.Maybe(seat.Flag("hidden", "true if nobody else should notice. The Game Master always knows."))
}

func moodField() seat.Field {
	return seat.Maybe(seat.OneOf("mood", "What your face shows as you do it, to anyone who can see you. Being hurt is by what somebody said or did, and being injured is in the body. Leave out if it shows nothing much.", art.Moods...))
}

func (t *Table) sayTool(id string) seat.Tool {
	fields := []seat.Field{
		seat.Text("text", "Only the words spoken, without quotation marks. Most lines need nothing else. Now and then, where a pause or some small thing that others would see says what the words don't, you can put it among them between asterisks: My father. *He looks at the clock.* Never mind. At most two in a line, of a few words each, and not in one line after another, even if it's a habit of yours. Use act for anything that matters by itself."),
		seat.Maybe(seat.List("to", "Names, to say it quietly so that only they hear. Leave out to speak normally.")), moodField(),
		seat.Maybe(seat.Brief("talking_to", maxToward, "Only when these words are for yourself, or for an animal or thing that can't answer: which it is, in a few plain words, such as \"herself\" or \"the old mule\". Use say again for words to anyone or anything else.")),
		seat.Maybe(seat.Flag("sung", "true if you sing these words.")),
		seat.Maybe(seat.Flag("shouted", "true if you shout them, so that they're also heard at the places in earshot that you were told of.")),
	}
	fields = append(append(fields, vowingFields()...), tellingFields(id)...)
	if game.Outside(id) {
		fields = append(fields, seat.Maybe(seat.Text("known_as", "Only when these words tell people what to call you: the name you give them, true or not.")))
	} else {
		fields = append(fields, seat.Maybe(seat.Flag("its_me", "Only while you're in disguise: true if these words tell whoever hears them who you really are.")))
	}
	return seat.NewTool("say", "Say something aloud, in your character's voice. Everyone with you hears it.",
		seat.Object(fields...),
		during(t, id, playing, func(now *turn, a sayArgs) (string, error) { return t.say(now, id, a) }))
}

func (t *Table) actTool(id, about string, more ...seat.Field) seat.Tool {
	return seat.NewTool("act", about,
		seat.Object(append([]seat.Field{seat.Text("text", "What your character does, as a full sentence that names them."), hiddenFlag(), moodField(), havingField(), leavingField(), makingField()}, more...)...),
		during(t, id, playing, func(now *turn, a actArgs) (string, error) { return t.act(now, id, a) }))
}

func (t *Table) passTool(id string) seat.Tool {
	return seat.NewTool("pass", "Let the moment go by.", seat.Object(),
		during(t, id, answering, func(*turn, noArgs) (string, error) { return "End your turn here.", nil }))
}

// tooLong is whether something is well over its limit. Models can't count letters, so
// one that's nearly right is let through.
func tooLong(text string, most int) bool { return len([]rune(text)) > most+most/4 }

func needs(text string) error {
	switch len([]rune(strings.TrimSpace(text))) {
	case 0:
		return seat.Refuse("There was nothing in it.")
	case 1:
		return seat.Refuse("That was only one letter. Say what you mean in a few words.")
	}
	return nil
}

func (t *Table) say(now *turn, id string, a sayArgs) (string, error) {
	if err := now.allowsWords(a.Text); err != nil {
		return "", err
	}
	words, directed := spokenOnly(a.Text)
	if words == "" {
		return "", seat.Refuse("Put only the words spoken in text. Use act for the rest, or to if it's said quietly.")
	}
	a.Text = words
	if tooLong(a.Toward, maxToward) {
		return "", seat.Refuse("Say who or what you're talking to in a few words.")
	}
	if len(a.To) > 0 && a.Toward != "" {
		return "", seat.Refuse("Use to for people, or talking_to for something that can't answer, but not both.")
	}
	if len(a.To) > 0 && a.Loud {
		return "", seat.Refuse("Everyone hears a shout. Leave out to, or don't shout.")
	}
	if err := t.tellAbsent(now, id, a); err != nil {
		return "", err
	}
	heard := t.hears(id, a.To)
	if a.Loud {
		heard = append(heard, t.carries(id)...)
	}
	a.Text = t.modestlyAmid(id, a.Text, heard)
	aloud := a
	aloud.Text = game.Said(a.Text, " ")
	if err := t.unknown(id, a.Toward, heard); err != nil {
		return "", err
	}
	if now.said == maxSaid {
		return "", saidPlenty
	}
	vow, err := t.vowed(id, aloud)
	if err != nil {
		return "", err
	}
	name, err := t.given(id, aloud.Text, a.KnownAs)
	if err != nil {
		return "", err
	}
	if t.Campaign.InParty(id) {
		if name, err = t.reveals(now, id, aloud, heard); err != nil {
			return "", err
		}
	}
	gone, err := t.letSlip(now, id, a.telling, heard)
	if err != nil {
		return "", err
	}
	now.said++
	said, err := t.write(t.voiced(game.Event{Kind: game.Speech, Reveals: gone, Actor: id, Name: name, Text: a.Text, To: a.To, Toward: strings.TrimSpace(a.Toward), Sung: a.Sung, Loud: a.Loud, Mood: a.Mood, SeenBy: heard, Unseen: t.unsighted(id, heard)}))
	directed += t.fidgets(id)
	if err != nil || len(vow) == 0 {
		return "Said." + directed, err
	}
	return "Said, and it'll be remembered." + directed, t.vow(said, a.Vow, vow)
}

func (t *Table) act(now *turn, id string, a actArgs) (string, error) {
	if err := now.allows(a.Text); err != nil {
		return "", err
	}
	if spoken.MatchString(a.Text) && !written.MatchString(a.Text) {
		return "", seat.Refuse("Use say for the words, and act for what goes with them.")
	}
	if now.did == maxDid {
		return "", plenty
	}
	if err := t.leaving(a.Leaves); err != nil {
		return "", err
	}
	if tooLong(a.Seeks, maxSought) {
		return "", seat.Refuse("Say in to_find_out what you want to know in a sentence.")
	}
	thing, err := t.making(id, a.Makes)
	if err != nil {
		return "", err
	}
	hidden, err := t.sneaks(now, id, a.Hidden)
	if err != nil {
		return "", err
	}
	witnesses := t.sees(id, hidden)
	a.Text = t.modestly(id, a.Text, witnesses)
	paid, err := t.prices(id, a.Using, a.Healing)
	if err != nil {
		return "", err
	}
	gone, err := t.letSlip(now, id, a.telling, witnesses)
	if err != nil {
		return "", err
	}
	had := t.having(id, a)
	e := t.voiced(game.Event{Kind: game.Action, Reveals: gone, Actor: id, Text: a.Text, Hope: strings.TrimSpace(a.Seeks), Mood: a.Mood, Had: had, SeenBy: witnesses})
	done := "Done."
	if seeking(e) && t.Campaign.InParty(id) {
		done += " The Game Master will tell you what you find."
	}
	answer, err := t.does(e, hidden, paid, done)
	if err != nil {
		return "", err
	}
	now.did++
	if err := t.made(id, thing, witnesses); err != nil {
		return "", err
	}
	if err := t.remains(id, a.Leaves, hidden); err != nil {
		return "", err
	}
	if had != "" {
		how, err := t.fed(id, "You", had)
		return answer + how, err
	}
	return answer, nil
}

// does records something done, what it used up and what that did.
func (t *Table) does(e game.Event, hidden bool, paid price, answer string) (string, error) {
	e.Spared = t.spared(paid.mends)
	counted, err := t.counted(e.Actor, paid.counts)
	if err != nil {
		return "", err
	}
	if _, err := t.write(e); err != nil {
		return "", err
	}
	if counted != "" {
		answer += " " + counted
	}
	t.pays(e, paid)
	mended, err := t.mend(e.Actor, paid.mends, hidden)
	if err != nil {
		return "", err
	}
	answer += mended
	if hidden {
		answer += t.hid(e.Actor)
	}
	return answer, nil
}

func (t *Table) try(now *turn, id string, a tryArgs) (string, error) {
	if err := now.allows(a.Doing); err != nil {
		return "", err
	}
	character, _ := t.Campaign.Character(id)
	if _, err := character.Sheet.Modifier(a.Skill); err != nil {
		return "", seat.Refuse("%v", err)
	}
	paid, err := t.prices(id, a.Using, a.Healing)
	if err != nil {
		return "", err
	}
	hidden, err := t.sneaks(now, id, a.Hidden)
	if err != nil {
		return "", err
	}
	e := game.Event{Kind: game.Attempt, Actor: id, Text: a.Doing, Hope: strings.TrimSpace(a.Hoping), Skill: a.Skill, Mood: a.Mood, SeenBy: t.sees(id, hidden)}
	if givesItselfAway(e) && !t.sits(id) && now.once("saying what a trick is for") {
		return "", seat.Refuse("Everybody there is given doing as you wrote it, so they'd be told what you're after. Put only what they could see or hear in it, and the rest in hoping. If that's how you meant it, send it again.")
	}
	answer, err := t.does(e, hidden, paid, "The Game Master will settle it. End your turn here.")
	if err == nil {
		now.tried = true
	}
	return answer, err
}

// guileful are the skills that stop working on somebody who's told what they're for.
var guileful = []string{"deception", "sleight of hand", "persuasion", "intimidation", "performance"}

// tellsWhy is words that say what something is meant to do to somebody.
var tellsWhy = regexp.MustCompile(`(?i)\b(?:so (?:that|as to)|in (?:the )?hopes?|hop(?:es|ing)|(?:mean|want)(?:s|ing)? (?:[\w’']+ ){1,6}to|believes?)\b`)

// givesItselfAway is whether somebody is trying to get something past others in words
// that tell them so.
func givesItselfAway(e game.Event) bool {
	return e.Hope == "" && len(e.Others()) > 0 && slices.Contains(guileful, strings.ToLower(e.Skill)) && tellsWhy.MatchString(e.Text)
}

// settleConflict rolls on one of somebody's inner conflicts, about something in
// particular if the GM has asked them. Only they learn of it.
func (t *Table) settleConflict(id string, row campaign.Conflict, about string) (string, error) {
	rolled := t.Roll.D20(0, dice.Normal)
	over := row.When
	if about = strings.TrimSpace(about); about != "" {
		over += " (" + strings.TrimSuffix(about, ".") + ")"
	}
	outcome := fmt.Sprintf("%s, %d: %s.", over, rolled.Total, row.For(rolled.Total))
	return t.record(game.Event{Kind: game.Inner, Actor: id, Text: outcome, Roll: &rolled, SeenBy: []string{id}}, outcome)
}
