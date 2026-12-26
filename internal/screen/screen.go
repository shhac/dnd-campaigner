// Package screen prints play for someone watching a terminal. Every block says
// who it comes from and who perceived it, and each kind of event has a look of
// its own.
package screen

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	maxWidth = 92
	margin   = "  "
)

// Options are how to print.
type Options struct {
	game.Eyes
	Colour bool
	Width  int
	// Live is a terminal somebody is watching, where a passing status can be
	// wiped away again.
	Live bool
}

// For fits the options to where the output is going. NO_COLOR turns colour off,
// as it does in other programs.
func For(out *os.File, reveal bool) Options {
	o := Options{Eyes: game.Eyes{Private: reveal}, Width: maxWidth}
	fd := int(out.Fd())
	if !term.IsTerminal(fd) || os.Getenv("TERM") == "dumb" {
		return o
	}
	o.Live, o.Colour = true, os.Getenv("NO_COLOR") == ""
	if width, _, err := term.GetSize(fd); err == nil && width > 20 {
		o.Width = min(width-1, maxWidth)
	}
	return o
}

// Screen prints events as they happen.
type Screen struct {
	Options
	out      io.Writer
	campaign *campaign.Campaign

	state   game.State
	called  map[string]string // what the party calls anyone outside it
	colours map[string]string
	last    string // the header of the block being printed
	status  bool   // a passing status is on the line
}

func New(out io.Writer, c *campaign.Campaign, o Options) *Screen {
	return &Screen{Options: o, out: out, campaign: c, state: game.Begin(), called: map[string]string{}, colours: map[string]string{}}
}

// Status says what the table is doing until the next thing is printed.
func (s *Screen) Status(text string) {
	if !s.Live {
		return
	}
	s.wipe()
	line := s.paint(dim, margin+"· "+text+"…")
	if printed(line) >= s.Width { // it would wrap, and couldn't be wiped
		fmt.Fprintln(s.out, line)
		return
	}
	fmt.Fprint(s.out, line)
	s.status = true
}

func (s *Screen) wipe() {
	if s.status {
		fmt.Fprint(s.out, "\r\x1b[2K")
	}
	s.status = false
}

// Cover prints what anyone has to know about the world before the story begins.
func (s *Screen) Cover(text string) { s.block("", dim, text) }

// Meet takes note of an event without printing it: who is around, and what they
// are called.
func (s *Screen) Meet(e game.Event) {
	s.state.Apply(e)
	for _, id := range e.Who {
		if e.Kind == game.Enter {
			s.called[id] = e.Voice
		}
	}
	if e.Voice != "" && e.Actor != game.GM {
		s.called[e.Actor] = s.known(e)
	}
}

// known is what whoever is watching knows someone outside the party as.
func (s *Screen) known(e game.Event) string {
	for _, c := range s.campaign.Party {
		if name := e.Told[c.ID]; name != "" && (s.Everyone() || s.As == c.ID) {
			return name
		}
	}
	return e.Voice
}

// Event prints an event, if the options allow it.
func (s *Screen) Event(e game.Event) {
	s.Meet(e)
	switch e.Kind {
	case game.Session:
		s.session(e)
	case game.Beat:
		s.beat(e)
	case game.Prologue:
		if e.Closed {
			s.rule(e.Text)
		}
	case game.Recap:
		if !s.Everyone() || !s.campaign.PartySaw(e) {
			s.block(s.paint(bold, "Previously"), "", e.Text)
		}
	case game.Aside:
		if e.Actor == game.GM && (!s.Everyone() || !s.campaign.PartySaw(e)) {
			s.block(s.paint(bold, "The Game Master"), "outside the story", e.Text)
		}
	case game.Changed:
		if !s.Everyone() || !s.campaign.PartySaw(e) {
			for _, c := range e.Changes {
				s.block(s.paint(bold, "What came of it"), "", c.Did+" "+c.After)
			}
		}
	case game.Reached:
		s.block(s.paint(bold, "Everyone goes up a level"), "", e.Text)
	case game.Grew:
		var gains []string
		if s.Means(e.Actor) {
			for _, g := range e.Growth.Gains {
				gains = append(gains, g.Name+": "+g.Text)
			}
		}
		s.block(s.people([]string{e.Actor})+s.paint(dim, fmt.Sprintf(" · reaches level %d", e.Growth.Level)), "", strings.Join(gains, "\n"))
	case game.Narration:
		s.block(s.route(e, ""), "", e.Text)
	case game.Speech:
		s.block(s.route(e, manner(e)), s.speech(e), "“"+game.Unquoted(e.Text)+"”")
	case game.Action:
		s.block(s.route(e, ""), italic, e.Text)
	case game.Attempt:
		s.block(s.route(e, e.Skill), italic, e.Text)
	case game.Roll:
		s.roll(e)
	case game.Move:
		if e.Walked() {
			s.block(s.route(e, ""), italic, e.Text)
			return
		}
		s.block(s.people(e.Who)+s.paint(dim, " · "+game.NowAt(e.Place)), "", e.Here)
	case game.Dress:
		s.block(s.people(e.Who)+s.paint(dim, " · "+e.Text), "", "")
	case game.Hurt:
		s.block(s.people([]string{e.Actor})+s.paint(dim, " · "+s.points(e)), "", "")
	case game.Dying:
		s.block(s.people([]string{e.Actor})+s.paint(dim, " · "+s.faring(e)), "", "")
	case game.Afflict:
		s.condition(e)
	case game.Wounded:
		who := e.Text
		if game.Outside(e.Actor) {
			who = s.people([]string{e.Actor})
		}
		s.block(who+s.paint(dim, " · "+game.Looks(e.Outcome)), "", "")
	case game.Tally:
		s.tally(e)
	case game.Time:
		if e.Text != "" {
			s.rule(e.Text)
		}
	case game.Hand:
		who, how := e.Exchange.How(func(id string) string { return s.people([]string{id}) }, e.Exchange.From == "" || e.Witnessed(e.Exchange.From))
		s.block(who+s.paint(dim, " · "+how), "", "")
	case game.Rest:
		s.block(s.people(e.Who)+s.paint(dim, " · "+game.Resting(len(e.Who), e.Long)), "", "")
	case game.Introduced:
		s.block(s.people(e.Who)+s.paint(dim, " · "+strings.Join(slices.DeleteFunc([]string{e.Text, e.Here, e.Seems}, func(s string) bool { return s == "" }), ", ")), "", "")
	case game.Aimed:
		s.block(s.paint(bold, "What now")+s.paint(dim, " · ")+s.people(e.Who), "", e.Text)
	case game.Prompt:
		s.private(s.name(game.GM)+s.arrow()+s.people(e.Who), "asks", e.Text)
	case game.Enter:
		s.private(s.name(game.GM), "brings in "+e.Name+", known as “"+e.Voice+"”", e.Text)
	case game.Wish:
		if len(e.Who) > 0 {
			s.private(s.name(e.Actor)+s.arrow()+s.people(e.Who), "asks them along, to "+e.Place, "")
		}
	case game.HeldOut:
		s.block(s.name(e.Actor)+s.paint(dim, " · holds out "+e.Exchange.What()), "", "")
	case game.Ready:
		if !e.Closed && e.Of == 0 {
			s.private(s.name(e.Actor), "is ready, if this happens: "+e.Text, e.Wants)
		}
	case game.Exit:
		s.private(s.name(game.GM), "lets "+s.called[e.Who[0]]+" go", "")
	case game.Inner:
		s.private(s.name(e.Actor), game.Privately(e), e.Text)
	case game.Noted:
		s.private(s.name(e.Actor)+s.arrow()+s.people(e.Who), "makes of them", e.Text)
	case game.Ruling, game.Note, game.Journal, game.Nudge, game.Kept:
		s.private(s.name(e.Actor), labels[e.Kind], e.Text)
	}
}

var labels = map[game.Kind]string{game.Ruling: "ruling", game.Note: "note", game.Journal: "journal", game.Nudge: "nudge", game.Kept: "secret"}

// manner is how something was said.
func manner(e game.Event) string {
	var how []string
	if len(e.To) > 0 {
		how = append(how, "quietly")
	}
	if e.Sung {
		how = append(how, "singing")
	}
	if e.Loud {
		how = append(how, "shouting")
	}
	if e.Toward != "" {
		how = append(how, "to "+e.Toward)
	}
	return strings.Join(how, ", ")
}

// route is who something came from and who perceived it.
func (s *Screen) route(e game.Event, how string) string {
	from := s.name(e.Actor)
	if e.Voice != "" {
		from = s.paint(bold+outsider, s.known(e))
	}
	header := from + s.arrow() + s.audience(e)
	if how != "" {
		header += s.paint(dim, " · "+how)
	}
	return header
}

func (s *Screen) arrow() string { return s.paint(dim, " → ") }

// audience is everyone who perceived something, besides whoever did it and the
// Game Master, who always does.
func (s *Screen) audience(e game.Event) string {
	perceived := func(id string) bool { return id == e.Actor || slices.Contains(e.SeenBy, id) }
	others := e.Others()
	party := s.state.Present()
	if len(others) > 1 && !slices.ContainsFunc(party, func(id string) bool { return !perceived(id) }) {
		return s.paint(dim, "everyone")
	}
	if len(others) == 0 && e.Kind == game.Speech {
		return s.paint(dim, "alone")
	}
	if len(others) == 0 && e.Actor != game.GM {
		return s.paint(dim, "nobody else")
	}
	return s.people(others)
}

func (s *Screen) people(ids []string) string {
	var all []string
	for _, id := range ids {
		all = append(all, s.name(id))
	}
	return strings.Join(all, s.paint(dim, ", "))
}

func (s *Screen) name(id string) string {
	if c, ok := s.campaign.Character(id); ok {
		return s.paint(bold+s.colour(id), c.Name)
	}
	if !game.Outside(id) {
		return s.paint(bold, "Game Master")
	}
	name := s.called[id]
	if name == "" {
		name = "someone else"
	}
	return s.paint(bold+outsider, name)
}

// speech is the look of someone's words: their own colour, so a conversation can
// be followed at a glance.
func (s *Screen) speech(e game.Event) string {
	if e.Voice != "" {
		return outsider
	}
	return s.colour(e.Actor)
}

func (s *Screen) roll(e game.Event) {
	if e.Roll == nil {
		return
	}
	what := e.RolledFor()
	text := fmt.Sprintf("⚄ %s: %s rolled %v, total ", what, e.Roll.Expr, e.Roll.Dice)
	s.block(s.route(e, ""), "", s.paint(dim, text)+s.paint(bold, fmt.Sprint(e.Roll.Total))+s.paint(dim, s.needed(e))+came(e))
}

// came is what came of a roll, on a line of its own.
func came(e game.Event) string {
	if e.Outcome == "" {
		return ""
	}
	return "\n" + e.Outcome
}

func (s *Screen) needed(e game.Event) string {
	switch {
	case len(e.Who) > 0 && !s.Counts(e.Who[0]): // how hard somebody is to hit is theirs to know
		return ""
	case e.Untold:
		return ", needing ???"
	case e.Need > 0:
		return fmt.Sprintf(", needing %d", e.Need)
	}
	return ""
}

func (s *Screen) session(e game.Event) {
	if e.Closed {
		s.rule("The session ends")
		return
	}
	s.rule("The session begins")
	s.block(s.people(e.Who), "", "")
}

func (s *Screen) beat(e game.Event) {
	s.private(s.name(game.GM), "sums up", e.Text)
	s.rule("The scene ends")
}

// private prints something only one person at the table knows.
func (s *Screen) private(from, what, text string) {
	if s.Secrets() {
		s.block(from+s.paint(dim, " · "+what), dim, text)
	}
}

// block prints text under a header, which isn't repeated while it stays the same.
func (s *Screen) block(header, style, text string) {
	s.wipe()
	if header != s.last {
		fmt.Fprintln(s.out, "\n"+header)
	}
	s.last = header
	if text == "" {
		return
	}
	for i, paragraph := range strings.Split(strings.TrimSpace(text), "\n") {
		if i > 0 && paragraph == "" {
			fmt.Fprintln(s.out)
			continue
		}
		for _, line := range wrap(paragraph, s.Width-len(margin)) {
			fmt.Fprintln(s.out, margin+s.paint(style, line))
		}
	}
}

func (s *Screen) rule(text string) {
	s.wipe()
	s.last = ""
	fmt.Fprintln(s.out, "\n"+s.paint(dim, "── ")+s.paint(bold, text)+s.paint(dim, " "+strings.Repeat("─", max(3, s.Width-len(text)-4))))
}

func wrap(text string, width int) []string {
	var lines []string
	line, size := "", 0
	for _, word := range strings.Fields(text) {
		n := printed(word)
		if size > 0 && size+1+n > width {
			lines, line, size = append(lines, line), "", 0
		}
		if size > 0 {
			line, size = line+" ", size+1
		}
		line, size = line+word, size+n
	}
	return append(lines, line)
}
