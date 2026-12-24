// Package recap has a model remind somebody of what happened last time, from
// only what they saw of it.
package recap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	patience = 2 * time.Minute
	// Most is how many pages there can be, and MaxText how many letters are on one.
	Most    = 5
	least   = 2
	MaxText = 280
)

const task = `You write the "previously" at the start of an episode. Somebody is about to go on with a story after some days away, and has forgotten most of it. You are given everything they saw of the last part, in order.

Write three to five short pages with the pages tool:
- Pick what the next part can't be followed without: what somebody wants, what went wrong, what was promised or found out, and by whom. Leave out the rest, however charming.
- Each page is one or two plain sentences, in the past tense, about one moment. Say who people are the first time: "Hepzibah, who owns the yard".
- If you're told that it's for one of the characters, call them "you".
- The last page is about now: where they are, what has to be done and by when, and what nobody knows yet. Ask nothing, and don't guess what comes next.
- Use only what you're given. If it doesn't say why somebody did something, neither do you.`

// Page is one moment of it.
type Page struct {
	Text  string   `json:"text"`
	Place string   `json:"place"`
	Who   []string `json:"who"`
}

// Story is what one person is to be reminded of.
type Story struct {
	For    string   // the character it's for, or nobody for whoever is watching
	Before []string // what they were reminded of at the start of earlier sessions
	Lately []string // what they saw of the last one
	Now    []string // where things stand
	Places []string // everywhere it could be shown
	People []string // and everybody who could be shown there
}

// Writer asks a model, afresh each time.
type Writer struct {
	Opener seat.Opener
	Model  seat.Model
}

type pagesArgs struct {
	Pages []Page `json:"pages"`
}

var tooFew = errors.New("nothing was written")

// Write puts a story into a few pages.
func (w Writer) Write(ctx context.Context, s Story) ([]Page, error) {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	var pages []Page
	tool := seat.NewTool("pages", "Hand in all the pages, in order.",
		seat.Object(seat.Each("pages", "Three to five of them.",
			seat.Text("text", "What it says, in under 240 letters."),
			seat.OneOf("place", "Where it happened, to show behind it.", s.Places...),
			seat.List("who", "Whoever it's about who was there, by exactly these names, three at most: "+strings.Join(s.People, "; ")+"."))),
		func(_ context.Context, a pagesArgs) (string, error) {
			if err := s.takes(a.Pages); err != nil {
				return "", err
			}
			pages = a.Pages
			return "Thank you. That's all.", nil
		})
	open, err := w.Opener.Open(ctx, seat.Spec{Model: w.Model, Instructions: task, Context: func() (string, error) { return "", nil }, Tools: []seat.Tool{tool}})
	if err != nil {
		return nil, err
	}
	defer open.Close()
	if _, err := open.Turn(ctx, s.String()); err != nil && pages == nil {
		return nil, err
	}
	if pages == nil {
		return nil, tooFew
	}
	return pages, nil
}

// takes refuses pages that couldn't be shown.
func (s Story) takes(pages []Page) error {
	if len(pages) < least || len(pages) > Most {
		return seat.Refuse("Hand in three to five pages, all at once.")
	}
	for i, p := range pages {
		if p.Text = strings.TrimSpace(p.Text); p.Text == "" || len([]rune(p.Text)) > MaxText {
			return seat.Refuse("Page %d has %d letters. Keep each to one or two sentences, under 240.", i+1, len([]rune(p.Text)))
		}
		if !slices.Contains(s.Places, p.Place) {
			return seat.Refuse("Page %d: %q isn't one of the places. They are: %s.", i+1, p.Place, strings.Join(s.Places, "; "))
		}
		pages[i].Text = p.Text
		pages[i].Who = slices.DeleteFunc(p.Who, func(name string) bool { return !slices.Contains(s.People, name) })
	}
	return nil
}

func (s Story) String() string {
	who := "It's for somebody watching everyone, so call nobody \"you\"."
	if s.For != "" {
		who = "It's for " + s.For + ", so call them \"you\"."
	}
	parts := []string{who}
	for _, p := range []struct {
		name  string
		lines []string
	}{{"what-they-were-reminded-of-before", s.Before}, {"what-they-saw-last-time", s.Lately}, {"where-things-stand", s.Now}} {
		if len(p.lines) > 0 {
			parts = append(parts, "<"+p.name+">\n"+strings.Join(p.lines, "\n\n")+"\n</"+p.name+">")
		}
	}
	return strings.Join(parts, "\n\n")
}
