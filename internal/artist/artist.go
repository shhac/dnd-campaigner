// Package artist draws people nobody has drawn yet, in a campaign's own style,
// and adds them to the extras kept on this computer.
package artist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
)

const (
	tries = 2
	// by is what draws. It is written in the tags of every picture.
	by = "gpt-6.3-astra"
)

// Job is one picture to make.
type Job struct {
	Dir    string // where to work, and to leave picture.png
	Prompt string
	From   string   // the drawing to change, or nothing for a new one
	With   []string // others to go by, in the order that the prompt numbers them
}

// Artist draws for one campaign.
type Artist struct {
	Style string // how the campaign's people are drawn
	Land  string // and its places
	Stock string // the campaign's folder on this computer
	// Paint makes one picture. Without it, Codex does.
	Paint func(context.Context, Job) error
}

// Draw makes a picture of someone and of their moods, puts them with the other
// extras, and says which they are. It is given only what a stranger could see.
func (a Artist) Draw(ctx context.Context, looks art.Looks) (string, error) {
	if err := os.MkdirAll(a.Stock, 0o700); err != nil {
		return "", err
	}
	desk, err := os.MkdirTemp(a.Stock, ".drawing-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(desk)
	shows := looks.Shows()
	neutral, err := a.paint(ctx, Job{Dir: filepath.Join(desk, art.Neutral), Prompt: portrait(a.Style, shows)})
	if err != nil {
		return "", err
	}
	drawn, err := a.moods(ctx, desk, neutral)
	if err != nil {
		return "", err
	}
	return a.keep(desk, drawn, shows)
}

// moods draws somebody in every mood, going by the neutral drawing of them.
func (a Artist) moods(ctx context.Context, desk, neutral string) (map[string]string, error) {
	drawn := map[string]string{art.Neutral: neutral}
	var (
		wait sync.WaitGroup
		mu   sync.Mutex
	)
	for _, mood := range art.Moods {
		wait.Go(func() {
			// A mood that can't be drawn is left out, and neutral stands in for it.
			if file, err := a.paint(ctx, Job{Dir: filepath.Join(desk, mood), Prompt: changed(mood), From: neutral}); err == nil {
				mu.Lock()
				defer mu.Unlock()
				drawn[mood] = file
			}
		})
	}
	wait.Wait()
	return drawn, ctx.Err()
}

func (a Artist) paint(ctx context.Context, job Job) (string, error) {
	return a.drawn(ctx, job, usable)
}

// drawn makes a picture, and another if the first isn't as it should be.
func (a Artist) drawn(ctx context.Context, job Job, usable func(file string) error) (string, error) {
	paint := a.Paint
	if paint == nil {
		paint = codex
	}
	if err := os.MkdirAll(job.Dir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(job.Dir, "picture.png")
	var err error
	for range tries {
		if err = paint(ctx, job); err == nil {
			err = usable(file)
		}
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	return file, errors.Join(err, ctx.Err())
}

// keep cuts everything out and moves it in among the extras all at once, so that
// nobody finds somebody half drawn.
func (a Artist) keep(desk string, drawn, shows map[string]string) (string, error) {
	number := strconv.FormatInt(time.Now().Unix(), 10)
	done := filepath.Join(desk, "done")
	if err := hang(drawn, filepath.Join(done, art.Usual), art.Tags{Who: number, Look: art.Usual, Shows: shows}); err != nil {
		return "", err
	}
	if err := reference(drawn[art.Neutral], filepath.Join(done, "reference.webp")); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(a.Stock, "extras"), 0o700); err != nil {
		return "", err
	}
	if err := os.Rename(done, filepath.Join(a.Stock, "extras", number)); err != nil {
		return "", err
	}
	return "extras/" + number, nil
}

// hang cuts out one outfit's pictures into a folder, each with its tags.
func hang(drawn map[string]string, to string, tags art.Tags) error {
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	heads, err := cutOut(drawn, to)
	if err != nil {
		return err
	}
	tags.Approved, tags.Made.By, tags.Made.On = true, by, time.Now().Format(time.DateOnly)
	for mood, head := range heads {
		tags.Mood, tags.Stance, tags.Head = mood, stances[mood], head
		text, err := json.MarshalIndent(tags, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, mood+".json"), append(text, '\n'), 0o600); err != nil {
			return err
		}
	}
	return nil
}

const rules = `Use $imagegen to %s the requested image.

You are acting as an image-generation worker. Be direct and terse.

Hard constraints:
- Use $imagegen's default built-in image_gen path only.
- Do not use the $imagegen CLI fallback, scripts/image_gen.py, gpt-image-1.5, native API transparency, OPENAI_API_KEY, curl, SDKs, or any direct image API.
- If the built-in path fails or needs a CLI/API fallback, stop.
- Generate one image, then save it as picture.png in the current folder.
- Do not read files outside the current folder.

Intent: %s
`

const backdrop = `Scene/backdrop: perfectly flat, uniform pure green #00FF00 everywhere outside the outline. No shadow, gradient, texture or green light on the figure. Green clothing is still plainly green, but deep and muted: bottle, olive or sea green, never bright.
Text (verbatim): none
`

const ending = `
Final response format only:
STATUS: ok|blocked|failed
IMAGE_PATH: <absolute path, or none>
NOTES: <one short sentence>
`

func portrait(style string, shows map[string]string) string {
	return fmt.Sprintf(rules, "generate", "generate") + `Asset type: character cut-out for a stylish role-playing game web page, shown large beside speech bubbles
Style/medium: ` + strings.TrimSpace(style) + ` Original character, not resembling any existing game's character.
Composition/framing: portrait 2:3, one person from mid-thigh up, three-quarter view, whole head, arms and anything held well inside the frame with a margin all round. One thick, clean, unbroken outline round the whole figure, with simple edges and no loose wisps outside it.
` + backdrop + `Subject, exactly as described and nothing special added: ` + art.Describe(shows) + `.
Pose: relaxed and natural for who they are, hands and waist in view, facing slightly to one side.
Colour: the main clothing colour must be plain to see at a glance, even when the picture is tiny.
Constraints: fully and plainly dressed. ` + glance(shows["kind"]) + ` Their age must be clear at a glance too.
Avoid: text, readable symbols, logos, watermark, extra people, extra limbs, glamour posing, cropped head or hands, a hand or strap showing through or in front of a worn shield.
` + ending
}

// glance is what a stranger must be able to tell at once. Left to itself, a
// drawing of a strong or plainly dressed woman often reads as a man.
func glance(kind string) string {
	switch {
	case strings.HasSuffix(kind, " woman"):
		return "She reads as a woman at first glance, in face, neck and figure, however strong, old or plainly dressed she is."
	case strings.HasSuffix(kind, " man"):
		return "He reads as a man at first glance, in face, neck and figure."
	}
	return "They are androgynous on purpose: face and figure read as neither man nor woman."
}

func changed(mood string) string {
	return fmt.Sprintf(rules, "edit", "edit") + `Input images: reference.png is the approved portrait of this character, for identity and style.
Asset type: one of a set of cut-outs of the same character, swapped in place as their mood changes in a role-playing game web page.
Primary request: the same person, now ` + mood + `: ` + stances[mood] + `
Keep unchanged: who they are. Same face shape, features, age, sex, skin, hair, scars, build, clothes, belongings, line style, shading, palette and light. Same framing, the same size in the frame, head at the same height, the same outline.
Change only: expression, gaze, head tilt, arms and shoulders. A hand that holds something stays closed round it, whatever the mood, and only an empty one can open. Make the feeling readable at a glance from across a room.
` + backdrop + `Avoid: text, symbols, emotion marks, tears drawn as streams, blood, extra people, extra limbs, cropped head or hands.
` + ending
}

// stances are how anyone looks in each mood. Somebody in the party has their
// own, written for them.
var stances = map[string]string{
	art.Neutral:  "relaxed",
	"amused":     "eyes creased, a real smile, head tilted, shoulders loose",
	"angry":      "brows hard down, jaw set, leaning forward, one fist closed",
	"worried":    "brows drawn up in the middle, lips pressed, glancing aside, arms held close",
	"sad":        "eyes lowered, mouth soft and turned down, shoulders sunk, hands slack",
	"surprised":  "eyes wide, brows high, mouth open, drawn back with a hand up",
	"determined": "level stare, chin up, mouth firm, shoulders squared",
	"hurt":       "wounded by what somebody has just said or done, not in the body: looking straight at whoever did it, eyes wide and wet, brows drawn up in the middle, lips parted, drawn back a little, arms low and hands open, touching no part of themselves",
	"injured":    "in pain: eyes screwed shut, teeth clenched, bent to one side with a hand pressed to their ribs",
}
