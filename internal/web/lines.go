package web

import (
	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// Line is one thing to show. N counts only what this viewer is shown, since a gap
// would say that something happened elsewhere.
type Line struct {
	N    int       `json:"n"`
	Kind game.Kind `json:"kind"`
	// From is whoever did it, and FromName what they were called at the time.
	From     string `json:"from,omitempty"`
	FromName string `json:"fromName,omitempty"`
	// How says who it was for, in words.
	How   string `json:"how,omitempty"`
	Quiet bool   `json:"quiet,omitempty"`
	Sung  bool   `json:"sung,omitempty"`
	Loud  bool   `json:"loud,omitempty"`
	// Mood is what the face of whoever did it shows.
	Mood  string   `json:"mood,omitempty"`
	Aimed []string `json:"aimed,omitempty"`
	// Deaf are those on stage who are known not to have perceived it.
	Deaf []string `json:"deaf,omitempty"`
	Text []Span   `json:"text,omitempty"`
	// Answers is what this replies to, if others have spoken since.
	Answers *Answered `json:"answers,omitempty"`
	Roll    *Roll     `json:"roll,omitempty"`
	// Why is what did somebody harm or good, Good which of those it was, and Falls
	// whether it was too much for them.
	Why   string `json:"why,omitempty"`
	Good  bool   `json:"good,omitempty"`
	Falls bool   `json:"falls,omitempty"`
	// Skill is what an attempt is tried with.
	Skill string `json:"skill,omitempty"`
	// Changes are what came of some choices.
	Changes []Change `json:"changes,omitempty"`
	// Grown is what somebody has become.
	Grown *Grown `json:"grown,omitempty"`
	// Picture is one of the moment this line tells of.
	Picture *Plate `json:"picture,omitempty"`
	// Stage is who can be seen and where, when that has changed.
	Stage *Stage `json:"stage,omitempty"`
	// Met are people to draw from now on, or who are now called something else.
	Met []Person `json:"met,omitempty"`

	seq    int      // where it came from in the log, which the page is never told
	seenBy []string // nor this
	raw    string   // nor the words as they were written
}

// Change is a choice made in line N, and what came of it in line Later. Either is
// 0 if this viewer had no line of it.
type Change struct {
	N     int    `json:"n,omitempty"`
	Did   []Span `json:"did"`
	Later int    `json:"later,omitempty"`
	After []Span `json:"after"`
}

// Plate is a picture of a moment, with the words that go under it.
type Plate struct {
	ID   string `json:"id"`
	Says []Span `json:"says"`
}

// Grown is what going up a level changed.
type Grown struct {
	Level   int                   `json:"level"`
	Name    string                `json:"name,omitempty"` // what they chose, if there was a choice
	Changes []campaign.Difference `json:"changes"`
	Gains   []game.Gain           `json:"gains,omitempty"`
}

// Offer is what somebody could become. All is what comes with any of the ways.
type Offer struct {
	All  Grown   `json:"all"`
	Ways []Grown `json:"ways"`
}

// Threat is an attack about to land, and what they could do about it.
type Threat struct {
	Text    string        `json:"text"`
	Options []game.Option `json:"options"`
}

// Answered is the part of what somebody said that a line replies to.
type Answered struct {
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Text     string `json:"text"`
}

// Roll is a throw of the dice, and what it had to reach unless that is Untold.
type Roll struct {
	What     string `json:"what"`
	Dice     []int  `json:"dice"`
	Kept     []int  `json:"kept"`
	Modifier int    `json:"modifier"`
	Total    int    `json:"total"`
	Sides    int    `json:"sides"`
	Need     int    `json:"need,omitempty"`
	Untold   bool   `json:"untold,omitempty"`
	// Came is what came of it, and Made whether it reached what it had to.
	Came string `json:"came,omitempty"`
	Made bool   `json:"made,omitempty"`
	// Attack is whether it's to hit somebody.
	Attack bool `json:"attack,omitempty"`
	// Mode is advantage or disadvantage, and Asked what they had meant to use, if
	// the Game Master called for something else.
	Mode  string `json:"mode,omitempty"`
	Asked string `json:"asked,omitempty"`
	// Helped is what else counted towards it. The modifier has it in already.
	Helped string `json:"helped,omitempty"`
}

// Stage is a place and the people in it.
type Stage struct {
	Place  string   `json:"place"`
	People []string `json:"people"`
	// Picture is a handle for what the place looks like, if it has been drawn.
	Picture string `json:"picture,omitempty"`
	// Night is whether that picture is a dark one.
	Night bool `json:"night,omitempty"`
	// Here is what the place is like, and Known what only this viewer knows of it.
	Here  string `json:"here,omitempty"`
	Known string `json:"known,omitempty"`
	// Hour is the time, and Coming what this viewer knows to be due.
	Hour   string   `json:"hour,omitempty"`
	Coming []Coming `json:"coming,omitempty"`
	// Aims are what the party here are trying to do, as far as this viewer knows.
	Aims []Aim `json:"aims,omitempty"`
	// Elsewhere is where the rest of the party are, for somebody watching everyone.
	Elsewhere []Spot `json:"elsewhere,omitempty"`
	// Ways are where a character could walk to from here, and Earshot whether
	// anywhere else would hear them shout.
	Ways    []string `json:"ways,omitempty"`
	Earshot bool     `json:"earshot,omitempty"`
	// Falls is what comes down on whoever is here, or fills the air, and Outside
	// what this viewer has been out in and can still hear from in here. Wet is how
	// wet people are.
	Falls   string            `json:"falls,omitempty"`
	Outside string            `json:"outside,omitempty"`
	Wet     map[string]string `json:"wet,omitempty"`
}

// Spot is a place, and who of the party is there.
type Spot struct {
	Place string   `json:"place"`
	Who   []string `json:"who"`
}

// Aim is what some people are trying to do. Who is empty if that's everyone.
type Aim struct {
	Who  string `json:"who,omitempty"`
	What string `json:"what"`
}

// Coming is something to be done, or that will happen, by a time.
type Coming struct {
	What string `json:"what"`
	By   string `json:"by"`
	Late bool   `json:"late,omitempty"`
}

// Person is somebody this viewer has met. ID is a handle that means nothing
// outside this run, because the log's own name for someone can be a name nobody
// has learnt.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Party  bool   `json:"party,omitempty"`
	Colour string `json:"colour"`
	Looks  string `json:"looks,omitempty"`
	// Line says who they are, for somebody choosing whom to play.
	Line string `json:"line,omitempty"`
	// Known is who they are to this viewer, and Here why they've come.
	Known string `json:"known,omitempty"`
	Here  string `json:"here,omitempty"`
	// Seems is how they seem towards this viewer's people.
	Seems     string    `json:"seems,omitempty"`
	Promises  []Promise `json:"promises,omitempty"`
	Wondering []Wonder  `json:"wondering,omitempty"`
	// Notes are what others make of them, and Deeds what they've done and how often.
	Notes   []Note   `json:"notes,omitempty"`
	Deeds   []string `json:"deeds,omitempty"`
	Numbers *Numbers `json:"numbers,omitempty"`
	// Conditions are what this viewer knows they have.
	Conditions []Condition `json:"conditions,omitempty"`
	// Down is whether they have been seen to fall, and Dead to die.
	Down bool `json:"down,omitempty"`
	Dead bool `json:"dead,omitempty"`
	// Head is where the head is in their picture, if they have one.
	Head *art.Head `json:"head,omitempty"`
	// Look is what they're wearing, as part of the address of their pictures.
	Look string `json:"look,omitempty"`
	// Clad is the same in words, if it isn't what they're drawn in.
	Clad string `json:"clad,omitempty"`
	// Guise is who they pass for, for whoever knows better.
	Guise string `json:"guise,omitempty"`
	// Moods are what else they have been drawn as.
	Moods []string `json:"moods,omitempty"`
}

// Promise is one between somebody and others, made in line N. How says what came
// of it, once something has.
type Promise struct {
	N     int      `json:"n"`
	From  string   `json:"from"`
	To    []string `json:"to"`
	Words string   `json:"words"`
	How   string   `json:"how,omitempty"`
}

// Note is what somebody makes of somebody, and what they made of them before, the
// latest first. By is whose it is, for a viewer who can read everybody's.
type Note struct {
	By     string   `json:"by,omitempty"`
	Text   string   `json:"text"`
	Before []string `json:"before,omitempty"`
}

// Wonder is a question somebody hasn't had answered. By is whose, for a viewer
// who can read everybody's journals.
type Wonder struct {
	By   string `json:"by,omitempty"`
	What string `json:"what"`
}

// Numbers are what a character's own player has on their sheet.
type Numbers struct {
	Class     string         `json:"class,omitempty"`
	Level     string         `json:"level"`
	Armour    string         `json:"armour"`
	HitPoints game.Points    `json:"hitPoints"`
	Abilities map[string]int `json:"abilities"`
	Skills    map[string]int `json:"skills"`
	// Counts are what they use up, and what builds up in them.
	Counts []Count `json:"counts,omitempty"`
	// Money and Things are what they have as far as this viewer knows, Things
	// being what they've come by in play, and Gone what they no longer have.
	Money  string       `json:"money,omitempty"`
	Things []game.Thing `json:"things,omitempty"`
	Gone   []string     `json:"gone,omitempty"`
	// Learnt is what they have taken to heart, the latest last.
	Learnt []string `json:"learnt,omitempty"`
}

// Count is how much somebody has of something. Of is nothing for what builds up,
// and Use is whether they can choose to use it.
type Count struct {
	Name string `json:"name"`
	Now  int    `json:"now"`
	Of   int    `json:"of,omitempty"`
	Use  bool   `json:"use,omitempty"`
}

// Condition is something that has hold of somebody.
type Condition struct {
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"`
	Lasts string `json:"lasts,omitempty"`
}

// Span is a stretch of text. One with a person in it is their name, and a
// written one was set apart with asterisks: an inscription, a letter, a stress.
type Span struct {
	Text    string `json:"t"`
	Person  string `json:"p,omitempty"`
	Is      string `json:"is,omitempty"` // a place, a skill, or a person not met yet
	Written bool   `json:"w,omitempty"`
	Done    bool   `json:"d,omitempty"` // something they do in the middle of saying the rest
}
