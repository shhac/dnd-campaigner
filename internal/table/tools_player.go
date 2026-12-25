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

// aside is a stage direction written into speech. A word or two between
// asterisks is only emphasis.
var aside = regexp.MustCompile(`\*[^*]*\S\s+\S+\s+\S[^*]*\*`)

const waiting = seat.Refusal("The Game Master has to settle what you just tried. End your turn here.")

type (
	sayArgs struct {
		Text    string   `json:"text"`
		To      []string `json:"to"`
		Mood    string   `json:"mood"`
		KnownAs string   `json:"known_as"`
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
		telling
	}
	tryArgs struct {
		Skill  string    `json:"skill"`
		Doing  string    `json:"doing"`
		Hidden bool      `json:"hidden"`
		Mood   string    `json:"mood"`
		Using  []useArgs `json:"using"`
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
	uses := usingField(character.Sheet.Uses())
	more := append(slices.Clone(uses), tellingFields(id)...)
	return append(t.wardrobe(id),
		t.sayTool(id),
		t.goTool(id),
		t.actTool(id, "Do something that can't fail. One or two sentences, third person, present tense.", more...),
		t.giveTool(id),
		seat.NewTool("try", "Attempt something that might fail. The Game Master settles how it goes, so end your turn afterwards.",
			seat.Object(append([]seat.Field{
				seat.Text("skill", "The skill, ability, saving throw, tool or attack that fits best: "+campaign.Checks()+"."),
				seat.Text("doing", "What you are attempting and how, never how it turns out."), hiddenFlag(), moodField()}, uses...)...),
			during(t, id, playing, func(now *turn, a tryArgs) (string, error) { return t.try(now, id, a) })),
		seat.NewTool("torn", "Roll privately when you honestly can't decide what to do. Nobody else learns that you rolled. Not for whether to tell a secret: only you can decide that.",
			seat.Object(seat.OneOf("over", "Which of your inner conflicts this is.", conflicts...)),
			during(t, id, wondering, func(now *turn, a tornArgs) (string, error) {
				row, ok := character.Sheet.Conflict(a.Over)
				if !ok {
					return "", seat.Refuse("That isn't on your sheet. Choose from: %s", strings.Join(conflicts, "; "))
				}
				now.torn = true
				return t.settleConflict(id, row)
			})),
		t.keepTool(id),
		seat.NewTool("journal", "Write in your private journal. Nobody else ever reads it, the Game Master included.",
			seat.Object(seat.Text("text", "What you want to remember."), lessonField(), wonderingField()),
			during(t, id, recording, func(now *turn, a journalArgs) (string, error) {
				if now.growing {
					return "", seat.Refuse("You've written that already. Choose with grow.")
				}
				if err := needs(a.Text); err != nil {
					return "", err
				}
				lesson := strings.TrimSpace(a.Learnt)
				if len([]rune(lesson)) > maxLesson {
					return "", seat.Refuse("Say what you've learnt in one sentence.")
				}
				return t.record(game.Event{Kind: game.Journal, Actor: id, Text: a.Text, Lesson: lesson, Wondering: t.wonders(id, a.Wondering), SeenBy: []string{id}}, "Written.")
			})),
		t.growTool(id),
		t.passTool(id),
	)
}

func hiddenFlag() seat.Field {
	return seat.Maybe(seat.Flag("hidden", "true if nobody else should notice. The Game Master always knows."))
}

func moodField() seat.Field {
	return seat.Maybe(seat.OneOf("mood", "What your face shows as you do it, to anyone who can see you. Leave out if it shows nothing much.", art.Moods...))
}

func (t *Table) sayTool(id string) seat.Tool {
	fields := []seat.Field{
		seat.Text("text", "Only the words spoken, without quotation marks."),
		seat.Maybe(seat.List("to", "Names, to say it quietly so that only they hear. Leave out to speak normally.")), moodField(),
		seat.Maybe(seat.Text("talking_to", "Only when these words are for yourself, or for an animal or thing that can't answer: which it is, in a few plain words, such as \"herself\" or \"the old mule\". Use say again for words to anyone or anything else.")),
		seat.Maybe(seat.Flag("sung", "true if you sing these words.")),
		seat.Maybe(seat.Flag("shouted", "true if you shout them, so that they're also heard at the places in earshot that you were told of.")),
	}
	fields = append(append(fields, vowingFields()...), tellingFields(id)...)
	if game.Outside(id) {
		fields = append(fields, seat.Maybe(seat.Text("known_as", "Only when these words tell people what to call you: the name you give them, true or not.")))
	}
	return seat.NewTool("say", "Say something aloud, in your character's voice. Everyone with you hears it.",
		seat.Object(fields...),
		during(t, id, playing, func(now *turn, a sayArgs) (string, error) { return t.say(now, id, a) }))
}

func (t *Table) actTool(id, about string, more ...seat.Field) seat.Tool {
	return seat.NewTool("act", about,
		seat.Object(append([]seat.Field{seat.Text("text", "What your character does, as a full sentence that names them."), hiddenFlag(), moodField(), havingField()}, more...)...),
		during(t, id, playing, func(now *turn, a actArgs) (string, error) { return t.act(now, id, a) }))
}

func (t *Table) passTool(id string) seat.Tool {
	return seat.NewTool("pass", "Let the moment go by.", seat.Object(),
		during(t, id, playing, func(*turn, noArgs) (string, error) { return "End your turn here.", nil }))
}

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
	if err := now.allows(a.Text); err != nil {
		return "", err
	}
	if aside.MatchString(a.Text) {
		return "", seat.Refuse("Put only the words spoken in text. Use act for the rest, or to if it's said quietly.")
	}
	if len([]rune(a.Toward)) > maxToward {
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
	if err := t.changeOfSubject(now, id, a.Text); err != nil {
		return "", err
	}
	heard := t.hears(id, a.To)
	if a.Loud {
		heard = append(heard, t.carries(id)...)
	}
	if err := t.unknown(id, a.Toward, heard); err != nil {
		return "", err
	}
	if now.said == maxSaid {
		return "", seat.Refuse("That's plenty for one turn. Let someone answer.")
	}
	vow, err := t.vowed(id, a)
	if err != nil {
		return "", err
	}
	name, err := t.given(id, a.Text, a.KnownAs)
	if err != nil {
		return "", err
	}
	gone, err := t.letSlip(now, id, a.telling, heard)
	if err != nil {
		return "", err
	}
	now.said++
	said, err := t.write(t.voiced(game.Event{Kind: game.Speech, Reveals: gone, Actor: id, Name: name, Text: a.Text, To: a.To, Toward: strings.TrimSpace(a.Toward), Sung: a.Sung, Loud: a.Loud, Mood: a.Mood, SeenBy: heard}))
	if err != nil || len(vow) == 0 {
		return "Said.", err
	}
	return "Said, and it'll be remembered.", t.vow(said, a.Vow, vow)
}

func (t *Table) act(now *turn, id string, a actArgs) (string, error) {
	if err := now.allows(a.Text); err != nil {
		return "", err
	}
	if spoken.MatchString(a.Text) {
		return "", seat.Refuse("Use say for the words, and act for what goes with them.")
	}
	witnesses := t.sees(id, a.Hidden)
	if err := t.unknown(id, a.Text, witnesses); err != nil {
		return "", err
	}
	if now.did == maxDid {
		return "", seat.Refuse("That's plenty for one turn. Let the moment land.")
	}
	had, err := t.having(now, id, a)
	if err != nil {
		return "", err
	}
	if had == "" {
		if err := t.changeOfSubject(now, id, a.Text); err != nil {
			return "", err
		}
	}
	spent, err := t.spends(id, a.Using)
	if err != nil {
		return "", err
	}
	gone, err := t.letSlip(now, id, a.telling, witnesses)
	if err != nil {
		return "", err
	}
	e := t.voiced(game.Event{Kind: game.Action, Reveals: gone, Actor: id, Text: a.Text, Mood: a.Mood, Had: had, SeenBy: witnesses})
	answer, err := t.does(e, a.Hidden, spent, "Done.")
	if err != nil {
		return "", err
	}
	now.did++
	if had != "" {
		how, err := t.digest(id)
		return answer + how, err
	}
	return answer, nil
}

// does records something done and what it used up, if it can go unnoticed when
// it's meant to.
func (t *Table) does(e game.Event, hidden bool, spent []game.Count, answer string) (string, error) {
	if hidden {
		if err := t.hides(e.Actor); err != nil {
			return "", err
		}
	}
	counted, err := t.counted(e.Actor, spent)
	if err != nil {
		return "", err
	}
	if _, err := t.write(e); err != nil {
		return "", err
	}
	if counted != "" {
		answer += " " + counted
	}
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
	spent, err := t.spends(id, a.Using)
	if err != nil {
		return "", err
	}
	e := game.Event{Kind: game.Attempt, Actor: id, Text: a.Doing, Skill: a.Skill, Mood: a.Mood, SeenBy: t.sees(id, a.Hidden)}
	answer, err := t.does(e, a.Hidden, spent, "The Game Master will settle it. End your turn here.")
	if err == nil {
		now.tried = true
	}
	return answer, err
}

// settleConflict rolls on one of a character's own rows. Only they learn of it.
func (t *Table) settleConflict(id string, row campaign.Conflict) (string, error) {
	rolled := t.Roll.D20(0, dice.Normal)
	outcome := fmt.Sprintf("%s, %d: %s.", row.When, rolled.Total, row.For(rolled.Total))
	return t.record(game.Event{Kind: game.Inner, Actor: id, Text: outcome, Roll: &rolled, SeenBy: []string{id}}, outcome)
}
