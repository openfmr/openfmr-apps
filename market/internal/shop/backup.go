package shop

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const keptBackups = 14

// Backup writes a whole copy of the database into a folder once a day, and keeps the last 14, until ctx
// ends. The folder must also be copied to another computer: it is of no use if this one is gone.
func (s *Shop) Backup(ctx context.Context, folder string, log *slog.Logger) {
	for {
		if err := s.backup(ctx, folder); err != nil && ctx.Err() == nil {
			log.Error("the backup could not be written")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute): // it looks often, because this program may start at any time
		}
	}
}

func (s *Shop) backup(ctx context.Context, folder string) error {
	name := filepath.Join(folder, "market-"+s.Now().UTC().Format("2006-01-02")+".db")
	if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
		return err // there is one of today
	}
	// Under another name until it is whole, so that nobody takes half of one for a backup.
	half := name + ".half"
	if err := os.Remove(half); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, half); err != nil {
		return err
	}
	// The group may read it, for whoever copies it to another computer.
	if err := errors.Join(os.Chmod(half, 0o640), os.Rename(half, name)); err != nil {
		return err
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	var old []string
	for _, f := range files {
		if strings.HasPrefix(f.Name(), "market-") && strings.HasSuffix(f.Name(), ".db") {
			old = append(old, f.Name())
		}
	}
	slices.Sort(old)
	for _, f := range old[:max(0, len(old)-keptBackups)] {
		if err := os.Remove(filepath.Join(folder, f)); err != nil {
			return err
		}
	}
	return nil
}
