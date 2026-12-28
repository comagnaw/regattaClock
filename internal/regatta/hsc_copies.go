package regatta

import (
	"errors"
	"fmt"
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

// Copies of the open draft (see hsc.SaveCopy): Save Copy... on the Draft
// tab, a copy before any rebuild unless the HSC unticks it, and Draft
// Copies... on the RegattaCentral tab to open one. A rebuild never replays
// hand edits; a copy is how one is undone.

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
	keep := widget.NewCheck(common.HSCCopyFirst, nil)
	keep.SetChecked(true)
	body := container.NewVBox(text.Wrapping(msg), keep)
	d := dialog.NewCustomConfirm(title, common.HSCRebuildConfirm, common.CancelButtonText, body,
		func(yes bool) {
			if !yes {
				if cancel != nil {
					cancel()
				}
				return
			}
			if keep.Checked {
				v.saveCopy(fmt.Sprintf(common.HSCCopyRebuildFormat, now().Format(common.HSCCopyWhenFormat)), false)
			}
			rebuild()
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// showOpen opens a draft. With one open, it lists that regatta's draft and
// its copies in the folder, each with Open, and Browse... for any other
// draft file; with none open, it goes straight to the file browser.
func (v *hscView) showOpen() {
	if v.file == nil {
		v.openDraft()
		return
	}
	drafts, err := hsc.RegattaDrafts(filepath.Dir(v.filePath), v.file.RegattaID)
	if err != nil {
		applog.Warn("HSC drafts couldn't be listed", "component", "hsc", "error", err)
	}
	var d dialog.Dialog
	browse := widget.NewButton(common.HSCBrowseButton, func() {
		d.Hide()
		v.openDraft()
	})
	rows := container.NewVBox(text.NoteWrapping(common.HSCDraftCopiesNote))
	for _, info := range drafts {
		open := widget.NewButton(common.HSCOpenButton, nil)
		path := info.Path
		open.OnTapped = func() {
			f, err := hsc.LoadFile(path)
			if err != nil {
				dialog.ShowError(errors.New(v.openError(err)), v.r.window)
				return
			}
			d.Hide()
			v.openFile(f, path)
		}
		if path == v.filePath {
			open.SetText(common.HSCDraftCopyOpenNow)
			open.Disable()
		}
		rows.Add(container.NewBorder(nil, nil, nil, open, text.Wrapping(draftCopyLine(info))))
	}
	rows.Add(widget.NewSeparator())
	rows.Add(container.NewBorder(nil, nil, nil, browse, text.Wrapping(common.HSCBrowseNote)))
	d = dialog.NewCustom(common.HSCOpenTitle, common.CloseButtonText, container.NewVScroll(rows), v.r.window)
	d.Resize(fyne.NewSize(560, 420))
	d.Show()
}

// draftCopyLine is a draft's line in the copies list: "Before merging 1x -
// saved Dec 26 14:30, 74 races".
func draftCopyLine(d hsc.DraftInfo) string {
	name := d.Copy
	if name == "" {
		name = common.HSCDraftItself
	}
	races := common.HSCBarNotBuilt
	if d.Races > 0 {
		races = racesText(d.Races)
	}
	return fmt.Sprintf(common.HSCDraftCopyLineFormat, name, d.Saved.Local().Format(common.HSCCopyWhenFormat), races)
}
