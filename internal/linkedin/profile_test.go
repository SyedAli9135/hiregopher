package linkedin

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "export.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, content := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadExport(t *testing.T) {
	p, err := ReadFile(t.Context(), writeZip(t, map[string]string{
		"Profile.csv":     "\ufeffFirst Name,Headline,Birth Date,Summary\nTest,Go Developer,1 Jan,\"Builds services.\nWrite to me@example.com or +1 555 010 9999\"\n",
		"Positions.csv":   "Company Name,Title,New Column,Started On,Finished On\nExample Ltd,Developer,x,Jan 2024,\n",
		"messages.csv":    "CONTENT\nA private message\n",
		"Connections.csv": "Notes:\nbroken \" file\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Headline: Go Developer", "Builds services.", "Title: Developer; Company Name: Example Ltd; Started On: Jan 2024"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("text does not contain %q:\n%s", want, p.Text)
		}
	}
	for _, private := range []string{"example.com", "555", "1 Jan", "private message"} {
		if strings.Contains(p.Text, private) {
			t.Errorf("text contains %q", private)
		}
	}
	if _, err := ReadFile(t.Context(), writeZip(t, map[string]string{"other.csv": "a\nb\n"})); err == nil {
		t.Error("an export without a profile was accepted")
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkedin.json")
	if _, err := Load(path); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("Load() without a file = %v", err)
	}
	if err := Save(path, Profile{Text: "Go Developer", Review: &Review{Headline: "Better"}}); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil || p.Text != "Go Developer" || p.Review == nil || p.Review.Headline != "Better" {
		t.Errorf("Load() = %+v, %v", p, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("permissions %v, %v", info.Mode(), err)
	}
}
