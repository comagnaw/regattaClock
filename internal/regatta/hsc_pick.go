package regatta

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// raceSelect is a dropdown for a long list of races. Fyne's Select always
// opens its list at the top, so on a 75-race regatta the choice - race 60,
// say - is a long scroll away; this one opens with the choice in the
// middle of the list, highlighted. It offers the slice of Select's API the
// edit dialogs use.
type raceSelect struct {
	widget.BaseWidget
	Options   []string
	OnChanged func(string) // the choice changed, by the HSC or SetSelectedIndex

	selected int
	button   *widget.Button
	popUp    *widget.PopUp
	list     *widget.List
	syncing  bool // highlighting the choice in the open list, not choosing
}

// raceSelectMaxHeight caps the open list, as a share of the window.
const raceSelectMaxHeight = 0.6

func newRaceSelect(options []string, changed func(string)) *raceSelect {
	s := &raceSelect{Options: options, OnChanged: changed, selected: -1}
	s.button = widget.NewButtonWithIcon("", theme.MenuDropDownIcon(), s.open)
	s.button.Alignment = widget.ButtonAlignLeading
	s.button.IconPlacement = widget.ButtonIconTrailingText
	s.ExtendBaseWidget(s)
	return s
}

func (s *raceSelect) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(s.button)
}

// SelectedIndex is the choice's index, or -1 for none.
func (s *raceSelect) SelectedIndex() int { return s.selected }

// SetSelectedIndex chooses option i, calling OnChanged when it changes.
func (s *raceSelect) SetSelectedIndex(i int) {
	if i < 0 || i >= len(s.Options) || i == s.selected {
		return
	}
	s.selected = i
	s.button.SetText(s.Options[i])
	if s.OnChanged != nil {
		s.OnChanged(s.Options[i])
	}
}

// SetOptions replaces the options, clearing the choice.
func (s *raceSelect) SetOptions(options []string) {
	s.Options = options
	s.selected = -1
	s.button.SetText("")
}

// open shows the options under the button - above it if they don't fit -
// scrolled so the choice sits mid-list.
func (s *raceSelect) open() {
	c := fyne.CurrentApp().Driver().CanvasForObject(s)
	if c == nil || len(s.Options) == 0 {
		return
	}
	s.list = widget.NewList(
		func() int { return len(s.Options) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(s.Options[i]) },
	)
	s.list.OnSelected = func(i widget.ListItemID) {
		if s.syncing {
			return
		}
		s.popUp.Hide()
		s.SetSelectedIndex(i)
	}
	row := s.list.MinSize().Height + theme.Padding() // an item and its separator
	w := s.Size().Width
	for _, o := range s.Options {
		w = max(w, fyne.MeasureText(o, theme.TextSize(), fyne.TextStyle{}).Width+2*theme.InnerPadding()+theme.ScrollBarSize()+2*theme.Padding())
	}
	h := min(float32(len(s.Options))*row, c.Size().Height*raceSelectMaxHeight)
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(s)
	pos.Y += s.Size().Height
	if pos.Y+h > c.Size().Height {
		pos.Y = max(0, pos.Y-s.Size().Height-h)
	}
	w = min(w, c.Size().Width-pos.X)
	s.popUp = widget.NewPopUp(s.list, c)
	s.popUp.ShowAtPosition(pos)
	s.popUp.Resize(fyne.NewSize(w, h))
	if s.selected >= 0 {
		s.list.ScrollToOffset(max(0, float32(s.selected)*row-(h-row)/2))
		s.syncing = true
		s.list.Select(s.selected) // highlighted; already in view, so no scroll
		s.syncing = false
	}
}
