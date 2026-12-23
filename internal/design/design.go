package design

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"text/template"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

//go:embed guides
var guides embed.FS

//go:embed prompt.md
var promptText string

var instructions = template.Must(template.New("design").Parse(promptText))

// Owner is the person the design is for.
type Owner interface {
	// Ask shows a message and returns the reply. It fails when they leave.
	Ask(message string) (string, error)
	// Agree puts a yes or no question to them.
	Agree(question string) (bool, error)
	// Status tells them what is going on.
	Status(string)
}

// Config is what a design conversation needs.
type Config struct {
	Kind      Kind
	Campaigns string // the folder all campaigns are in
	ID        string // the campaign to make, or to add a character to
	Draft     string // a private folder that keeps the draft if they leave early
	Idea      string // what they said they want, if anything
	Model     seat.Model
	Opener    seat.Opener
	Owner     Owner
	Roll      dice.Roller
}

type designer struct {
	Config
	desk *desk
	// examined is what the draft held when a fresh reader last saw it.
	examined string
	finished bool
	fault    error
}

// Run holds the conversation until the design is saved or the owner leaves.
func Run(ctx context.Context, c Config) error {
	desk, err := newDesk(c.Kind, c.Campaigns, c.ID, c.Draft)
	if err != nil {
		return err
	}
	d := &designer{Config: c, desk: desk}
	var brief strings.Builder
	if err := instructions.Execute(&brief, c); err != nil {
		return err
	}
	c.Owner.Status("Opening the conversation")
	s, err := c.Opener.Open(ctx, seat.Spec{Model: c.Model, Instructions: brief.String(), Context: d.context, Tools: d.tools()})
	if err != nil {
		return err
	}
	defer s.Close()
	message := "Start by asking me what you need to know."
	if c.Idea != "" {
		message = "Here is what I have in mind: " + c.Idea
	}
	for {
		reply, err := s.Turn(ctx, message)
		if err := errors.Join(d.fault, err); err != nil {
			return err
		}
		if d.finished {
			c.Owner.Status(strings.TrimSpace(reply))
			return nil
		}
		if message, err = c.Owner.Ask(strings.TrimSpace(reply)); err != nil {
			return err
		}
	}
}

// context tells a new or compacted conversation what has been written, since
// the draft outlives both.
func (d *designer) context() (string, error) {
	files, err := d.desk.files()
	if err != nil || len(files) == 0 {
		return "", err
	}
	return "Your draft already has these files. Read them before going on:\n- draft/" + strings.Join(files, "\n- draft/"), nil
}

type (
	fileArgs struct {
		File string `json:"file"`
	}
	folderArgs struct {
		Folder string `json:"folder"`
	}
	writeArgs struct {
		File string `json:"file"`
		Text string `json:"text"`
	}
	rollArgs struct {
		Dice string `json:"dice"`
	}
	doneArgs struct {
		Summary string `json:"summary"`
	}
	noArgs struct{}
)

func (d *designer) tools() []seat.Tool {
	return []seat.Tool{
		seat.NewTool("list", "List the files under guides, campaigns or draft, or a folder inside one.",
			seat.Object(seat.Text("folder", "Such as guides, campaigns/the-ember-tithe/gm or draft.")), guard(d, d.list)),
		seat.NewTool("read", "Read one file.",
			seat.Object(seat.Text("file", "A path from list, such as guides/campaign.md.")), guard(d, d.read)),
		seat.NewTool("write", "Save a file of the draft, replacing it if it is already there.",
			seat.Object(seat.Text("file", "Its path inside the campaign, such as common/world.md."), seat.Text("text", "The whole file, in Markdown.")),
			guard(d, func(_ context.Context, a writeArgs) (string, error) {
				if err := d.desk.write(a.File, a.Text); err != nil {
					return "", seat.Refuse("%v", err)
				}
				d.Owner.Status("Wrote " + a.File)
				return "Saved to the draft.", nil
			})),
		seat.NewTool("check", "Find problems with the draft.", seat.Object(), guard(d, func(context.Context, noArgs) (string, error) {
			problems, err := d.desk.problems()
			if err != nil || len(problems) > 0 {
				return strings.Join(problems, "\n"), err
			}
			return "No problems.", nil
		})),
		seat.NewTool("roll", "Roll dice.", seat.Object(seat.Text("dice", "Such as 4d6kh3.")), guard(d, func(_ context.Context, a rollArgs) (string, error) {
			rolled, err := d.Roll.Roll(a.Dice)
			if err != nil {
				return "", seat.Refuse("%v", err)
			}
			return rolled.String(), nil
		})),
		seat.NewTool("done", "Finish, once the owner is happy with it.",
			seat.Object(seat.Text("summary", "One sentence on what was made, with no spoilers.")), guard(d, d.done)),
	}
}

// guard keeps a fault that isn't the model's, to end the conversation with.
func guard[T any](d *designer, do func(context.Context, T) (string, error)) func(context.Context, T) (string, error) {
	return func(ctx context.Context, a T) (string, error) {
		answer, err := do(ctx, a)
		if _, refused := err.(seat.Refusal); err != nil && !refused {
			d.fault = err
		}
		return answer, err
	}
}

// open finds which files a path is in: the guides, the campaigns or the draft.
func (d *designer) open(name string) (fs.FS, string, error) {
	top, rest, _ := strings.Cut(strings.Trim(path.Clean(name), "/"), "/")
	if rest == "" {
		rest = "."
	}
	switch top {
	case "guides":
		root, err := fs.Sub(guides, "guides")
		return root, rest, err
	case "campaigns":
		return os.DirFS(d.Campaigns), rest, nil
	case "draft":
		return os.DirFS(d.Draft), rest, nil
	}
	return nil, "", seat.Refuse("%q should start with guides, campaigns or draft", name)
}

func (d *designer) list(_ context.Context, a folderArgs) (string, error) {
	root, name, err := d.open(a.Folder)
	if err != nil {
		return "", err
	}
	folder, err := fs.Sub(root, name)
	if err != nil {
		return "", seat.Refuse("There is no folder called %s.", a.Folder)
	}
	files, err := markdown(folder)
	if err != nil {
		return "", seat.Refuse("There is no folder called %s.", a.Folder)
	}
	if len(files) == 0 {
		return "It is empty.", nil
	}
	return strings.Join(files, "\n"), nil
}

func (d *designer) read(_ context.Context, a fileArgs) (string, error) {
	root, name, err := d.open(a.File)
	if err != nil {
		return "", err
	}
	text, err := fs.ReadFile(root, name)
	if err != nil || path.Ext(name) != ".md" {
		return "", seat.Refuse("There is no file called %s.", a.File)
	}
	return string(text), nil
}

func (d *designer) done(ctx context.Context, a doneArgs) (string, error) {
	problems, err := d.desk.problems()
	if err != nil {
		return "", err
	}
	if len(problems) > 0 {
		return "", seat.Refuse("Fix these first:\n%s", strings.Join(problems, "\n"))
	}
	design, err := d.desk.load()
	if err != nil {
		return "", err
	}
	visible := d.visible(design)
	if visible != "" && visible != d.examined {
		return d.examine(ctx, visible)
	}
	yes, err := d.Owner.Agree(strings.TrimSpace(a.Summary) + "\nSave it to campaigns/" + d.ID + "?")
	if err != nil {
		return "", err
	}
	if !yes {
		return "They aren't ready to save it. Ask what they'd like to change.", nil
	}
	if err := d.desk.publish(); err != nil {
		return "", err
	}
	d.finished = true
	return "Saved. Say goodbye in a line.", nil
}

// visible is what a player would be given from the draft: the common files, and
// each new character's own sheet. Someone the GM plays has nothing to look at.
func (d *designer) visible(design *campaign.Campaign) string {
	files, _ := d.desk.files()
	drafted := strings.Join(files, "\n")
	var parts []string
	for _, c := range design.Party {
		if !strings.Contains(drafted, "party/"+c.ID+"/") {
			continue
		}
		for _, doc := range design.ForPlayer(c.ID) {
			parts = append(parts, doc.Text)
		}
	}
	if len(parts) == 0 && d.Kind == Campaign {
		for _, doc := range design.Common() {
			parts = append(parts, doc.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// examine has someone who knows nothing else read what a player would.
func (d *designer) examine(ctx context.Context, visible string) (string, error) {
	d.Owner.Status("A fresh reader is looking for spoilers")
	reader, err := d.Opener.Open(ctx, seat.Spec{
		Model:        d.Model,
		Instructions: "You are about to play in a Dungeons & Dragons campaign, and you are sharp at guessing plots. Nothing here is about software.",
		Context:      func() (string, error) { return visible, nil },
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
	guess, err := reader.Turn(ctx, "That is everything a player has been given before the first session. What do you suspect is really going on? List your guesses, most confident first, and quote the line that led you to each. Reply with the list and nothing else.")
	if err != nil {
		return "", fmt.Errorf("the fresh reader stopped: %w", err)
	}
	d.examined = visible
	return "Someone who has read only what a player would says:\n\n" + strings.TrimSpace(guess) + "\n\nIf any of that is meant to be discovered in play, fix the file that gave it away. If it's all fair, use done again.", nil
}
