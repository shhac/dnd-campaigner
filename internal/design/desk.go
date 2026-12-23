// Package design holds a conversation about a new campaign or character, with
// tools made for writing one. What it writes stays in a draft until the files
// check out, a fresh reader has looked for spoilers, and the owner agrees.
package design

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// Kind is what is being designed.
type Kind string

const (
	Campaign  Kind = "campaign"
	Character Kind = "character"
)

// desk is where a design is written: a draft folder laid over the campaigns
// that already exist.
type desk struct {
	kind      Kind
	campaigns string // the folder all campaigns are in
	id        string // the campaign being made, or added to
	draft     string // holds the new files, laid out as they will be
}

var (
	plainName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// additions are the only files a new character may bring.
	additions = regexp.MustCompile(`^(party/[a-z0-9-]+/(sheet|appearance|gm)|gm/npcs/[a-z0-9-]+)\.md$`)
)

func newDesk(kind Kind, campaigns, id, draft string) (*desk, error) {
	if !plainName.MatchString(id) {
		return nil, fmt.Errorf("%q can't be a campaign's folder. Use lower-case words joined by hyphens, such as the-ember-tithe", id)
	}
	_, err := os.Stat(filepath.Join(campaigns, id))
	exists := err == nil
	if kind == Campaign && exists {
		return nil, fmt.Errorf("there is already a campaign called %s", id)
	}
	if kind == Character && !exists {
		return nil, fmt.Errorf("there is no campaign called %s", id)
	}
	return &desk{kind: kind, campaigns: campaigns, id: id, draft: draft}, os.MkdirAll(draft, 0o700)
}

// write saves one file of the draft. A Refusal says what is wrong with the
// request, and any other error is a fault.
func (d *desk) write(name, text string) error {
	if !filepath.IsLocal(name) || path.Clean(name) != name || path.Ext(name) != ".md" {
		return seat.Refuse("%q should be a path inside the campaign that ends in .md, such as common/world.md", name)
	}
	top, _, nested := strings.Cut(name, "/")
	if !nested || !slices.Contains([]string{"common", "gm", "party"}, top) {
		return seat.Refuse("%q should be inside common/, gm/ or party/, because the folder decides who reads it", name)
	}
	if strings.TrimSpace(text) == "" {
		return seat.Refuse("there is nothing to write")
	}
	if d.kind == Character && !additions.MatchString(name) {
		return seat.Refuse("a new character can only add their own folder in party/, or one file in gm/npcs/")
	}
	if _, err := os.Stat(filepath.Join(d.campaigns, d.id, filepath.FromSlash(name))); err == nil {
		return seat.Refuse("%s already exists, and existing files aren't changed here", name)
	}
	file := filepath.Join(d.draft, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strings.TrimSpace(text)+"\n"), 0o600)
}

// files lists the draft.
func (d *desk) files() ([]string, error) { return markdown(os.DirFS(d.draft)) }

func markdown(root fs.FS) ([]string, error) {
	var found []string
	err := fs.WalkDir(root, ".", func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() && path.Ext(p) == ".md" {
			found = append(found, p)
		}
		return err
	})
	return found, err
}

// assembled is the campaign as it would be with the draft in place, in a
// temporary folder for the caller to remove.
func (d *desk) assembled() (string, error) {
	parent, err := os.MkdirTemp("", "campaign-")
	if err != nil {
		return "", err
	}
	whole := filepath.Join(parent, d.id)
	if d.kind == Character {
		if err := os.CopyFS(whole, os.DirFS(filepath.Join(d.campaigns, d.id))); err != nil {
			return parent, err
		}
	}
	return parent, copyInto(whole, d.draft)
}

// load reads the assembled campaign.
func (d *desk) load() (*campaign.Campaign, error) {
	parent, err := d.assembled()
	defer os.RemoveAll(parent)
	if err != nil {
		return nil, err
	}
	return campaign.Load(filepath.Join(parent, d.id))
}

// problems is what must be fixed before the draft can be published.
func (d *desk) problems() ([]string, error) {
	files, err := d.files()
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return []string{"nothing has been written yet"}, nil
	}
	c, err := d.load()
	if err != nil {
		return []string{strings.ReplaceAll(err.Error(), os.TempDir(), "")}, nil
	}
	var found []string
	for _, problem := range c.Problems() {
		// A campaign is designed before its party.
		if d.kind == Campaign && len(c.Party) == 0 && problem == campaign.NoParty {
			continue
		}
		found = append(found, problem)
	}
	for _, name := range files {
		text, err := os.ReadFile(filepath.Join(d.draft, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		if blank := placeholder.FindString(string(text)); blank != "" {
			found = append(found, fmt.Sprintf("%s still has a blank from the template: %s", name, blank))
		}
	}
	return append(found, d.partial(files)...), nil
}

var placeholder = regexp.MustCompile(`\{[A-Za-z][^{}\n]*\}`)

// partial finds a party folder without its sheet, which the loader would take
// for no character at all.
func (d *desk) partial(files []string) []string {
	var found []string
	for _, name := range files {
		folder := path.Dir(name)
		if strings.HasPrefix(name, "party/") && !slices.Contains(files, folder+"/sheet.md") {
			found = append(found, folder+" has no sheet.md")
		}
	}
	return slices.Compact(found)
}

// publish moves the draft into the campaigns folder.
func (d *desk) publish() error {
	if err := copyInto(filepath.Join(d.campaigns, d.id), d.draft); err != nil {
		return err
	}
	return os.RemoveAll(d.draft)
}

// copyInto adds files to a folder, and never replaces one.
func copyInto(to, from string) error {
	names, err := markdown(os.DirFS(from))
	if err != nil {
		return err
	}
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(from, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		file := filepath.Join(to, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = f.Write(text)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
