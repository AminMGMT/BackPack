package backup

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/backpack/backpack/internal/manage/core"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/schedule"
)

// backupMetaName is a synthetic entry stored inside the archive (not written to
// disk on restore) that captures settings living outside ConfigDir — currently
// the auto-refresh interval, which is kept in the crontab.
const backupMetaName = ".backpack-backup.json"

// fleetKeyName is the one file in the config directory that is never archived.
// See where it is skipped, below, and internal/node/seal.go for what it is.
const fleetKeyName = "node.key"

// backupMeta is the sidecar metadata embedded in every backup archive.
type backupMeta struct {
	Version          string `json:"version"`
	Created          string `json:"created"`
	AutoRefreshHours int    `json:"auto_refresh_hours"`
}

// RestoreResult summarises what a restore put back in place.
type RestoreResult struct {
	Files            int      // config files written to disk
	Tunnels          []string // tunnels re-registered as systemd services
	Started          int      // tunnels successfully started
	Failed           int      // tunnels that failed to start
	WebUIConfig      bool     // webui.json was present in the archive
	TelegramConfig   bool     // telegram.json was present in the archive
	AutoRefreshHours int      // auto-refresh interval restored from the archive

	// Warnings are the things the restore carried on past. A restore that half
	// worked and said so is recoverable; one that half worked quietly is
	// discovered weeks later, by whatever stopped happening.
	Warnings []string
}

// WriteBackup streams a gzip-compressed tar of the entire config directory.
//
// Exported because the web panel streams a backup straight to the browser as a
// download; everything else goes through BackupToFile.
// (every tunnel TOML, webui.json, telegram.json, certificates, meta and the
// recorded install path) plus a small sidecar capturing the auto-refresh
// schedule, to w. It is the single source for both the CLI and web downloads.
func WriteBackup(w io.Writer) error { return writeBackupTree(w, app.ConfigDir) }

// writeBackupTree is WriteBackup against a named root, so that the archive
// itself can be exercised against a tree a test builds rather than against the
// one real installation on the machine.
func writeBackupTree(w io.Writer, root string) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)

	if err := writeBackupEntries(tw, root); err != nil {
		tw.Close()
		gz.Close()
		return err
	}

	// Both of these were deferred, and a deferred Close reports to nobody.
	// They are not cleanup: closing the tar writer writes the archive's footer
	// and closing the gzip writer writes the compressed trailer, so a failure
	// here — a full disk, a browser that hung up — is the difference between a
	// backup and most of one. Reported as an error, the caller deletes the file
	// and says so; discarded, it returns success over a truncated archive that
	// is not found to be short until the day it is needed.
	if err := tw.Close(); err != nil {
		gz.Close()
		return fmt.Errorf("finishing the archive: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("finishing compression: %w", err)
	}
	return nil
}

// writeBackupEntries puts the sidecar and the whole config tree into tw.
func writeBackupEntries(tw *tar.Writer, root string) error {
	// Sidecar metadata for settings that don't live under ConfigDir.
	meta := backupMeta{
		Version:          app.Version,
		Created:          time.Now().UTC().Format(time.RFC3339),
		AutoRefreshHours: schedule.AutoRefreshHours(),
	}
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("describing the backup: %w", err)
	}
	if err := tw.WriteHeader(&tar.Header{
		Name: backupMetaName,
		Mode: 0600,
		Size: int64(len(metaJSON)),
	}); err != nil {
		return err
	}
	if _, err := tw.Write(metaJSON); err != nil {
		return err
	}

	// Walk the config directory and add every file, preserving relative paths
	// and permissions (so 0600 key/config files stay 0600 on restore).
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// The metrics collectors and the atomic writers publish a file by
			// writing a temporary one and renaming it, so an entry listed a
			// moment ago can be gone by the time it is looked at. That is the
			// directory being live, not a backup that failed.
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		// The fleet's sealing key is deliberately not in the archive.
		//
		// It is the whole of what the sealing is worth. The registry beside it
		// holds the root password of every managed server, and a backup is a
		// thing people move — downloaded through the panel, sent through the
		// bot, kept on a laptop, attached to a support message. Sealed with a
		// key that travels in the same file, that is plaintext with extra
		// steps.
		//
		// Restoring onto the machine that took the backup still works, because
		// a restore seeds its staging tree from the live directory and keeps a
		// file the archive does not mention. Restoring onto a different machine
		// leaves those passwords unreadable, and the fleet screen asks for them
		// again — which is what an operator would choose if they were asked
		// whether a backup should carry them.
		if rel == fleetKeyName {
			return nil
		}

		// A half-written publication is not part of the configuration. It is
		// either renamed into place a moment later (and archived under its real
		// name on the next backup) or removed by its writer.
		if isPublishTemp(rel) {
			return nil
		}

		// Anything that is not a directory or an ordinary file is refused
		// rather than archived. A symlink here produced an entry with no
		// target recorded and no content behind it — neither the link nor the
		// file it pointed at — so the archive looked complete and restored to
		// something that was not. This directory is written by Backpack and
		// holds configs, certificates and JSON; a symlink in it is a surprise,
		// and the time to hear about a surprise in a backup is while it is
		// being taken.
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to back up %s: not a regular file (%s)", rel, info.Mode().Type())
		}

		if !info.IsDir() {
			return writeFileEntry(tw, path, filepath.ToSlash(rel))
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel) + "/"
		return tw.WriteHeader(hdr)
	})
}

// isPublishTemp reports whether rel, relative to the config directory, is the
// temporary half of an atomic publication: "<name>.json.tmp" from the metrics
// writers, or ".<name>-<random>.tmp" from app.WriteFileAtomic.
func isPublishTemp(rel string) bool {
	if filepath.Dir(rel) != "." || !strings.HasSuffix(rel, ".tmp") {
		return false
	}
	return strings.HasSuffix(rel, ".json.tmp") || strings.HasPrefix(rel, ".")
}

// writeFileEntry archives one file from a single open descriptor. The header's
// size and the bytes written come from the same file: a collector that renames
// a new snapshot over this one between the directory walk and here would
// otherwise leave a header for the old size in front of the new content, and
// the archive would fail, or be silently wrong, depending on which was longer.
func writeFileEntry(tw *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // replaced and removed since it was listed
		}
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to back up %s: not a regular file (%s)", name, info.Mode().Type())
	}
	hdr, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	hdr.Name = name
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if _, err := io.CopyN(tw, f, hdr.Size); err != nil {
		return fmt.Errorf("archive %s: %w", name, err)
	}
	return nil
}

// backupRetention is how many backup archives are kept in the backup folder;
// older ones are pruned automatically so backups never fill the disk.
const backupRetention = 10

// partialAge is how old an unfinished archive must be before it is swept up.
// Long enough that a backup running right now in another process is never
// mistaken for wreckage.
const partialAge = time.Hour

// pruneBackups deletes all but the newest backupRetention archives in dir, and
// sweeps up any partial file left behind by a backup that did not finish.
func pruneBackups(dir string) {
	sweepPartials(dir)

	matches, _ := filepath.Glob(filepath.Join(dir, "backpack-backup-*.tar.gz"))
	if len(matches) <= backupRetention {
		return
	}
	// Names are timestamped, so lexical order is chronological.
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	for _, old := range matches[backupRetention:] {
		os.Remove(old)
	}
}

// sweepPartials removes stale temporary archives. A backup that is interrupted
// hard enough — the machine loses power mid-write — never runs its own
// cleanup, and without this the leftovers accumulate in the backup directory
// for as long as the host lives. They are named so they cannot be mistaken for
// a backup and are not counted against the retention limit.
func sweepPartials(dir string) {
	matches, _ := filepath.Glob(filepath.Join(dir, ".backpack-backup-*.partial"))
	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil || time.Since(info.ModTime()) < partialAge {
			continue
		}
		os.Remove(path)
	}
}

// BackupToFile writes a timestamped backup archive into dir and returns its
// path. dir is created if missing, and old archives beyond the retention limit
// are pruned.
// It is written to a temporary file in the same directory and renamed into
// place once it is complete and on disk, so a name matching
// backpack-backup-*.tar.gz is always a whole archive. Writing straight to the
// final name meant an interrupted backup — a full disk, a reboot, a killed
// process — left a truncated file sitting under a name that says otherwise,
// which pruning then counts as one of the ten kept and a restore accepts as
// far as the point it was cut off.
func BackupToFile(dir string) (string, error) {
	return publishBackup(dir, WriteBackup)
}

// publishBackup writes whatever write produces into dir under a backup name,
// atomically. Taking the writer as an argument keeps the publishing — the
// temporary file, the fsync, the rename, the cleanup on failure — testable
// without a config directory to archive.
func publishBackup(dir string, write func(io.Writer) error) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(dir, ".backpack-backup-*.partial")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	// Until the rename, every path out of here removes the partial file.
	defer func() {
		if tmpPath != "" {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()

	// CreateTemp makes it 0600 already; this says so out loud, because the
	// archive holds every tunnel token and private key on the host.
	if err := tmp.Chmod(0600); err != nil {
		return "", err
	}
	if err := write(tmp); err != nil {
		return "", err
	}
	// Fsync before the rename: without it the rename can reach the disk before
	// the bytes do, and a crash in between leaves a correctly named archive
	// with nothing, or part of something, inside it.
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	path, err := freeBackupPath(dir)
	if err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return "", err
	}
	tmpPath = "" // published; the cleanup above must not delete it now

	syncDir(dir)
	pruneBackups(dir)
	return path, nil
}

// freeBackupPath returns a timestamped archive path that nothing is using.
//
// The timestamp resolves to the second, so an automatic backup and one taken
// from the panel or the bot in that same second used to land on one name and
// the second quietly replaced the first. A suffix is appended rather than a
// random name so that the lexical order the pruning relies on is still
// chronological.
func freeBackupPath(dir string) (string, error) {
	stamp := time.Now().Format("20060102-150405")
	for n := 0; n < 100; n++ {
		name := fmt.Sprintf("backpack-backup-%s.tar.gz", stamp)
		if n > 0 {
			name = fmt.Sprintf("backpack-backup-%s-%d.tar.gz", stamp, n)
		}
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		}
	}
	return "", fmt.Errorf("could not find an unused backup name in %s", dir)
}

// syncDir flushes a directory entry so a rename survives a crash. Best effort:
// the backup is already written and named, and a platform that will not open a
// directory is not a reason to report failure.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}

// Restore reads a backup archive produced by WriteBackup and puts the
// configuration it holds in place, then re-registers a systemd service for
// every tunnel it finds and starts them. It also restores the auto-refresh
// schedule from the archive sidecar.
//
// Nothing in the live config directory changes until the whole archive has
// been read, checked and staged; see internal/manage/restore.go.
//
// The caller is responsible for (re)starting the web-panel service afterwards —
// that lives in the webui package to avoid an import cycle.
func Restore(r io.Reader) (RestoreResult, error) {
	var res RestoreResult

	if err := os.MkdirAll(app.ConfigDir, 0755); err != nil {
		return res, err
	}

	// Beside the config directory, so the commit is a rename rather than a copy
	// across filesystems — and so a restore cannot half-succeed for want of
	// space somewhere else.
	stage, err := os.MkdirTemp(filepath.Dir(app.ConfigDir), ".backpack-restore-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(stage)

	contents, err := stageRestore(r, app.ConfigDir, stage)
	if err != nil {
		// Staging failed, so the live directory was never touched.
		return res, err
	}
	if err := commitRestore(app.ConfigDir, stage); err != nil {
		return res, err
	}

	res.Files = contents.Files
	res.WebUIConfig = contents.WebUIConfig
	res.TelegramConfig = contents.TelegramConfig
	res.AutoRefreshHours = contents.AutoRefreshHours
	res.Warnings = append(res.Warnings, contents.Warnings...)
	sawConfig := contents.SawTunnelConfig

	if sawConfig {
		// Re-register a systemd unit for every restored tunnel, then start them.
		tunnels := core.List()
		unitFailed := map[string]bool{}
		for _, t := range tunnels {
			res.Tunnels = append(res.Tunnels, t.Name)
			if err := core.WriteUnit(t.Name); err != nil {
				unitFailed[t.Name] = true
			}
		}
		_ = core.DaemonReload()
		for _, t := range tunnels {
			if unitFailed[t.Name] {
				res.Failed++
				continue
			}
			// Enabled first so it survives a reboot, then restarted.
			//
			// Starting is not enough: `systemctl start` does nothing to a
			// service that is already running, so a tunnel that was up would
			// carry on with the configuration it was started with and quietly
			// ignore the one just restored. It would also keep writing its old
			// traffic totals over the restored ones.
			if err := core.StartService(app.ServiceName(t.Name)); err != nil {
				res.Failed++
				continue
			}
			if err := core.RestartService(app.ServiceName(t.Name)); err != nil {
				res.Failed++
				continue
			}
			res.Started++
		}
	}

	// Restore the auto-refresh schedule captured in the sidecar.
	if res.AutoRefreshHours > 0 {
		_ = schedule.SetAutoRefresh(res.AutoRefreshHours)
	}

	return res, nil
}
