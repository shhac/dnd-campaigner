package artist

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// patience is how long one picture may take.
const patience = 8 * time.Minute

// Ready reports what is missing before anything can be drawn.
func Ready() error {
	if _, err := exec.LookPath("codex"); err != nil {
		return errors.New("drawing people needs the codex command, signed in to ChatGPT")
	}
	return nil
}

// codex makes a picture with its built-in image tool, in a session that can write
// only in the job's own folder.
func codex(ctx context.Context, job Job) error {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	args := []string{"exec", "-m", by, "-c", `model_reasoning_effort="medium"`, "--cd", job.Dir, "--skip-git-repo-check", "--sandbox", "workspace-write"}
	attach := func(from, as string) error {
		picture, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		reference := filepath.Join(job.Dir, as)
		args = append(args, "-i", reference)
		return os.WriteFile(reference, picture, 0o600)
	}
	if job.From != "" {
		if err := attach(job.From, "reference.png"); err != nil {
			return err
		}
	}
	for _, picture := range job.With {
		if err := attach(picture, filepath.Base(picture)); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, "codex", append(args, "-")...)
	cmd.Stdin = strings.NewReader(job.Prompt)
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("codex: %w: %s", err, out[max(0, len(out)-300):])
	}
	return nil
}
