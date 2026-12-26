package resume

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var sample = Resume{
	Name: "Test Person", Email: "test@example.com",
	Experience: []Experience{{Company: "Example Ltd", Title: "Developer", Bullets: []string{"One", "Two"}}},
}

func TestSaveKeepsThePreviousResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume.json")
	if backup, err := Save(path, sample); err != nil || backup != "" {
		t.Fatalf("first Save() = %q, %v", backup, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("resume must be private: %v, %v", info, err)
	}

	changed := sample
	changed.Name = "New Name"
	backup, err := Save(path, changed)
	if err != nil || backup == "" {
		t.Fatalf("second Save() = %q, %v", backup, err)
	}
	for file, want := range map[string]Resume{path: changed, backup: sample} {
		if got, err := Load(file); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Load(%s) = %+v, %v", file, got, err)
		}
	}
	if _, err := Save(path, Resume{}); err == nil {
		t.Error("an empty resume was saved")
	}
}

func TestTextHasReferencesButNoContactDetails(t *testing.T) {
	text := sample.Text()
	if !strings.Contains(text, "E1.2 Two") {
		t.Errorf("missing bullet reference in:\n%s", text)
	}
	if strings.Contains(text, sample.Name) || strings.Contains(text, sample.Email) {
		t.Errorf("contact details in:\n%s", text)
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	long := strings.Repeat("resume text ", 20)
	if got, err := ReadFile(t.Context(), write("a.md", long)); err != nil || got != strings.TrimSpace(long) {
		t.Errorf("ReadFile() = %q, %v", got, err)
	}
	for _, path := range []string{write("short.txt", "hi"), write("a.exe", long), filepath.Join(dir, "missing.md")} {
		if _, err := ReadFile(t.Context(), path); err == nil {
			t.Errorf("%s accepted", path)
		}
	}
}
