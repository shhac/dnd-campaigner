package artist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/webp"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// landQuality is lower than for people, because places stay in the background.
const landQuality = 80

// maxID is how much of what sort of place it is goes into a picture's name.
const maxID = 40

// Place draws somewhere nobody has drawn, in one light, and says which picture it
// is. It's kept by what sort of place it is, and never by whose or what happened
// there, so that it can stand for others like it.
func (a Artist) Place(ctx context.Context, s art.Scene) (string, error) {
	id := strings.Trim(notLetters.ReplaceAllString(strings.ToLower(s.Sort), "-"), "-")
	id = id[:min(len(id), maxID)] + "-" + strconv.FormatInt(time.Now().Unix(), 10)
	p := art.Place{Name: s.Sort, Shows: s.Sort, Approved: true}
	p.Made.By, p.Made.On = by, time.Now().Format(time.DateOnly)
	return id, a.land(ctx, filepath.Join(a.Stock, "places", id), p, s.Light, Job{Prompt: scene(a.Land, s.What, s.Light)})
}

// Relight draws one of those again as it is by day or by night.
func (a Artist) Relight(ctx context.Context, p art.Place, light string) error {
	return a.land(ctx, filepath.Dir(p.File(light)), p, light, Job{Prompt: relit(light), From: p.File(p.Lights[0])})
}

var notLetters = regexp.MustCompile(`[^a-z]+`)

func (a Artist) land(ctx context.Context, to string, p art.Place, light string, job Job) error {
	if err := os.MkdirAll(a.Stock, 0o700); err != nil {
		return err
	}
	desk, err := os.MkdirTemp(a.Stock, ".drawing-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(desk)
	job.Dir = filepath.Join(desk, light)
	if job.From != "" {
		from := filepath.Join(desk, "from.png")
		if err := asPNG(job.From, from); err != nil {
			return err
		}
		job.From = from
	}
	file, err := a.drawn(ctx, job, wideEnough)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	if err := widescreen(file, filepath.Join(to, light+".webp")); err != nil {
		return err
	}
	p.Lights = append(slices.Clone(p.Lights), light)
	text, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// The tags come last and all at once, because it's these that say what's there.
	tags := filepath.Join(desk, "place.json")
	if err := os.WriteFile(tags, append(text, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tags, filepath.Join(to, "place.json"))
}

func asPNG(from, to string) error {
	im, err := open(from)
	if err != nil {
		return err
	}
	return write(to, func(w io.Writer) error { return png.Encode(w, im) })
}

func wideEnough(file string) error {
	im, err := open(file)
	if err != nil {
		return err
	}
	if b := im.Bounds(); b.Dx()*10 < b.Dy()*14 {
		return errors.New("the drawing isn't wide enough for a background")
	}
	return nil
}

// widescreen cuts a drawing to the shape of the page's other backgrounds.
func widescreen(from, to string) error {
	im, err := open(from)
	if err != nil {
		return err
	}
	b := im.Bounds()
	high := min(b.Dy(), b.Dx()*9/16)
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), high))
	draw.Draw(out, out.Bounds(), im, image.Pt(0, (b.Dy()-high)/2), draw.Src)
	return write(to, func(w io.Writer) error {
		return webp.Encode(w, out, webp.Options{Quality: landQuality, Method: webp.DefaultMethod})
	})
}

const landEnding = `Weather: nothing falling. No rain, snowflakes or drops in the air, even if the words above mention them, because the page draws those itself. Wet ground and settled snow are fine.
Text (verbatim): none
Avoid: people, animals, faces, text, signs with letters, readable symbols, logos.
` + ending

func scene(style, what, light string) string {
	return fmt.Sprintf(rules, "generate", "generate") + `Asset type: background behind characters and speech bubbles in a stylish role-playing game web page
Primary request: an empty place, as described here. Leave out anybody it mentions, and draw no names: ` + strings.TrimSpace(what) + `
Light: ` + lights[light] + `
Style/medium: ` + strings.TrimSpace(style) + ` Few details in the middle and lower half, so characters stand out in front.
Composition/framing: landscape 16:9, wide, seen at a standing person's eye level, with a broad clear stretch of floor or ground in the foreground
` + landEnding
}

func relit(light string) string {
	return fmt.Sprintf(rules, "edit", "edit") + `The attached reference.png is this same place in another light: keep every building, wall, object, the camera angle and the drawing style exactly where and how they are, and change only the light and what follows from it.
Asset type: background behind characters and speech bubbles in a stylish role-playing game web page
New light: ` + lights[light] + `
` + landEnding
}

var lights = map[string]string{
	game.Day:   "daytime. If it's indoors or underground, whatever light would reach it by day.",
	game.Night: "night, with whatever lamps or fires would be lit there, and clear enough to make everything out.",
}
