package hsc

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/comagnaw/regattaClock/internal/common"
)

// The standard layout (examples/Heat Sheet Input Examples.xlsx), as
// internal/reader reads it:
//
//   - A1:I1, merged: "<regatta name> Heat Sheet"; A2:I2, merged: the date.
//   - Row 4: the column headings.
//   - From row 5, three rows per race. Column A (merged over the three rows)
//     is the race number, column B (merged) the start time. Column C holds
//     the boat class, the flight, and the progression. Columns D-I are lanes
//     1-6: school, then info (seed, alternate class, EXH or SCR), then rower.
const (
	titleSuffix   = " Heat Sheet"
	dateLayout    = "Monday, January 2, 2006"
	headingRow    = 4
	firstRaceRow  = 5
	rowsPerRace   = 3
	lastColumn    = "I"
	laneColumnOne = 4 // column D
)

var headings = []string{"#", "Time", "Race", "Lane 1", "Lane 2", "Lane 3", "Lane 4", "Lane 5", "Lane 6"}

// A break is a bar after its race, as tall as a race and merged across
// every column (so the reader, which takes a race from column A merged on
// its own, passes over it): white on the blue-teal RDs have used.
const (
	breakFill         = "156082"
	breakFormat       = "Break  %s - %s  (%d min)"
	breakNoTimeFormat = "Break  (%d min)"
)

// breakText is the bar's wording.
// raceColumnWidth is column C's width, in characters: wide enough for each
// half of a two-part advance rule ("Next 3 to Petite Final") and a merged
// race's class.
const raceColumnWidth = 24

// lineHeight is one line of the sheet's text, in points: Excel's default
// row height.
const lineHeight = 15

func breakText(b BreakBar) string {
	mins := int(b.Length / time.Minute)
	if b.Start == "" {
		return fmt.Sprintf(breakNoTimeFormat, mins)
	}
	return fmt.Sprintf(breakFormat, b.Start, b.End, mins)
}

// WriteFile saves the draft as an .xlsx workbook at path.
func (d Draft) WriteFile(path string) error {
	out, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("hsc: write heat sheet: %w", err)
	}
	if err := d.Write(out); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("hsc: write heat sheet: %w", err)
	}
	return nil
}

// Write writes the draft as an .xlsx workbook with a single "Heat Sheet"
// worksheet in the standard layout, values only: no formulas or macros.
func (d Draft) Write(w io.Writer) error {
	f := excelize.NewFile()
	defer f.Close()
	sh := common.HeatSheetName
	if err := f.SetSheetName(f.GetSheetName(0), sh); err != nil {
		return fmt.Errorf("hsc: write heat sheet: %w", err)
	}
	st, err := newStyles(f)
	if err != nil {
		return fmt.Errorf("hsc: write heat sheet: %w", err)
	}

	var errs []error
	try := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	// Title and date.
	try(f.MergeCell(sh, "A1", lastColumn+"1"))
	try(f.SetCellStr(sh, "A1", d.Name+titleSuffix))
	try(f.SetCellStyle(sh, "A1", lastColumn+"1", st.title))
	try(f.MergeCell(sh, "A2", lastColumn+"2"))
	if !d.Date.IsZero() {
		try(f.SetCellStr(sh, "A2", d.Date.Format(dateLayout)))
	}
	try(f.SetCellStyle(sh, "A2", lastColumn+"2", st.date))
	try(f.SetRowHeight(sh, 1, 24))
	try(f.SetRowHeight(sh, 2, 20))

	// Column headings.
	for i, h := range headings {
		cell, _ := excelize.CoordinatesToCellName(i+1, headingRow)
		try(f.SetCellStr(sh, cell, h))
	}
	try(f.SetCellStyle(sh, fmt.Sprintf("A%d", headingRow), fmt.Sprintf("%s%d", lastColumn, headingRow), st.heading))

	// Races, with a break bar after any race a break follows.
	bars := map[int]BreakBar{}
	for _, b := range d.Breaks {
		bars[b.After] = b
	}
	top := firstRaceRow
	for _, r := range d.Races {
		bottom := top + rowsPerRace - 1
		a, b := fmt.Sprintf("A%d", top), fmt.Sprintf("B%d", top)
		try(f.MergeCell(sh, a, fmt.Sprintf("A%d", bottom)))
		try(f.SetCellInt(sh, a, int64(r.Number)))
		try(f.MergeCell(sh, b, fmt.Sprintf("B%d", bottom)))
		if r.Time != "" {
			try(f.SetCellStr(sh, b, r.Time))
		}
		try(f.SetCellStyle(sh, a, fmt.Sprintf("A%d", bottom), st.number))
		try(f.SetCellStyle(sh, b, fmt.Sprintf("B%d", bottom), st.time))

		// A two-part advance rule ("Top 3 to Grand Final, Next 3 to Petite
		// Final") is too long for column C: it is broken after the comma
		// into two lines, on a row twice as tall. The reader joins it again.
		rule := r.Progression
		if a, b, two := strings.Cut(rule, ", "); two {
			rule = a + ",\n" + b
			try(f.SetRowHeight(sh, top+rowsPerRace-1, 2*lineHeight))
		}
		for row, v := range [rowsPerRace]string{r.Class, r.Flight, rule} {
			cell := fmt.Sprintf("C%d", top+row)
			if v != "" {
				try(f.SetCellStr(sh, cell, v))
			}
			try(f.SetCellStyle(sh, cell, cell, st.race[row]))
		}
		for lane := 1; lane <= Lanes; lane++ {
			l := r.Lanes[lane]
			for row, v := range []string{l.SchoolText(), l.InfoText(), l.Rower} {
				cell, _ := excelize.CoordinatesToCellName(laneColumnOne+lane-1, top+row)
				if v != "" {
					try(f.SetCellStr(sh, cell, v))
				}
				try(f.SetCellStyle(sh, cell, cell, st.lane[row]))
			}
		}
		top += rowsPerRace

		if b, ok := bars[r.Number]; ok {
			first, last := fmt.Sprintf("A%d", top), fmt.Sprintf("%s%d", lastColumn, top+rowsPerRace-1)
			try(f.MergeCell(sh, first, last))
			try(f.SetCellStr(sh, first, breakText(b)))
			try(f.SetCellStyle(sh, first, last, st.breakBar))
			top += rowsPerRace
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("hsc: write heat sheet: %w", errs[0])
	}

	// Columns, panes and printing: headings stay in view and repeat on every
	// printed page, which is one page wide.
	for col, width := range map[string]float64{"A": 4, "B": 8, "C": raceColumnWidth} {
		try(f.SetColWidth(sh, col, col, width))
	}
	try(f.SetColWidth(sh, "D", lastColumn, 18))
	try(f.SetPanes(sh, &excelize.Panes{
		Freeze: true, YSplit: headingRow, TopLeftCell: fmt.Sprintf("A%d", firstRaceRow), ActivePane: "bottomLeft",
	}))
	one, zero := 1, 0
	try(f.SetPageLayout(sh, &excelize.PageLayoutOptions{FitToWidth: &one, FitToHeight: &zero}))
	fit := true
	try(f.SetSheetProps(sh, &excelize.SheetPropsOptions{FitToPage: &fit}))
	try(f.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Titles", RefersTo: fmt.Sprintf("'%s'!$%d:$%d", sh, headingRow, headingRow), Scope: sh,
	}))
	if len(errs) > 0 {
		return fmt.Errorf("hsc: write heat sheet: %w", errs[0])
	}

	if _, err := f.WriteTo(w); err != nil {
		return fmt.Errorf("hsc: write heat sheet: %w", err)
	}
	return nil
}

// styles are the sheet's cell formats. race and lane are per row of a
// race's three: [0] the top row, [1] the middle, [2] the bottom, which
// carries the line under the race.
type styles struct {
	title, date, heading, number, time, breakBar int
	race, lane                                   [rowsPerRace]int
}

func newStyles(f *excelize.File) (styles, error) {
	thin := func(sides ...string) []excelize.Border {
		bs := make([]excelize.Border, 0, len(sides))
		for _, s := range sides {
			bs = append(bs, excelize.Border{Type: s, Color: "808080", Style: 1})
		}
		return bs
	}
	center := &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	var s styles
	var err error
	add := func(dst *int, st *excelize.Style) {
		if err != nil {
			return
		}
		*dst, err = f.NewStyle(st)
	}

	add(&s.title, &excelize.Style{Font: &excelize.Font{Bold: true, Size: 16}, Alignment: center})
	add(&s.date, &excelize.Style{Font: &excelize.Font{Size: 12}, Alignment: center})
	add(&s.heading, &excelize.Style{
		Font: &excelize.Font{Bold: true}, Alignment: center,
		Border: thin("top", "bottom", "left", "right"),
		Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E7E6E6"}},
	})
	add(&s.number, &excelize.Style{Font: &excelize.Font{Bold: true}, Alignment: center, Border: thin("left", "right", "bottom")})
	add(&s.time, &excelize.Style{Alignment: center, Border: thin("left", "right", "bottom")})
	add(&s.breakBar, &excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 14, Color: "FFFFFF"}, Alignment: center,
		Border: thin("top", "bottom", "left", "right"),
		Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{breakFill}},
	})

	// Row by row within a race: the class bold, the flight plain, the
	// progression italic; in a lane the school bold, the info plain, the
	// rower italic. The bottom row closes the race with a line.
	fonts := [rowsPerRace]*excelize.Font{{Bold: true}, {}, {Italic: true}}
	for row := range rowsPerRace {
		sides := []string{"left", "right"}
		if row == rowsPerRace-1 {
			sides = append(sides, "bottom")
		}
		align := center
		if row == rowsPerRace-1 {
			align = &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true} // a two-line rule
		}
		add(&s.race[row], &excelize.Style{Font: fonts[row], Alignment: align, Border: thin(sides...)})
		add(&s.lane[row], &excelize.Style{Font: fonts[row], Alignment: center, Border: thin(sides...)})
	}
	return s, err
}
