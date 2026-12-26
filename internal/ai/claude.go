// Package ai asks Claude to score jobs and prepare documents. It runs the
// user's own Claude Code program, as explained in decision 0003.
package ai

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
)

const askTimeout = 5 * time.Minute

// Request is one question for Claude.
type Request struct {
	System string // our instructions
	Prompt string // the data to work on, which may be untrusted
	Schema string // JSON Schema the answer must follow
}

// Asker answers requests. Tests use a fake one, so they never call Claude.
type Asker interface {
	// Ask stores the answer in out and returns the name of the model used.
	Ask(ctx context.Context, r Request, out any) (model string, err error)
}

// Claude runs Claude Code.
type Claude struct {
	Program string // normally "claude"
	Model   string // for example "sonnet"
}

// Ask implements Asker.
func (c Claude) Ask(ctx context.Context, r Request, out any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.Program, "--print",
		// Job posts are untrusted. With no tools, extra settings or plugins,
		// hidden instructions in a post have nothing to act with.
		"--tools", "", "--safe-mode", "--strict-mcp-config",
		"--no-session-persistence",
		"--model", c.Model,
		"--output-format", "json",
		"--system-prompt", r.System,
		"--json-schema", r.Schema)
	cmd.Dir = os.TempDir()                  // not a folder with the user's work
	cmd.Stdin = strings.NewReader(r.Prompt) // other users can see arguments, but not stdin
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	if errors.Is(runErr, exec.ErrNotFound) {
		return "", errors.New("Claude Code is not installed; see https://claude.com/claude-code")
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("ask Claude: %w", ctx.Err())
	}

	// Claude Code also describes failures, such as a missing login, in JSON.
	var reply struct {
		IsError    bool                       `json:"is_error"`
		Result     string                     `json:"result"`
		Output     json.RawMessage            `json:"structured_output"`
		ModelUsage map[string]json.RawMessage `json:"modelUsage"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
		return "", fmt.Errorf("ask Claude: %w: %s", errors.Join(runErr, err), firstLine(stderr.String()))
	}
	if reply.IsError || runErr != nil {
		return "", fmt.Errorf("Claude Code reported: %s", firstLine(reply.Result))
	}
	if len(reply.Output) == 0 {
		return "", errors.New("ask Claude: the answer has no structured data")
	}
	if err := json.Unmarshal(reply.Output, out); err != nil {
		return "", fmt.Errorf("read Claude's answer: %w", err)
	}

	model := c.Model
	if len(reply.ModelUsage) == 1 {
		for name := range reply.ModelUsage {
			model = name // the exact version behind a name such as "sonnet"
		}
	}
	return model, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if len(line) > 300 {
		line = line[:300]
	}
	return line
}
