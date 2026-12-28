package regatta

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Versions of the draft (see hsc.SaveCopy): Save Version... on the draft
// bar, one saved before a Start Over unless the HSC unticks it and before
// every restore, and Versions... to restore one into the draft. The HSC
// always works in the regatta's one draft; a version is never edited.

// now is the clock copies are stamped with; tests set it.
var now = time.Now

// saveCopyDialog asks for a copy's name, then saves it beside the draft.
func (v *hscView) saveCopyDialog() {
	if v.file == nil {
		return
	}
	name := widget.NewEntry()
	name.SetText(fmt.Sprintf(common.HSCCopyNameDefaultFormat, now().Format(common.HSCCopyWhenFormat)))
	v.form(common.HSCSaveCopyTitle, []*widget.FormItem{
		widget.NewFormItem(common.HSCCopyNameLabel, name),
		widget.NewFormItem("", text.NoteWrapping(common.HSCSaveCopyNote)),
	}, func() { v.saveCopy(name.Text, true) })
}

// saveCopy saves the draft as a copy named name, asking before replacing
// one of that name when ask is set (and replacing it otherwise). It says
// where the copy went when ask is set; it reports whether it saved.
func (v *hscView) saveCopy(name string, ask bool) bool {
	if v.file == nil {
		return false
	}
	v.writeFile() // the copy holds the draft as it is now
	dir := filepath.Dir(v.filePath)
	path, err := v.file.SaveCopy(dir, name, now(), !ask)
	switch {
	case errors.Is(err, hsc.ErrCopyExists):
		dialog.ShowConfirm(common.HSCCopyExistsTitle, fmt.Sprintf(common.HSCCopyExistsFormat, name), func(yes bool) {
			if yes {
				v.saveCopy(name, false)
				dialog.ShowInformation(common.HSCSaveCopyTitle, fmt.Sprintf(common.HSCCopySavedFormat, filepath.Base(path)), v.r.window)
			}
		}, v.r.window)
		return false
	case err != nil:
		applog.Warn("HSC draft copy failed", "component", "hsc", "error", err)
		dialog.ShowError(err, v.r.window)
		return false
	}
	applog.Info("HSC draft copy saved", "component", "hsc", "file", filepath.Base(path))
	if ask {
		dialog.ShowInformation(common.HSCSaveCopyTitle, fmt.Sprintf(common.HSCCopySavedFormat, filepath.Base(path)), v.r.window)
	}
	return true
}

// confirmRebuildWith asks before a rebuild, with a "Save a copy first" box,
// ticked, that saves the draft as it is before rebuild runs.
func (v *hscView) confirmRebuildWith(title, msg string, rebuild, cancel func()) {
	// The box is offered only when the draft holds work no version has;
	// otherwise there is nothing a version would keep.
	unsaved := v.unsavedWork()
	keep := widget.NewCheck(common.HSCCopyFirst, nil)
	keep.SetChecked(unsaved)
	body := container.NewVBox(text.Wrapping(msg))
	if unsaved {
		body.Add(keep)
	}
	d := dialog.NewCustomConfirm(title, common.HSCRebuildConfirm, common.CancelButtonText, body,
		func(yes bool) {
			if !yes {
				if cancel != nil {
					cancel()
				}
				return
			}
			if keep.Checked && !v.saveSnapshot(common.HSCCopyRebuildName) {
				return
			}
			rebuild()
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// showVersions lists the draft's versions in its folder, newest first,
// each with Restore.
func (v *hscView) showVersions() {
	if v.file == nil {
		return
	}
	drafts, err := hsc.RegattaDrafts(filepath.Dir(v.filePath), v.file.RegattaID)
	if err != nil {
		applog.Warn("HSC versions couldn't be listed", "component", "hsc", "error", err)
	}
	var d dialog.Dialog
	rows := container.NewVBox(text.NoteWrapping(common.HSCVersionsNote))
	n := 0
	for _, info := range drafts {
		if info.Copy == "" {
			continue // the draft itself
		}
		n++
		path, name := info.Path, info.Copy
		restore := widget.NewButton(common.HSCRestoreButton, func() {
			d.Hide()
			v.confirmRestore(path, name)
		})
		del := widget.NewButton(common.HSCDeleteVersionButton, func() {
			d.Hide()
			v.confirmDeleteVersion(path, name)
		})
		rows.Add(container.NewBorder(nil, nil, nil, container.NewHBox(restore, del), text.Wrapping(draftCopyLine(info))))
	}
	if n == 0 {
		rows.Add(text.Wrapping(common.HSCVersionsNone))
	}
	d = dialog.NewCustom(common.HSCVersionsTitle, common.CloseButtonText, container.NewVScroll(rows), v.r.window)
	d.Resize(fyne.NewSize(560, 420))
	d.Show()
}

// confirmRestore asks, then restores the version at path into the draft.
// When the draft holds work no version has, a ticked box saves it first as
// "Before last restore".
func (v *hscView) confirmRestore(path, name string) {
	unsaved := v.unsavedWork()
	keep := widget.NewCheck(common.HSCCopyFirst, nil)
	keep.SetChecked(unsaved)
	body := container.NewVBox(text.Wrapping(fmt.Sprintf(common.HSCRestoreFormat, name)))
	if unsaved {
		body.Add(keep)
	}
	d := dialog.NewCustomConfirm(common.HSCRestoreTitle, common.HSCRestoreButton, common.CancelButtonText, body,
		func(yes bool) {
			if yes {
				v.restoreVersion(path, keep.Checked)
			}
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// restoreVersion makes the version at path the draft: everything it holds
// but the export history. With keep, the draft as it was is saved first as
// "Before last restore". The version itself is left as it was.
func (v *hscView) restoreVersion(path string, keep bool) {
	ver, err := hsc.LoadFile(path)
	if err != nil {
		dialog.ShowError(errors.New(v.openError(err)), v.r.window)
		return
	}
	if keep && !v.saveSnapshot(common.HSCRestoreSnapshotName) {
		return
	}
	applog.Info("HSC version restored", "component", "hsc", "version", ver.Copy)
	v.useDraft(v.file.Restore(ver), v.filePath)
}

// saveSnapshot saves the draft as the automatic version name ("Before last
// restore"), replacing the one before: one undo, not a growing list.
func (v *hscView) saveSnapshot(name string) bool {
	v.writeFile()
	if _, err := v.file.SaveCopy(filepath.Dir(v.filePath), name, now(), true); err != nil {
		applog.Warn("HSC version save failed", "component", "hsc", "error", err)
		dialog.ShowError(err, v.r.window)
		return false
	}
	return true
}

// unsavedWork reports whether the draft holds work no version in its folder
// has (see hsc.File.SameWork): what Restore and Start Over would lose.
func (v *hscView) unsavedWork() bool {
	if v.file == nil {
		return false
	}
	v.file.Settings = v.settings
	drafts, err := hsc.RegattaDrafts(filepath.Dir(v.filePath), v.file.RegattaID)
	if err != nil {
		return true
	}
	for _, d := range drafts {
		if d.Copy == "" {
			continue
		}
		if ver, err := hsc.LoadFile(d.Path); err == nil && v.file.SameWork(ver) {
			return false
		}
	}
	return true
}

// confirmDeleteVersion asks, then deletes the version file at path and
// shows the list again.
func (v *hscView) confirmDeleteVersion(path, name string) {
	dialog.ShowConfirm(common.HSCDeleteVersionTitle, fmt.Sprintf(common.HSCDeleteVersionFormat, name), func(yes bool) {
		if !yes {
			v.showVersions()
			return
		}
		if err := os.Remove(path); err != nil {
			applog.Warn("HSC version delete failed", "component", "hsc", "error", err)
			dialog.ShowError(err, v.r.window)
			return
		}
		applog.Info("HSC version deleted", "component", "hsc", "version", name)
		v.showVersions()
	}, v.r.window)
}

// draftCopyLine is a draft's line in the copies list: "Before merging 1x -
// saved Dec 26 14:30, 74 races".
func draftCopyLine(d hsc.DraftInfo) string {
	name := d.Copy
	races := common.HSCBarNotBuilt
	if d.Races > 0 {
		races = racesText(d.Races)
	}
	return fmt.Sprintf(common.HSCDraftCopyLineFormat, name, d.Saved.Local().Format(common.HSCCopyWhenFormat), races)
}
