// Package provider holds one file per model program. A provider turns text into
// text. The model gets no tools.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"aside/internal/core/maker"
)

// Claude asks the user's own, signed-in Claude Code. It never touches the login.
type Claude struct {
	Path          string
	Small, Strong string
	Folder        string // an empty folder to run in, so no project is read
}

// Settings of a surrounding session that would change how the child behaves.
var notForTheChild = []string{"CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT=", "CLAUDE_CODE_SESSION_ID=", "CLAUDE_CODE_PLUGIN_DIRS=", "CLAUDE_CODE_CHILD_SESSION="}

func (c Claude) Ask(ctx context.Context, r maker.Request) (string, error) {
	if err := os.MkdirAll(c.Folder, 0o700); err != nil {
		return "", err
	}
	model := c.Small
	if r.Step == maker.StepWrite {
		model = c.Strong
	}
	run := exec.CommandContext(ctx, c.Path, "-p",
		"--model", model,
		"--system-prompt", r.System,
		"--json-schema", r.Shape,
		"--output-format", "json",
		"--tools", "",
		"--setting-sources", "",
		"--strict-mcp-config",
		"--disable-slash-commands",
		"--no-session-persistence",
	)
	run.Dir = c.Folder
	run.Stdin = strings.NewReader(r.Prompt)
	run.WaitDelay = time.Second
	for _, pair := range os.Environ() {
		isKept := true
		for _, name := range notForTheChild {
			isKept = isKept && !strings.HasPrefix(pair, name)
		}
		if isKept {
			run.Env = append(run.Env, pair)
		}
	}
	// This stops our own sensor inside the child. Without it, each model call
	// would start another one.
	run.Env = append(run.Env, "ASIDE_CHILD=1")
	var out, errs bytes.Buffer
	run.Stdout, run.Stderr = &out, &errs
	failed := run.Run()

	var answer struct {
		IsError bool            `json:"is_error"`
		Result  string          `json:"result"`
		Shaped  json.RawMessage `json:"structured_output"`
	}
	parsed := json.Unmarshal(out.Bytes(), &answer)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case answer.IsError:
		return "", fmt.Errorf("the model program said: %.200s", answer.Result)
	case failed != nil:
		return "", fmt.Errorf("the model program failed: %w: %.200s", failed, strings.TrimSpace(errs.String()))
	case parsed != nil:
		return "", fmt.Errorf("the model program did not answer in JSON: %w", parsed)
	case len(answer.Shaped) == 0 || string(answer.Shaped) == "null":
		return "", errors.New("the model program gave no answer in the agreed shape")
	}
	return string(answer.Shaped), nil
}
