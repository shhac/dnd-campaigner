package game

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"
)

// Log is a game's events, on disk and in memory. One process holds it at a time.
type Log struct {
	mu     sync.Mutex
	file   logFile
	size   int64 // how much of the file holds whole events
	events []Event
	now    func() time.Time
	// state is how things stood when there were stood events.
	state State
	stood int
	// Recorded, when set, is told of each event once it is saved.
	Recorded func(Event)
}

type logFile interface {
	io.WriteCloser
	Truncate(size int64) error
}

// OpenLog opens a game's log, creating it if need be.
func OpenLog(file string) (*Log, error) {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, errors.New("this game is already being played")
	}
	events, size, err := repair(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Log{file: f, size: size, events: events, now: time.Now}, nil
}

// ReadLog reads a game's events without opening the game.
func ReadLog(file string) ([]Event, error) {
	f, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	events, _, err := read(f)
	return events, err
}

// repair drops a last line that was cut short by a crash, so the next event
// isn't joined to it.
func repair(f *os.File) ([]Event, int64, error) {
	events, good, err := read(f)
	if err != nil {
		return nil, 0, err
	}
	return events, good, f.Truncate(good)
}

// read returns the events and how many bytes hold whole ones.
func read(r io.Reader) ([]Event, int64, error) {
	var events []Event
	var good int64
	lines := bufio.NewReader(r)
	for {
		line, err := lines.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return events, good, nil
		}
		if err != nil {
			return nil, 0, err
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, 0, fmt.Errorf("the game's log is damaged at event %d: %w", len(events)+1, err)
		}
		if e.Seq != len(events)+1 {
			return nil, 0, fmt.Errorf("the game's log is out of order: event %d is numbered %d", len(events)+1, e.Seq)
		}
		events = append(events, e.upgraded())
		good += int64(len(line))
	}
}

// Record saves an event and returns it numbered.
func (l *Log) Record(e Event) (Event, error) {
	e, err := l.save(e)
	if err == nil && l.Recorded != nil {
		l.Recorded(e)
	}
	return e, err
}

func (l *Log) save(e Event) (Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(e.SeenBy) == 0 {
		return e, fmt.Errorf("a %s event says nobody saw it", e.Kind)
	}
	e.Seq, e.At = len(l.events)+1, l.now().UTC()
	line, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	line = append(line, '\n')
	if _, err := l.file.Write(line); err != nil {
		// Take back a part-written line, or the next event would be joined to it
		// and the whole game would be unreadable.
		return e, fmt.Errorf("saving the game: %w", errors.Join(err, l.file.Truncate(l.size)))
	}
	l.size += int64(len(line))
	l.events = append(l.events, e)
	return e, nil
}

// Events is everything so far, to read and not to change. Events are only ever
// added, so whoever has these can keep them, and adding to them makes a copy.
func (l *Log) Events() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clip(l.events)
}

// State is how things stand after everything so far, to read and not to change.
// It's worked out once for each event, however often it's asked for.
func (l *Log) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stood != len(l.events) || l.stood == 0 {
		l.state, l.stood = Replay(l.events), len(l.events)
	}
	return l.state
}

// Close lets another process open the game.
func (l *Log) Close() error { return l.file.Close() }
