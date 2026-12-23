package table

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

type (
	wearArgs struct {
		Outfit string `json:"outfit"`
	}
	dressArgs struct {
		Who    []string `json:"who"`
		Outfit string   `json:"outfit"`
	}
)

// wardrobe lets someone change their clothes, if they've been drawn in others.
func (t *Table) wardrobe(id string) []seat.Tool {
	owned := t.Gallery.Wardrobe(id)
	if len(owned) < 2 {
		return nil
	}
	var looks, all []string
	for _, o := range owned {
		looks = append(looks, o.Look)
		all = append(all, fmt.Sprintf("%s, %s (%s)", o.Look, dressed(o), o.Clothes))
	}
	return []seat.Tool{
		seat.NewTool("wear", "Change your clothes, when there's time and a reason to. This is everything you have: "+strings.Join(all, "; ")+".",
			seat.Object(seat.OneOf("outfit", "What to change into.", looks...)),
			during(t, id, playing, func(now *turn, a wearArgs) (string, error) { return t.wear(now, id, a) })),
	}
}

func (t *Table) wear(now *turn, id string, a wearArgs) (string, error) {
	if now.tried {
		return "", waiting
	}
	if now.did == maxDid {
		return "", seat.Refuse("That's plenty for one turn. Let the moment land.")
	}
	if err := t.change(id, []string{id}, a.Outfit); err != nil {
		return "", err
	}
	now.did++
	return "Changed.", nil
}

// dressingTools let the GM change what people have on when time passes, in a
// campaign where any of the party has been drawn in more than one thing.
func (t *Table) dressingTools() []seat.Tool {
	looks := []string{art.Usual}
	var all []string
	for _, c := range t.Campaign.Party {
		var others []string
		for _, o := range t.Gallery.Wardrobe(c.ID) {
			if o.Look == art.Usual {
				continue
			}
			others = append(others, fmt.Sprintf("%s (%s)", o.Look, dressed(o)))
			if !slices.Contains(looks, o.Look) {
				looks = append(looks, o.Look)
			}
		}
		if len(others) > 0 {
			all = append(all, c.Name+": "+strings.Join(others, ", "))
		}
	}
	if len(all) == 0 {
		return nil
	}
	return []seat.Tool{
		seat.NewTool("dress", "Change what people have on, when you move time along: into bed, up in the morning, out of the door. They can change by themselves too. Besides what they usually wear, they have: "+strings.Join(all, "; ")+".",
			seat.Object(
				seat.List("who", "Everyone who changes."),
				seat.OneOf("outfit", "What they change into.", looks...)),
			gmTool(t, func(_ *turn, a dressArgs) (string, error) {
				ids, err := t.people(a.Who)
				if err != nil {
					return "", err
				}
				if len(ids) == 0 {
					return "", seat.Refuse("Say who changes.")
				}
				return "Changed.", t.change(game.GM, ids, a.Outfit)
			})),
	}
}

// change puts people into other clothes. Only those with them see it, so people
// in different places are told apart.
func (t *Table) change(by string, ids []string, look string) error {
	s := t.state()
	for _, id := range ids {
		if _, ok := t.Gallery.Outfit(id, look); !ok {
			return seat.Refuse("%s has nothing like that. They have: %s.", t.name(id), strings.Join(t.owned(id), ", "))
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return wearing(s, id) == look })
	if len(ids) == 0 {
		return seat.Refuse("They're wearing that already.")
	}
	for len(ids) > 0 {
		company := s.Beside(ids[0])
		o, _ := t.Gallery.Outfit(ids[0], look)
		var together, rest []string
		for _, id := range ids {
			if theirs, _ := t.Gallery.Outfit(id, look); slices.Contains(company, id) && theirs.For == o.For {
				together = append(together, id)
				continue
			}
			rest = append(rest, id)
		}
		if _, err := t.Log.Record(game.Event{Kind: game.Dress, Actor: by, Who: together, Look: look, Text: dressed(o), SeenBy: withGM(company)}); err != nil {
			return err
		}
		ids = rest
	}
	return nil
}

func (t *Table) owned(id string) []string {
	looks := []string{art.Usual}
	for _, o := range t.Gallery.Wardrobe(id) {
		if o.Look != art.Usual {
			looks = append(looks, o.Look)
		}
	}
	return looks
}

func wearing(s game.State, id string) string { return cmp.Or(s.Wearing[id], art.Usual) }

// dressed is what an outfit is for.
func dressed(o art.Outfit) string {
	if o.Look == art.Usual {
		return "dressed as usual"
	}
	return "dressed " + cmp.Or(o.For, "in something else")
}

// changed tells somebody that people they're with have changed their clothes.
func (t *Table) changed(to string, e game.Event) string {
	var each []string
	for i, name := range t.namesTo(to, e.Who) {
		o, _ := t.Gallery.Outfit(e.Who[i], e.Look)
		each = append(each, fmt.Sprintf("%s %s %s", subject(to, e.Who[i], name), e.Text, about(o)))
	}
	return "[" + strings.Join(each, "; ") + "]"
}

func subject(to, id, name string) string {
	if to == id {
		return "You're now"
	}
	return name + " is now"
}

func about(o art.Outfit) string {
	if o.Clothes == "" {
		return ""
	}
	return "in " + o.Clothes
}

// clothes reminds somebody, as their turn starts, of anyone with them who isn't
// in their usual clothes, which may have changed while they were apart.
func (t *Table) clothes(id string) string {
	s := t.state()
	var odd []string
	beside := s.Beside(id)
	names := t.namesTo(id, beside)
	for i, other := range beside {
		o, ok := t.Gallery.Outfit(other, wearing(s, other))
		if !ok || o.Look == art.Usual {
			continue
		}
		if other == id {
			odd = append(odd, "You're in "+o.Clothes+".")
			continue
		}
		odd = append(odd, names[i]+" is in "+o.Clothes+".")
	}
	if len(odd) == 0 {
		return ""
	}
	return strings.Join(odd, " ") + "\n\n"
}

// oddlyDressed reminds the GM who isn't in their usual clothes, so that nobody
// goes to a battle in a nightshirt by mistake.
func (t *Table) oddlyDressed(present []string) string {
	s := t.state()
	var odd []string
	for _, id := range present {
		if o, ok := t.Gallery.Outfit(id, wearing(s, id)); ok && o.Look != art.Usual {
			odd = append(odd, fmt.Sprintf("%s, %s", t.name(id), dressed(o)))
		}
	}
	if len(odd) == 0 {
		return ""
	}
	return "Not in their usual clothes: " + strings.Join(odd, "; ") + ". Use dress when that should change."
}
