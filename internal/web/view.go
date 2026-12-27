package web

import (
	"reflect"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file decides what someone looking at the page is given. They get lines
// made for them, never the log's own events, because anything sent to a browser
// can be read there.

// Viewer is whose eyes the page looks through.
type Viewer = game.Eyes

// view turns a game's events into one viewer's lines, taking each event once.
type view struct {
	Viewer
	campaign *campaign.Campaign // with everybody as this viewer has seen them become
	base     *campaign.Campaign // as it was written
	look     *look
	state    game.State

	lines     []Line
	stage     Stage  // by the log's names
	told      *Stage // the stage as the page last had it
	people    []known
	seen      map[string]bool // people outside the party who have shown themselves where they are
	arriving  map[string]bool // those in it whose arrival nobody has described yet
	spellings []spelling
	marks     []mark
	remarked  []int             // lines that changed after they were made
	backdrops map[string]string // files, by their handles
	plates    map[string]string // the same, for pictures of moments
	// learnt is how people are as far as this viewer has been shown, which can lag
	// behind the truth. Who is where is for state and stage to say.
	learnt game.State
	sent   map[string]Person // everybody as the page last had them
	// leaving is somebody who has just been seen to walk away, and is gone by the
	// next line.
	leaving string
	// sky is the weather when this viewer was last out in it.
	sky string
	// underway is whether anybody has said or done anything in this scene.
	underway bool
	hour     int // on the clock when the last line was made
	// recalling is whether this viewer is being reminded of the last session, and
	// longAgo whether the stage is as it was then.
	recalling, longAgo bool
	// last is how each place looked when this viewer was last there.
	last map[string]Stage
}

func newView(who Viewer, c *campaign.Campaign, l *look) *view {
	v := &view{Viewer: who, campaign: c, base: c, look: l, state: game.Begin(), seen: map[string]bool{}, arriving: map[string]bool{}, backdrops: map[string]string{}, plates: map[string]string{}, learnt: game.Begin(), last: map[string]Stage{}, sent: map[string]Person{}}
	v.learnNames(c.Known...)
	v.learnSkills()
	return v
}

func (v *view) learnSkills() {
	mine, _ := v.campaign.Character(v.As)
	v.learnNames(skills(mine, v.As != "")...)
}

// take adds the line an event makes for this viewer, if it makes one.
func (v *view) take(e game.Event) {
	defer v.begins(e)
	v.stage.People = v.state.Follow(v.As, e, v.stage.People)
	e = v.perceived(e)
	v.leave()
	v.loseSight(e)
	v.arrives(e)
	if e.Kind == game.Tick { // only the GM is told, but whoever knows of a condition sees how long it has left
		v.learnt.Apply(e)
	}
	if !v.Everyone() && !e.Witnessed(v.As) {
		return
	}
	if e.Kind == game.Pictured {
		v.illustrate(e)
		return
	}
	if e.Kind == game.Sorted && v.learnNames(e.Names...) {
		v.remark()
	}
	line := Line{Kind: e.Kind, Skill: v.TriedWith(e), seq: e.Seq, seenBy: e.SeenBy, raw: e.Text}
	shown := v.shows(e)
	if shown || v.learns(e) {
		v.learnt.Apply(e)
	}
	if e.Kind == game.Grew {
		v.grows(e, &line)
	}
	if shown {
		v.meet(e)
	}
	v.notice(e, shown)
	if !shown {
		return
	}
	v.meetStage()
	v.seeAlive()
	line.Met = v.changed()
	if v.longAgo { // anything more would be about now
		v.stage = Stage{Place: v.stage.Place, Picture: v.stage.Picture, Night: v.stage.Night, People: v.stage.People}
	} else {
		v.keepPlace()
		v.keepTime()
		v.keepAims()
		v.keepElsewhere()
		v.keepWeather()
	}
	v.learnNames(game.Name{Name: v.placeName(v.stage.Place), Is: game.Place})
	if v.told == nil || !reflect.DeepEqual(*v.told, v.stage) {
		now := v.stage
		v.told, line.Stage = &now, &Stage{Place: v.placeName(now.Place), Picture: now.Picture, Night: now.Night, Here: now.Here, Known: now.Known, Hour: now.Hour, Coming: now.Coming, Aims: now.Aims, Elsewhere: now.Elsewhere, Ways: now.Ways, Earshot: now.Earshot, Falls: now.Falls, Outside: now.Outside, Wet: v.wet(now.Wet), People: v.handles(now.People)}
	}
	if !v.recalling {
		v.last[v.stage.Place] = v.stage
	}
	v.word(e, &line)
	line.Answers = v.answers(e, line)
	line.N, v.hour = len(v.lines)+1, v.state.Clock
	v.lines = append(v.lines, line)
}

// perceived is an event with anybody this viewer takes for somebody else as that
// person. Whoever has said who they are is themselves from those words on.
func (v *view) perceived(e game.Event) game.Event {
	who := v.state.Beheld(v.As, e.Actor)
	e = e.For(v.As)
	e.Actor = who
	return e
}

// begins notes whether a scene has got going. What people are trying to do is
// announced as it opens, and after that it's there for whoever asks.
func (v *view) begins(e game.Event) {
	switch e.Kind {
	case game.Beat, game.Session, game.Prologue:
		v.underway = false
	case game.Speech, game.Action, game.Attempt:
		v.underway = true
	}
}

// learns says whether an event this viewer knows of tells them something about how
// people are, even if it makes no line.
func (v *view) learns(e game.Event) bool {
	switch e.Kind {
	case game.Arrival, game.Due, game.Introduced, game.Promised:
		return true
	case game.Aimed:
		return v.Everyone() || slices.Contains(e.Who, v.As)
	case game.Noted:
		return v.Secrets()
	case game.Counted:
		return v.Private || v.campaign.PartySaw(e)
	}
	return false
}

// shows says whether an event this viewer knows of makes a line.
func (v *view) shows(e game.Event) bool {
	switch e.Kind {
	case game.Narration, game.Speech, game.Action, game.Attempt, game.Session, game.Hurt, game.Dying, game.Rest, game.Reached, game.Grew:
		return true
	case game.Afflict:
		return !v.unmet(e.Actor) && (v.Private || v.campaign.PartySaw(e))
	case game.Wounded:
		return v.campaign.PartySaw(e)
	case game.Aimed:
		return slices.ContainsFunc(e.Who, func(id string) bool {
			before := v.learnt.Aims[id].What
			return (id == v.As || v.Everyone() && v.open(e.Who, v.state.Beside(id))) && before != e.Text && (before == "" || !v.underway)
		})
	case game.Aside:
		return e.Actor == game.GM && (!v.Everyone() || !v.campaign.PartySaw(e))
	case game.Recap, game.Changed: // each has their own, and whoever watches everyone has the one that's nobody's
		return !v.Everyone() || !v.campaign.PartySaw(e)
	case game.Time:
		return e.Text != ""
	case game.Hand, game.HeldOut:
		return v.Private || v.campaign.PartySaw(e)
	case game.Roll:
		return e.Roll != nil
	case game.Wish: // the rest is in what they were seen to do
		return v.Secrets() && len(e.Who) > 0
	case game.Ready:
		return v.Secrets() && !e.Closed
	case game.Move:
		return v.Secrets() || v.campaign.PartySaw(e)
	case game.Dress:
		return !slices.ContainsFunc(e.Who, v.unmet)
	case game.Recognised:
		return v.Secrets() || slices.Contains(e.Who, v.As)
	case game.Beat:
		return v.Everyone()
	case game.Prologue:
		return e.Closed
	case game.Prompt, game.Inner, game.Journal, game.Nudge, game.Kept:
		return v.Secrets()
	case game.Ruling, game.Note, game.Enter, game.Exit:
		return v.Everyone() && v.Private
	}
	return false
}

func (v *view) handles(ids []string) []string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, v.look.handle(id))
	}
	return all
}
