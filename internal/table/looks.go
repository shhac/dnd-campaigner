package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// maxOffered is how many pictures the GM is told of when none is an obvious fit.
const maxOffered = 3

// looksArgs are how someone the GM has made up looks, so that a picture drawn
// for nobody in particular can stand for them.
type looksArgs struct {
	Looks   art.Looks `json:"looks"`
	Picture string    `json:"picture"`
}

func (t *Table) looksFields() []seat.Field {
	if !t.pictured() {
		return nil
	}
	return []seat.Field{
		seat.Maybe(seat.Group("looks", "How they look to a stranger. Required the first time, for someone without a page. No names, and nothing that couldn't be seen.",
			seat.Text("people", "Human, dwarf, half-elf and so on."),
			seat.OneOf("sex", "What a stranger would take them for.", art.Sexes...),
			seat.OneOf("age", "How old they look. Young is up to about 25, grown up to 40, middle-aged up to 60.", art.Ages...),
			seat.Text("build", "Such as: short and stout."),
			seat.Text("hair", "Its colour and how it's worn."),
			seat.Text("skin", "Its colour, and whether it's lined, weathered and so on."),
			seat.Text("clothes", "What they wear, with its main colour."),
			seat.Maybe(seat.Text("striking", "Only if there is something nobody could miss, such as a missing arm.")))),
		seat.Maybe(seat.Text("picture", "Only to change the picture you were told shows them: another you were offered, or "+game.Unlike+".")),
	}
}

// pictured is whether there is any use in asking how people look.
func (t *Table) pictured() bool { return t.Draw != nil || len(t.Gallery.Extras()) > 0 }

// appearance is how someone brought in looks: the picture that will show them,
// if it changes, how they'd describe themselves, and what the GM should know.
type appearance struct {
	look, self, news string
	draw             bool
}

func (t *Table) appearance(id, who string, a looksArgs, made bool) (appearance, error) {
	if _, drawn := t.Gallery.Of(id, art.Usual, art.Neutral); drawn || !t.pictured() {
		return appearance{}, nil
	}
	problem := unseen(a.Looks, who)
	if problem == "" {
		t.portraits.looks[id] = a.Looks
	}
	if a.Picture != "" {
		return t.repicture(id, strings.TrimSpace(a.Picture))
	}
	if t.state().Faces[id] != "" {
		return appearance{}, nil
	}
	if problem != "" {
		if made || a.Looks != (art.Looks{}) {
			return appearance{}, seat.Refuse("%s", problem)
		}
		return appearance{}, nil
	}
	ids, close := t.Gallery.Suiting(a.Looks, t.playedBy(id))
	if close > 0 {
		p, _ := t.Gallery.Extra(ids[0])
		return appearance{look: ids[0], self: p.Description(), news: fmt.Sprintf("The players see this picture of them: %s. Narrate them so. If it's wrong for who they are, use enter again with picture as %q.", p.Description(), game.Unlike)}, nil
	}
	if t.Draw != nil {
		return appearance{self: art.Describe(a.Looks.Shows()), draw: true}, nil
	}
	return appearance{self: art.Describe(a.Looks.Shows()), news: t.offer(ids)}, nil
}

// unseen is what's wrong with a description, if anything is.
func unseen(l art.Looks, who string) string {
	switch {
	case !slices.Contains(art.Sexes, l.Sex) || !slices.Contains(art.Ages, l.Age):
		return fmt.Sprintf("Say how they look, in looks. sex is one of: %s. age is one of: %s.", strings.Join(art.Sexes, ", "), strings.Join(art.Ages, ", "))
	case slices.ContainsFunc([]string{l.People, l.Build, l.Hair, l.Skin, l.Clothes}, func(s string) bool { return strings.TrimSpace(s) == "" }):
		return "Say how they look, in looks: people, sex, age, build, hair, skin and clothes."
	case len(campaign.Spellings(who)) > 0 && campaign.Named(art.Describe(l.Shows()), who):
		return "Nobody can see a name. Leave it out of looks."
	}
	return ""
}

func (t *Table) repicture(id, picture string) (appearance, error) {
	if picture == game.Unlike {
		wanted := appearance{look: game.Unlike, news: "No picture shows them now."}
		if looks, ok := t.portraits.looks[id]; ok {
			wanted.self, wanted.draw = art.Describe(looks.Shows()), t.Draw != nil
		}
		return wanted, nil
	}
	p, ok := t.Gallery.Extra(picture)
	if !ok {
		return appearance{}, seat.Refuse("There is no picture called %s.", picture)
	}
	if t.playedBy(id)(picture) {
		return appearance{}, seat.Refuse("%s has already been someone else in this game.", picture)
	}
	return appearance{look: picture, self: p.Description(), news: "The players see this picture of them: " + p.Description() + ". Narrate them so."}, nil
}

func (t *Table) offer(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	var all []string
	for _, id := range ids[:min(maxOffered, len(ids))] {
		p, _ := t.Gallery.Extra(id)
		all = append(all, id+": "+p.Description())
	}
	return "No picture is an obvious match. If one of these would do as well, use enter again with it as picture, and narrate them so.\n- " + strings.Join(all, "\n- ")
}

// playedBy says which extras have been somebody else in this game. A face the
// players have seen on one person never turns up on another.
func (t *Table) playedBy(id string) func(extra string) bool {
	events := t.Log.Events()
	return func(extra string) bool {
		return slices.ContainsFunc(events, func(e game.Event) bool {
			return (e.Kind == game.Enter || e.Kind == game.Face) && e.Look == extra && !slices.Contains(e.Who, id)
		})
	}
}
