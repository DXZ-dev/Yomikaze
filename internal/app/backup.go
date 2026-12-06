package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const keepBackups = 7

// BackupDir is where automatic database copies live.
func (a *App) BackupDir() string { return filepath.Join(a.Cfg.DataDir, "backups") }

// BackupNow writes a consistent copy of the database (VACUUM INTO) and prunes old ones.
func (a *App) BackupNow() (string, error) {
	dir := a.BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "mangaku-"+time.Now().Format("2006-01-02-150405")+".db")
	if _, err := a.DB.Exec(fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(name, "'", "''"))); err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "mangaku-*.db"))
	sort.Strings(files)
	for len(files) > keepBackups {
		_ = os.Remove(files[0])
		files = files[1:]
	}
	return name, nil
}

type BackupInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
}

func (a *App) ListBackups() []BackupInfo {
	files, _ := filepath.Glob(filepath.Join(a.BackupDir(), "mangaku-*.db"))
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	out := []BackupInfo{}
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			out = append(out, BackupInfo{Name: filepath.Base(f), Size: st.Size(), At: st.ModTime().Unix()})
		}
	}
	return out
}

func (a *App) backupLoop(ctx context.Context) {
	for {
		l := a.ListBackups()
		if len(l) == 0 || time.Since(time.Unix(l[0].At, 0)) > 24*time.Hour {
			if _, err := a.BackupNow(); err != nil {
				a.Log.Warn("copia automática fallida", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}
