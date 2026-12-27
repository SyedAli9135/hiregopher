package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// maxBackupFile protects against a damaged or harmful file filling the disk.
const maxBackupFile = 2 << 30 // 2 GiB

// The names of the files inside a backup.
const (
	backupDatabase = "hiregopher.db"
	backupResume   = "resume.json"
	backupConfig   = "config.json"
	backupLinkedIn = "linkedin.json"
)

// Backup saves the database, master resume and settings in one private file.
func (a *App) Backup(ctx context.Context) (path string, err error) {
	dir := filepath.Join(a.Paths.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create backup folder: %w", err)
	}
	temp, err := os.MkdirTemp(dir, "tmp-*")
	if err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	defer os.RemoveAll(temp)
	database := filepath.Join(temp, backupDatabase)
	if err := a.DB.CopyTo(ctx, database); err != nil {
		return "", err
	}

	// Build the file under a temporary name, so a crash cannot leave one that
	// looks complete. CreateTemp makes it readable only by the user.
	f, err := os.CreateTemp(temp, "backup")
	if err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	z := zip.NewWriter(f)
	err = errors.Join(addFile(z, backupDatabase, database), addFile(z, backupConfig, a.Paths.ConfigFile()))
	for name, path := range map[string]string{backupResume: a.Paths.ResumeFile(), backupLinkedIn: a.Paths.LinkedInFile()} {
		if addErr := addFile(z, name, path); !errors.Is(addErr, fs.ErrNotExist) {
			err = errors.Join(err, addErr) // these may not exist yet
		}
	}
	if err := errors.Join(err, z.Close(), f.Sync(), f.Close()); err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	path = filepath.Join(dir, "hiregopher-"+time.Now().Format("20060102-150405.000")+".zip")
	if err := os.Rename(f.Name(), path); err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	return path, nil
}

func addFile(z *zip.Writer, name, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := z.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return err
}

// Restore replaces the user's data with a backup. It checks the whole backup
// first, and returns a new backup of the data it replaced.
func Restore(ctx context.Context, paths config.Paths, file string) (previous string, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return "", fmt.Errorf("open backup: %w", err)
	}
	defer z.Close()
	temp, err := os.MkdirTemp(paths.DataDir, "restore-*")
	if err != nil {
		return "", fmt.Errorf("restore: %w", err)
	}
	defer os.RemoveAll(temp)

	// Only known names are used, so a backup cannot write anywhere else.
	targets := map[string]string{backupDatabase: paths.DatabaseFile(), backupResume: paths.ResumeFile(),
		backupConfig: paths.ConfigFile(), backupLinkedIn: paths.LinkedInFile()}
	found := map[string]string{}
	for _, entry := range z.File {
		if _, ok := targets[entry.Name]; !ok {
			return "", fmt.Errorf("%s is not a HireGopher backup: it contains %q", file, entry.Name)
		}
		found[entry.Name] = filepath.Join(temp, entry.Name)
		if err := extract(entry, found[entry.Name]); err != nil {
			return "", fmt.Errorf("read backup: %w", err)
		}
	}
	if found[backupDatabase] == "" || found[backupConfig] == "" {
		return "", fmt.Errorf("%s is not a complete HireGopher backup", file)
	}
	if _, err := config.Load(found[backupConfig]); err != nil {
		return "", err
	}
	if path := found[backupResume]; path != "" {
		if _, err := resume.Load(path); err != nil {
			return "", err
		}
	}
	if path := found[backupLinkedIn]; path != "" {
		if _, err := linkedin.Load(path); err != nil {
			return "", err
		}
	}
	db, err := store.Open(ctx, found[backupDatabase]) // also updates an older database
	if err != nil {
		return "", err
	}
	if err := db.Close(); err != nil {
		return "", err
	}

	current, err := store.Open(ctx, paths.DatabaseFile())
	if err != nil {
		return "", err
	}
	previous, err = (&App{DB: current, Paths: paths}).Backup(ctx)
	if err := errors.Join(err, current.Close()); err != nil {
		return "", fmt.Errorf("nothing was changed: %w", err)
	}
	for name, path := range found {
		if err := os.Rename(path, targets[name]); err != nil {
			return previous, fmt.Errorf("restore %s; your previous data is in %s: %w", name, previous, err)
		}
	}
	return previous, nil
}

func extract(entry *zip.File, path string) error {
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, maxBackupFile+1))
	if n > maxBackupFile {
		err = errors.New("the file is too large")
	}
	return errors.Join(err, out.Close())
}
