package regatta

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"

	"github.com/comagnaw/regattaClock/internal/clock"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Race Overlay is the race scenes' whole layout on one overlay window
// (overlay.go): the running clock and the winning-time line top right, the
// lane assignments bottom left, and the title bar bottom centre, all inside
// the graphics-safe area. Show / Clear Race puts a race's clock and lanes on
// it; the title bar stays whatever is on air.

// Race Overlay text sizes, in canvas pixels: today's on-air windows at the
// scale OBS drew them (the clock at 0.574, the lanes at 0.723), at 100 %
// display scaling. Tuned in the field.
const (
	raceClockSize   = float32(69)
	raceWinningSize = float32(25)
	raceLaneSize    = float32(32)
)

// overlayRowGap - the space between two lines of an overlay part, in canvas
// pixels: Fyne's default padding at 100 %, scaled with the rest.
const overlayRowGap = float32(4)

// raceLanesBottom - the lanes block's bottom edge, in canvas pixels: clear
// of the title bar, whose band ends at the safe area's bottom edge.
const raceLanesBottom = float32(950)

// onAirLaneRows - the lane rows the lanes block always lays out: a full
// six-lane race. Lanes are listed from the top, and a race with fewer lanes
// leaves the rows below empty, so the block's top never moves.
const onAirLaneRows = 6

// onAirLanesTitleIndent - the four spaces that indent the lanes block's
// title past the lane numbers, so the title stands apart from the rows
// without being centred far from them.
const onAirLanesTitleIndent = "    "

// raceOverlay is the Race Overlay's parts. Its texts are built once and only
// change their words, so a long race day adds no canvas objects.
type raceOverlay struct {
	*overlayStage
	clock   *overlayPart
	lanes   *overlayPart
	heading *canvas.Text   // the lanes block's race title
	rows    []*canvas.Text // the lane rows
}

// newRaceOverlay builds the Race Overlay's parts at scale k, blank, with the
// session's clock texts (s.clockTime, s.clockWinning) and enough lane rows
// for the schedule's largest race.
func (r *Regatta) newRaceOverlay(s *streamer, k float32) *raceOverlay {
	white := func(t *canvas.Text) *canvas.Text { t.Color = uitheme.White; return t }
	s.clockTime = white(text.OverlayLineCenter(common.EmptyString, raceClockSize*k))
	s.clockWinning = white(text.OverlayLineCenter(" ", raceWinningSize*k))
	o := &raceOverlay{
		overlayStage: newOverlayStage(k),
		heading:      white(text.OverlayLine(" ", raceLaneSize*k)),
	}

	// The clock's box is fixed, sized for its widest face, so the time
	// does not shift sideways as its digits change.
	face := container.New(layout.NewCustomPaddedVBoxLayout(overlayRowGap*k), s.clockTime, s.clockWinning)
	s.clockTime.Text = onAirTimeSample
	s.clockWinning.Text = fmt.Sprintf(common.OnAirWinningTimeFormat, onAirTimeSample)
	faceSize := face.MinSize()
	s.clockTime.Text, s.clockWinning.Text = common.EmptyString, " "

	rows := onAirLaneRows
	if r.schedule != nil {
		for _, sr := range r.schedule.Races {
			rows = max(rows, len(sr.Lanes))
		}
	}
	block := container.New(layout.NewCustomPaddedVBoxLayout(overlayRowGap*k),
		o.heading, white(text.OverlayLine(" ", raceLaneSize*k))) // " ": the blank line keeps its height
	for range rows {
		row := white(text.OverlayLine(" ", raceLaneSize*k))
		o.rows = append(o.rows, row)
		block.Add(row)
	}

	o.clock = o.add(&overlayPart{obj: face, anchor: anchorTopRight, x: safeRight, y: safeTop, fixed: faceSize})
	o.lanes = o.add(&overlayPart{obj: block, anchor: anchorBottomLeft, x: safeLeft, y: raceLanesBottom})
	return o
}

// renderTitleBar writes the Heat Sheet's regatta name and date into an
// overlay's title bar.
func (r *Regatta) renderTitleBar(o *overlayStage) {
	t := common.EmptyString
	if r.schedule != nil {
		t = overlayTitle(r.schedule.Name, r.schedule.Date)
	}
	if o.title.Text != t {
		o.setTitle(t)
		o.stage.Refresh()
	}
}

// renderRace draws the race on air: its clock and its lanes.
func (r *Regatta) renderRace(w *onAirWindow) {
	r.renderClock(w)
	r.renderLanes(w)
}

// clearRace blanks the clock and the lanes; the title bar stays.
func (r *Regatta) clearRace() {
	s := r.onAir
	s.stopClock()
	s.clockTime.Text, s.clockWinning.Text = common.EmptyString, " "
	s.race.setLanes(" ", nil)
	s.race.stage.Refresh()
}

// renderClock tracks the race's recorded start. Until the ST records it - the
// STM puts the race up while the crews are on the line - the clock waits at
// zero, and it starts by itself when the start arrives. A corrected start
// moves it live; a start the ST cleared puts it back to zero to wait again.
func (r *Regatta) renderClock(w *onAirWindow) {
	s := r.onAir
	r.renderWinningTime(w.race)

	rec := r.primaryStart(w.race)
	if !store.CanTrackWallClock(rec) {
		s.stopClock()
		if zero := clock.FormatElapsed(0); s.clockTime.Text != zero {
			s.clockTime.Text = zero
			s.clockTime.Refresh()
		}
		return
	}
	base := rec.Clock.Corrected(*rec.StartedAt)
	if s.setClock(base) {
		// A new or moved start: paint now rather than up to a tick later.
		s.clockTime.Text = clock.FormatElapsed(trueNow().Sub(base))
		s.clockTime.Refresh()
	}
}

// renderWinningTime sets the line under the running clock. Once the race is
// official it is the referee's winning time. Before that it is the time the
// FT's First Finish press implies - the FT's own pre-filled value
// (clock.WinningTimeFrom), live as soon as finish.json carries it - so viewers
// see the winner's time while the clock runs on for the boats behind. Blank
// (its height kept) until the first finish, for a cancelled race, or when the
// start is too bad to derive from.
func (r *Regatta) renderWinningTime(n int) {
	res := r.primaryResult(n)
	shown := " "
	switch {
	case res.Cancelled != nil:
	case store.HasOfficialResult(res) && res.WinningTime != common.EmptyString:
		shown = fmt.Sprintf(common.OnAirWinningTimeFormat, res.WinningTime)
	default:
		if wt, ok := clock.WinningTimeFrom(r.primaryStart(n), res); ok {
			shown = fmt.Sprintf(common.OnAirWinningTimeFormat, clock.FormatWinningTime(wt))
		}
	}
	if w := r.onAir.clockWinning; w.Text != shown {
		w.Text = shown
		w.Refresh()
	}
}

// renderLanes shows the race's lane assignments, laid out as the old
// lane-image PNGs did: the race title in the lanes' own type, indented four
// spaces, a blank line, then the rows from the top. A race that left the
// schedule holds its last lanes.
func (r *Regatta) renderLanes(w *onAirWindow) {
	race, ok := r.raceByNumber(w.race)
	if !ok {
		w.held = true
		return
	}
	w.held = false
	lines := laneLines(race)
	print := race.RaceTitle() + "\n" + strings.Join(lines, "\n")
	if print == w.print {
		return
	}
	w.print = print
	o := r.onAir.race
	o.setLanes(onAirLanesTitleIndent+race.RaceTitle(), lines)
	o.stage.Refresh() // the block's width follows its longest line
}

// setLanes writes the lanes block: its heading, then lines from the top, an
// empty row kept as a space so it keeps its height. Lines beyond the block's
// rows are not shown; it is sized for the schedule's largest race.
func (o *raceOverlay) setLanes(heading string, lines []string) {
	o.heading.Text = heading
	for i, row := range o.rows {
		row.Text = " "
		if i < len(lines) {
			row.Text = lines[i]
		}
	}
}

// laneLines is the race's lanes in order, "1  Robinson", skipping a lane
// with no school. In brackets after the school: the lane's status (SCR, EXH)
// - the overlay has no place column, so a scratch must not look like a boat
// racing - then its Info (reader.EntryInfo), as the web results show it.
func laneLines(race reader.RaceData) []string {
	var lines []string
	for lane, e := range race.OrderedLanes() {
		if e.SchoolName == common.EmptyString {
			continue
		}
		line := fmt.Sprintf(common.OnAirLaneFormat, lane, e.SchoolName)
		var notes []string
		if e.Status != reader.StatusOK {
			notes = append(notes, string(e.Status))
		}
		if info := reader.EntryInfo(race.BoatClass, e); info != common.EmptyString {
			notes = append(notes, info)
		}
		if len(notes) > 0 {
			line += fmt.Sprintf(common.OnAirLaneNoteFormat, strings.Join(notes, reader.QualifierSeparator))
		}
		lines = append(lines, line)
	}
	return lines
}
