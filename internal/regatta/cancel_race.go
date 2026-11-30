package regatta

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// Cancelling a race (docs/features/TODO.md "PFT: cancel a race, with a
// reason"): the primary finish timer marks a race that will not be raced -
// usually weather - with a reason. It is recorded in finish.json
// (RaceResult.Cancelled), shown as the race's state in every tree, and
// published in place of results; no Referee Approval is involved. Timing
// already recorded is kept, unpublished, so Un-cancel puts the race back as
// it was. A cancelled race cannot be timed, so it cannot be approved until it
// is un-cancelled.

// canCancelRace reports whether race n's Cancel Race button is live: not yet
// approved, and its clock not open (the clock owns the result while open).
func (r *Regatta) canCancelRace(n int, res store.RaceResult) bool {
	if res.Cancelled != nil {
		return true // Un-cancel
	}
	_, open := r.openClocks[n]
	return !res.Approved && !open
}

// toggleCancelRace opens the cancel dialog for race n, or the un-cancel
// confirmation for a race already cancelled.
func (r *Regatta) toggleCancelRace(n int) {
	if !r.isPublisher() || r.finishLog == nil {
		return
	}
	res := r.finishLog.Races[n]
	if !r.canCancelRace(n, res) {
		return
	}
	if res.Cancelled != nil {
		r.confirmUncancelRace(n, *res.Cancelled)
		return
	}
	r.showCancelRace(n)
}

// showCancelRace asks for the reason: Weather, Water / course conditions, or
// Other (a note required). The note is optional for the other two.
func (r *Regatta) showCancelRace(n int) {
	labels := make([]string, len(store.CancelReasons))
	byLabel := make(map[string]string, len(store.CancelReasons))
	for i, id := range store.CancelReasons {
		labels[i] = store.ReasonLabel(id)
		byLabel[labels[i]] = id
	}
	note := widget.NewEntry()
	note.SetPlaceHolder(common.CancelRaceNotePlaceholder)
	reasons := widget.NewRadioGroup(labels, nil)

	confirm := widget.NewButton(common.CancelRaceConfirmText, nil)
	confirm.Importance = widget.DangerImportance
	keep := widget.NewButton(common.KeepRaceButtonText, nil)
	ready := func() bool { return cancelReady(byLabel[reasons.Selected], note.Text) }
	update := func() { setEnabled(confirm, ready()) }
	reasons.OnChanged = func(string) { update() }
	note.OnChanged = func(string) { update() }
	update()

	intro := widget.NewLabel(common.CancelRaceIntro)
	intro.Wrapping = fyne.TextWrapWord
	form := widget.NewForm(
		widget.NewFormItem(common.CancelRaceReasonLabel, reasons),
		widget.NewFormItem(common.CancelRaceNoteLabel, note),
	)
	d := dialog.NewCustomWithoutButtons(fmt.Sprintf(common.CancelRaceTitleFormat, n), container.NewVBox(intro, form), r.window)
	d.SetButtons([]fyne.CanvasObject{keep, confirm})
	keep.OnTapped = d.Hide
	confirm.OnTapped = func() {
		if !ready() {
			return
		}
		d.Hide()
		r.setRaceCancelled(n, &store.Cancellation{
			Reason: byLabel[reasons.Selected],
			Note:   strings.TrimSpace(note.Text),
			At:     time.Now().UTC(),
		})
	}
	d.Resize(fyne.NewSize(520, 0))
	d.Show()
}

// cancelReady reports whether a cancellation can be recorded: a reason is
// chosen, and Other has a note.
func cancelReady(reason, note string) bool {
	return reason != "" && (reason != store.CancelOther || strings.TrimSpace(note) != "")
}

// confirmUncancelRace asks before clearing race n's cancellation.
func (r *Regatta) confirmUncancelRace(n int, c store.Cancellation) {
	d := dialog.NewConfirm(fmt.Sprintf(common.UncancelRaceTitleFormat, n),
		fmt.Sprintf(common.UncancelRaceMessageFormat, n, c.Why()),
		func(ok bool) {
			if ok {
				r.setRaceCancelled(n, nil)
			}
		}, r.window)
	d.SetConfirmText(common.UncancelRaceButtonText)
	d.SetDismissText(common.KeepRaceButtonText)
	d.Show()
}

// setRaceCancelled records race n's cancellation in finish.json (nil
// un-cancels it). Guarded like the race note: refused while writes are
// blocked, rolled back if the write fails. Un-cancelling a race that holds
// nothing else - no timing, no note - removes its entry, so the start timer
// is no longer locked out of it. Reports whether it was recorded.
func (r *Regatta) setRaceCancelled(n int, c *store.Cancellation) bool {
	if !r.isPublisher() || r.finishLog == nil {
		return false
	}
	prev, existed := r.finishLog.Races[n]
	if (c == nil) == (prev.Cancelled == nil) {
		return true // already so
	}
	if r.writesBlocked {
		r.showPublishError(common.CancelRaceNotRecordedMessage)
		return false
	}
	res := prev
	res.RaceNumber = n
	res.Cancelled = c
	if c == nil && emptyResult(res) {
		delete(r.finishLog.Races, n)
	} else {
		r.finishLog.Races[n] = res
	}
	if err := store.SaveFinish(r.session, r.finishLog); err != nil {
		if existed {
			r.finishLog.Races[n] = prev
		} else {
			delete(r.finishLog.Races, n)
		}
		applog.Error("race cancellation not recorded", "component", "race_tree", "race", n, "error", err)
		r.showPublishError(common.CancelRaceNotRecordedMessage)
		return false
	}
	if c != nil {
		applog.Info("race cancelled", "component", "race_tree", "race", n, "reason", c.Reason)
	} else {
		applog.Info("race un-cancelled", "component", "race_tree", "race", n)
	}
	r.refreshRow(n)
	return true
}

// emptyResult reports whether res records nothing but its race number - no
// timing, approval, note or cancellation.
func emptyResult(res store.RaceResult) bool {
	return res.Cancelled == nil && res.Note == "" && !res.Approved &&
		res.StartedAt == nil && res.FirstFinishAt == nil && res.StoppedAt == nil &&
		res.WinningTime == "" && len(res.Rows) == 0
}

// refreshCancelButton labels race n's Cancel Race / Un-cancel button and
// enables it when canCancelRace allows. Time Race is disabled while the race
// is cancelled.
func (r *Regatta) refreshCancelButton(row *raceRow, res store.RaceResult) {
	if row.cancelBtn == nil {
		return
	}
	text := common.CancelRaceButtonText
	if res.Cancelled != nil {
		text = common.UncancelRaceButtonText
	}
	row.cancelBtn.SetText(text)
	setEnabled(row.cancelBtn, r.canCancelRace(row.raceNumber, res) && !r.writesBlocked)
	setEnabled(row.timeBtn, res.Cancelled == nil)
}
