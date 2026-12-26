package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

// fakeAsker returns a fixed answer and remembers the request.
type fakeAsker struct {
	answer  string
	request Request
}

func (f *fakeAsker) Ask(_ context.Context, r Request, out any) (string, error) {
	f.request = r
	return "fake-model", json.Unmarshal([]byte(f.answer), out)
}

var testResume = resume.Resume{
	Name: "Test Person", Email: "test@example.com", Phone: "555-0100",
	Experience: []resume.Experience{{Company: "Example Ltd", Title: "Developer", Bullets: []string{"Wrote Go"}}},
}

func TestScore(t *testing.T) {
	f := &fakeAsker{answer: `{"score":72,"summary":"Good fit","matches":[{"requirement":"Go","evidence":"Wrote Go"}],"gaps":[],"concerns":[]}`}
	j := job.Job{Title: "Go Developer", Description: strings.Repeat("é", maxDescription+5)}
	got, err := Score(t.Context(), f, testResume, job.Search{Country: "Kenya"}, j)
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != 72 || got.Verdict() != "strong" || got.Model != "fake-model" || got.PromptVersion != ScorePromptVersion {
		t.Errorf("score = %+v", got)
	}
	for _, private := range []string{testResume.Name, testResume.Email, testResume.Phone} {
		if strings.Contains(f.request.Prompt, private) {
			t.Errorf("the prompt contains %q, which Claude does not need", private)
		}
	}
	if n := strings.Count(f.request.Prompt, "é"); n != maxDescription {
		t.Errorf("sent %d description characters, want %d", n, maxDescription)
	}
	if strings.Contains(f.request.System, "Go Developer") {
		t.Error("job text must not be mixed with our instructions")
	}

	for _, bad := range []string{`{"score":101,"summary":"x"}`, `{"score":-1,"summary":"x"}`, `{"score":50}`} {
		if _, err := Score(t.Context(), &fakeAsker{answer: bad}, testResume, job.Search{}, j); err == nil {
			t.Errorf("answer %s accepted", bad)
		}
	}
}

func TestImportResumeReportsChangedFacts(t *testing.T) {
	const text = "Test Person\nDeveloper, Example Ltd\nWrote Go ser-\nvices for 3 teams"
	f := &fakeAsker{answer: `{"name":"Test Person","skills":["Rust"],"experience":[
		{"company":"Example Ltd","title":"Developer","bullets":["Wrote Go services for 3 teams","Led 9 people"]}]}`}
	_, unsure, err := ImportResume(t.Context(), f, text)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(unsure, "|"); got != "Rust|Led 9 people" {
		t.Errorf("unsure = %q", got)
	}
	if _, _, err := ImportResume(t.Context(), &fakeAsker{answer: `{}`}, text); err == nil {
		t.Error("an empty result should be an error")
	}
}

// program writes a stand-in for Claude Code.
func program(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestClaude(t *testing.T) {
	args := filepath.Join(t.TempDir(), "args")
	t.Setenv("ARGS_FILE", args)
	ok := program(t, `printf '%s\n' "$@" > "$ARGS_FILE"
cat > "$ARGS_FILE.stdin"
echo '{"is_error":false,"structured_output":{"answer":"yes"},"modelUsage":{"model-1":{}}}'`)

	var out struct{ Answer string }
	model, err := Claude{Program: ok, Model: "sonnet"}.Ask(t.Context(), Request{System: "rules", Prompt: "secret data", Schema: "{}"}, &out)
	if err != nil || out.Answer != "yes" || model != "model-1" {
		t.Fatalf("answer %q, model %q, error %v", out.Answer, model, err)
	}
	got, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	// The empty line after --tools is what turns every tool off.
	if !strings.Contains(string(got), "--tools\n\n") || !strings.Contains(string(got), "--safe-mode\n") {
		t.Errorf("safety options are missing: %s", got)
	}
	if strings.Contains(string(got), "secret data") {
		t.Error("the prompt must not be visible in the arguments")
	}
	if stdin, _ := os.ReadFile(args + ".stdin"); string(stdin) != "secret data" {
		t.Errorf("stdin = %q", stdin)
	}

	failures := map[string]string{
		"not logged in": `echo '{"is_error":true,"result":"Please log in"}'; exit 1`,
		"no data":       `echo '{"is_error":false,"result":"hello"}'`,
		"not JSON":      `echo oops; echo "bad option" >&2; exit 1`,
	}
	want := map[string]string{"not logged in": "Please log in", "no data": "no structured data", "not JSON": "bad option"}
	for name, script := range failures {
		_, err := Claude{Program: program(t, script), Model: "sonnet"}.Ask(t.Context(), Request{}, &out)
		if err == nil || !strings.Contains(err.Error(), want[name]) {
			t.Errorf("%s: error = %v, want %q", name, err, want[name])
		}
	}
	if _, err := (Claude{Program: "missing-claude-program"}).Ask(t.Context(), Request{}, &out); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("missing program: error = %v", err)
	}
}

func TestWriteDraft(t *testing.T) {
	f := &fakeAsker{answer: `{"summary":"Developer","cover_letter":"Dear hiring team,","skills":["Rust"],
		"experience":[{"ref":"E1","bullets":[{"source":"E1.1","text":"Wrote Go"},{"source":"E1.5","text":"Invented"}]}]}`}
	d, notes, model, err := WriteDraft(t.Context(), f, testResume, job.Job{Title: "Go Developer"})
	if err != nil || model != "fake-model" {
		t.Fatalf("model %q, error %v", model, err)
	}
	if len(d.Experience[0].Bullets) != 1 || len(d.Skills) != 0 || len(notes) != 2 {
		t.Errorf("draft was not repaired: %+v, notes %q", d, notes)
	}
	if strings.Contains(f.request.Prompt, testResume.Email) {
		t.Error("the prompt contains contact details")
	}
	if _, _, _, err := WriteDraft(t.Context(), &fakeAsker{answer: `{}`}, testResume, job.Job{}); err == nil {
		t.Error("an empty draft was accepted")
	}
}
