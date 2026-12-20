package regatta

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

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

// The Streamer's Results window lays a race out the way the web results page
// does (examples/web-results: Place, Lane, School, Info, Split, Time), in the
// lanes window's type and white on the on-air key green, so a regatta audience
// sees one results format and every on-air window keys out the same way. Its
// data is publish.BuildView, the same view the web results are written from.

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

// leadingSeed matches the seed number the Heat Sheet printed at the start of
// an entry's info, dropped from the Info cell when the seed is shown on its
// own (as the web results page does).
var leadingSeed = regexp.MustCompile(`^\s*\d+\b\s*`)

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
		rows = append(rows, []string{place, row.Lane, row.School, onAirInfo(row.AdditionalInfo, e), row.Split, row.Time})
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
		rows = append(rows, []string{place, strconv.Itoa(ln), e.SchoolName, onAirInfo(e.AdditionalInfo, e),
			common.EmptyString, common.EmptyString})
	}
	return rows
}

// onAirInfo is a row's Info cell: the entry's seed and its printed info
// without the seed number the Heat Sheet put there, as the web results page
// writes them. The rowers' names the web page adds are left out on air: a
// crew's list would set the width of the whole window.
func onAirInfo(info string, e store.ScheduleEntry) string {
	var parts []string
	rest := info
	if e.Seed != nil {
		parts = append(parts, fmt.Sprintf(common.OnAirSeedFormat, *e.Seed))
		rest = leadingSeed.ReplaceAllString(rest, common.EmptyString)
	}
	if rest = strings.TrimSpace(rest); rest != common.EmptyString {
		parts = append(parts, rest)
	}
	return strings.Join(parts, common.OnAirInfoSeparator)
}

// resultsBody lays out the results window: the race title, then a table of
// column headings over the rows, both centred in the window, padded to
// onAirLaneRows rows so every race fills the same box. Each column is as wide
// as its widest cell.
func resultsBody(title string, rows [][]string) fyne.CanvasObject {
	g := newResultsGrid(max(len(rows), onAirLaneRows))
	g.set(title, rows)
	return g.root
}

// resultsGrid is the results layout built once with a fixed number of rows,
// so its text can be changed in place: the slideshow reuses one grid for
// every slide rather than building new canvas objects each time.
type resultsGrid struct {
	root    *fyne.Container
	heading *canvas.Text
	cells   [][]*canvas.Text // [column][row]
}

func newResultsGrid(rows int) *resultsGrid {
	g := &resultsGrid{heading: text.OnAirHeading(common.EmptyString)}
	g.heading.Color = uitheme.White
	table := container.NewHBox()
	for c, name := range onAirResultCols {
		var head *canvas.Text
		if onAirResultLeading[c] {
			head = text.OnAirColumnHeaderLeading(name)
		} else {
			head = text.OnAirColumnHeader(name)
		}
		head.Color = uitheme.White
		col := container.NewVBox(head)
		cells := make([]*canvas.Text, rows)
		for i := range cells {
			if onAirResultLeading[c] {
				cells[i] = text.OnAirLine(" ")
			} else {
				cells[i] = text.OnAirLineCenter(" ")
			}
			cells[i].Color = uitheme.White
			col.Add(cells[i])
		}
		g.cells = append(g.cells, cells)
		table.Add(container.New(layout.NewCustomPaddedLayout(0, 0, onAirColGap/2, onAirColGap/2), col))
	}
	body := container.NewVBox(g.heading, container.NewCenter(table))
	g.root = container.New(layout.NewCustomPaddedLayout(onAirMargin, onAirMargin, onAirMargin, onAirMargin), body)
	return g
}

// set writes a race into the grid: its title and rows, an empty cell or a
// row past the race's last kept as a space so it keeps its height. Rows
// beyond the grid's are not shown; the slideshow's grid is sized for the
// schedule's largest race.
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

// resultsWindowSize is the results window that fits every race on the
// schedule: the widest title, and each column's widest possible value, over
// six rows, plus onAirResultsWidthBuffer of spare width.
func (r *Regatta) resultsWindowSize() fyne.Size {
	line := text.OnAirLine(common.EmptyString).TextSize
	wider := func(a, b string, size float32) string {
		style := fyne.TextStyle{Bold: true}
		if fyne.MeasureText(b, size, style).Width > fyne.MeasureText(a, size, style).Width {
			return b
		}
		return a
	}
	place := common.EmptyString
	for _, p := range onAirPlaceSamples {
		place = wider(place, p, line)
	}
	title, school, info := common.EmptyString, common.EmptyString, common.EmptyString
	if r.schedule != nil {
		for _, sr := range r.schedule.Races {
			if len(sr.Lanes) == 0 {
				continue
			}
			rd := reader.RaceData{RaceNumber: sr.RaceNumber, BoatClass: sr.BoatClass, FlightInfo: sr.FlightInfo}
			title = wider(title, rd.RaceTitle(), text.OnAirHeading(common.EmptyString).TextSize)
			for _, e := range sr.Lanes {
				school = wider(school, e.SchoolName, line)
				info = wider(info, onAirInfo(e.AdditionalInfo, e), line)
			}
		}
	}
	sample := [][]string{{place, "6", school, info, onAirTimeSample, onAirTimeSample}}
	size := resultsBody(title, sample).MinSize()
	return fyne.NewSize(size.Width+onAirResultsWidthBuffer, size.Height)
}
