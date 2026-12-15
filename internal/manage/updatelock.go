package manage

import (
	"errors"

	"github.com/backpack/backpack/internal/app"
)

// Updates and roll-backs replace the binary and restart every tunnel. The menu,
// the panel and the Telegram bot can each start one, from separate processes,
// and two at once would snapshot and restart over each other.

// updateLockPath is a variable so tests can point it somewhere writable.
var updateLockPath = app.ConfigDir + "/update.lock"

// ErrUpdateRunning is returned while another update or roll-back holds the lock.
var ErrUpdateRunning = errors.New("another update or roll-back is already running on this server")

// whileUpdating runs op holding the update lock.
func whileUpdating(logf func(string), op func() error) error {
	release, err := lockUpdates(updateLockPath)
	if errors.Is(err, ErrUpdateRunning) {
		return err
	}
	if err != nil {
		// A server where the file cannot be made can still be updated.
		if logf != nil {
			logf("Could not take the update lock (" + err.Error() + ") — going on without it.")
		}
		return op()
	}
	defer release()
	return op()
}
