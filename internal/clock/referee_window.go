package clock

import (
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
)

// fixedVariantTheme pins a theme to one light/dark variant, ignoring the app
// setting. The Referee Approval window is always light: referees read it at a
// distance and the striped results table was designed for a light background.
type fixedVariantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

func (t fixedVariantTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(name, t.variant)
}

// refereeTheme is the always-light theme for the Referee Approval window. It
// wraps the window (container.NewThemeOverride) so its widgets render light, and
// approval.go reads the cell colours from it directly since a ThemeOverride does
// not recolour raw canvas.Text.
var refereeTheme fyne.Theme = fixedVariantTheme{
	Theme:   theme.DefaultTheme(),
	variant: theme.VariantLight,
}

func refereeColor(name fyne.ThemeColorName) color.Color {
	return refereeTheme.Color(name, theme.VariantLight)
}

// refereeDarkColor is the dark-variant value of a colour, for the reverse-
// contrast header row of the results table.
func refereeDarkColor(name fyne.ThemeColorName) color.Color {
	return theme.DefaultTheme().Color(name, theme.VariantDark)
}

// refereeColWeights is the fraction of the grid width each column gets - OOF,
// Place, Split, Time, School, Info - in proportion to what each needs at
// refereeFontDesign ("OOF", "Place", "01:23.4", a long school name, a
// qualifier such as "Brown/Brown"), so at ApprovalWinWidth every column fits
// at that size and School keeps the width the font rule expects.
var refereeColWeights = [refereeCols]float32{0.088, 0.104, 0.13, 0.13, 0.296, 0.252}

// refereeSchoolCol / refereeInfoCol - the free-text columns, shortened with
// an ellipsis to fit (fitText) rather than running into the next column.
const (
	refereeSchoolCol = 4
	refereeInfoCol   = 5
)

// scalingGridLayout lays the approvals grid into weighted columns and scales
// the cell font with the window: it grows toward refereeFontDesign as the
// window is widened and shrinks to refereeFontMin so the columns always fit
// without a horizontal scrollbar. The font is driven by the School column, the
// binding constraint; the short columns hold "1" / "DQ" / "01:23.4" easily at
// that size. full holds each School / Info cell's complete text, so a value
// too long for its column at the current size is shortened with an ellipsis
// and restored when the window grows; nil (a bare layout) skips that.
type scalingGridLayout struct {
	full map[*canvas.Text]string
}

func (l scalingGridLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if len(objs) < refereeCols {
		return
	}

	var colW [refereeCols]float32
	for i := range colW {
		colW[i] = size.Width * refereeColWeights[i]
	}

	fs := colW[refereeSchoolCol] / refereeCharWidthDivisor
	switch {
	case fs < refereeFontMin:
		fs = refereeFontMin
	case fs > refereeFontDesign:
		fs = refereeFontDesign
	}

	cellH := fs*refereeRowHeightFactor + theme.Padding()*2

	for idx, o := range objs {
		col := idx % refereeCols
		if t := cellText(o); t != nil {
			changed := t.TextSize != fs
			t.TextSize = fs
			if whole, ok := l.full[t]; ok && (col == refereeSchoolCol || col == refereeInfoCol) {
				// Before the grid has a real size (a layout at zero width) keep
				// the full text; fit once there is a column to fit into.
				fitted := whole
				if avail := colW[col] - refereeColGutter - 2*theme.Padding(); avail > 0 {
					fitted = fitText(whole, avail, fs, t.TextStyle)
				}
				if fitted != t.Text {
					t.Text = fitted
					changed = true
				}
			}
			if changed {
				t.Refresh()
			}
		}
		row := idx / refereeCols
		var x float32
		for i := range col {
			x += colW[i]
		}
		// Inset each cell by a gutter so a wide value (e.g. "OOF" at 48pt) keeps
		// clear air from the next column instead of bleeding into it.
		o.Move(fyne.NewPos(x+refereeColGutter/2, float32(row)*cellH))
		o.Resize(fyne.NewSize(colW[col]-refereeColGutter, cellH))
	}
}

func (scalingGridLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if len(objs) < refereeCols {
		return fyne.Size{}
	}
	rows := len(objs) / refereeCols
	cellH := refereeFontDesign*refereeRowHeightFactor + theme.Padding()*2
	return fyne.NewSize(refereeMinGridWidth, float32(rows)*cellH)
}

// fitText returns s, or s shortened with an ellipsis, so it measures at most
// width at size in style.
func fitText(s string, width, size float32, style fyne.TextStyle) string {
	if fyne.MeasureText(s, size, style).Width <= width {
		return s
	}
	const ellipsis = "…"
	runes := []rune(s)
	for n := len(runes) - 1; n > 0; n-- {
		cut := strings.TrimRight(string(runes[:n]), " ") + ellipsis
		if fyne.MeasureText(cut, size, style).Width <= width {
			return cut
		}
	}
	return ellipsis
}

// cellText finds the canvas.Text inside a grid cell (Stack{ rect, Padded{ Text } }).
func cellText(o fyne.CanvasObject) *canvas.Text {
	switch v := o.(type) {
	case *canvas.Text:
		return v
	case *fyne.Container:
		for _, child := range v.Objects {
			if t := cellText(child); t != nil {
				return t
			}
		}
	}
	return nil
}

// showRefereeeApproval opens the Referee Approval results in its own movable
// window (so it can be dragged onto a referee-facing screen), pinned to the
// light theme, with the grid font scaling to fit. Fyne has no cross-window
// modal, so "block the clock" is done by disabling the clock's controls while
// the window is open.
func (c *Clock) showRefereeeApproval(raceNumber int) {
	if c.refereeWindow != nil {
		c.refereeWindow.RequestFocus()
		return
	}

	c.blockClockForReferee()

	grid := c.results.asApprovals(c.laps.getOOFLanes(), c.raceData)

	approve := widget.NewButton(common.ApproveButtonText, func() {
		c.refereeApprovalFunc(raceNumber)(true)
		c.closeRefereeWindow()
	})
	approve.Importance = widget.HighImportance
	cancel := widget.NewButton(common.CancelButtonText, func() {
		c.closeRefereeWindow()
	})

	footer := container.NewHBox(layout.NewSpacer(), approve, layout.NewSpacer(), cancel, layout.NewSpacer())
	content := ApprovalWindowContent(c.raceData.RaceTitle(), grid.Container, footer)

	w := c.App.NewWindow(fmt.Sprintf(common.RefereeApproveTitle, raceNumber))
	w.SetContent(content)
	w.Resize(fyne.NewSize(ApprovalWinWidth, ApprovalWinHeight))
	w.CenterOnScreen()
	w.SetOnClosed(func() {
		c.refereeWindow = nil
		if c.clockClosed {
			return // the clock is tearing down; nothing to restore or raise
		}
		c.unblockClockAfterReferee()
		// Raise the clock on the next event-loop tick - doing it inline, mid
		// close, is too early: the window manager then picks the next focus
		// window itself and the operator lands on whatever was behind (the race
		// tree). fyne.Do defers to after the close completes.
		fyne.Do(func() {
			c.window.Show()
			c.window.RequestFocus()
		})
	})
	c.refereeWindow = w
	w.Show()
}

// closeRefereeWindow closes the approval window if it is open. Its SetOnClosed
// clears c.refereeWindow and restores the clock, so this is safe to call more
// than once (e.g. a double-tapped Approve).
func (c *Clock) closeRefereeWindow() {
	if c.refereeWindow != nil {
		c.refereeWindow.Close()
	}
}

// blockClockForReferee disables every clock control while the approval window is
// open. unblockClockAfterReferee restores them from the current race state.
func (c *Clock) blockClockForReferee() {
	for _, b := range c.blockableButtons() {
		if b != nil {
			b.Disable()
		}
	}
	c.winningTime.Disable()
	for i := range c.laps {
		c.laps[i].oofLaneNum.Disable()
		c.laps[i].place.Disable()
	}
}

func (c *Clock) unblockClockAfterReferee() {
	c.buttons.start.Enable()
	c.buttons.lap.Enable()
	c.buttons.stop.Enable()
	c.buttons.clear.Enable()
	for i := range c.laps {
		c.laps[i].place.Enable()
	}

	if c.isNotRunning() {
		c.winningTime.Enable()
	}
	if c.winningTime.Text != common.EmptyString {
		if _, err := parseTime(c.winningTime.Text); err == nil {
			c.commitButton().Enable()
		}
	}
	c.refreshCommitStatus() // Close button + status line
	c.refreshContent()      // OOF entry enablement from the running state
}

func (c *Clock) blockableButtons() []*widget.Button {
	return []*widget.Button{
		c.buttons.start, c.buttons.lap, c.buttons.stop, c.buttons.clear,
		c.buttons.referee, c.buttons.save, c.buttons.close,
	}
}
