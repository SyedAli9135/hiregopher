package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testPaths(t *testing.T) Paths {
	t.Helper()
	root := t.TempDir()
	return Paths{
		ConfigDir: filepath.Join(root, "config", appName),
		DataDir:   filepath.Join(root, "data", appName),
	}
}

func checkMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s permissions = %o, want %o", path, got, want)
	}
}

func TestInitCreatesPrivateFiles(t *testing.T) {
	p := testPaths(t)
	created, err := Init(p)
	if err != nil || !created {
		t.Fatalf("Init() = %v, %v; want true, nil", created, err)
	}
	checkMode(t, p.ConfigDir, 0o700)
	checkMode(t, p.DataDir, 0o700)
	checkMode(t, p.ConfigFile(), 0o600)

	got, err := Load(p.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("Load() = %+v, want defaults", got)
	}
}

func TestInitKeepsSettingsAndRepairsPermissions(t *testing.T) {
	p := testPaths(t)
	if err := os.MkdirAll(p.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const existing = `{"search":{"country":"Exampleland"}}`
	if err := os.WriteFile(p.ConfigFile(), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	created, err := Init(p)
	if err != nil || created {
		t.Fatalf("Init() = %v, %v; want false, nil", created, err)
	}
	got, err := os.ReadFile(p.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != existing {
		t.Errorf("settings were changed to %s", got)
	}
	checkMode(t, p.ConfigDir, 0o700)
	checkMode(t, p.ConfigFile(), 0o600)
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name, json string
		wantErr    string // empty means the settings are valid
	}{
		{"valid", `{"log_level":"DEBUG","search":{"roles":["Go Developer"],"time_zone":"Europe/London"}}`, ""},
		{"missing values use defaults", `{}`, ""},
		{"misspelled setting", `{"serach":{}}`, "unknown field"},
		{"broken JSON", `{`, "read settings"},
		{"extra content", `{} {}`, "unexpected content"},
		{"bad log level", `{"log_level":"LOUD"}`, "read settings"},
		{"negative experience", `{"search":{"years_experience":-1}}`, "years_experience"},
		{"negative salary", `{"search":{"min_salary_usd":-1}}`, "min_salary_usd"},
		{"unknown country", `{"search":{"country":"Exampleland"}}`, "country"},
		{"no usage limit", `{"ai":{"max_scores_per_run":0}}`, "max_scores_per_run"},
		{"option as model", `{"ai":{"model":"--help"}}`, "ai.model"},
		{"bad time zone", `{"search":{"time_zone":"Mars/Base"}}`, "time_zone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.json), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestDefaultPaths(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "cfg"))
	t.Setenv("XDG_DATA_HOME", "")

	got, err := DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	want := Paths{
		ConfigDir: filepath.Join(root, "cfg", "hiregopher"),
		DataDir:   filepath.Join(root, ".local", "share", "hiregopher"),
	}
	if got != want {
		t.Errorf("DefaultPaths() = %+v, want %+v", got, want)
	}

	t.Setenv("XDG_DATA_HOME", "relative")
	if _, err := DefaultPaths(); err == nil {
		t.Error("a relative XDG_DATA_HOME should be rejected")
	}
}
