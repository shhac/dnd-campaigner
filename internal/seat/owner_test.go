package seat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	harness "github.com/shhac/lib-agent-harness"
	"github.com/shhac/lib-agent-harness/session"
)

func TestNoToolIsUsedWithTheOwnersAddress(t *testing.T) {
	const address = "Sam.Pell@post.example"
	for given, stopped := range map[string]bool{
		`{"text":"Write to sam.pell@POST.example."}`:            true,
		`{"text":"Write to sam.pell\u0040post.example."}`:       true,
		`{"text":"It's Sam dot Pell at post dot example."}`:     true,
		`{"turns":[{"prompt":"Is it Sam.Pell@post.example?"}]}`: true,
		`{"text":"Sam Pell left a post, for example."}`:         false,
		`{"text":"Write to ann@post.example."}`:                 false,
	} {
		ran := false
		hidden := &owner{}
		handler := answering([]Tool{{Name: "say", Run: func(context.Context, json.RawMessage) (string, error) { ran = true; return "Said.", nil }}}, hidden, &messages{})
		hidden.known(address) // the session opens after its tools are made
		result, err := handler.CallTool(t.Context(), session.ToolCall{Name: "say", Arguments: json.RawMessage(given)})
		if err != nil {
			t.Fatal(err)
		}
		if ran == stopped || result.IsError != stopped {
			t.Errorf("%s: ran %v, and was told %q", given, ran, result.Content)
		}
		if strings.Contains(strings.ToLower(result.Content), "pell") {
			t.Errorf("the refusal repeats it: %q", result.Content)
		}
	}
}

func TestTheOwnersAddressIsLeftOutOfWhatAModelWrites(t *testing.T) {
	hidden := &owner{}
	const said = "I was given sam@post.example, which I didn't need."
	if got := hidden.without(said); got != said {
		t.Errorf("with no address to look for: %q", got)
	}
	hidden.known("") // an account that has none
	hidden.known("sam@post.example")
	if got := hidden.without(said); got != "I was given "+leftOut+", which I didn't need." {
		t.Errorf("%q", got)
	}
}

func TestAnAddressThatCannotBeFoundOnlyWarns(t *testing.T) {
	for _, c := range []struct {
		email string
		err   error
		blind bool
	}{
		{email: "sam@post.example"},
		{email: "sam@post.example", err: errors.New("it couldn't say what is left")}, // which matters to nobody here
		{blind: true},
		{email: "Sam Pell", blind: true},
		{email: "sam\xff@post.example", blind: true},
		{err: errors.New("it isn't installed"), blind: true},
	} {
		if why := blind(harness.AccountSnapshot{Email: c.email}, c.err); (why != "") != c.blind || strings.Contains(why, "am") {
			t.Errorf("%q, %v: %q", c.email, c.err, why)
		}
	}
}
