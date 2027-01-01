package reader

import (
	"fmt"
	"iter"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/common"
)

// sourceData - interface that needs to be satisfied in order to call the load function
type sourceData interface {
	// setNameAndDate - from source data, load the regatta Name and Date into RegattaData
	setNameAndDate()

	// setSourceInfo - from source data, collect meta-data that descrbes the source data
	setSourceInfo()

	// loadRaces - from source data, load RaceData into RegattaData
	loadRaces()
}

// load - used to load RegattaData from implmented sourceData
func load(b sourceData) {
	b.setNameAndDate()
	b.setSourceInfo()
	b.loadRaces()
}

// RegattaData - represents the structure of the regatta data we'll read from Excel
type RegattaData struct {
	// Name - title of Regatta
	Name string

	// Date - date of Regatta
	Date string

	// SourceInfo - meta-data for the source data
	SourceInfo

	// Races - slice of RaceData
	Races []RaceData
}

type SourceInfo struct {

	// Type - describes the source type for the race data
	Type string

	// URI - uniform resource identifier for the source race data
	URI string

	// Hash - sha256 hash for the last read of the source data
	Hash string
}

// NewRegattaData - return pointer to initilized RegattaData
func NewRegattaData() *RegattaData {
	return &RegattaData{
		SourceInfo: SourceInfo{},
		Races:      make([]RaceData, 0),
	}
}

// ScheduleRaces - count number of Races with more 1 or more Lanes with boats return integer
func (r *RegattaData) ScheduledRaces() int {
	scheduledRaces := 0
	for _, race := range r.Races {
		if len(race.Lanes) > 0 {
			scheduledRaces++
		}
	}
	return scheduledRaces
}

// SortedRaces - return RegttaData as sorted RaceData based on RaceNumber
func (r *RegattaData) SortedRaces() []RaceData {
	races := make([]RaceData, len(r.Races))
	copy(races, r.Races)
	sort.Slice(races, func(i, j int) bool {
		return races[i].RaceNumber < races[j].RaceNumber
	})
	return races
}

// RaceData represents the data for a single race
type RaceData struct {

	// RaceNumber - integer value of race number
	RaceNumber int

	// ScheduledTime - the race's scheduled start time as read from the
	// workbook's Time column (e.g. "09:00 AM"), stored as-is with no parsing
	// into time.Time. Empty when the workbook has no value for this race.
	ScheduledTime string

	// Lanes -  lane number (1-6) as key for each RaceEntry
	Lanes map[int]RaceEntry

	// Rawdata - can be used to store raw table of sourceData for a race
	RawData

	// BoatCount - how many boats are in the race
	BoatCount int

	// BoatClass - what class of boat is in this race
	BoatClass string

	// FlightInfo - what heat is this race in, if any.
	FlightInfo string

	// Progression - the race's advancement rule as the Heat Sheet prints it
	// in the race column's third row ("3 to Semi Finals"), empty when none.
	// Not reworded (docs/features/heat-sheet-metadata.md).
	Progression string
}

// RawData - 3 row x 7 column table which represents sourceData for a race,
// read from the Heat Sheet worksheet's 3-row block: row 0 is boat class
// (col 0) and per-lane school name; row 1 is flight/heat info (col 0) and a
// per-lane note - seed, Exhibition, source heat, another event, SCRATCHED;
// row 2 is the race's advancement rule (col 0, RaceData.Progression) and the
// per-lane rowers' names (RaceEntry.Athletes).
type RawData [][]string

// getBoatClass - position 0x0 of table holds BoatClass value
func (r RawData) getBoatClass() string {
	return r[0][0]
}

// getFlightInfo - position 1x0 of table holds FlightInfo value
func (r RawData) getFlightInfo() string {
	return r[1][0]
}

// getProgression - position 2x0 holds the advancement rule, as printed; a
// rule wrapped over two lines in its cell ("Top 3 to Grand Final,\nNext 3
// to Petite Final") is read as one line.
func (r RawData) getProgression() string {
	return strings.Join(strings.Fields(r[2][0]), " ")
}

// getRaceEntryByLane - for given column (lane), pull raceEntry attributes
// from the respective row. The Heat Sheet worksheet carries no result data -
// RaceEntry has no field for it
// (docs/features/personas/closed/schedule-data-model.md's "Remove from schedule"
// section).
func (r RawData) getRaceEntryByLane(lane int) RaceEntry {
	raceEntry := RaceEntry{}

	raceEntry.SchoolName = r[0][lane]
	raceEntry.AdditionalInfo = r[1][lane]
	raceEntry.Status = detectStatus(raceEntry.AdditionalInfo)
	raceEntry.parseInfo(r[0][0], r[2][lane])
	return raceEntry
}

// newRaceData - init RaceData with provided raceNum
func newRaceData(raceNum int) RaceData {
	// make 3 rows of empty entries
	rawData := make([][]string, 3)
	for i := range rawData {
		// make 7 columns of empty entries
		rawData[i] = make([]string, 7)
	}
	return RaceData{
		RaceNumber: raceNum,
		Lanes:      make(map[int]RaceEntry),
		RawData:    rawData,
	}
}

// RaceTitle is the race's title everywhere in the app - the FT's clock
// banner, the approval and Compare windows, View Results and the Streamer's
// on-air windows: "#7 09:42 W-1-4+ Heat 2" - the race number, the scheduled
// time in 24-hour form (Time24), the boat class and the flight, each left out
// when empty. Hyphens inside a class ("M-JR-4+") are the class's own.
// Published results keep the older form: see PublishedTitle.
func (r *RaceData) RaceTitle() string {
	parts := []string{fmt.Sprintf("#%d", r.RaceNumber)}
	for _, p := range []string{Time24(r.ScheduledTime), r.BoatClass, r.FlightInfo} {
		if p != common.EmptyString {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

// PublishedTitle is the title written into published web results ("Race 7 -
// W-1-4+ - Heat 2") and fingerprinted in publish.Revision. It keeps the form
// every published file and the converted archive already carry, so the
// results page reads alike across old and new files and an upgrade does not
// move every published race's revision (turning Published to Re-publish).
func (r *RaceData) PublishedTitle() string {
	titleText := fmt.Sprintf("Race %d", r.RaceNumber)
	if r.BoatClass != common.EmptyString {
		titleText = fmt.Sprintf("%s - %s", titleText, r.BoatClass)
	}
	if r.FlightInfo != common.EmptyString {
		titleText = fmt.Sprintf("%s - %s", titleText, r.FlightInfo)
	}
	return titleText
}

// RaceDetail is RaceTitle without the race number and time - just the boat
// class and flight ("W-1-4+ Heat 2"), empty if neither is set. For the race
// tree, whose own columns show the number and the time.
func (r *RaceData) RaceDetail() string {
	var parts []string
	for _, p := range []string{r.BoatClass, r.FlightInfo} {
		if p != common.EmptyString {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

// time24Layouts - the scheduled-time forms Time24 reads: the standard Heat
// Sheet's 24-hour cell ("09:42", h:mm), and the 12-hour forms other sheets,
// the sample generator and converted past results have carried.
var time24Layouts = []string{"15:04", "15:04:05", "03:04 PM", "3:04 PM", "03:04PM", "3:04PM", "03:04:05 PM", "3:04:05 PM"}

// Time24 is a scheduled time in 24-hour "HH:MM" form, as the standard Heat
// Sheet prints it: "09:42 AM" and "9:42" become "09:42", "1:15 PM" becomes
// "13:15". Text it cannot read is returned as printed, and "" stays "".
func Time24(s string) string {
	t := strings.TrimSpace(s)
	for _, layout := range time24Layouts {
		if v, err := time.Parse(layout, strings.ToUpper(t)); err == nil {
			return v.Format("15:04")
		}
	}
	return t
}

// ScheduledTimeDisplay - the race's scheduled start time in 24-hour form
// (Time24), or the shared "no time" placeholder when the workbook did not have one for this race.
func (r *RaceData) ScheduledTimeDisplay() string {
	if r.ScheduledTime == common.EmptyString {
		return common.NoStartTimeText
	}
	return Time24(r.ScheduledTime)
}

// HasBoats - returns true if row from RaceData has boats
func (r *RaceData) HasBoats() bool {
	return r.BoatCount > 0
}

// OrderedLanes returns an iterator that yields lane numbers and entries in ascending order by lane number
func (r *RaceData) OrderedLanes() iter.Seq2[int, RaceEntry] {
	return func(yield func(int, RaceEntry) bool) {
		keys := make([]int, 0, len(r.Lanes))
		for k := range r.Lanes {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		for _, k := range keys {
			if !yield(k, r.Lanes[k]) {
				return
			}
		}
	}
}

func (r *RaceData) SchoolNames() []string {
	schoolsByLane := []string{}
	lanes := []int{1, 2, 3, 4, 5, 6}
	for _, laneNum := range lanes {
		schoolsByLane = append(schoolsByLane, r.Lanes[laneNum].SchoolName)
	}
	return schoolsByLane
}

func (r *RaceData) AdditionalInfos() []string {
	additionalInfo := []string{}
	lanes := []int{1, 2, 3, 4, 5, 6}
	for _, laneNum := range lanes {
		additionalInfo = append(additionalInfo, r.Lanes[laneNum].AdditionalInfo)
	}
	return additionalInfo
}

// RaceEntry represents a single entry in a race
type RaceEntry struct {

	// SchoolName - what school is represented in this lane
	SchoolName string

	// AdditionalInfo - this may represent rower name or A vs B boat for school with multiple boats in race
	AdditionalInfo string

	// Status - this lane's status at schedule time (scratched, exhibition),
	// detected from AdditionalInfo at import (detectStatus, parseInfo). Same-
	// shaped but distinct type from store.ScheduleEntryStatus - reader must
	// never import store (regattaData.go's own package doc).
	Status RaceEntryStatus

	// The parts of the lane's info that are data, read without rewording
	// (parseInfo); AdditionalInfo keeps the full printed text.
	Seed       *int   // the entry's seed: a leading number in the info row
	Athletes   string // rowers' names, from the third row
	SourceHeat string // in a final, the heat the boat came from ("Heat 2")
	EntryEvent string // a boat class different from the race's ("W-Jr-2x")
}

// RaceEntryStatus mirrors store.ScheduleEntryStatus - see that type's doc
// comment for why this isn't a shared type or a reuse of
// internal/regattacentral.LaneStatus.
type RaceEntryStatus string

const (
	StatusOK         RaceEntryStatus = ""
	StatusScratched  RaceEntryStatus = "SCR"
	StatusExhibition RaceEntryStatus = "EXH"
)

var (
	reSeed       = regexp.MustCompile(`^\s*(\d{1,3})\b`)
	reExhibition = regexp.MustCompile(`(?i)\b(?:exhibition|exh|ex)\b`)
	reSourceHeat = regexp.MustCompile(`(?i)\bheat\s*\d+\b`)
	reEntryEvent = regexp.MustCompile(`(?i)\b[MW]-[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*[x+]?`)
)

// parseInfo reads the data out of the lane's info row (AdditionalInfo) and
// third row, as printed: a leading seed number, "Exhibition" (status EXH
// unless the lane is scratched), the source heat, another event than the
// race's, and the rowers' names from the third row. Nothing is reworded.
func (e *RaceEntry) parseInfo(raceClass, third string) {
	info := e.AdditionalInfo
	if m := reSeed.FindStringSubmatch(info); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			e.Seed = &n
		}
	}
	if m := reSourceHeat.FindString(info); m != "" {
		e.SourceHeat = m
	}
	if m := reEntryEvent.FindString(info); m != "" && !sameClass(m, raceClass) {
		e.EntryEvent = m
	}
	if third != common.EmptyString && !reExhibition.MatchString(third) {
		e.Athletes = third
	}
	if e.Status == StatusOK && (reExhibition.MatchString(info) || reExhibition.MatchString(third)) {
		e.Status = StatusExhibition
	}
}

// sameClass compares two boat classes ignoring case, spaces and a "+".
func sameClass(a, b string) bool {
	norm := func(s string) string {
		return strings.ToLower(strings.NewReplacer(" ", "", "+", "").Replace(s))
	}
	return norm(a) == norm(b)
}

// detectStatus derives a RaceEntryStatus from a lane's raw AdditionalInfo
// text - exact match only (not substring), against every spelling an RD is
// likely to free-type for a scratch ("scratched", "scratch", "scr"), via a
// lowercase normalization so any case combination matches. Exact-match, not
// substring, so a school name or boat-class code that happens to contain
// "scr" is never mistaken for a scratch.
func detectStatus(additionalInfo string) RaceEntryStatus {
	switch strings.ToLower(strings.TrimSpace(additionalInfo)) {
	case "scratched", "scratch", "scr":
		return StatusScratched
	default:
		return StatusOK
	}
}

func (r RaceEntry) isEmptyEntry() bool {
	return r.SchoolName == common.EmptyString
}

// Captured counts what an import read from the Heat Sheet beyond schools and
// lanes, for the Regatta Director's import confirmation.
type Captured struct {
	Progressions, Seeds, Exhibitions, Athletes int
}

// Any reports whether anything was captured.
func (c Captured) Any() bool {
	return c.Progressions+c.Seeds+c.Exhibitions+c.Athletes > 0
}

// Captured counts the races with an advancement rule and the lanes with a
// seed, an exhibition boat, or rowers' names.
func (r *RegattaData) Captured() Captured {
	var c Captured
	for _, race := range r.Races {
		if race.Progression != common.EmptyString {
			c.Progressions++
		}
		for _, e := range race.Lanes {
			if e.Seed != nil {
				c.Seeds++
			}
			if e.Status == StatusExhibition {
				c.Exhibitions++
			}
			if e.Athletes != common.EmptyString {
				c.Athletes++
			}
		}
	}
	return c
}

// reSpaces collapses the gaps left after removing words from the info text.
var reSpaces = regexp.MustCompile(`\s+`)

// Qualifier is the short text that tells lane's boat apart from the others in
// the race, for the Referee Approval and View Results Info column: the
// printed info (AdditionalInfo) without the parts that are noise or shown
// elsewhere, then the rowers' names (Athletes), joined with " · ".
//
// Removed from the info: a scratch (the row shows SCR), a leading seed
// number, the exhibition word (the Place column shows EXH), and an event
// that is the race's own (an M-Jr-4x boat in an M-Jr-4x race). What remains
// is kept as printed - a different event ("W-3-4+"), a source heat
// ("Heat 2"), an A/B or other note. Empty when nothing is left, as for most
// boats. Display only: nothing is stored.
func (r RaceData) Qualifier(lane int) string {
	return EntryQualifier(r.BoatClass, r.Lanes[lane])
}

// EntryQualifier is Qualifier for one entry in a race of class raceClass,
// for a caller holding an entry rather than the race (the Streamer's
// windows, the web results).
func EntryQualifier(raceClass string, e RaceEntry) string {
	info := e.AdditionalInfo
	if detectStatus(info) == StatusScratched {
		info = common.EmptyString
	}
	info = reSeed.ReplaceAllString(info, common.EmptyString)
	info = reExhibition.ReplaceAllString(info, common.EmptyString)
	info = reEntryEvent.ReplaceAllStringFunc(info, func(ev string) string {
		if sameClass(ev, raceClass) {
			return common.EmptyString
		}
		return ev
	})
	info = strings.Trim(reSpaces.ReplaceAllString(info, " "), " ,;-/")

	var parts []string
	if info != common.EmptyString {
		parts = append(parts, info)
	}
	if a := strings.TrimSpace(e.Athletes); a != common.EmptyString && !strings.Contains(info, a) {
		parts = append(parts, a)
	}
	return strings.Join(parts, QualifierSeparator)
}

// QualifierSeparator joins the parts of a Qualifier.
const QualifierSeparator = " · "

// EntryInfo is the Info a regatta audience sees for an entry - the
// Streamer's on-air windows and the published web results: its seed, then
// its Qualifier, joined with QualifierSeparator ("Seed 3 · B boat ·
// Smith"). The seed leads, as a final's seeding matters to viewers; the
// Qualifier already leaves out what is shown elsewhere or is the race's own
// (a scratch, the exhibition word, the race's own class). Display only.
func EntryInfo(raceClass string, e RaceEntry) string {
	q := EntryQualifier(raceClass, e)
	if e.Seed == nil {
		return q
	}
	seed := fmt.Sprintf(common.InfoSeedFormat, *e.Seed)
	if q == common.EmptyString {
		return seed
	}
	return seed + QualifierSeparator + q
}
