package regatta

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The tabs' ? buttons: the Draft tab's lists its buttons, each with what it
// is for, grouped as they sit on the tab; the Entries tab's, its columns.

// helpButton opens the Draft tab's help.
func (v *hscView) helpButton() *widget.Button {
	return v.newHelpButton(v.showDraftHelp)
}

// newHelpButton is a tab's ? button.
func (v *hscView) newHelpButton(show func()) *widget.Button {
	b := widget.NewButtonWithIcon("", theme.QuestionIcon(), show)
	b.Importance = widget.LowImportance
	return b
}

// showDraftHelp shows the Draft tab's buttons and what each is for.
func (v *hscView) showDraftHelp() {
	v.showHelp(common.HSCDraftHelpTitle, common.HSCDraftHelp)
}

// showEntriesHelp shows what the Entries tab's columns are for.
func (v *hscView) showEntriesHelp() {
	v.showHelp(common.HSCEntriesHelpTitle, common.HSCEntriesHelp)
}

// showRCHelp shows what the RegattaCentral tab's controls do.
func (v *hscView) showRCHelp() {
	v.showHelp(common.HSCRCHelpTitle, common.HSCRCHelp)
}

// showFormatHelp shows what the Format & Times tab's fields do.
func (v *hscView) showFormatHelp() {
	v.showHelp(common.HSCFormatHelpTitle, common.HSCFormatHelp)
}

// showHelp shows help sections in a dialog.
func (v *hscView) showHelp(title string, sections []common.HSCHelpSection) {
	d := dialog.NewCustom(title, common.CloseButtonText,
		container.NewVScroll(helpContent(sections)), v.r.window)
	d.Resize(fyne.NewSize(680, 600))
	d.Show()
}

// helpContent lays out help sections: each a heading, an optional line on
// how to get to its buttons, then a name column (as wide as its widest
// name) beside each description.
func helpContent(sections []common.HSCHelpSection) fyne.CanvasObject {
	nameWidth := float32(0)
	for _, s := range sections {
		for _, it := range s.Items {
			nameWidth = max(nameWidth, text.BoldLabel(it.Name).MinSize().Width)
		}
	}
	box := container.NewVBox()
	for i, s := range sections {
		if i > 0 {
			box.Add(widget.NewSeparator())
		}
		box.Add(text.Header3(s.Title))
		if s.Intro != "" {
			box.Add(text.NoteWrapping(s.Intro))
		}
		for _, it := range s.Items {
			name := text.BoldLabel(it.Name)
			box.Add(container.NewBorder(nil, nil,
				container.NewGridWrap(fyne.NewSize(nameWidth, name.MinSize().Height), name), nil,
				text.Wrapping(it.What)))
		}
		if s.Note != "" {
			// What holds for every item: under the descriptions, in the
			// note style, so it reads as an addendum, not another item.
			box.Add(container.New(layout.NewCustomPaddedLayout(0, 0, nameWidth+theme.Padding(), 0), text.NoteWrapping(s.Note)))
		}
	}
	return box
}
