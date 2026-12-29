package regatta

import (
	"fmt"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Write-ins on the Entries tab (hsc/writein.go): a break-glass entry for a
// team that can't enter through RegattaCentral. Add Write-in... under an
// event's crews; a write-in's row is tagged, with Edit... and Delete....

// writeInTools are a write-in row's tag and buttons.
func (v *hscView) writeInTools(eventID, id int) fyne.CanvasObject {
	edit := widget.NewButton(common.HSCEditWriteIn, func() { v.writeInDialog(eventID, id) })
	del := widget.NewButton(common.HSCDeleteWriteIn, func() { v.confirmDeleteWriteIn(id) })
	edit.Importance, del.Importance = widget.LowImportance, widget.LowImportance
	return container.NewHBox(text.Note(common.HSCWriteInTag), edit, del)
}

// writeInDialog adds a write-in to event eventID, or edits write-in id
// (non-zero): the school - picked from the school list, or typed - the
// stroke and a boat letter.
func (v *hscView) writeInDialog(eventID, id int) {
	if v.file == nil {
		return
	}
	var cur hsc.WriteIn
	for _, w := range v.settings.WriteIns {
		if w.ID == id {
			cur = w
		}
	}
	school := widget.NewSelectEntry(v.schoolChoices())
	school.SetText(cur.School)
	school.SetPlaceHolder(common.HSCWriteInSchoolHint)
	stroke := widget.NewEntry()
	stroke.SetText(cur.Stroke)
	stroke.SetPlaceHolder(common.HSCWriteInStrokeHint)
	boat := widget.NewSelect(append([]string{common.HSCNoneChoice}, hsc.BoatLetters...), nil)
	boat.SetSelected(common.HSCNoneChoice)
	if cur.Boat != "" {
		boat.SetSelected(cur.Boat)
	}
	title := common.HSCAddWriteInTitle
	if id != 0 {
		title = common.HSCEditWriteInTitle
	}
	boatItem := widget.NewFormItem(common.HSCBoatHeader, boat)
	boatItem.HintText = common.HSCWriteInBoatHint // a school's only boat prints none
	v.form(title, []*widget.FormItem{
		widget.NewFormItem(common.HSCSchoolHeader, school),
		widget.NewFormItem(common.HSCStrokeHeader, stroke),
		boatItem,
		widget.NewFormItem("", text.NoteWrapping(common.HSCWriteInNote)),
	}, func() {
		letter := boat.Selected
		if letter == common.HSCNoneChoice {
			letter = ""
		}
		v.changeWriteIns(func(f *hsc.File) error {
			if id != 0 {
				return f.EditWriteIn(id, school.Text, stroke.Text, letter, v.schoolList)
			}
			_, err := f.AddWriteIn(eventID, school.Text, stroke.Text, letter, v.schoolList)
			return err
		})
	})
}

// confirmDeleteWriteIn asks, then deletes write-in id.
func (v *hscView) confirmDeleteWriteIn(id int) {
	name := ""
	for _, w := range v.settings.WriteIns {
		if w.ID == id {
			name = w.School
		}
	}
	dialog.ShowConfirm(common.HSCDeleteWriteInTitle, fmt.Sprintf(common.HSCDeleteWriteInFormat, name), func(yes bool) {
		if !yes {
			return
		}
		// Its lane, if chosen on the Draft tab, isn't the write-in's any more.
		if race, lane := v.chosen(); race != nil && lane != 0 && race.Lanes[lane].EntryID == id {
			v.draftLane = 0
		}
		v.changeWriteIns(func(f *hsc.File) error { return f.RemoveWriteIn(id) })
	}, v.r.window)
}

// changeWriteIns makes a write-in change on the draft file, then shows it
// everywhere: the window's settings take the file's, the Entries tab its
// crews, and the draft is saved - built again when it follows the
// settings; a hand-edited one has the new boat in Unplaced.
func (v *hscView) changeWriteIns(do func(f *hsc.File) error) {
	v.file.Settings = v.settings
	if err := do(v.file); err != nil {
		dialog.ShowError(err, v.r.window)
		return
	}
	v.settings = v.file.Settings
	v.merged = v.file.Entries()
	v.regatta = &v.merged
	v.save()
	v.fillSeeds()
	if v.draftBand != nil {
		v.preview()
	}
}

// schoolChoices are the schools a write-in can be picked from: the school
// list's, or, without one, the regatta's.
func (v *hscView) schoolChoices() []string {
	if v.schoolList != nil {
		return v.schoolList.Schools()
	}
	var out []string
	if v.regatta != nil {
		for _, ev := range v.regatta.Events {
			for _, e := range ev.Entries {
				if !slices.Contains(out, e.School) {
					out = append(out, e.School)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}
