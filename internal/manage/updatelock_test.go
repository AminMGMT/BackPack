//go:build unix

package manage

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestOnlyOneUpdateRunsAtATime(t *testing.T) {
	old := updateLockPath
	updateLockPath = filepath.Join(t.TempDir(), "update.lock")
	t.Cleanup(func() { updateLockPath = old })

	err := whileUpdating(nil, func() error {
		ran := false
		if err := whileUpdating(nil, func() error { ran = true; return nil }); !errors.Is(err, ErrUpdateRunning) || ran {
			t.Errorf("a second update ran: ran=%v err=%v", ran, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := whileUpdating(nil, func() error { return nil }); err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
}

func TestUpdateGoesOnWhereTheLockCannotBeMade(t *testing.T) {
	old := updateLockPath
	updateLockPath = filepath.Join(t.TempDir(), "missing", "update.lock")
	t.Cleanup(func() { updateLockPath = old })

	ran := false
	if err := whileUpdating(nil, func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
}
