package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCommand(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, logs bytes.Buffer
	err = run(t.Context(), args, &out, &logs)
	return out.String(), logs.String(), err
}

func TestInitThenCheck(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))

	if _, _, err := runCommand(t, "check"); err == nil || !strings.Contains(err.Error(), "hiregopher init") {
		t.Fatalf("check before init: error = %v, want advice to run init", err)
	}
	for _, want := range []string{"Created", "Kept"} {
		out, _, err := runCommand(t, "init")
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("init = %q, %v; want %q", out, err, want)
		}
	}
	out, logs, err := runCommand(t, "check")
	if err != nil || out != "Settings are valid.\nDatabase is ready. Jobs saved: 0\n" || logs != "" {
		t.Fatalf("check = %q, logs %q, error %v", out, logs, err)
	}
}

func TestLogsDoNotContainSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	if _, _, err := runCommand(t, "init"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "hiregopher")
	settings := `{"log_level":"DEBUG","search":{"country":"Kenya"}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}

	_, logs, err := runCommand(t, "check")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs, "settings loaded") || strings.Contains(logs, "Kenya") {
		t.Errorf("unexpected logs: %s", logs)
	}
}

func TestHelpAndBadInput(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		if out, _, err := runCommand(t, args...); err != nil || out != usage {
			t.Errorf("run(%q) = %q, %v; want usage", args, out, err)
		}
	}
	for _, args := range [][]string{{"unknown"}, {"init", "extra"}} {
		if _, _, err := runCommand(t, args...); err == nil {
			t.Errorf("run(%q) should fail", args)
		}
	}
}

func TestServiceUnitEscapesPaths(t *testing.T) {
	got := serviceUnit("/home/a b/100%/$x/hiregopher", "/bin:/home/a b/bin")
	for _, want := range []string{`Environment="PATH=/bin:/home/a b/bin"`, `ExecStart="/home/a b/100%%/$$x/hiregopher" run`} {
		if !strings.Contains(got, want) {
			t.Errorf("unit does not contain %s:\n%s", want, got)
		}
	}
	if _, _, err := runCommand(t, "schedule", "maybe"); err == nil {
		t.Error("an unknown choice was accepted")
	}
}
