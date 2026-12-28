package seat

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/shhac/lib-agent-harness/session"
)

type whisper struct {
	Text string   `json:"text"`
	To   []string `json:"to"`
	Mood string   `json:"mood"`
}

func TestAnswer(t *testing.T) {
	fault := errors.New("disk full at /Users/someone/games")
	tool := NewTool("say", "", Object(Text("text", ""), Maybe(OneOf("mood", "", "angry", "sad"))), func(_ context.Context, w whisper) (string, error) {
		switch w.Text {
		case "":
			return "", Refuse("Say something.")
		case "crash":
			return "", fault
		}
		return "Said to " + strings.Join(w.To, ","), nil
	})
	for _, c := range []struct {
		raw, want string
		failed    bool
	}{
		{`{"text":"hi","to":["Bo"]}`, "Said to Bo", false},
		{`{"text":"hi","mood":"sad"}`, "Said to", false},
		{`{"text":"hi","mood":null}`, "Said to", false},
		{`{"text":"hi","mood":"sad, and he is the killer"}`, "mood has to be one of: angry; sad", true},
		{``, "Say something.", true},
		{`{"text":"hi","too":["Bo"]}`, "wasn't called correctly", true},
		{`{"text":"hi","to":["Bo"],"reveals":[]}`, "Said to Bo", false},
		{`{"text":"hi","reveals":"[]"}`, "Said to", false},
		{`{"text":"crash"}`, "That didn't work.", true},
	} {
		got, failed := tool.Answer(t.Context(), json.RawMessage(c.raw))
		if !strings.Contains(got, c.want) || failed != c.failed || strings.Contains(got, "/Users") {
			t.Errorf("%s answered %q, %v", c.raw, got, failed)
		}
	}
}

func TestASessionIsSealed(t *testing.T) {
	t.Setenv("CLAUDE_CODE_DISABLE_AUTO_MEMORY", "") // put back afterwards
	tool := NewTool("say", "", Object(Text("text", "")), func(context.Context, whisper) (string, error) { return "Said.", nil })
	got, folder, err := Sealed{Dir: t.TempDir()}.options(Spec{Model: Model{"claude", "opus"}, Instructions: "You are Ossara.", Tools: []Tool{tool}}, &owner{}, &messages{})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CLAUDE_CODE_DISABLE_AUTO_MEMORY") != "1" {
		t.Error("one character could read what another's session noted down")
	}
	if got.Restriction == nil || len(got.Restriction.Tools.Tools) != 1 || got.Restriction.Tools.Tools[0].Name != "say" {
		t.Fatalf("the session has %+v", got.Restriction)
	}
	if strings.Contains(strings.ToLower(folder), "ossara") {
		t.Errorf("the folder says whose session it is: %s", folder)
	}
	for name, want := range map[string]string{"say": "Said.", "Bash": "There is no such tool."} {
		answer, err := got.Restriction.Tools.Handler.CallTool(t.Context(), session.ToolCall{Name: name, Arguments: json.RawMessage(`{"text":"hi"}`)})
		if err != nil || answer.Content != want || answer.IsError != (name != "say") {
			t.Errorf("%s answered %+v, %v", name, answer, err)
		}
	}
}

func TestParseModel(t *testing.T) {
	if m, err := ParseModel("claude:opus"); err != nil || m != (Model{"claude", "opus"}) {
		t.Errorf("%v, %v", m, err)
	}
	for _, bad := range []string{"", "opus", "claude:", "gemini:pro"} {
		if _, err := ParseModel(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestJudge(t *testing.T) {
	given := []string{"mcp__table__say"}
	for body, want := range map[string]string{
		`{"tools":[{"name":"mcp__table__say"}],"messages":[]}`:                  "",
		`{"tools":[{"name":"mcp__table__say"},{"name":"Bash"}]}`:                "Bash",
		`{"tools":[],"messages":["` + planted + `"]}`:                           "instruction file",
		`{"tools":[],"messages":["# userEmail"]}`:                               "email",
		`{"tools":[],"system":"Contents of /x/memory/MEMORY.md (auto-memory)"}`: "memory",
	} {
		err := judge([]byte(body), given)
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", body, err)
		}
	}
}
