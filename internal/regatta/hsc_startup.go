package regatta

import (
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Choosing the regatta (author, 2027-01-02): the HSC starts by saying which
// regatta is loaded and choosing it on purpose - continue the last one, open
// another regatta's folder, or start a new regatta in a folder of its own -
// as RD and the timers do. Switch Regatta... in the draft bar asks the same
// while working.

// folderDraft is a regatta's draft found in a folder.
type folderDraft struct {
	file *hsc.File
	path string
}

// folderDrafts are the regattas' drafts in dir - not their saved versions -
// in file-name order. A file that can't be read is skipped.
func folderDrafts(dir string) []folderDraft {
	paths, _ := filepath.Glob(filepath.Join(dir, "*"+hsc.FileExt))
	var out []folderDraft
	for _, p := range paths {
		f, err := hsc.LoadFile(p)
		if err != nil || f.Copy != "" {
			continue
		}
		out = append(out, folderDraft{f, p})
	}
	return out
}

// regattaSummary describes a regatta's draft for choosing it: the regatta,
// its size, its folder and the state of its open version.
func regattaSummary(f *hsc.File, path string) string {
	head := f.Regatta.Name
	if !f.Regatta.Date.IsZero() {
		head += common.HSCBarSep + f.Regatta.Date.Format(common.HSCOverviewDateFormat)
	}
	events, entries, _ := regattaCounts(f.Regatta)
	lines := []string{
		head,
		fmt.Sprintf(common.HSCStartCountsFormat, events, entries),
		fmt.Sprintf(common.HSCStartFolderFormat, filepath.Dir(path)),
	}
	version := f.Open
	if version == "" {
		version = common.HSCUntitled
	}
	state := common.HSCBarNotBuilt
	switch {
	case f.Placed == nil:
	case f.Placed.Auto:
		state = common.HSCBarFollows
	default:
		state = common.HSCBarEdited
	}
	parts := []string{state}
	switch n := len(f.Exports); n {
	case 0:
	case 1:
		parts = append(parts, common.HSCStartExportedOnce)
	default:
		parts = append(parts, fmt.Sprintf(common.HSCStartExportedFormat, n))
	}
	lines = append(lines, fmt.Sprintf(common.HSCStartVersionFormat, version, strings.Join(parts, common.HSCBarSep)))
	return strings.Join(lines, "\n")
}

// chooser is the regatta dialog on show. closed marks it answered, so
// closing it by a button isn't taken for Cancel.
type chooser struct {
	d      dialog.Dialog
	closed bool
}

// close hides the dialog as answered.
func (c *chooser) close() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	c.d.Hide()
}

// chooseRegatta asks which regatta to work on. At start-up it offers the
// last draft, if it is still there, to continue, and cancel calls back (the
// persona picker; nil stays on the empty window). From Switch Regatta...
// it shows the open regatta, and Cancel keeps working on it.
func (v *hscView) chooseRegatta(atStart bool, back func()) {
	var last *hsc.File
	lastPath := ""
	if atStart {
		if p := v.prefs.String(hscKey(common.PrefHSCDraftPath)); p != "" {
			if f, err := loadIfExists(p); err == nil && f != nil {
				last, lastPath = f, p
			}
		}
	} else if v.file != nil {
		last, lastPath = v.file, v.filePath
	}

	c := &chooser{}
	v.chooser = c
	rows := container.NewVBox()
	title := common.HSCStartTitle
	var buttons []fyne.CanvasObject
	switch {
	case last != nil && atStart:
		title = common.HSCStartContinueTitle
		rows.Add(text.Wrapping(regattaSummary(last, lastPath)))
		cont := widget.NewButton(common.HSCStartContinue, func() {
			c.close()
			v.openFile(last, lastPath)
		})
		cont.Importance = widget.HighImportance
		buttons = append(buttons, cont)
	case last != nil:
		title = common.HSCSwitchTitle
		rows.Add(text.BoldLabel(common.HSCSwitchOpenNow))
		rows.Add(text.Wrapping(regattaSummary(last, lastPath)))
	default:
		rows.Add(text.Wrapping(common.HSCStartNone))
	}
	again := func() { v.chooseRegatta(atStart, back) }
	buttons = append(buttons,
		widget.NewButton(common.HSCStartOpenAnother, func() { c.close(); v.pickRegattaFolder(again) }),
		widget.NewButton(common.HSCStartNewRegatta, func() { c.close(); v.pickNewFolder(again) }),
		widget.NewButton(common.CancelButtonText, func() { c.close(); v.cancelChooser(atStart, back) }),
	)
	d := dialog.NewCustomWithoutButtons(title, rows, v.r.window)
	d.SetButtons(buttons)
	d.SetOnClosed(func() {
		if !c.closed { // Escape, or a click away
			c.closed = true
			v.cancelChooser(atStart, back)
		}
	})
	c.d = d
	d.Resize(fyne.NewSize(560, d.MinSize().Height))
	d.Show()
}

func (v *hscView) cancelChooser(atStart bool, back func()) {
	if atStart && back != nil {
		back()
	}
}

// switchRegatta is Switch Regatta.... It doesn't ask to save: every
// change is already in the regatta's draft file, and opening it again
// (Continue, or its folder) finds it as it was - an untitled draft too.
func (v *hscView) switchRegatta() {
	v.chooseRegatta(false, nil)
}

// folderPicker opens the folder browser at start, or where the drafts are
// kept, calling chosen with the folder, or again on Cancel.
func (v *hscView) folderPicker(title, confirm, start string, chosen func(dir string), again func()) {
	d := dialog.NewFolderOpen(func(l fyne.ListableURI, err error) {
		if err != nil || l == nil {
			again()
			return
		}
		chosen(filepath.FromSlash(l.Path()))
	}, v.r.window)
	d.SetTitleText(title)
	d.SetConfirmText(confirm)
	if start == "" {
		start = v.draftsFolder()
		if start != "" {
			start = filepath.Dir(start) // beside it: the regatta folders' parent
		}
	}
	if start != "" {
		if l, err := storage.ListerForURI(storage.NewFileURI(start)); err == nil {
			d.SetLocation(l)
		}
	}
	d.Show()
}

// pickRegattaFolder opens a regatta from its folder: the one draft there to
// confirm, a choice of several (a folder from before one regatta per
// folder), or, with none, an offer to start a new regatta in it.
func (v *hscView) pickRegattaFolder(again func()) {
	v.folderPicker(common.HSCStartOpenAnotherTitle, common.UseThisFolderText, "", func(dir string) {
		v.openFolder(dir, again)
	}, again)
}

// openFolder opens the regatta in dir, as pickRegattaFolder says.
func (v *hscView) openFolder(dir string, again func()) {
	drafts := folderDrafts(dir)
	switch len(drafts) {
	case 0:
		dialog.ShowConfirm(common.HSCStartEmptyTitle, fmt.Sprintf(common.HSCStartEmptyFormat, dir), func(yes bool) {
			if yes {
				v.r.newHSCRegatta(dir)
				return
			}
			again()
		}, v.r.window)
	case 1:
		f, path := drafts[0].file, drafts[0].path
		confirm := dialog.NewConfirm(common.HSCStartOpenTitle, regattaSummary(f, path), func(yes bool) {
			if yes {
				v.r.openHSCRegatta(f, path)
				return
			}
			again()
		}, v.r.window)
		confirm.SetConfirmText(common.HSCOpenButton)
		confirm.Show()
	default:
		v.pickFromFolder(drafts, again)
	}
}

// pickFromFolder lists a folder's regattas to open one.
func (v *hscView) pickFromFolder(drafts []folderDraft, again func()) {
	rows := container.NewVBox(text.NoteWrapping(common.HSCStartSeveral))
	var d dialog.Dialog
	picked := false
	for _, fd := range drafts {
		open := widget.NewButton(common.HSCOpenButton, func() {
			picked = true
			d.Hide()
			v.r.openHSCRegatta(fd.file, fd.path)
		})
		rows.Add(widget.NewSeparator())
		rows.Add(container.NewBorder(nil, nil, nil, open, text.Wrapping(regattaSummary(fd.file, fd.path))))
	}
	d = dialog.NewCustom(common.HSCStartOpenAnotherTitle, common.CancelButtonText, container.NewVScroll(rows), v.r.window)
	d.SetOnClosed(func() {
		if !picked {
			again()
		}
	})
	d.Resize(fyne.NewSize(600, 420))
	d.Show()
}

// pickNewFolder starts a new regatta in a folder of its own. A folder that
// already holds a regatta is offered to open instead: one folder, one
// regatta.
func (v *hscView) pickNewFolder(again func()) {
	start := ""
	if dir := replayDir(); dir != "" {
		start = v.draftsFolder() // replayed downloads stay in the replay folder
	}
	v.folderPicker(common.HSCStartNewTitle, common.HSCStartNewConfirm, start, func(dir string) {
		v.newInFolder(dir, again)
	}, again)
}

// newInFolder starts a new regatta in dir, or, if dir already holds one,
// offers to open it or choose another folder.
func (v *hscView) newInFolder(dir string, again func()) {
	drafts := folderDrafts(dir)
	if len(drafts) == 0 {
		v.r.newHSCRegatta(dir)
		return
	}
	f, path := drafts[0].file, drafts[0].path
	d := dialog.NewConfirm(common.HSCStartTakenTitle,
		fmt.Sprintf(common.HSCStartTakenFormat, f.Regatta.Name), func(open bool) {
			if open {
				v.r.openHSCRegatta(f, path)
				return
			}
			v.pickNewFolder(again)
		}, v.r.window)
	d.SetConfirmText(common.HSCStartTakenOpen)
	d.SetDismissText(common.HSCStartTakenOther)
	d.Show()
}

// freshHSC puts a new, empty HSC view in the window, so nothing of the
// regatta before it is left on any tab.
func (r *Regatta) freshHSC() *hscView {
	r.heatSheet = newHSCView(r)
	content := r.heatSheet.content()
	r.window.SetContent(content)
	return r.heatSheet
}

// openHSCRegatta opens a regatta's draft in a fresh view; its folder is
// where the regatta's downloads and exports go.
func (r *Regatta) openHSCRegatta(f *hsc.File, path string) {
	r.App.Preferences().SetString(hscKey(common.PrefHSCDraftsFolder), filepath.Dir(path))
	v := r.freshHSC()
	v.refreshFolderLabel()
	v.openFile(f, path)
	applog.Info("HSC regatta opened", "component", "hsc", "regatta", f.RegattaID)
}

// newHSCRegatta starts a new regatta in dir: an empty view on the
// RegattaCentral tab, ready for the regatta's id.
func (r *Regatta) newHSCRegatta(dir string) {
	p := r.App.Preferences()
	p.SetString(hscKey(common.PrefHSCDraftsFolder), dir)
	p.SetString(hscKey(common.PrefHSCDraftPath), "")
	p.SetString(common.PrefHSCRegattaID, "")
	v := r.freshHSC()
	v.refreshFolderLabel()
	v.tabs.SelectIndex(0)
	applog.Info("HSC new regatta", "component", "hsc")
}
