package clock

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
)

// approvals - represents the fyne Container that is used to present
// race results to referee for approval
type approvals struct {
	*fyne.Container
	layout scalingGridLayout
}

// initApprovalContainer - generates an approvals with a header. The grid uses
// scalingGridLayout: weighted columns (narrow OOF/Place, wide School) and a font
// that scales with the Referee Approval window (referee_window.go).
func initApprovalContainer() *approvals {
	l := scalingGridLayout{full: map[*canvas.Text]string{}}
	a := &approvals{Container: container.New(l), layout: l}
	a.setHeader()
	return a
}

// addCell appends one cell, remembering its full text so the layout can
// shorten a School or Info value to fit and restore it when there is room.
// School and Info are leading-aligned; the rest are centred.
func (a *approvals) addCell(col int, str string, fg, bg color.Color) {
	cell := approvalCell(str, fg, bg, col == refereeSchoolCol || col == refereeInfoCol)
	if t := cellText(cell); t != nil {
		a.layout.full[t] = str
	}
	a.Add(cell)
}

// approvalCell - one grid cell: a background rectangle behind the text. Colours
// are passed in explicitly (not read from the current theme) because the
// window's ThemeOverride re-themes widgets but not raw canvas.Text.
func approvalCell(str string, fg, bg color.Color, leading bool) *fyne.Container {
	t := text.Cell(str)
	t.Color = fg
	if leading {
		t.Alignment = fyne.TextAlignLeading
	}
	return container.NewStack(
		canvas.NewRectangle(bg),
		container.NewPadded(t),
	)
}

// setHeader - populates the first row of the grid with the table header, in
// reverse contrast: a dark background with the lightest table white as the text.
func (a *approvals) setHeader() {
	headers := []string{common.RaceOrderOfFinish, common.RacePlace, common.RaceSplit, common.RaceTime, common.RaceSchool, common.RaceInfo}
	fg := refereeColor(theme.ColorNameBackground)     // lightest white used in the table
	bg := refereeDarkColor(theme.ColorNameBackground) // default dark background
	for i, header := range headers {
		a.addCell(i, header, fg, bg)
	}
}

// setRow - append one results row, striped so rows read across.
func (a *approvals) setRow(row int, cells []string) {
	fg := refereeColor(theme.ColorNameForeground)
	bg := refereeColor(theme.ColorNameBackground)
	if row%2 != 0 {
		bg = refereeColor(theme.ColorNameInputBackground)
	}
	for i, cell := range cells {
		a.addCell(i, cell, fg, bg)
	}
}

// ApprovalWindowContent wraps grid in the same light-themed, race-title-headed
// layout the Referee Approval window uses (fixedVariantTheme, a background
// rectangle so the whole window stays light even in dark mode, a VScroll'd
// grid, and a bottom-anchored footer) - footer holds the caller's own
// buttons (Approve/Cancel for the live clock; a single Close for a read-only
// viewer). Exported so internal/regatta's Director/Awards results window
// renders the exact same look a Referee saw, not a re-derived approximation.
func ApprovalWindowContent(raceTitle string, grid *fyne.Container, footer fyne.CanvasObject) fyne.CanvasObject {
	// Header1 (large) so it reads at the same distance the Referee Approval
	// window is designed for.
	title := text.Header1(raceTitle)
	title.Color = refereeColor(theme.ColorNameForeground) // canvas.Text ignores the ThemeOverride

	body := container.NewBorder(
		container.NewCenter(title),
		footer,
		nil, nil,
		container.NewVScroll(grid),
	)

	// The window canvas paints the *global* theme's background behind everything,
	// and a ThemeOverride does not change that - so lay an explicit light
	// rectangle under the content to keep the whole window light in dark mode.
	return container.NewStack(
		canvas.NewRectangle(refereeColor(theme.ColorNameBackground)),
		container.NewThemeOverride(body, refereeTheme),
	)
}

// scratchedRows returns an approval-grid row for each scratched lane in race
// that has no row in shown: lane order, place SCR, no split or time. Both
// approval grids end with them, as the web results page lists scratched
// lanes after the results. Display only - a scratched lane is never a lap
// row, so finish.json and the published results are unaffected.
func scratchedRows(race reader.RaceData, shown map[int]bool) [][]string {
	var rows [][]string
	for lane := 1; lane <= 6; lane++ {
		e, ok := race.Lanes[lane]
		if !ok || e.Status != reader.StatusScratched || shown[lane] {
			continue
		}
		rows = append(rows, []string{strconv.Itoa(lane), common.RaceScratched,
			common.EmptyString, common.EmptyString, e.SchoolName, race.Qualifier(lane)})
	}
	return rows
}

// ApprovalGrid renders the exact grid the Referee Approval window shows
// (OOF, Place, Split, Time, School, Info - scalingGridLayout, striped rows) from a
// store.RaceResult's own Rows, joined against race for school names. Rows
// are listed in the order they were saved - lap order (serializeLapRows),
// the order the boats crossed the line, which is also the web results'
// order - so an exhibition or DQ boat sits where it crossed. Scratched lanes
// follow (scratchedRows). Unlike results.asApprovals, which reads live
// laps/results Clock state, this works from a plain value, so a read-only
// viewer with no live clock (the Director/Awards results window) can render
// the identical grid a Referee saw and approved. Exported for
// internal/regatta's read-only race-tree personas.
//
// A row with no lane (Lane outside 1-6) is skipped, as asApprovals skips a
// lap with no OOF lane: it is a lap the finish timer captured but never put
// in a lane - an extra Lap tap, or an unused lap row - so the Referee never
// saw it and it is not a result. The web results drop it too
// (publish/webjson toRace).
func ApprovalGrid(race reader.RaceData, rows []store.LapRow) *fyne.Container {
	a := initApprovalContainer()
	shown := map[int]bool{}
	n := 0
	for _, lr := range rows {
		if lr.Lane < 1 || lr.Lane > 6 {
			continue
		}
		shown[lr.Lane] = true
		n++
		a.setRow(n, []string{strconv.Itoa(lr.Lane), lr.Place, lr.Split, lr.Time,
			race.Lanes[lr.Lane].SchoolName, race.Qualifier(lr.Lane)})
	}
	for _, row := range scratchedRows(race, shown) {
		n++
		a.setRow(n, row)
	}
	return a.Container
}
