package clock

import (
	"strconv"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// results - two dimensional slice
// first dimension is each row, which represents different data on the y axis
// second dimension is each lane, with index 0 being labels for the rows of data.
type results [][]string

// initResults - initialize results table
func initResults(rd reader.RaceData) results {
	// schools needs to be padded as first column for labels
	schools := []string{""}
	schools = append(schools, rd.SchoolNames()...)
	// additionalInfo needs to be padded as first column for labels
	additionalInfo := []string{""}
	additionalInfo = append(additionalInfo, rd.AdditionalInfos()...)

	return [][]string{
		{"", "Lane 1", "Lane 2", "Lane 3", "Lane 4", "Lane 5", "Lane 6"},
		schools,
		additionalInfo,
		{"Place", "", "", "", "", "", ""},
		{"Split", "", "", "", "", "", ""},
		{"Time", "", "", "", "", "", ""},
	}
}

// updateFromLapRows - using provide lane, row, and laps update the lane column
// - only if the lap place keeps its time (a place, Next Place, or DQ); a DNF /
// DNS lane keeps the cleared split and time it was given on selection
func (r results) updateFromLapRows(lane, row int, l laps) {
	if keepsTime(l.place(row)) {
		r.updatePlace(lane, l.place(row))
		r.updateSplit(lane, l.split(row))
		r.updateTime(lane, l.calculatedTime(row))
	}
}

// clear - with provided lane, update lane column with empty strings
func (r results) clear(lane int) {
	r.updatePlace(lane, common.EmptyString)
	r.updateSplit(lane, common.EmptyString)
	r.updateTime(lane, common.EmptyString)
}

// laneAsRow - with proved lane, return the lane data as a slice, which could represent a row
func (r results) laneAsRow(lane int) []string {
	return []string{
		strconv.Itoa(lane),
		r.place(lane),
		r.split(lane),
		r.time(lane),
		r.school(lane),
	}
}

// school - with proved lane, return school name
func (r results) school(lane int) string {
	return r[1][lane]
}

// place - with proved lane, return place
func (r results) place(lane int) string {
	return r[3][lane]
}

// split - with proved lane, return split
func (r results) split(lane int) string {
	return r[4][lane]
}

// time - with proved lane, return time
func (r results) time(lane int) string {
	return r[5][lane]
}

// updatePlace - with proved lane and place, update place for lane
func (r results) updatePlace(lane int, place string) {
	r[3][lane] = place
}

// updateSplit - with proved lane and split, update split for lane
func (r results) updateSplit(lane int, split string) {
	r[4][lane] = split
}

// updateTime - with proved lane and time, update time for lane
func (r results) updateTime(lane int, time string) {
	r[5][lane] = time
}

// isPlace - with provided lane, check if place string is valid integer char
func (r results) isPlace(lane int) bool {
	place, err := strconv.Atoi(r.place(lane))
	if err != nil {
		return false
	}
	return place >= 1 && place <= 6
}

// isNextPlace - with provided lane, see if place string value matches "Next Place"
func (r results) isNextPlace(lane int) bool {
	return r.place(lane) == nextPlace
}

// asApprovals - with provided oofLanes (lap order), return results as
// approvals: laps with an OOF lane only, in lap order - the order the boats
// crossed the line, so an EXH or DQ boat sits where it crossed - then race's
// scratched lanes. It is the same order ApprovalGrid gives a saved result and
// the web results publish, so View Results and the web page match this
// window.
func (r results) asApprovals(oofLanes []int, race reader.RaceData) *approvals {
	approvals := initApprovalContainer()
	shown := map[int]bool{}
	n := 0
	for _, lane := range oofLanes {
		if lane == badLaneNum {
			continue
		}
		shown[lane] = true
		n++
		approvals.setRow(n, append(r.laneAsRow(lane), race.Qualifier(lane)))
	}
	for _, row := range scratchedRows(race, shown) {
		n++
		approvals.setRow(n, row)
	}
	return approvals
}
