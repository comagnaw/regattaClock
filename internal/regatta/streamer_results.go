package regatta

import (
	"sort"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer's Results Overlay (and every slide of the Intermission
// Overlay's slideshow) lays a race out the way the web results page does
// (examples/web-results: Place, Lane, School, Info, Split, Time), in the
// on-air type and white on the on-air key green, so a regatta audience sees
// one results format and every overlay keys out the same way. Its data is
// publish.BuildView, the same view the web results are written from.

// onAirResultCols - the results columns, as the web results page heads them.
var onAirResultCols = []string{
	common.RacePlace, common.OnAirLane, common.RaceSchool, common.RaceInfo, common.RaceSplit, common.RaceTime,
}

// onAirResultLeading - the text columns (School, Info), left-aligned; the
// short-value columns are centred.
var onAirResultLeading = map[int]bool{2: true, 3: true}

// onAirPlaceSamples - every place a row can show, for sizing the Place column.
var onAirPlaceSamples = []string{"1", "2", "3", "4", "5", "6", "DQ", "DNF", "DNS", "EXH", "SCR"}

// onAirTimeSample sizes the Split and Time columns.
const onAirTimeSample = "00:00.0"

// onAirResultsTitle is the race's title as the app shows it, "#5 09:42 M-1x
// Heat 1" (reader.RaceData.RaceTitle) - the published results keep pr.Title.
func onAirResultsTitle(pr publish.PublishableRace) string {
	rd := reader.RaceData{RaceNumber: pr.RaceNumber, ScheduledTime: pr.ScheduledTime, BoatClass: pr.BoatClass, FlightInfo: pr.FlightInfo}
	return rd.RaceTitle()
}

// primaryPublishable is race n's approved primary-team result joined to the
// schedule, exactly as BuildView prepares it for the web results; ok is false
// when there is no approved result (or the race is not on the schedule).
func (r *Regatta) primaryPublishable(n int) (publish.PublishableRace, bool) {
	tt := r.teamLogs[persona.TeamPrimary]
	if tt == nil || tt.finish == nil || r.schedule == nil {
		return publish.PublishableRace{}, false
	}
	res, ok := tt.finish.Races[n]
	if !ok || !store.HasOfficialResult(res) {
		return publish.PublishableRace{}, false
	}
	view := publish.BuildView(r.schedule, &store.FinishLog{Races: map[int]store.RaceResult{n: res}})
	if len(view) != 1 {
		return publish.PublishableRace{}, false
	}
	return view[0], true
}

// onAirResultRows is the race's rows as the web results page lists them:
// the finish order first - skipping a lap row with no lane, which the referee
// never saw, and placing an exhibition boat as EXH - then every other entered
// lane in lane order, a scratched one placed SCR.
func onAirResultRows(pr publish.PublishableRace) [][]string {
	var rows [][]string
	placed := map[int]bool{}
	for _, row := range pr.Rows {
		if row.Lane == common.EmptyString {
			continue
		}
		lane, _ := strconv.Atoi(row.Lane)
		e := pr.Lanes[lane]
		place := row.Place
		if place == common.EmptyString && e.Status == store.StatusExhibition {
			place = string(store.StatusExhibition)
		}
		placed[lane] = true
		rows = append(rows, []string{place, row.Lane, row.School, e.Info(pr.BoatClass), row.Split, row.Time})
	}

	lanes := make([]int, 0, len(pr.Lanes))
	for ln := range pr.Lanes {
		lanes = append(lanes, ln)
	}
	sort.Ints(lanes)
	for _, ln := range lanes {
		e := pr.Lanes[ln]
		if placed[ln] || e.SchoolName == common.EmptyString {
			continue
		}
		place := common.EmptyString
		if e.Status == store.StatusScratched {
			place = string(store.StatusScratched)
		}
		rows = append(rows, []string{place, strconv.Itoa(ln), e.SchoolName, e.Info(pr.BoatClass),
			common.EmptyString, common.EmptyString})
	}
	return rows
}

// Results table sizes, in canvas pixels: today's Results window at the
// scale OBS drew it (about 1:1). The Results Overlay and the slideshow use
// the same, so a slide is the Results Overlay's table.
const (
	resultsHeadingSize = float32(48)
	resultsRowSize     = float32(44)
	resultsColHeadSize = float32(32)
	resultsColGap      = float32(16) // between two columns
)

// resultsGrid is the results table built once with a fixed number of rows,
// so its text can be changed in place: an overlay reuses one grid for every
// race rather than building new canvas objects each time. It draws the race
// title, then the column headings over the rows, centred.
type resultsGrid struct {
	root    *fyne.Container
	heading *canvas.Text
	cells   [][]*canvas.Text // [column][row]
}

// newResultsGrid builds a blank grid of rows rows at scale k window units per
// canvas pixel.
func newResultsGrid(rows int, k float32) *resultsGrid {
	white := func(t *canvas.Text) *canvas.Text { t.Color = uitheme.White; return t }
	g := &resultsGrid{heading: white(text.OverlayLineCenter(" ", resultsHeadingSize*k))}
	table := container.NewHBox()
	for c, name := range onAirResultCols {
		cell, head := text.OverlayLineCenter, text.OverlayLineCenter
		if onAirResultLeading[c] {
			cell, head = text.OverlayLine, text.OverlayLine
		}
		col := container.New(layout.NewCustomPaddedVBoxLayout(overlayRowGap*k), white(head(name, resultsColHeadSize*k)))
		cells := make([]*canvas.Text, rows)
		for i := range cells {
			cells[i] = white(cell(" ", resultsRowSize*k))
			col.Add(cells[i])
		}
		g.cells = append(g.cells, cells)
		gap := resultsColGap * k / 2
		table.Add(container.New(layout.NewCustomPaddedLayout(0, 0, gap, gap), col))
	}
	g.root = container.New(layout.NewCustomPaddedVBoxLayout(overlayRowGap*k), g.heading, container.NewCenter(table))
	return g
}

// set writes a race into the grid: its title and rows, an empty cell or a
// row past the race's last kept as a space so it keeps its height. Rows
// beyond the grid's are not shown; the grid is sized for the schedule's
// largest race.
func (g *resultsGrid) set(title string, rows [][]string) {
	g.heading.Text = title
	for c, cells := range g.cells {
		for i, cell := range cells {
			v := " "
			if i < len(rows) && rows[i][c] != common.EmptyString {
				v = rows[i][c]
			}
			cell.Text = v
		}
	}
	g.root.Refresh()
}

// resultsGridRows is how many rows a results grid needs: a full six-lane
// race, or the schedule's largest.
func (r *Regatta) resultsGridRows() int {
	rows := onAirLaneRows
	if r.schedule != nil {
		for _, sr := range r.schedule.Races {
			rows = max(rows, len(sr.Lanes))
		}
	}
	return rows
}

// resultsGridScale is the scale a results grid is built at on an overlay at
// scale k: k, or smaller if the schedule's widest race - its longest title,
// and each column's widest possible value - would not fit the
// graphics-safe width.
func (r *Regatta) resultsGridScale(k float32) float32 {
	wider := func(a, b string, size float32) string {
		style := fyne.TextStyle{Bold: true}
		if fyne.MeasureText(b, size, style).Width > fyne.MeasureText(a, size, style).Width {
			return b
		}
		return a
	}
	place := common.EmptyString
	for _, p := range onAirPlaceSamples {
		place = wider(place, p, resultsRowSize)
	}
	title, school, info := common.EmptyString, common.EmptyString, common.EmptyString
	if r.schedule != nil {
		for _, sr := range r.schedule.Races {
			if len(sr.Lanes) == 0 {
				continue
			}
			rd := reader.RaceData{RaceNumber: sr.RaceNumber, ScheduledTime: sr.ScheduledTime, BoatClass: sr.BoatClass, FlightInfo: sr.FlightInfo}
			title = wider(title, rd.RaceTitle(), resultsHeadingSize)
			for _, e := range sr.Lanes {
				school = wider(school, e.SchoolName, resultsRowSize)
				info = wider(info, e.Info(sr.BoatClass), resultsRowSize)
			}
		}
	}
	g := newResultsGrid(1, 1)
	g.set(title, [][]string{{place, "6", school, info, onAirTimeSample, onAirTimeSample}})
	if w, room := g.root.MinSize().Width, safeRight-safeLeft; w > room {
		return k * room / w * 0.98 // a little spare: text is not quite linear in size
	}
	return k
}

// resultsTop - the top edge of the Results Overlay's table, in canvas
// pixels: where OBS placed the Results window.
const resultsTop = float32(300)

// resultsOverlay is the Results Overlay: one race's approved result, centred
// near the top, over the title bar. Its grid is built once and only changes
// its text.
type resultsOverlay struct {
	*overlayStage
	grid  *resultsGrid
	table *overlayPart
}

// newResultsOverlay builds the Results Overlay at scale k, blank.
func (r *Regatta) newResultsOverlay(k float32) *resultsOverlay {
	o := &resultsOverlay{
		overlayStage: newOverlayStage(k, true),
		grid:         newResultsGrid(r.resultsGridRows(), r.resultsGridScale(k)),
	}
	o.grid.root.Hide()
	o.table = o.add(&overlayPart{obj: o.grid.root, anchor: anchorTopCentre, x: canvasWidth / 2, y: resultsTop})
	return o
}

// renderResults shows the race's approved result laid out like the web
// results page. A result that is no longer approved (or a race that left
// the schedule) holds the last approved version.
func (r *Regatta) renderResults(w *onAirWindow) {
	pr, ok := r.primaryPublishable(w.race)
	if !ok {
		w.held = true
		return
	}
	w.held = false
	if print := pr.Title + "\n" + pr.Revision; print == w.print {
		return
	} else {
		w.print = print
	}
	o := r.onAir.results
	o.grid.set(onAirResultsTitle(pr), onAirResultRows(pr))
	o.grid.root.Show()
	o.stage.Refresh() // re-centre: the table's width follows the race
}

// clearResults blanks the Results Overlay's table; the title bar stays.
func (r *Regatta) clearResults() {
	r.onAir.results.grid.root.Hide()
	r.onAir.results.stage.Refresh()
}
