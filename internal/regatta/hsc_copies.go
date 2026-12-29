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
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Versions of the draft (see hsc.SaveCopy). The HSC works on one version at
// a time, open in the regatta's draft: Save writes the changes back to it,
// Save As... saves them under a new name, and Open... opens another one -
// asking first when there are changes Save hasn't written. Every change is
// also saved to the draft at once, so closing the app loses nothing: the
// changes are still there, unsaved, next time.

// now is the clock versions are stamped with; tests set it.
var now = time.Now

// saveDraft is Save: the changes go back to the open version, or, for a
// draft not saved as a version yet, to a new one (Save As...).
func (v *hscView) saveDraft() {
	if v.file == nil {
		return
	}
	if v.file.Open == "" {
		v.saveAsDialog(nil)
		return
	}
	v.writeVersion(v.file.Open)
}

// saveAsDialog asks for a version's name, then saves the draft under it and
// makes it the open version; then runs after, if set, once saved.
func (v *hscView) saveAsDialog(after func()) {
	if v.file == nil {
		return
	}
	name := widget.NewEntry()
	name.SetText(fmt.Sprintf(common.HSCVersionNameDefaultFormat, now().Format(common.HSCCopyWhenFormat)))
	v.form(common.HSCSaveAsTitle, []*widget.FormItem{
		widget.NewFormItem(common.HSCVersionNameLabel, name),
		widget.NewFormItem("", text.NoteWrapping(common.HSCSaveAsNote)),
	}, func() { v.saveAs(name.Text, after) })
}

// saveAs saves the draft as the version name, asking before replacing
// another version of that name.
func (v *hscView) saveAs(name string, after func()) {
	path := filepath.Join(filepath.Dir(v.filePath), hsc.CopyFileName(v.file.Regatta.Name, name))
	save := func() {
		if v.writeVersion(name) && after != nil {
			after()
		}
	}
	if _, err := os.Stat(path); err == nil && name != v.file.Open {
		dialog.ShowConfirm(common.HSCVersionExistsTitle, fmt.Sprintf(common.HSCVersionExistsFormat, name), func(yes bool) {
			if yes {
				save()
			}
		}, v.r.window)
		return
	}
	save()
}

// writeVersion saves the draft as the version name, replacing it, and makes
// it the open version. It reports whether it saved.
func (v *hscView) writeVersion(name string) bool {
	v.writeFile()
	path, err := v.file.SaveCopy(filepath.Dir(v.filePath), name, now(), true)
	if err != nil {
		applog.Warn("HSC version save failed", "component", "hsc", "error", err)
		dialog.ShowError(err, v.r.window)
		return false
	}
	ver, err := hsc.LoadFile(path)
	if err != nil {
		dialog.ShowError(errors.New(v.openError(err)), v.r.window)
		return false
	}
	applog.Info("HSC version saved", "component", "hsc", "version", name)
	v.file.Open, v.version = ver.Copy, ver
	v.writeFile()
	return true
}

// unsavedChanges reports whether the draft has changes its open version
// doesn't (see hsc.File.SameWork); a draft not saved as a version always
// has.
func (v *hscView) unsavedChanges() bool {
	if v.file == nil {
		return false
	}
	v.file.Settings = v.settings
	return v.version == nil || !v.file.SameWork(v.version)
}

// loadOpenVersion reads the draft's open version, to tell whether the
// draft has unsaved changes. A version whose file is gone leaves the draft
// untitled.
func (v *hscView) loadOpenVersion() {
	v.version = nil
	if v.file == nil || v.file.Open == "" {
		return
	}
	path := filepath.Join(filepath.Dir(v.filePath), hsc.CopyFileName(v.file.Regatta.Name, v.file.Open))
	ver, err := hsc.LoadFile(path)
	if err != nil {
		applog.Warn("HSC open version couldn't be read", "component", "hsc", "error", err)
		v.file.Open = ""
		return
	}
	v.version = ver
}

// askSave runs then, first asking whether to save the draft's unsaved
// changes: Save (then then), Don't Save (then, the changes dropped), or
// Cancel.
func (v *hscView) askSave(then func()) {
	if !v.unsavedChanges() {
		then()
		return
	}
	msg := common.HSCSaveChangesUntitled
	if v.file.Open != "" {
		msg = fmt.Sprintf(common.HSCSaveChangesFormat, v.file.Open)
	}
	var d dialog.Dialog
	save := widget.NewButton(common.HSCSaveButton, func() {
		d.Hide()
		if v.file.Open == "" {
			v.saveAsDialog(then)
			return
		}
		if v.writeVersion(v.file.Open) {
			then()
		}
	})
	save.Importance = widget.HighImportance
	dontSave := widget.NewButton(common.HSCDontSaveButton, func() {
		d.Hide()
		then()
	})
	cancel := widget.NewButton(common.CancelButtonText, func() { d.Hide() })
	d = dialog.NewCustomWithoutButtons(common.HSCSaveChangesTitle, container.NewVBox(
		text.Wrapping(msg),
		container.NewHBox(layout.NewSpacer(), cancel, dontSave, save),
	), v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// showOpen lists the regatta's versions, newest first, each with Open and
// Delete..., and Browse... for a draft or version file of another regatta.
// With no draft open, it goes straight to the file browser.
func (v *hscView) showOpen() {
	if v.file == nil {
		v.openDraft()
		return
	}
	drafts, err := hsc.RegattaDrafts(filepath.Dir(v.filePath), v.file.RegattaID)
	if err != nil {
		applog.Warn("HSC versions couldn't be listed", "component", "hsc", "error", err)
	}
	var d dialog.Dialog
	rows := container.NewVBox(text.NoteWrapping(common.HSCOpenNote))
	n := 0
	for _, info := range drafts {
		if info.Copy == "" {
			continue // the regatta's draft, where the open version is worked on
		}
		n++
		path, name := info.Path, info.Copy
		open := widget.NewButton(common.HSCOpenButton, func() {
			d.Hide()
			v.askSave(func() { v.openVersion(path) })
		})
		del := widget.NewButton(common.HSCDeleteVersionButton, func() {
			d.Hide()
			v.confirmDeleteVersion(path, name)
		})
		line := draftCopyLine(info)
		if name == v.file.Open {
			line += common.HSCOpenNowSuffix
		}
		rows.Add(container.NewBorder(nil, nil, nil, container.NewHBox(open, del), text.Wrapping(line)))
	}
	if n == 0 {
		rows.Add(text.Wrapping(common.HSCOpenNone))
	}
	browse := widget.NewButton(common.HSCBrowseButton, func() {
		d.Hide()
		v.openDraft()
	})
	rows.Add(widget.NewSeparator())
	rows.Add(container.NewBorder(nil, nil, nil, browse, text.Wrapping(common.HSCBrowseNote)))
	d = dialog.NewCustom(common.HSCOpenTitle, common.CloseButtonText, container.NewVScroll(rows), v.r.window)
	d.Resize(fyne.NewSize(600, 420))
	d.Show()
}

// openVersion opens the version at path in the draft: everything it holds
// but the export history. Unsaved changes are dropped - askSave comes
// first.
func (v *hscView) openVersion(path string) {
	ver, err := hsc.LoadFile(path)
	if err != nil {
		dialog.ShowError(errors.New(v.openError(err)), v.r.window)
		return
	}
	applog.Info("HSC version opened", "component", "hsc", "version", ver.Copy)
	v.useDraft(v.file.FromVersion(ver), v.filePath)
}

// confirmRebuildWith asks before a settings change lays out a hand-edited
// draft again (flights or heats, Petite Finals, Redraw). Nothing is saved
// to the open version until Save, so the message says how to undo it.
func (v *hscView) confirmRebuildWith(title, msg string, rebuild, cancel func()) {
	if v.file != nil && v.file.Open != "" {
		msg += "\n\n" + fmt.Sprintf(common.HSCRebuildUndoFormat, v.file.Open)
	}
	d := dialog.NewCustomConfirm(title, common.HSCRebuildConfirm, common.CancelButtonText, text.Wrapping(msg),
		func(yes bool) {
			if !yes {
				if cancel != nil {
					cancel()
				}
				return
			}
			rebuild()
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// confirmDeleteVersion asks, then deletes the version file at path and
// shows the list again. Deleting the open version leaves the draft as it
// is, untitled.
func (v *hscView) confirmDeleteVersion(path, name string) {
	dialog.ShowConfirm(common.HSCDeleteVersionTitle, fmt.Sprintf(common.HSCDeleteVersionFormat, name), func(yes bool) {
		if !yes {
			v.showOpen()
			return
		}
		if err := os.Remove(path); err != nil {
			applog.Warn("HSC version delete failed", "component", "hsc", "error", err)
			dialog.ShowError(err, v.r.window)
			return
		}
		applog.Info("HSC version deleted", "component", "hsc", "version", name)
		if name == v.file.Open {
			v.file.Open, v.version = "", nil
			v.writeFile()
		}
		v.showOpen()
	}, v.r.window)
}

// draftCopyLine is a version's line in the Open list: "Before merging 1x -
// saved Dec 26 14:30, 74 races".
func draftCopyLine(d hsc.DraftInfo) string {
	races := common.HSCBarNotBuilt
	if d.Races > 0 {
		races = racesText(d.Races)
	}
	return fmt.Sprintf(common.HSCDraftCopyLineFormat, d.Copy, d.Saved.Local().Format(common.HSCCopyWhenFormat), races)
}
