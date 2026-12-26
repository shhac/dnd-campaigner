package table

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	maxClad = 120
	// maxSewn is how many outfits one session may have drawn, since each takes nine
	// pictures.
	maxSewn = 3
	// maxTried is how many times one session looks for a picture that would pass for
	// what somebody has put on.
	maxTried = 12
)

type (
	wearArgs struct {
		Outfit string `json:"outfit"`
		Into   string `json:"into"`
		As     string `json:"seen_as"`
	}
	dressArgs struct {
		Who []string `json:"who"`
		wearArgs
	}
	// garb is what somebody has on: the outfit they're drawn in, and what it is in
	// words if that isn't what they were drawn in.
	garb struct{ look, clad, says string }
)

func intoField() seat.Field {
	return seat.Maybe(seat.Brief("into", maxClad, "For anything else: what it is, in a few words, such as \"a borrowed oilskin and boots too big for them\". Only what anybody could see."))
}

// wardrobe lets someone change their clothes, for any they own or can get hold of.
func (t *Table) wardrobe(id string) seat.Tool {
	about, fields := "Change your clothes, or put something on over them, when there's time and a reason to.", []seat.Field{intoField(), guiseField()}
	if owned := t.Gallery.Wardrobe(id); len(owned) > 1 {
		var looks, all []string
		for _, o := range owned {
			looks = append(looks, o.Look)
			all = append(all, fmt.Sprintf("%s, %s (%s)", o.Look, dressed(o), o.Clothes))
		}
		about += " You have these: " + strings.Join(all, "; ") + "."
		fields = append([]seat.Field{seat.Maybe(seat.OneOf("outfit", "Which of those to change into.", looks...))}, fields...)
	}
	return seat.NewTool("wear", about, seat.Object(fields...),
		during(t, id, playing, func(now *turn, a wearArgs) (string, error) { return t.wear(now, id, a) }))
}

func (t *Table) wear(now *turn, id string, a wearArgs) (string, error) {
	if now.tried {
		return "", waiting
	}
	if now.did == maxDid {
		return "", plenty
	}
	if err := t.change(now, id, []string{id}, a); err != nil {
		return "", err
	}
	now.did++
	return "Changed.", nil
}

// dressTool lets the GM change what people have on when time passes, or when
// somebody else sees to it.
func (t *Table) dressTool() seat.Tool {
	about, looks := "", []string{art.Usual}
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
	if len(all) > 0 {
		about = " Besides what they usually wear, they have: " + strings.Join(all, "; ") + "."
	}
	return seat.NewTool("dress", "Change what people have on, when you move time along: into bed, up in the morning, out of the door. They can change by themselves too."+about,
		seat.Object(
			seat.List("who", "Everyone who changes."),
			seat.Maybe(seat.OneOf("outfit", "What they change into, if it's one of theirs.", looks...)), intoField(), guiseField()),
		gmTool(t, func(now *turn, a dressArgs) (string, error) {
			ids, err := t.people(a.Who)
			if err != nil {
				return "", err
			}
			if len(ids) == 0 {
				return "", seat.Refuse("Say who changes.")
			}
			return "Changed.", t.change(now, game.GM, ids, a.wearArgs)
		}))
}

// alreadySaid is how people begin when they're asked what they put on.
var alreadySaid = regexp.MustCompile(`(?i)^(now )?(wearing|dressed in|changed into|in) `)

// clad is what somebody says they put on, tidied up.
func (a wearArgs) clad() (string, error) {
	words := strings.TrimRight(strings.Join(strings.Fields(game.Unquoted(a.Into)), " "), ".")
	words = alreadySaid.ReplaceAllString(words, "")
	switch {
	case words == "" && a.Outfit == "":
		return "", seat.Refuse("Say what goes on: one of the outfits there are, or into for anything else.")
	case tooLong(words, maxClad):
		return "", seat.Refuse("Say what it is in a few words, up to %d letters.", maxClad)
	}
	return words, nil
}

// puts is what somebody would have on after changing. Until there's a picture of
// them in clothes like that, theirs stays as it was.
func (t *Table) puts(s game.State, id, look, clad string) (garb, error) {
	if clad != "" {
		return garb{cmp.Or(s.Fitted[game.Fitting(id, clad)], s.Wearing[id]), clad, "wearing " + clad}, nil
	}
	o, ok := t.Gallery.Outfit(id, look)
	if !ok && look != art.Usual {
		return garb{}, seat.Refuse("%s has nothing like that. They have: %s. Use into for anything else.", t.name(id), strings.Join(t.owned(id), ", "))
	}
	return garb{look: look, says: dressed(cmp.Or(o, art.Outfit{Look: look}))}, nil
}

// change puts people into other clothes. Only those with them see it, so people
// in different places are told apart.
func (t *Table) change(now *turn, by string, ids []string, a wearArgs) error {
	clad, err := a.clad()
	if err != nil {
		return err
	}
	passes, err := t.guise(now, ids, a.As)
	if err != nil {
		return err
	}
	s, into := t.state(), map[string]garb{}
	for _, id := range ids {
		if into[id], err = t.puts(s, id, a.Outfit, clad); err != nil {
			return err
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool {
		if s.Guises[id].As != "" || passes != nil {
			return false
		}
		if clad != "" {
			return strings.EqualFold(s.Clad[id], clad)
		}
		return wearing(s, id) == a.Outfit && s.Clad[id] == ""
	})
	if len(ids) == 0 {
		return seat.Refuse("They're wearing that already.")
	}
	for len(ids) > 0 {
		company, on := s.Beside(ids[0]), into[ids[0]]
		var together, rest []string
		for _, id := range ids {
			if into[id] == on && slices.Contains(company, id) {
				together = append(together, id)
				continue
			}
			rest = append(rest, id)
		}
		if _, err := t.write(game.Event{Kind: game.Dress, Actor: by, Who: together, Look: on.look, Clad: on.clad, Text: on.says, Guise: passes, Name: t.unmasked(together, passes), SeenBy: withGM(perceiving(s, company, by, game.Blinded))}); err != nil {
			return err
		}
		for _, id := range together {
			if err := t.sew(id, clad); err != nil {
				return err
			}
		}
		ids = rest
	}
	return nil
}

// sew has somebody shown in clothes they've put on, if they weren't at once: in
// a picture that would pass for them, or else in a new one if the owner wants that.
// Nothing waits for it, and if it fails their picture stays as it was.
func (t *Table) sew(id, clad string) error {
	s, made := t.state(), game.Fitting(id, clad)
	if clad == "" || s.Past == game.Telling || s.Fitted[made] != "" || t.portraits.tried[made] {
		return nil
	}
	face := t.Gallery.Face(id, s.Faces[id])
	drawn := t.Gallery.Drawn(face)
	if i := slices.IndexFunc(drawn, func(o art.Outfit) bool { return strings.EqualFold(o.Clothes, clad) }); i >= 0 {
		return t.fit(id, face, clad, drawn[i].Look)
	}
	compares := t.Suits != nil && len(drawn) > 0
	usual, known := t.Gallery.Of(face, art.Usual, art.Neutral)
	draws := t.DrawOutfit != nil && known && len(t.portraits.sewn) < maxSewn
	if (!compares && !draws) || len(t.portraits.tried) == maxTried {
		return nil
	}
	t.portraits.tried[made] = true
	if draws { // it has its place until it turns out not to be needed
		t.portraits.sewn[made] = true
	}
	f := art.Fitting{Face: face, Picture: usual.File, Look: fmt.Sprint(art.Worn, len(t.Log.Events())), Clothes: clad, Shows: usual.Shows, From: usual.Made.From, Sum: usual.Made.SHA256}
	if !strings.Contains(face, "/") {
		f.Face = "party/" + face
	}
	t.atADesk(func(ctx context.Context) func() error {
		if compares {
			if i, err := t.Suits(ctx, clad, clothesOf(drawn)); err == nil && i >= 0 {
				return func() error {
					delete(t.portraits.sewn, made)
					return t.fit(id, face, clad, drawn[i].Look)
				}
			}
		}
		if !draws {
			return func() error { return nil }
		}
		err := t.DrawOutfit(ctx, f)
		return func() error {
			if err != nil {
				return t.undrawn(err)
			}
			return t.fit(id, face, clad, f.Look)
		}
	})
	return nil
}

func clothesOf(drawn []art.Outfit) []string {
	var all []string
	for _, o := range drawn {
		all = append(all, o.Clothes)
	}
	return all
}

// fit has somebody shown in an outfit whenever they have these clothes on, unless
// the GM has given them another face meanwhile.
func (t *Table) fit(id, face, clad, look string) error {
	if t.Gallery.Face(id, t.state().Faces[id]) != face {
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Fitted, Actor: game.GM, Who: []string{id}, Look: look, Clad: clad, SeenBy: []string{game.GM}})
	return err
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
		return "in their usual clothes"
	}
	return "dressed " + cmp.Or(o.For, "in something else")
}

// attire is what somebody has on, unless it's what they usually do.
func (t *Table) attire(s game.State, id string) string {
	if clad := s.Clad[id]; clad != "" {
		return clad
	}
	if o, ok := t.Gallery.Outfit(id, wearing(s, id)); ok && o.Look != art.Usual {
		return o.Clothes
	}
	return ""
}

// changed tells somebody that people they're with have changed their clothes.
func (t *Table) changed(to string, e game.Event) string {
	var each []string
	for i, name := range t.namesTo(to, e.Who) {
		o, _ := t.Gallery.Outfit(e.Who[i], e.Look)
		if to == e.Who[i] {
			name = "You"
		}
		each = append(each, be(name)+" now wearing "+cmp.Or(e.Clad, o.Clothes, "something else"))
	}
	if _, fooled := game.InGuise(e.Who[0]); fooled && e.Name != "" {
		each = append(each, "you can see now that it's "+e.Name)
	}
	if e.Guise != nil {
		each = append(each, fmt.Sprintf("people who don't know would take them for %q", e.Guise.As))
	}
	return "[" + strings.Join(each, "; ") + "]"
}

// clothes reminds somebody, as their turn starts, of anyone with them who isn't
// in their usual clothes, which may have changed while they were apart.
func (t *Table) clothes(id string) string {
	s := t.state()
	var odd []string
	if on := t.attire(s, id); on != "" {
		odd = append(odd, "You're in "+on+".")
	}
	if g := s.Guises[id]; g.As != "" {
		odd = append(odd, t.whoKnowsMe(id, g))
	}
	company := t.company(id)
	names := t.namesTo(id, company)
	for i, other := range company {
		if on := t.attire(s, s.Behind(other)); on != "" && other != id {
			odd = append(odd, names[i]+" is in "+on+".")
		}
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
		if clad := s.Clad[id]; clad != "" {
			odd = append(odd, t.name(id)+", wearing "+clad)
		} else if o, ok := t.Gallery.Outfit(id, wearing(s, id)); ok && o.Look != art.Usual {
			odd = append(odd, fmt.Sprintf("%s, %s", t.name(id), dressed(o)))
		}
	}
	if len(odd) == 0 {
		return ""
	}
	return "Not in their usual clothes: " + strings.Join(odd, "; ") + ". Use dress when that should change."
}
