package design

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// atOnce is how many fresh readers are at work at a time.
const atOnce = 4

// reading is everything one person's player would be given from the draft.
type reading struct{ who, text string }

// readings is one for each person the draft adds. They are never put together,
// because no player gets to compare them.
func (d *designer) readings(design *campaign.Campaign) ([]reading, error) {
	files, err := d.desk.files()
	if err != nil {
		return nil, err
	}
	drafted := func(file string) bool { return slices.Contains(files, file) }
	var looks []campaign.Doc
	for _, c := range design.Party {
		if drafted("party/" + c.ID + "/appearance.md") {
			looks = append(looks, design.Appearance(c.ID))
		}
	}
	var all []reading
	for _, c := range design.Party {
		if drafted("party/" + c.ID + "/sheet.md") {
			all = append(all, reading{c.Name, joined(append(played(design, c.ID), looks...))})
		}
	}
	if len(all) == 0 && d.Kind == Campaign {
		all = append(all, reading{"anyone in the party", joined(design.ForParty())})
	}
	for _, p := range design.Cast {
		if drafted("cast/" + p.ID + ".md") {
			all = append(all, reading{p.Name, joined(design.ForPerson(p.ID, game.Untold))})
		}
	}
	return all, nil
}

// played is what a character's player has at any time in a game, whether or not
// its prologue is played.
func played(design *campaign.Campaign, id string) []campaign.Doc {
	docs := design.ForPlayer(id, game.Untold)
	for _, d := range design.ForPlayer(id, game.Telling) {
		if !slices.Contains(docs, d) {
			docs = append(docs, d)
		}
	}
	return docs
}

func joined(docs []campaign.Doc) string {
	var parts []string
	for _, doc := range docs {
		parts = append(parts, doc.Text)
	}
	return strings.Join(parts, "\n\n")
}

// examine has each reading looked over by someone who knows nothing else. One
// that hasn't changed since it was last read is left out.
func (d *designer) examine(ctx context.Context, all []reading) (string, error) {
	fresh := slices.DeleteFunc(slices.Clone(all), func(r reading) bool { return d.examined[r.who] == r.text })
	if len(fresh) == 0 {
		return "", nil
	}
	d.Owner.Status(fmt.Sprintf("Looking for spoilers, with a fresh reader for each of: %s", strings.Join(names(fresh), ", ")))
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	guesses, faults := make([]string, len(fresh)), make([]error, len(fresh))
	places := make(chan struct{}, atOnce)
	var reading sync.WaitGroup
	for i, r := range fresh {
		reading.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			if guesses[i], faults[i] = d.guess(ctx, r); faults[i] != nil {
				stop()
			}
		})
	}
	reading.Wait()
	if err := errors.Join(faults...); err != nil {
		return "", err
	}
	report := "Each of these people was read by someone who saw only what that person's player would."
	for i, r := range fresh {
		d.examined[r.who] = r.text
		report += "\n\n## As " + r.who + "\n\n" + strings.TrimSpace(guesses[i])
	}
	return report + "\n\nIf any of that is something they shouldn't know yet, fix the file that gave it away. If it's all fair, use done again.", nil
}

func names(all []reading) []string {
	var who []string
	for _, r := range all {
		who = append(who, r.who)
	}
	return who
}

func (d *designer) guess(ctx context.Context, r reading) (string, error) {
	reader, err := d.Opener.Open(ctx, seat.Spec{
		Model:        d.Model,
		Instructions: "You are about to play " + r.who + " in a Dungeons & Dragons campaign, and you are sharp at guessing plots. Nothing here is about software.",
		Context:      func() (string, error) { return r.text, nil },
		Tools: []seat.Tool{seat.NewTool("note", "Keep a note while you think.", seat.Object(seat.Text("text", "The note.")),
			func(context.Context, struct {
				Text string `json:"text"`
			}) (string, error) {
				return "Noted.", nil
			})},
	})
	if err != nil {
		return "", err
	}
	defer reader.Close()
	guess, err := reader.Turn(ctx, "That is everything you have been given before the first session. What have you been told, or do you suspect, about what is really going on? List it, surest first, and quote the line that led you to each. Reply with the list and nothing else.")
	if err != nil {
		return "", fmt.Errorf("the fresh reader for %s stopped: %w", r.who, err)
	}
	return guess, nil
}
