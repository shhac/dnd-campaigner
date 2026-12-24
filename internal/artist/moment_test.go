package artist

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestAMomentIsDrawnFromHowPeopleLook(t *testing.T) {
	portrait := filepath.Join(t.TempDir(), "neutral.webp")
	if err := reference(sketch(t, 400, 600), portrait); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "moments", "12.webp")
	a := Artist{Style: "STYLE"}
	a.Paint = func(_ context.Context, job Job) error {
		if len(job.With) != 1 || filepath.Base(job.With[0]) != "reference-1.png" {
			t.Errorf("went by %q", job.With)
		}
		for _, want := range []string{"She kneels.", "Ana: Red hair. reference-1.png is", "Ben: Bald.\n", "a cold yard", lights[game.Night], "STYLE"} {
			if !strings.Contains(job.Prompt, want) {
				t.Errorf("the artist wasn't told %q in:\n%s", want, job.Prompt)
			}
		}
		return doll(filepath.Join(job.Dir, "picture.png"), 1000, 1500)
	}
	m := art.Moment{What: "She kneels.", Like: "a cold yard", Light: game.Night, Who: []art.Sitter{{Name: "Ana", Looks: "Red\nhair.", Picture: portrait}, {Name: "Ben", Looks: "Bald."}}}
	if err := a.Moment(t.Context(), m, to); err != nil {
		t.Fatal(err)
	}
	if im, err := open(to); err != nil || im.Bounds() != image.Rect(0, 0, 1000, 1250) {
		t.Errorf("the picture is wrong: %v", err)
	}
	a.Paint = func(context.Context, Job) error { return errors.New("no paint") }
	if err := a.Moment(t.Context(), m, filepath.Join(filepath.Dir(to), "13.webp")); err == nil {
		t.Error("nothing was said about a picture that couldn't be drawn")
	}
	if left, _ := os.ReadDir(filepath.Dir(to)); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}

func sketch(t *testing.T, w, h int) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "sketch.png")
	if err := doll(file, w, h); err != nil {
		t.Fatal(err)
	}
	return file
}
