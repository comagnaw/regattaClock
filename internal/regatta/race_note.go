package regatta

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// Race notes (docs/features/heat-sheet-metadata.md): the primary finish
// timer adds a short remark to a race with an approved result - "Restarted
// after equipment failure in lane 3" - stored in finish.json and published
// with the race. Editing a published race's note changes its revision, so
// its button asks to Re-publish.

// editRaceNote opens the note editor for race n.
func (r *Regatta) editRaceNote(n int) {
	if !r.isPublisher() || r.finishLog == nil {
		return
	}
	res, ok := r.finishLog.Races[n]
	if !ok || !store.CanPublish(res) {
		return
	}
	entry := widget.NewMultiLineEntry()
	entry.SetPlaceHolder(common.RaceNotePlaceholder)
	entry.SetText(res.Note)
	entry.Wrapping = fyne.TextWrapWord
	d := dialog.NewForm(fmt.Sprintf(common.RaceNoteTitleFormat, n), common.SaveButtonText, common.CancelButtonText,
		[]*widget.FormItem{widget.NewFormItem(common.RaceNoteLabel, entry)},
		func(save bool) {
			if save {
				r.setRaceNote(n, entry.Text)
			}
		}, r.window)
	d.Resize(fyne.NewSize(480, 220))
	d.Show()
}

// setRaceNote records race n's note in finish.json. Guarded like the publish
// settings: refused while writes are blocked, rolled back if the write fails.
// Reports whether it was recorded.
func (r *Regatta) setRaceNote(n int, note string) bool {
	if !r.isPublisher() || r.finishLog == nil {
		return false
	}
	res, ok := r.finishLog.Races[n]
	if !ok {
		return false
	}
	note = strings.TrimSpace(note)
	if note == res.Note {
		return true
	}
	if r.writesBlocked {
		r.showPublishError(common.RaceNoteNotRecordedMessage)
		return false
	}
	prev := res.Note
	res.Note = note
	r.finishLog.Races[n] = res
	if err := store.SaveFinish(r.session, r.finishLog); err != nil {
		res.Note = prev
		r.finishLog.Races[n] = res
		applog.Error("race note not recorded", "component", "publish", "race", n, "error", err)
		r.showPublishError(common.RaceNoteNotRecordedMessage)
		return false
	}
	applog.Info("race note set", "component", "publish", "race", n, "empty", note == "")
	r.refreshRow(n)
	return true
}

// refreshNoteButton enables a race's Note button with its Publish button's
// condition (an approved result), and marks it when the race has a note.
func (r *Regatta) refreshNoteButton(row *raceRow, res store.RaceResult) {
	if row.noteBtn == nil {
		return
	}
	text := common.RaceNoteButtonText
	if res.Note != "" {
		text = common.RaceNoteSetButtonText
	}
	row.noteBtn.SetText(text)
	setEnabled(row.noteBtn, store.CanPublish(res) && !r.publishing)
}
