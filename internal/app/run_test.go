package app

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/store"
)

func TestOnlyOneRunAtATime(t *testing.T) {
	a, _ := testApp(t, `{}`)
	id, err := a.DB.StartRun(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.RunDaily(t.Context()); !errors.Is(err, store.ErrRunning) {
		t.Fatalf("second run: %v, want ErrRunning", err)
	}
	if err := a.DB.FinishRun(t.Context(), id, 3, 2, "one source failed"); err != nil {
		t.Fatal(err)
	}
	runs, err := a.DB.Runs(t.Context())
	if err != nil || len(runs) != 1 || runs[0].Added != 3 || runs[0].Scored != 2 || runs[0].Finished.IsZero() {
		t.Errorf("Runs() = %+v, %v", runs, err)
	}
}

func TestForgetOldJobs(t *testing.T) {
	used, unused := testJob("1", "Go Developer"), testJob("2", "Go Developer")
	used.Description, unused.Description = "Used", "Unused"
	a, _ := testApp(t, `{}`, used, unused)
	if err := a.DB.SetStatus(t.Context(), 1, "applied", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.DB.ForgetOldJobs(t.Context(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{1: "Used", 2: ""} {
		if j, err := a.DB.Job(t.Context(), id); err != nil || j.Description != want {
			t.Errorf("job %d has text %q, %v; want %q", id, j.Description, err, want)
		}
	}
}

// restorable returns an app whose database is in the standard place.
func restorable(t *testing.T) *App {
	t.Helper()
	a, _ := testApp(t, `{"port":9000}`)
	a.DB.Close()
	db, err := store.Open(t.Context(), a.Paths.DatabaseFile())
	if err != nil {
		t.Fatal(err)
	}
	a.DB = db
	return a
}

func TestBackupAndRestore(t *testing.T) {
	a := restorable(t)
	count := func() int {
		db, err := store.Open(t.Context(), a.Paths.DatabaseFile())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		n, err := db.CountJobs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := a.DB.AddManualJob(t.Context(), testJob("1", "Go Developer")); err != nil {
		t.Fatal(err)
	}
	backup, err := a.Backup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(backup); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("backup permissions: %v, %v", info.Mode(), err)
	}

	// Lose everything, then go back.
	if err := a.DB.DeleteAllJobs(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.DB.Close()
	if err := os.WriteFile(a.Paths.ConfigFile(), []byte(`{"port":9999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	previous, err := Restore(t.Context(), a.Paths, backup)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := a.Config()
	if n := count(); n != 1 || err != nil || cfg.Port != 9000 {
		t.Errorf("after restore: %d jobs, port %d, %v", n, cfg.Port, err)
	}
	if _, err := a.Resume(); err != nil {
		t.Error(err)
	}
	if _, err := Restore(t.Context(), a.Paths, previous); err != nil || count() != 0 {
		t.Errorf("the replaced data cannot be restored: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.Paths.DataDir, "restore-*")); len(left) > 0 {
		t.Errorf("temporary files are left: %v", left)
	}
}

func TestRestoreRejectsOtherFiles(t *testing.T) {
	a := restorable(t)
	defer a.DB.Close()
	before, err := os.ReadFile(a.Paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string]map[string]string{
		"outside path": {"../evil": "x"},
		"incomplete":   {"config.json": "{}"},
		"bad database": {"config.json": "{}", "hiregopher.db": strings.Repeat("not a database", 100)},
		"bad settings": {"config.json": `{"port":1}`, "hiregopher.db": ""},
	} {
		path := filepath.Join(t.TempDir(), "backup.zip")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for file, content := range files {
			w, err := z.Create(file)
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
		if _, err := Restore(t.Context(), a.Paths, path); err == nil {
			t.Errorf("%s: restored", name)
		}
	}
	if after, err := os.ReadFile(a.Paths.ConfigFile()); err != nil || string(after) != string(before) {
		t.Errorf("a rejected backup changed the settings, %v", err)
	}
}
