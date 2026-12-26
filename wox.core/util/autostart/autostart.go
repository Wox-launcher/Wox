package autostart

import (
	"errors"
	"fmt"
	"os"
)

// Only Stale identifies an existing, enabled Wox entry with a repairable target.
// A missing entry may have been removed deliberately in system settings.
type Status uint8

const (
	Disabled Status = iota
	Enabled
	RequiresApproval
	NotFound
	Unavailable
	Stale
	Invalid
)

var ErrRequiresApproval = errors.New("login item requires approval in system settings")

// Each adapter snapshots the native entry it inspected. Undo restores the
// original command or file, including any desktop-specific metadata.
type registration struct {
	status Status
	write  func(enable bool) (undo func() error, err error)
}

func ReadStatus() (Status, error) {
	entry, err := inspect()
	if err != nil {
		return Unavailable, err
	}
	return entry.status, nil
}

// Update verifies a user request before committing the corresponding preference.
func Update(enable bool, save func() error) error {
	entry, err := inspect()
	if err != nil {
		return err
	}
	return entry.update(enable, ReadStatus, save)
}

// RepairStale is never a fallback for a missing or disabled registration.
func RepairStale() error {
	entry, err := inspect()
	if err != nil || entry.status != Stale {
		return err
	}
	return entry.update(true, ReadStatus, nil)
}

// Two installations can share a profile. Only a missing target proves that
// an automatic move is safe. A symlink to the current binary is already valid.
func movedTargetStatus(previous, current string) (Status, error) {
	old, err := os.Stat(previous)
	if os.IsNotExist(err) {
		return Stale, nil
	}
	if err != nil {
		return Unavailable, err
	}
	now, err := os.Stat(current)
	if err != nil {
		return Unavailable, err
	}
	if os.SameFile(old, now) {
		return Enabled, nil
	}
	return Invalid, nil
}

func (s Status) matches(enable bool) bool {
	if enable {
		return s == Enabled
	}
	return s == Disabled || s == NotFound
}

// A native request can race another actor or require approval. Check the
// effective state, and never undo an approval decision taken outside Wox.
func (entry registration) update(enable bool, read func() (Status, error), save func() error) (err error) {
	if entry.status == Unavailable {
		return errors.New("autostart status unavailable")
	}
	if entry.status == RequiresApproval {
		return ErrRequiresApproval
	}
	if !entry.status.matches(enable) {
		undo, writeErr := entry.write(enable)
		after, readErr := read()
		if after == RequiresApproval || errors.Is(writeErr, ErrRequiresApproval) {
			return ErrRequiresApproval
		}
		if undo != nil {
			defer func() {
				if err != nil {
					err = errors.Join(err, undo())
				}
			}()
		}
		if readErr != nil {
			return errors.Join(writeErr, readErr)
		}
		if !after.matches(enable) {
			if writeErr != nil {
				return writeErr
			}
			return fmt.Errorf("autostart verification failed (enabled=%t, status=%d)", enable, after)
		}
	}
	if save != nil {
		return save()
	}
	return nil
}
