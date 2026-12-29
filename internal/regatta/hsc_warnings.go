package regatta

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The Draft band: one line of facts and notices, then a chip per warning.
// A warning about races filters the race list to them (click again to
// show every race); one that isn't - unplaced crews, unknown schools - lists
// its items.

// showDraftStrip shows the draft's facts and warnings on the band, keeping
// an active warning filter in step with the draft: its races follow the
// edit just made, and it clears once the warning is gone.
func (v *hscView) showDraftStrip() {
	facts, warns := draftSummary(v.file, v.draft, v.eventOf, v.schoolList)
	if only := v.filter.only; only != nil {
		if w := warningFor(warns, only.key); w != nil && w.races != nil {
			v.filter.only = &warningFilter{key: only.key, races: raceSet(w.races)}
		} else {
			v.filter.only = nil
		}
	}
	chips := container.NewHBox()
	for _, w := range warns {
		chips.Add(v.warningChip(w))
	}
	if len(warns) == 0 {
		chips.Add(text.Note(common.HSCNoWarnings))
	}
	v.draftBand.showStrip(facts, warns, chips)
}

// warningChip is a warning's chip: its name and count, with a warning
// icon. A chip whose filter is on is filled amber, like the other filters.
func (v *hscView) warningChip(w draftWarning) *widget.Button {
	b := widget.NewButtonWithIcon(fmt.Sprintf(common.HSCWarningChipFormat, w.key, w.count),
		theme.NewWarningThemedResource(theme.WarningIcon()), nil)
	if v.filter.only != nil && v.filter.only.key == w.key {
		b.Importance = widget.WarningImportance
	}
	b.OnTapped = func() {
		if w.races == nil {
			v.showWarningList(w)
			return
		}
		v.toggleWarningFilter(w)
	}
	return b
}

// toggleWarningFilter shows only w's races, or every race again when its
// filter is already on. The class filter and crew search still apply.
func (v *hscView) toggleWarningFilter(w draftWarning) {
	if v.filter.only != nil && v.filter.only.key == w.key {
		v.filter.only = nil
	} else {
		v.filter.only = &warningFilter{key: w.key, races: raceSet(w.races)}
	}
	v.showDraftStrip() // the chip's fill follows
	v.fillDraft()
	v.showFilterState()
}

// showWarningList lists a warning that isn't about races.
func (v *hscView) showWarningList(w draftWarning) {
	rows := container.NewVBox()
	if w.key == common.HSCNoteUnplaced {
		rows.Add(text.NoteWrapping(common.HSCNoteUnplacedDetail))
	}
	for _, it := range w.items {
		rows.Add(text.Wrapping(it))
	}
	d := dialog.NewCustom(fmt.Sprintf(common.HSCWarningChipFormat, w.key, w.count), common.CloseButtonText,
		container.NewVScroll(rows), v.r.window)
	d.Resize(fyne.NewSize(520, min(420, rows.MinSize().Height+140)))
	d.Show()
}

// raceSet is ns as a set.
func raceSet(ns []int) map[int]bool {
	s := make(map[int]bool, len(ns))
	for _, n := range ns {
		s[n] = true
	}
	return s
}
