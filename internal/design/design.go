package design

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"text/template"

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
	// examined is what each fresh reader was last given, by whose player they were.
	examined map[string]string
	finished bool
	fault    error
}

// Run holds the conversation until the design is saved or the owner leaves.
func Run(ctx context.Context, c Config) error {
	desk, err := newDesk(c.Kind, c.Campaigns, c.ID, c.Draft)
	if err != nil {
		return err
	}
	d := &designer{Config: c, desk: desk, examined: map[string]string{}}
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
			seat.Object(seat.Text("file", "Its path inside the campaign, such as common/world.md."), seat.Text("text", "The whole file, in Markdown unless it is campaign.json.")),
			guard(d, func(_ context.Context, a writeArgs) (string, error) {
				if err := d.desk.write(a.File, a.Text); err != nil {
					return "", err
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
		if err != nil && !seat.Refused(err) {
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
	files, err := written(folder)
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
	if err != nil || !legible(name) {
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
	all, err := d.readings(design)
	if err != nil {
		return "", err
	}
	if report, err := d.examine(ctx, all); err != nil || report != "" {
		return report, err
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
