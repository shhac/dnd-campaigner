package art

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestEveryPictureInTheRepoIsTaggedAndUpToDate(t *testing.T) {

	folders, _ := filepath.Glob("../../campaigns/*")
	if len(folders) == 0 {
		t.Fatal("found no campaigns")
	}
	for _, dir := range folders {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		g, err := Load(dir)
		if err != nil {
			t.Error(err)
		}
		for name, p := range g.pictures {
			if _, want, _ := strings.Cut(name, "/"); want != strings.Join([]string{p.Who, p.Look, p.Mood}, "/") {
				t.Errorf("%s is tagged as %s, %s, %s", name, p.Who, p.Look, p.Mood)
			}
			if p.Mood != Neutral && !slices.Contains(Moods, p.Mood) {
				t.Errorf("nobody can look like %s", name)
			}
			if p.Head.X <= 0 || p.Head.X >= 1 {
				t.Errorf("%s doesn't say where the head is", name)
			}
			if strings.HasPrefix(name, extras) {
				nobody(t, name, p)
				continue
			}
			if kept, worn := strings.CutPrefix(p.Look, Worn); worn && strings.Trim(kept, "0123456789") == "" {
				t.Errorf("%s has a number for a name, which a game could draw something else over", name)
			}
			text, err := fs.ReadFile(os.DirFS(dir), p.Made.From)
			if err != nil {
				t.Errorf("%s was drawn from a description that isn't there: %v", name, err)
			}
			if sum := fmt.Sprintf("%x", sha256.Sum256(text)); sum != p.Made.SHA256 {
				t.Errorf("%s has changed since %s was drawn from it. Its sum is now %s", p.Made.From, name, sum)
			}
		}
	}
}

// nobody checks that an extra is only a face, and can be found by it.
func nobody(t *testing.T, name string, p Picture) {
	t.Helper()
	if _, err := strconv.Atoi(p.Who); err != nil || p.Made.From != "" {
		t.Errorf("%s says who somebody is", name)
	}
	kind := p.Shows["kind"]
	i := strings.LastIndex(kind, " ")
	if i < 0 || !slices.Contains(Sexes, kind[i+1:]) || !slices.Contains(Ages, p.Shows["age"]) {
		t.Errorf("nobody would find %s: it's tagged as %q, %q", name, kind, p.Shows["age"])
	}
}

func TestEverythingDrawnKeepsItsReference(t *testing.T) {
	var folders []string
	for _, pattern := range []string{"party/*/usual", "cast/*/usual", "extras/*/usual", "places/*/place.json"} {
		found, err := filepath.Glob(filepath.Join("..", "..", "campaigns", "*", "art", filepath.FromSlash(pattern)))
		if err != nil || len(found) == 0 {
			t.Fatalf("nothing found for %s, %v", pattern, err)
		}
		folders = append(folders, found...)
	}
	for _, f := range folders {
		if _, err := os.Stat(filepath.Join(filepath.Dir(f), "reference.webp")); err != nil {
			t.Error(err)
		}
	}
}

func TestAPictureNeedsTagsAndApproval(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "art", "cast", "bo", Usual)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("neutral.webp", "x")
	if _, err := Load(dir); err == nil {
		t.Error("a picture without tags was taken")
	}
	write("neutral.json", `{"approved": false}`)
	g, err := Load(dir)
	if _, ok := g.Of("cast/bo", Usual, Neutral); ok || err != nil {
		t.Errorf("a picture nobody approved was shown, or %v", err)
	}
	write("neutral.json", `{"approved": true}`)
	g, _ = Load(dir)
	if _, ok := g.Of("cast/bo", Usual, Neutral); !ok {
		t.Error("an approved picture wasn't found")
	}
	if _, ok := g.Of("bo", Usual, Neutral); ok {
		t.Error("somebody in the party was given the picture of somebody outside it")
	}
}
