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

// BoldTruncatingCenter - a TruncatingCenter label in bold, for the values
// of a dense grid that must read at a glance (the Heat Sheet Creator's lane
// cells).
func BoldTruncatingCenter(t string) *widget.Label {
	l := TruncatingCenter(t)
	l.TextStyle = fyne.TextStyle{Bold: true}
	return l
}

// NoteTruncatingCenter - a centred italic label that clips with an
// ellipsis, for a grid row that reads as secondary to bold rows above it
// (a lane's rower names).
func NoteTruncatingCenter(t string) *widget.Label {
	l := TruncatingCenter(t)
	l.TextStyle = fyne.TextStyle{Italic: true}
	return l
}

// NoteTruncating - a leading italic label that clips with an ellipsis, for
// an aside that shares a row with controls and must never push them off
// (the Draft edit bar's hints and advance rule).
func NoteTruncating(t string) *widget.Label {
	l := Truncating(t)
	l.TextStyle = fyne.TextStyle{Italic: true}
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

// NoteWrapping - a Note that word-wraps instead of clipping, for an aside long
// enough to run past the edge of a narrow window. Place it where its width is
// set by its container (a VBox in a scroll), not in a Border's top, where a
// wrapping label's height can be measured before its width is known.
func NoteWrapping(t string) *widget.Label {
	l := Note(t)
	l.Wrapping = fyne.TextWrapWord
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

// Header3Leading - a Header3 aligned to the leading edge, for a section
// heading over a column of fields rather than centred over a page
func Header3Leading(t string) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, 20)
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

// OverlayLine - a line of a Streamer overlay window (the lane assignments,
// the title bar): the on-air type, bold and proportional - the race clock's
// face too - left-aligned, at size. An overlay draws a 1920x1080 broadcast
// canvas scaled to its window, so each part passes its own size, already
// scaled. The caller sets .Color, since an overlay keeps one look whatever
// the app theme.
func OverlayLine(t string, size float32) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignLeading, size)
}

// OverlayLineCenter - OverlayLine centred in its box: the running clock, the
// winning-time line, the title bar.
func OverlayLineCenter(t string, size float32) *canvas.Text {
	return newText(t, false, true, fyne.TextAlignCenter, size)
}
