// Package table runs a session of play. It decides whose turn it is, rolls the
// dice, records what happens and who witnessed it, and ends the session. The
// models only play.
package table

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/continuity"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/overhear"
	"github.com/shhac/dnd-campaigner/internal/recap"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxRounds is how many times play goes round before a scene is closed for
	// the GM.
	maxRounds = 6
	// maxQuiet is how many rounds a character can go without a turn.
	maxQuiet = 3
)

// Config is what a session is played with.
type Config struct {
	Campaign *campaign.Campaign
	Gallery  art.Gallery // the campaign's pictures, if it has any
	Log      *game.Log
	Settings game.Settings
	Opener   seat.Opener
	Roll     dice.Roller
	// Lots decides who goes first when the GM hands over to several. Without it,
	// they go as the GM listed them.
	Lots   dice.Roller
	GM     seat.Model
	Player seat.Model
	NPC    seat.Model
	// Own is a model for one person alone, by the name the log gives them.
	Own map[string]seat.Model
	// Draw makes a picture of someone nobody has drawn and says which extra it
	// is, for an owner who wants that.
	Draw func(context.Context, art.Looks) (string, error)
	// DrawPlace does the same for a place, and says which picture it is.
	DrawPlace func(context.Context, art.Scene) (string, error)
	// DrawMoment draws something that happened, by the number of the event, and says
	// which of the game's own pictures it is.
	DrawMoment func(ctx context.Context, of int, m art.Moment) (string, error)
	// DrawOutfit draws somebody in clothes that nobody has drawn them in, for an owner
	// who wants that.
	DrawOutfit func(context.Context, art.Fitting) error
	// Suits says which of the clothes that somebody has been drawn in would pass for
	// those they've put on, or -1 if none would. Without it, none does.
	Suits func(ctx context.Context, clad string, drawn []string) (int, error)
	// Overhear reads what the GM is about to tell some people, given what has
	// happened lately, and finds what they couldn't know. Without it, nobody does.
	Overhear func(ctx context.Context, lately []string, to, passage string) (overhear.Slip, bool)
	// Had is whether somebody has what that found after all, given everything they've
	// been given. Without it, nobody does.
	Had func(ctx context.Context, given string, slip overhear.Slip, passage string) bool
	// Compare finds what's on record that the story has left behind. Without it,
	// nobody does.
	Compare func(ctx context.Context, record string, story []string) []continuity.Lag
	// Recap reminds somebody of the last session. Without it, nobody is reminded.
	Recap func(context.Context, recap.Story) ([]recap.Page, error)
	// Weigh finds what somebody's choices changed, as a session ends. Without it,
	// nobody is told.
	Weigh func(context.Context, recap.Session) ([]recap.Change, error)
	// Tutor says what somebody could become as they go up a level. Without it, they
	// have only what the rules give everybody.
	Tutor func(context.Context, campaign.Character, game.Growth) ([]game.Way, error)
	// Tallies finds what's worth counting in what some people saw, and Search the
	// lines that somebody is trying to remember. Without them, nobody does.
	Tallies func(context.Context, remember.Scene) ([]remember.Deed, error)
	Search  func(ctx context.Context, question string, lines []remember.Line) ([]int, error)
	// Reflex is how soon after an answer a tool can only be being used by somebody
	// who hadn't read it. At nought, everybody always has.
	Reflex time.Duration
	// Answer answers what somebody asks about the game, from what they've seen of it.
	// Without it, the GM is asked.
	Answer func(context.Context, explain.Question) (explain.Answer, error)
	// Debrief keeps what a model says it was like to play its part, secrets and all.
	// Without it, nobody is asked.
	Debrief func(who, said string) error
	// TurnLimit is how long one turn may take.
	TurnLimit time.Duration
	// Status is told what the table is doing, for the owner to watch.
	Status func(string)
	// Thinking is told whose turn it is as each one starts, and nobody when one
	// ends. It must not wait for anything.
	Thinking func(who string)
	// Hold is asked before each turn, and returns when play may go on.
	Hold func(context.Context) error
	// Asking is told when it is up to a person what a character does, and nobody
	// once they have done it. What is the only thing they can do, if it isn't a
	// turn like any other: write their journal, or choose how they've grown.
	Asking func(who string, what game.Kind)
}

// Table is one session under way.
type Table struct {
	Config

	chairs map[string]*chair
	// life is the whole session's context. A seat opened in the middle of someone
	// else's turn has to outlive that turn.
	life context.Context
	// quiet counts the rounds since each character's last turn, and rounds
	// those since the scene began, so it is 0 until somebody has played in it.
	// Both start afresh when a game is continued.
	quiet  map[string]int
	rounds int
	// hurried is who has been told that this scene is nearly over.
	hurried map[string]bool
	// unsure is whether this game was saved before the table kept the time.
	unsure bool
	// owed is who was still to have a turn when a round was cut short, and
	// unanswered whoever had been spoken to but had gone as often as they could.
	owed, unanswered []string
	late             putOffs // and how often in a row
	// bought is what people have used that the table can't carry out, until the GM has
	// had a turn to. edged are the advantages on a sheet it has been reminded of.
	bought []payment
	edged  map[string]bool
	// questions are what the GM has asked in handing over, until each one's turn
	// comes or the scene is over.
	questions map[string]question
	// spokenTo is who last said something to each person who hasn't had a turn
	// since.
	spokenTo map[string]string
	// turned is how much had happened when each last had a turn.
	turned map[string]int
	// looked is the last thing that each who's ready for something has seen, and that
	// wasn't it.
	looked map[string]int
	// compared is how much had happened when the record was last held up against it.
	compared int
	// lagging is what was found then that could wait for the GM's next turn.
	lagging []lag
	// timed is how much had happened when the clock was last seen to.
	timed int
	view  view
	stay  stay
	held  held
	// silent counts the turns others have had since each character's last.
	silent map[string]int

	portraits portraits
	backdrops backdrops
	plates    plates
	studio    studio
	tallying  tallying

	// prompted is when each was last asked for notes on people, and beside who they
	// were last told is with them. going are those outside the party on their way out.
	prompted map[string]prompted
	beside   map[string][]string
	going    []string
	heard    lastTold

	// work is whatever goes on in the background, which is over before the table is.
	work sync.WaitGroup

	// mu guards turn, played, asides, unseen and guards: tool calls arrive on another goroutine while the
	// table waits for the model to finish, and people come and go as they like.
	mu     sync.Mutex
	turn   *turn
	played played
	asides asides
	unseen map[string]stealth
	guards map[string]guard
}

// New prepares a table.
func New(c Config) *Table {
	if c.Status == nil {
		c.Status = func(string) {}
	}
	if c.Thinking == nil {
		c.Thinking = func(string) {}
	}
	if c.Hold == nil {
		c.Hold = func(context.Context) error { return nil }
	}
	if c.Asking == nil {
		c.Asking = func(string, game.Kind) {}
	}
	if c.Log != nil { // there is none when seats are only being checked
		c.Campaign = c.Campaign.Grown(c.Log.State())
	}
	return &Table{Config: c, chairs: map[string]*chair{}, quiet: map[string]int{}, hurried: map[string]bool{}, late: putOffs{}, edged: map[string]bool{}, silent: map[string]int{}, questions: map[string]question{}, spokenTo: map[string]string{}, turned: map[string]int{}, looked: map[string]int{}, unseen: map[string]stealth{}, guards: map[string]guard{}, portraits: portraits{looks: map[string]art.Looks{}, sewn: map[string]bool{}, tried: map[string]bool{}}, backdrops: backdrops{asked: map[string]bool{}}, plates: plates{asked: map[int]bool{}}, studio: newStudio(), tallying: tallying{done: make(chan func() error, 1)}, prompted: map[string]prompted{}, beside: map[string][]string{}, heard: lastTold{}, played: newPlayed()}
}

// Play runs the session until it ends or ctx is cancelled. A cancelled session
// can be picked up where it stopped.
func (t *Table) Play(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer t.pack()
	defer stop()
	defer t.leave()
	defer func() { _ = t.letGo("") }() // the session is stopping already, and says why
	t.life = ctx
	if err := t.begin(); err != nil {
		return err
	}
	if err := t.prologue(ctx); err != nil {
		return err
	}
	if err := t.startClock(); err != nil {
		return err
	}
	if err := t.arrival(); err != nil {
		return err
	}
	if err := t.gather(ctx); err != nil {
		return err
	}
	t.takeUp()
	t.tallyUp()
	t.timed = len(t.Log.Events()) // nobody was playing while the game was away
	for {
		next, err := t.gmTurn(ctx)
		if err != nil {
			return err
		}
		if err := t.partings(ctx); err != nil {
			return err
		}
		if t.finished() {
			return t.end(ctx)
		}
		if t.owed, err = t.round(ctx, t.owing(next)); err != nil {
			return err
		}
		t.late.again(t.owed)
		if len(t.state().Present()) == 0 {
			if _, err := t.next(ctx, &turn{who: game.GM, purpose: toEnd}, nobodyLeft, ""); err != nil {
				return err
			}
			return t.end(ctx)
		}
	}
}

// owing adds whoever was still to come when the last round stopped early. Those it has
// happened to too often go first, once play leaves where it is.
func (t *Table) owing(next []string) []string {
	owed := slices.DeleteFunc(slices.Clone(t.owed), func(id string) bool { return !t.about(id) })
	late := slices.DeleteFunc(slices.Clone(owed), func(id string) bool { return !t.late.tooOften(id) })
	return ahead(late, append(next, except(owed, next)...))
}

// about is whether someone is still in play.
func (t *Table) about(id string) bool {
	s := t.state()
	_, outside := s.Cast[id]
	return outside || slices.Contains(s.Present(), id)
}

func (t *Table) state() game.State { return t.Log.State() }

func (t *Table) finished() bool { return t.state().Beats >= t.Settings.Beats }

// lastScene is whether the scene being played is the last of the session.
func (t *Table) lastScene() bool { return t.state().Beats+1 >= t.Settings.Beats }

// begin opens a session, unless the last one was cut short.
func (t *Table) begin() error {
	s := t.state()
	if s.Open {
		return nil
	}
	present := s.Present()
	if len(present) == 0 && len(s.Dead) > 0 {
		return errors.New("everybody in this game has died. Start another with: campaigner play")
	}
	present = t.Campaign.Playing(s)
	if len(present) == 0 {
		return fmt.Errorf("%s has nobody to play. Add someone with: campaigner new character %s", t.Campaign.Title, t.Campaign.ID)
	}
	_, err := t.write(game.Event{Kind: game.Session, Who: present, SeenBy: withGM(present)})
	return err
}

// arrival puts the party where the story opens, unless it has already begun.
func (t *Table) arrival() error {
	if t.state().Begun {
		return nil
	}
	present := t.Campaign.Starting
	_, err := t.write(game.Event{Kind: game.Arrival, Who: present, Place: game.OpeningPlace, SeenBy: withGM(present)})
	return err
}

// gmTurn gives the GM a turn and returns who goes next.
func (t *Table) gmTurn(ctx context.Context) ([]string, error) {
	if err := t.creeps(); err != nil {
		return nil, err
	}
	last := t.ranLong()
	before, _, err := t.brace(ctx) // one was coming when the game was stopped
	if err != nil {
		return nil, err
	}
	there := t.goThere()
	briefing := strings.TrimSpace(before + "\n\n" + there + "\n\n" + t.gmBriefing(last))
	t.keepQuestions(t.owed)
	done, err := t.exchange(ctx, briefing)
	if err != nil {
		return nil, err
	}
	if last && t.ranLong() { // unless the GM has ended it, or has somebody speak to a person in it
		if err := t.closeScene(ctx, done.handed); err != nil {
			return nil, err
		}
	}
	t.rounds++
	if len(done.handed) > 0 {
		return done.handed, nil
	}
	return t.quietest(), nil
}

// closeScene ends a scene that has run its length. The last one of a session winds
// down first, so that it doesn't stop mid-breath. Whoever the GM has
// just handed over to goes first in the next.
func (t *Table) closeScene(ctx context.Context, next []string) error {
	defer t.sceneOver(next...)
	if t.lastScene() {
		if err := t.windDown(ctx, next); err != nil {
			return err
		}
	}
	if t.finished() {
		return nil
	}
	_, err := t.write(t.stopsOn(game.Event{Kind: game.Beat, Actor: game.GM, Text: "The scene ran its length.", SeenBy: []string{game.GM}}, t.hanging()))
	return err
}

// sceneOver starts afresh whatever is counted scene by scene. Those who go next
// have still to hear what they were asked.
func (t *Table) sceneOver(next ...string) {
	t.rounds, t.view, t.owed = 0, view{}, nil
	t.stay.choose(nil)
	clear(t.spokenTo)
	clear(t.hurried)
	clear(t.late)
	t.keepQuestions(next)
	t.tallying.stuck = false
	t.tallyUp()
}

// keepQuestions forgets what everybody but these was asked.
func (t *Table) keepQuestions(ids []string) {
	maps.DeleteFunc(t.questions, func(id string, _ question) bool { return !slices.Contains(ids, id) })
}

func (t *Table) quietest() []string {
	present := t.able(t.state().Present())
	if t.stays() {
		present = t.able(t.state().At(t.view.place))
	}
	if len(present) == 0 {
		return nil
	}
	return []string{slices.MaxFunc(present, func(a, b string) int { return t.quiet[a] - t.quiet[b] })}
}

// written is who has already written their journal for a session that was stopped
// while it was closing. Nobody has a turn between the last scene and that.
func (t *Table) written() []string {
	var ids []string
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Beat {
			return ids
		}
		if e.Kind == game.Journal {
			ids = append(ids, e.Actor)
		}
	}
	return nil
}

// end lets everyone write their private record, then closes the session. The GM
// goes first, in case the party has come through something. People write theirs
// last, once they can see what their choices changed.
func (t *Table) end(ctx context.Context) error {
	present := t.state().Present()
	pages, still := t.weigh(ctx), except(present, t.written())
	people := t.sitting(still)
	if err := t.closes(ctx, game.GM); err != nil {
		return err
	}
	offers := t.teach(ctx)
	if err := t.parts(ctx, t.state().Outsiders()); err != nil {
		return err
	}
	for _, id := range except(still, people) {
		if err := t.closes(ctx, id); err != nil {
			return err
		}
	}
	if err := t.lookBack(<-pages); err != nil {
		return err
	}
	for _, id := range people {
		if err := t.closes(ctx, id); err != nil {
			return err
		}
	}
	if err := t.grow(ctx, <-offers); err != nil {
		return err
	}
	if err := t.dry(ctx); err != nil {
		return err
	}
	if err := t.settleUp(ctx); err != nil {
		return err
	}
	if _, err := t.write(game.Event{Kind: game.Session, Closed: true, SeenBy: withGM(present)}); err != nil {
		return err
	}
	return t.debrief(ctx)
}

// closes has somebody write their private record.
func (t *Table) closes(ctx context.Context, id string) error {
	asks, reminder := journalPrompt+t.leftHanging(id), "Write it with journal."
	if id == game.GM {
		asks, reminder = notePrompt+t.onMilestones(), "Write it with note."
	} else if about := t.dealings(id); len(about) > 0 {
		asks += " In the same entry, " + t.ponder(id, about)
	}
	_, err := t.next(ctx, &turn{who: id, purpose: toRecord}, asks, reminder)
	return err
}
