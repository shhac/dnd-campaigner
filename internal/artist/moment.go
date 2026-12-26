package artist

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/art"
)

const (
	momentQuality = 86
	// plateHigh and plateWide are the shape of a picture of a moment, like a plate in a book.
	plateHigh, plateWide = 5, 4
)

// Moment draws something that happened in a game. It belongs to that game alone,
// so it isn't kept with the extras.
func (a Artist) Moment(ctx context.Context, m art.Moment, to string) error {
	dir := filepath.Dir(to)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	desk, err := os.MkdirTemp(dir, ".drawing-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(desk)
	job := Job{Dir: filepath.Join(desk, "moment")}
	attach := func(picture string) (string, error) {
		file := filepath.Join(desk, fmt.Sprintf("reference-%d.png", len(job.With)+1))
		job.With = append(job.With, file)
		return filepath.Base(file), asPNG(picture, file)
	}
	var people []string
	for _, s := range m.Who {
		line := "- " + s.Name + ": " + strings.Join(strings.Fields(s.Looks), " ")
		if s.Picture != "" {
			name, err := attach(s.Picture)
			if err != nil {
				return err
			}
			line += " " + name + " is their approved portrait. Keep the same face, hair, build, age" + map[bool]string{true: " and clothes.", false: "."}[s.Clad == ""]
		}
		if s.Clad != "" {
			line += " They have changed their clothes, and are wearing " + s.Clad + "."
		}
		people = append(people, line)
	}
	where := "Where it is: " + strings.TrimSpace(m.Like)
	if m.Place != "" {
		name, err := attach(m.Place)
		if err != nil {
			return err
		}
		where = "Where it is: the place in " + name + ", from whatever side suits the moment."
	}
	job.Prompt = plate(a.Style, m, people, where)
	file, err := a.drawn(ctx, job, upright)
	if err != nil {
		return err
	}
	return bookPlate(file, to)
}

func plate(style string, m art.Moment, people []string, where string) string {
	return fmt.Sprintf(rules, "generate", "generate") + `Asset type: full-page illustration of one moment in a story, like a plate in a book, shown in a role-playing game web page
Primary request: ` + strings.TrimSpace(m.What) + `
People, and nobody else unless the request says so:
` + strings.Join(people, "\n") + `
` + where + `
Light: ` + lights[m.Light] + `
Style/medium: ` + strings.TrimSpace(style) + ` This is a whole scene and not a cut-out: painted to every edge, with no green backdrop and no outline round the figures that stands apart from the scene.
Composition/framing: portrait ` + fmt.Sprintf("%d:%d", plateWide, plateHigh) + `, one clear focus, seen close enough to read the faces, with nothing that matters within a tenth of any edge.
Constraints: everyone is fully dressed. Two arms and two hands each, every arm joined to its shoulder, hands with the right fingers, whatever is held resting in the hand that holds it, straight things straight. Show violence by faces and posture, with no gore.
Avoid: text, captions, speech bubbles, letters, readable symbols, names, logos, watermark, borders, extra people, the same person twice.
` + ending
}

func upright(file string) error {
	im, err := open(file)
	if err != nil {
		return err
	}
	if b := im.Bounds(); b.Dy()*10 < b.Dx()*11 {
		return errors.New("the drawing isn't tall enough")
	}
	return nil
}

// bookPlate cuts a drawing to shape, from all round alike.
func bookPlate(from, to string) error {
	im, err := open(from)
	if err != nil {
		return err
	}
	b := im.Bounds()
	w, h := min(b.Dx(), b.Dy()*plateWide/plateHigh), min(b.Dy(), b.Dx()*plateHigh/plateWide)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), im, image.Pt((b.Dx()-w)/2, (b.Dy()-h)/2), draw.Src)
	return asWebP(to, out, momentQuality)
}
