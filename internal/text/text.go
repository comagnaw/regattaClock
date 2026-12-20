package text

import (
	// "image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// BoldLabel - a bold widget.Label, for interactive layouts (column headers,
// table headings) where a canvas.Text cannot participate. The canvas.Text
// helpers above are for static display copy.
func BoldLabel(t string) *widget.Label {
	l := widget.NewLabel(t)
	l.TextStyle = fyne.TextStyle{Bold: true}
	return l
}

// BoldLabelCenter - a BoldLabel centred in its cell, for a column header that
// should sit over centred values.
func BoldLabelCenter(t string) *widget.Label {
	l := BoldLabel(t)
	l.Alignment = fyne.TextAlignCenter
	return l
}

// Truncating - a widget.Label that clips with an ellipsis rather than
// overflowing its container, for fixed-width table / list cells.
func Truncating(t string) *widget.Label {
	l := widget.NewLabel(t)
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

// TruncatingTrailing - a Truncating label aligned to the trailing edge, for a
// value that should sit against the right of its column.
func TruncatingTrailing(t string) *widget.Label {
	l := Truncating(t)
	l.Alignment = fyne.TextAlignTrailing
	return l
}

// TruncatingCenter - a Truncating label centred in its column.
func TruncatingCenter(t string) *widget.Label {
	l := Truncating(t)
	l.Alignment = fyne.TextAlignCenter
	return l
}

// Note - a leading italic widget.Label, for a small explanatory aside beneath a
// control or view (widget.Label is already leading-aligned by default).
func Note(t string) *widget.Label {
	l := widget.NewLabel(t)
	l.TextStyle = fyne.TextStyle{Italic: true}
	return l
}

// NoteCenter - a centred italic widget.Label: a Note captioning the control
// above it, such as the race clock's "Race time" line under the stopwatch.
func NoteCenter(t string) *widget.Label {
	l := Note(t)
	l.Alignment = fyne.TextAlignCenter
	return l
}

// Wrapping - a widget.Label that word-wraps instead of clipping, for banner and
// message text that can run long. The caller may still set Importance.
func Wrapping(t string) *widget.Label {
	l := widget.NewLabel(t)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// Header1 - returns title format of fyne Text
func Header1(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 48)
}

// Header2 - returns title format of fyne Text
func Header2(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 24)
}

// BannerHeading - a bold, leading-aligned canvas.Text sized for a title that
// sits inside a full-width colour band (a step up from Header2, below the
// Header1 page title). The caller sets .Color, since the band forces its own
// contrast rather than following the theme.
func BannerHeading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 28)
}

// Header3 - returns title format of fyne Text
func Header3(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 20)
}

// Cell - returns cell format of fyne Text
func Cell(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 48)
}

// Bold - returns cell format of fyne Text
func Bold(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 16)
}

// BoldLeading - returns Bold format of fyne Text aligned to the leading edge,
// for body copy that should read as a left aligned block rather than a heading
func BoldLeading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 16)
}

// CellCenter - a centred canvas.Text at the theme's body text size, matching
// a centred widget.Label, for a table cell whose text colour is set or
// animated directly (a Label takes its colour from the theme), such as the
// race tree's pulsing "On the Water" status.
func CellCenter(t string) *canvas.Text {
	return newText(t, false, false, fyne.TextAlignCenter, theme.TextSize())
}

// newText - with provided input, return fyne Text
func newText(t string, mono, bold bool, align fyne.TextAlign, size float32) *canvas.Text {
	return &canvas.Text{
		Text:      t,
		TextStyle: fyne.TextStyle{Monospace: mono, Bold: bold},
		Alignment: align,
		TextSize:  size,
	}
}

// OnAirClock - the Streamer wall clock's elapsed time: the finish timer's race
// clock face (Header1's bold, proportional type), drawn larger for the stream
// but small enough that the window is no wider than the lane assignments, as
// OBS scales the clock down on the page anyway. The caller sets .Color, since an on-air window keeps one look
// whatever the app theme.
func OnAirClock(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 120)
}

// OnAirHeading - the race title at the top of a Streamer on-air window (wall
// clock, lane assignments). The caller sets .Color.
func OnAirHeading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 48)
}

// OnAirHeadingLeading - OnAirHeading a step smaller and left-aligned, over the
// lane assignments so the title lines up with the lane rows. The caller sets
// .Color.
func OnAirHeadingLeading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 42)
}

// OnAirLine - one body line of a Streamer on-air window, such as a lane
// assignment, left-aligned so the lane numbers line up. The caller sets .Color.
func OnAirLine(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 44)
}

// OnAirLineCenter - OnAirLine centred, for a short value in an on-air
// table column (place, lane, split, time). The caller sets .Color.
func OnAirLineCenter(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 44)
}

// OnAirColumnHeader - a column heading in an on-air table, a step below the
// rows, centred over a short-value column. The caller sets .Color.
func OnAirColumnHeader(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, 32)
}

// OnAirColumnHeaderLeading - OnAirColumnHeader left-aligned, over a text
// column (school, info). The caller sets .Color.
func OnAirColumnHeaderLeading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 32)
}
