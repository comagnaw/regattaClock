package regatta

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// originPoller re-hashes the source workbook every originPollInterval and, when
// the schedule *content* has changed (not just the file), raises the RD's
// origin banner. RD only; started from startWatcher, stops with the watcher
// context (persona-plan.md 3b).
func (r *Regatta) originPoller(uri, acceptedHash string, stop <-chan struct{}) {
	if uri == common.EmptyString {
		return // a migrated / originless schedule: nothing to poll
	}
	last := acceptedHash
	t := time.NewTicker(originPollInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			last = r.pollOrigin(uri, last)
		}
	}
}

// pollOrigin hashes uri; on a change it re-reads the workbook off the UI thread
// and hands the candidate to inspectOriginCandidate. Returns the file hash to
// carry forward (unchanged when the file could not be read - a partial save
// retries next tick).
//
// A workbook Excel holds open on Windows - on this computer (including in a
// OneDrive-synced folder), or on another one sharing it over SMB - cannot even
// be hashed, and stays that way until Excel closes it, so every tick fails.
// That is surfaced as the originLocked banner rather than a Debug line:
// otherwise the RD saves changes in Excel and nothing happens, with no sign
// why. The banner clears on the first tick that reads the file.
func (r *Regatta) pollOrigin(uri, lastHash string) string {
	h, err := originHashFunc(uri)
	if err != nil {
		r.noteOriginReadFailure(uri, "hash", err)
		return lastHash
	}
	if h == lastHash {
		r.setOriginLocked(uri, false)
		return lastHash
	}

	candidate, err := reader.ReadExcelFile(uri)
	if err != nil {
		// Locked or mid-save (Excel writes a temp then renames). Do not advance
		// the hash so the next tick tries again.
		r.noteOriginReadFailure(uri, "re-read", err)
		return lastHash
	}

	r.setOriginLocked(uri, false)
	fyne.Do(func() { r.inspectOriginCandidate(candidate) })
	return h
}

// workbookLockedText formats a locked-workbook message for path: byFormat
// (file name, user) when Excel's owner file says who has it open, otherwise
// format (file name). Reading the owner file is a tiny local/share read, fine
// on the poll goroutine or for a one-off import error.
func workbookLockedText(path, format, byFormat string) string {
	file := filepath.Base(path)
	if who, ok := reader.ExcelLockOwner(path); ok {
		return fmt.Sprintf(byFormat, file, who)
	}
	return fmt.Sprintf(format, file)
}

// originHashFunc is an indirection seam so a test can simulate a workbook
// another program holds open on any OS.
var originHashFunc = filesystem.FileHash

// noteOriginReadFailure logs a failed origin poll step and, when the cause is
// another program holding the workbook, raises the locked banner. Other
// failures (mid-save, a missing share) stay at Debug and are retried quietly.
func (r *Regatta) noteOriginReadFailure(uri, step string, err error) {
	if filesystem.IsFileLocked(err) {
		applog.Warn("origin poll: workbook is open in another program", "component", "origin", "step", step, "path", uri, "err", err)
		r.setOriginLocked(uri, true)
		return
	}
	applog.Debug("origin poll: "+step+" failed", "component", "origin", "err", err)
}

// setOriginLocked shows or clears the originLocked banner on the UI thread.
// Clearing also re-arms it: a Dismiss silences one locked spell, not every
// later one.
func (r *Regatta) setOriginLocked(uri string, locked bool) {
	fyne.Do(func() {
		b := r.originLocked
		if b == nil {
			return
		}
		if locked {
			b.show(workbookLockedText(uri, common.OriginLockedBannerFormat, common.OriginLockedByBannerFormat))
			return
		}
		b.dismissed = false
		b.hide()
	})
}

// inspectOriginCandidate compares a freshly parsed workbook to the live schedule
// by content hash. Unchanged content just clears the banner; a real change the
// RD has not already dismissed raises it. Runs on the UI thread.
func (r *Regatta) inspectOriginCandidate(candidate *reader.RegattaData) {
	if r.originBanner == nil {
		return
	}
	current := store.ScheduleFromRegattaData(r.RegattaData)
	next := store.ScheduleFromRegattaData(candidate)
	nextHash := next.ContentHash()

	if nextHash == current.ContentHash() {
		applog.Debug("origin touched, schedule unchanged", "component", "origin")
		r.pendingOrigin = nil
		r.originBanner.hide()
		return
	}
	if nextHash == r.dismissedContentHash {
		return // the RD already declined exactly this change
	}

	r.pendingOrigin = candidate
	summary := originChangeSummary(current, next)
	applog.Info("origin has schedule changes", "component", "origin", "summary", summary)
	r.originBanner.show(fmt.Sprintf(common.OriginChangedBannerFormat, summary))
}

// applyPendingOrigin publishes the pending workbook: it becomes the candidate
// for the RegattaKey guard, which writes regattaSchedule.json when clear to and
// re-enters the director flow so timers pick the change up via their watcher.
func (r *Regatta) applyPendingOrigin() {
	if r.pendingOrigin == nil {
		return
	}
	r.RegattaData = r.pendingOrigin
	r.pendingOrigin = nil
	r.dismissedContentHash = common.EmptyString
	r.originBanner.hide()

	r.guardScheduleWrite(func() {
		applog.Info("schedule origin applied", "component", "origin",
			"name", r.RegattaData.Name, "races", r.RegattaData.ScheduledRaces())
		r.startDirectorFlow()
	})
}

// dismissOrigin hides the banner and records the content hash so the poll does
// not re-raise it for the same change.
func (r *Regatta) dismissOrigin() {
	if r.pendingOrigin != nil {
		r.dismissedContentHash = store.ScheduleFromRegattaData(r.pendingOrigin).ContentHash()
	}
	r.pendingOrigin = nil
	r.originBanner.hide()
}

// originChangeSummary is the one-line "what changed" for the banner. It reuses
// diffSchedule for touched races and adds race additions / removals.
func originChangeSummary(current, next *store.Schedule) string {
	cur := regattaDataFromSchedule(current)
	nxt := regattaDataFromSchedule(next)

	changed := diffSchedule(cur, nxt)
	scratches, moves, times := 0, 0, 0
	for _, ch := range changed {
		if ch.scratch {
			scratches++
		}
		if ch.moved || ch.meta {
			moves++
		}
		if ch.time {
			times++
		}
	}
	added, removed := raceSetDelta(cur, nxt)

	parts := make([]string, 0, 4)
	if n := len(changed); n > 0 {
		detail := make([]string, 0, 3)
		if scratches > 0 {
			detail = append(detail, fmt.Sprintf("%d scratch/restore", scratches))
		}
		if moves > 0 {
			detail = append(detail, fmt.Sprintf("%d lane/class", moves))
		}
		if times > 0 {
			detail = append(detail, fmt.Sprintf("%d time", times))
		}
		seg := fmt.Sprintf("%d race(s) changed", n)
		if len(detail) > 0 {
			seg += " (" + strings.Join(detail, ", ") + ")"
		}
		parts = append(parts, seg)
	}
	if added > 0 {
		parts = append(parts, fmt.Sprintf("%d added", added))
	}
	if removed > 0 {
		parts = append(parts, fmt.Sprintf("%d removed", removed))
	}
	if len(parts) == 0 {
		return "metadata only"
	}
	return strings.Join(parts, ", ")
}

// raceSetDelta counts races present in next but not current, and vice versa.
func raceSetDelta(current, next *reader.RegattaData) (added, removed int) {
	has := func(rd *reader.RegattaData) map[int]bool {
		m := map[int]bool{}
		for _, race := range rd.Races {
			m[race.RaceNumber] = true
		}
		return m
	}
	cur, nxt := has(current), has(next)
	for n := range nxt {
		if !cur[n] {
			added++
		}
	}
	for n := range cur {
		if !nxt[n] {
			removed++
		}
	}
	return added, removed
}
