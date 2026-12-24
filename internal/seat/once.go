package seat

import "context"

// Once asks a model one thing in a session of its own, which knows nothing but
// what it's told here. It answers with the tool, so what it says besides is lost.
func Once(ctx context.Context, o Opener, m Model, task, told string, answer Tool) error {
	open, err := o.Open(ctx, Spec{Model: m, Instructions: task, Context: func() (string, error) { return "", nil }, Tools: []Tool{answer}})
	if err != nil {
		return err
	}
	defer open.Close()
	_, err = open.Turn(ctx, told)
	return err
}
