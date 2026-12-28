// Package seat gives each person at the table a sealed AI session: one that
// holds the instructions, context and tools it was opened with, and has no other
// way to learn anything.
package seat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Spec is everything a seat is given.
type Spec struct {
	Model        Model
	Instructions string
	// Context is what the seat should know so far. It is asked for when a
	// conversation begins, and again if the engine compacts it.
	Context func() (string, error)
	Tools   []Tool
}

// Seat is one open session.
type Seat interface {
	// Turn sends text, waits until the model has finished with it, and returns
	// what it wrote outside its tools.
	Turn(ctx context.Context, text string) (string, error)
	Close()
}

// Opener opens seats.
type Opener interface {
	Open(ctx context.Context, spec Spec) (Seat, error)
}

// Tool is one thing a seat can do.
type Tool struct {
	Name, Description string
	Schema            map[string]any
	Run               func(context.Context, json.RawMessage) (string, error)
}

// Refusal is an error whose words are safe for the seat that caused it to read.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Refuse makes a Refusal.
func Refuse(format string, args ...any) error { return Refusal(fmt.Sprintf(format, args...)) }

// Refused reports whether an error is the model's to put right, rather than a
// fault of the game's.
func Refused(err error) bool {
	_, ok := errors.AsType[Refusal](err)
	return ok
}

// Answer is what a seat sees after a call. Any error that isn't a Refusal is
// replaced, since its text was written for the owner.
func (t Tool) Answer(ctx context.Context, arguments json.RawMessage) (text string, failed bool) {
	text, err := t.Run(ctx, arguments)
	if err == nil {
		return text, false
	}
	if refusal, ok := errors.AsType[Refusal](err); ok {
		return string(refusal), true
	}
	return "That didn't work. Try again, or do something else.", true
}

// NewTool makes a tool whose arguments decode into T. An argument T doesn't have
// is refused: ignoring a misplaced "to" would turn a whisper into a broadcast. One
// that's empty says nothing, so it's let pass.
func NewTool[T any](name, description string, schema map[string]any, run func(context.Context, T) (string, error)) Tool {
	return Tool{Name: name, Description: description, Schema: schema, Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
		var arguments T
		if len(bytes.TrimSpace(raw)) > 0 {
			raw = withoutBlanks(schema, raw)
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if err := d.Decode(&arguments); err != nil {
				return "", Refuse("%s wasn't called correctly: %v", name, err)
			}
			if err := offered(schema, raw); err != nil {
				return "", err
			}
		}
		return run(ctx, arguments)
	}}
}

var blanks = []string{"", "null", "[]", "{}", `""`, `"[]"`}

// withoutBlanks leaves out whatever is empty and isn't one of the tool's fields.
func withoutBlanks(schema map[string]any, raw json.RawMessage) json.RawMessage {
	var given map[string]json.RawMessage
	if json.Unmarshal(raw, &given) != nil {
		return raw
	}
	properties, _ := schema["properties"].(map[string]any)
	before := len(given)
	maps.DeleteFunc(given, func(name string, value json.RawMessage) bool {
		_, known := properties[name]
		return !known && slices.Contains(blanks, string(bytes.TrimSpace(value)))
	})
	if len(given) == before {
		return raw
	}
	kept, err := json.Marshal(given)
	if err != nil {
		return raw
	}
	return kept
}

// offered makes sure that every choice made is one of those there were. A model
// is shown the choices, but nothing holds it to them.
func offered(schema map[string]any, raw json.RawMessage) error {
	var given map[string]any
	if err := json.Unmarshal(raw, &given); err != nil {
		return err
	}
	properties, _ := schema["properties"].(map[string]any)
	for name, value := range given {
		property, _ := properties[name].(map[string]any)
		choices, limited := property["enum"].([]string)
		chosen, _ := value.(string)
		if limited && chosen != "" && !slices.Contains(choices, chosen) {
			return Refuse("%s has to be one of: %s", name, strings.Join(choices, "; "))
		}
	}
	return nil
}

// Field is one argument of a tool.
type Field struct {
	Name     string
	Type     map[string]any
	Optional bool
}

// Object is the schema of a tool that takes these arguments and no others.
func Object(fields ...Field) map[string]any {
	properties, required := map[string]any{}, []string{}
	for _, f := range fields {
		properties[f.Name] = f.Type
		if !f.Optional {
			required = append(required, f.Name)
		}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func text(kind, about string) map[string]any {
	return map[string]any{"type": kind, "description": about}
}

// Text is a required piece of text.
func Text(name, about string) Field { return Field{Name: name, Type: text("string", about)} }

// Brief is a required piece of text that says how long it can be.
func Brief(name string, most int, about string) Field {
	return Text(name, fmt.Sprintf("%s At most %d letters.", about, most))
}

// Number is a required whole number.
func Number(name, about string) Field { return Field{Name: name, Type: text("integer", about)} }

// Flag is a required yes or no.
func Flag(name, about string) Field { return Field{Name: name, Type: text("boolean", about)} }

// OneOf is a required choice from a list.
func OneOf(name, about string, choices ...string) Field {
	t := text("string", about)
	t["enum"] = choices
	return Field{Name: name, Type: t}
}

// List is a required list of text.
func List(name, about string) Field {
	t := text("array", about)
	t["items"] = map[string]any{"type": "string"}
	return Field{Name: name, Type: t}
}

// Each is a required list of objects.
func Each(name, about string, fields ...Field) Field {
	t := text("array", about)
	t["items"] = Object(fields...)
	return Field{Name: name, Type: t}
}

// Group is a required set of arguments that belong together.
func Group(name, about string, fields ...Field) Field {
	t := Object(fields...)
	t["description"] = about
	return Field{Name: name, Type: t}
}

// Maybe makes a field optional.
func Maybe(f Field) Field { f.Optional = true; return f }
