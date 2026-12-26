package regatta

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The Draft tab's ? button: a list of its buttons, each with what it is
// for, grouped as they sit on the tab.

// helpButton opens the Draft tab's help.
func (v *hscView) helpButton() *widget.Button {
	b := widget.NewButtonWithIcon("", theme.QuestionIcon(), v.showDraftHelp)
	b.Importance = widget.LowImportance
	return b
}

// showDraftHelp shows the Draft tab's buttons and what each is for.
func (v *hscView) showDraftHelp() {
	d := dialog.NewCustom(common.HSCDraftHelpTitle, common.CloseButtonText,
		container.NewVScroll(helpContent(common.HSCDraftHelp)), v.r.window)
	d.Resize(fyne.NewSize(680, 600))
	d.Show()
}

// helpContent lays out help sections: each a heading, an optional line on
// how to get to its buttons, then a name column (as wide as its widest
// name) beside each description, with its warning in bold under it.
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
			what := fyne.CanvasObject(text.Wrapping(it.What))
			if it.Warning != "" {
				warn := text.BoldWrapping(it.Warning)
				warn.Importance = widget.WarningImportance
				what = container.NewVBox(what, warn)
			}
			box.Add(container.NewBorder(nil, nil,
				container.NewGridWrap(fyne.NewSize(nameWidth, name.MinSize().Height), name), nil, what))
		}
	}
	return box
}
