package reader

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/xuri/excelize/v2"
)

// ReadExcelFile reads an Excel file and returns the regatta data
func ReadExcelFile(filePath string) (*RegattaData, error) {

	// Open the Excel file
	f, err := excelize.OpenFile(filePath)
	if err != nil {
		// %w, not %v: callers use filesystem.IsFileLocked to tell "Excel has
		// it open" apart from a missing or corrupt workbook.
		return nil, fmt.Errorf("failed to open Excel file: %w", err)
	}
	defer f.Close()

	excel, err := initExcel(f)
	if err != nil {
		return nil, err
	}

	hash, err := filesystem.FileHash(filePath)
	if err != nil {
		return nil, err
	}

	excel.fileHash = hash
	excel.filePath = filePath

	load(excel)

	return excel.RegattaData, nil
}

// excel - implments methods that satisfy sourceData interface
type excel struct {
	filePath    string
	fileHash    string
	file        *excelize.File
	sheetName   string
	mergedCells []excelize.MergeCell
	*RegattaData
}

// initExcel - initilize read of excel data
func initExcel(file *excelize.File) (excel, error) {

	var err error
	e := excel{}
	e.file = file

	// Find the sheet holding the race data
	e.sheetName, err = findRaceSheet(file)
	if err != nil {
		return e, err
	}

	// Get merged cells
	e.mergedCells, err = file.GetMergeCells(e.sheetName)
	if err != nil {
		return e, fmt.Errorf("failed to get merged cells: %v", err)
	}

	e.RegattaData = NewRegattaData()

	return e, nil
}

// findRaceSheet - locate the "Heat Sheet" worksheet wherever it sits in the
// workbook, falling back to the first worksheet for workbooks that do not
// name one. This is the RD's schedule source - race number, boat class,
// flight/heat, and lane assignments in 3-row blocks - never a "Results"
// worksheet, which mixes in result columns
// (docs/features/personas/closed/schedule-data-model.md's "Ingest source"
// section).
func findRaceSheet(file *excelize.File) (string, error) {
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return common.EmptyString, fmt.Errorf("no sheets found in Excel file")
	}

	for _, sheet := range sheets {
		if strings.EqualFold(strings.TrimSpace(sheet), common.HeatSheetName) {
			return sheet, nil
		}
	}

	return sheets[0], nil
}

func (e excel) setNameAndDate() {
	for _, mc := range e.mergedCells {
		if mc.GetStartAxis() == "A1" && mc.GetEndAxis() == "I1" {
			// Found our title. The Heat Sheet worksheet's own title cell ends
			// in " Heat Sheet" (e.g. "Charlie Brown Classic Heat Sheet"), not
			// the old Results worksheet's " Regatta Results" - trim whichever
			// suffix is present so RegattaData.Name is the clean regatta name
			// either way.
			name := strings.TrimSpace(mc.GetCellValue())
			name = strings.TrimSuffix(name, " Heat Sheet")
			name = strings.TrimSuffix(name, " Regatta Results")
			e.Name = name
			continue
		}
		if mc.GetStartAxis() == "A2" && mc.GetEndAxis() == "I2" {
			// Found our date
			e.Date = strings.TrimSpace(mc.GetCellValue())
			continue
		}
		if e.Name != common.EmptyString && e.Date != common.EmptyString {
			break
		}
	}
}

func (e excel) setSourceInfo() {
	e.RegattaData.SourceInfo.Type = "excel"
	e.RegattaData.SourceInfo.Hash = e.fileHash
	e.RegattaData.SourceInfo.URI = e.filePath
}

func (e excel) loadRaces() {
	for _, mc := range e.mergedCells {
		start := mc.GetStartAxis()
		end := mc.GetEndAxis()

		// Check if it's a 3-row merged cell in column A
		if strings.HasPrefix(start, "A") && strings.HasPrefix(end, "A") {
			startRow := getRowNumber(start)
			endRow := getRowNumber(end)

			if endRow-startRow == 2 { // 3 rows (inclusive)
				// Get the race number
				value := mc.GetCellValue()
				raceNum, err := strconv.Atoi(value)
				if err == nil {

					race := e.loadLanes(raceNum, startRow, endRow)

					// Add the race to RegattaData Races
					e.RegattaData.Races = append(e.RegattaData.Races, race)
				}
			}
		}
	}

	// Sort races by race number
	sort.Slice(e.RegattaData.Races, func(i, j int) bool {
		return e.RegattaData.Races[i].RaceNumber < e.RegattaData.Races[j].RaceNumber
	})

}

// loadLanes - parse 3 rows of data and columns C-I and return RaceData
func (e excel) loadLanes(raceNum, startRow, endRow int) RaceData {

	raceData := newRaceData(raceNum)

	// Column B holds the scheduled start time, merged across the whole 3-row
	// block the same way column A holds the race number - read once here, not
	// inside the per-row loop below (the other rows in the merge are blank).
	scheduledTime, _ := e.file.GetCellValue(e.sheetName, fmt.Sprintf("B%d", startRow))
	raceData.ScheduledTime = strings.TrimSpace(scheduledTime)

	// Get data for each row in the lane
	for row := startRow; row <= endRow; row++ {
		rawDataCols := []string{"C", "D", "E", "F", "G", "H", "I"}
		for i, rawCol := range rawDataCols {
			rawCellValue, _ := e.file.GetCellValue(e.sheetName, fmt.Sprintf("%s%d", rawCol, row))
			raceData.RawData[row-startRow][i] = strings.TrimSpace(rawCellValue)
		}
	}

	if raceData.RawData.shiftedUp() {
		raceData.RawData.shiftUp()
	}
	raceData.BoatClass = raceData.RawData.getBoatClass()
	raceData.FlightInfo = raceData.RawData.getFlightInfo()
	raceData.Progression = raceData.RawData.getProgression()

	for lane := 1; lane <= 6; lane++ {
		entry := raceData.RawData.getRaceEntryByLane(lane)

		// Only add entry if it is not considered empty
		if !entry.isEmptyEntry() {
			raceData.Lanes[lane] = entry
			raceData.BoatCount++
		}
	}

	return raceData

}

// Helper function to extract row number from cell reference
func getRowNumber(cellRef string) int {
	row := 0
	for _, c := range cellRef {
		if c >= '0' && c <= '9' {
			row = row*10 + int(c-'0')
		}
	}
	return row
}
