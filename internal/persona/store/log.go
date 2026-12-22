package store

import (
	"errors"
	"io/fs"
	"maps"
	"time"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/journal"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

// MaxClearedPerRace caps the per-race cleared-start history. A race restarting
// more than a handful of times is not worth unbounded file growth
// (persona-plan.md section 4).
const MaxClearedPerRace = 10

// ErrWrongPersona is returned when a Save is asked to write a file the session's
// persona does not own.
var ErrWrongPersona = errors.New("store: persona may not write this file")

// Envelope is the header on every persona-owned timing file. Its fields let a
// reader reject a file written for a different regatta and estimate the
// writer's clock offset.
type Envelope struct {
	Version    int
	Role       persona.Role
	Team       persona.Team
	RegattaKey string    // RegattaKey of the schedule this file belongs to
	Machine    string    // hostname, for skew and conflict messages
	WrittenAt  time.Time // writer's wall clock at the last write, UTC
	Sequence   int       // monotonic per writer; guards against stale reads

	// Clock is the writer's measured offset at write time, kept for the skew
	// banner. Correctness uses the per-record ClockRef instead.
	Clock timesync.ClockRef
}

// StartLog is the whole of one team's start times. Its payload is the entire
// Races map for the regatta, never a partial one (persona-plan.md section 5b).
type StartLog struct {
	Envelope
	Races map[int]StartRecord // keyed by race number
}

// StartRecord is one race's start time plus the non-destructive history of
// values the start timer has cleared.
type StartRecord struct {
	RaceNumber int
	StartedAt  *time.Time // nil when never recorded or currently cleared
	Display    string     // "HH:MM:SS.m" as shown in the ST race tree
	Clock      timesync.ClockRef

	Cleared []ClearedStart // oldest first; capped at MaxClearedPerRace
}

// ClearedStart is a start time the ST discarded, retained so a mistaken clear
// can be restored with the clock offset that was in force when it was captured.
type ClearedStart struct {
	StartedAt time.Time
	Display   string
	Clock     timesync.ClockRef
	ClearedAt time.Time
}

// FinishLog is the whole of one team's race results.
//
// Publish is the primary finish timer's choice of where this regatta's
// approved results are published, and the folder confirmed for each
// destination that needs one (publish-destinations.md). It lives here, not
// only in machine preferences, because it is regatta-scoped: finish.json is
// set aside when a new regatta starts (RegattaKey mismatch), so a new regatta
// always begins with the default destination and no folder, instead of
// silently publishing into the folders the previous regatta used.
//
// ResultsDir is the legacy (pre-Publish) record of the results-workbook
// folder. It is still read - as the spreadsheet destination's folder when
// Publish is nil - and is cleared the first time Publish is saved.
type FinishLog struct {
	Envelope
	ResultsDir string           `json:",omitempty"`
	Publish    *PublishSettings `json:",omitempty"`
	Races      map[int]RaceResult
}

// Results destination kinds a PublishSettings can name. The registry of what
// each one is lives in internal/publish/destinations; these are the stored IDs.
const (
	DestinationSpreadsheet    = "spreadsheet"
	DestinationWebJSON        = "webjson"
	DestinationRegattaCentral = "regattacentral"
)

// PublishSettings is the primary finish timer's per-regatta publish setup:
// the enabled destination kinds, in display order, and the folder confirmed
// for each kind that publishes to one.
type PublishSettings struct {
	Destinations []string          `json:",omitempty"`
	Dirs         map[string]string `json:",omitempty"`
	// SchoolList is the path of the PFT's optional school list
	// (internal/schools): the web results name schools as it does. Empty for
	// none - school names publish as the Heat Sheet prints them.
	SchoolList string `json:",omitempty"`
}

// PublishDestinations is the enabled destination kinds, defaulting to the
// results workbook alone - the behaviour before destinations were configurable.
func (f *FinishLog) PublishDestinations() []string {
	if f == nil || f.Publish == nil || len(f.Publish.Destinations) == 0 {
		return []string{DestinationSpreadsheet}
	}
	return append([]string(nil), f.Publish.Destinations...)
}

// PublishDir is the folder confirmed for kind, or "" when none is. The
// spreadsheet falls back to the legacy ResultsDir while Publish is unset.
func (f *FinishLog) PublishDir(kind string) string {
	if f == nil {
		return ""
	}
	if f.Publish == nil {
		if kind == DestinationSpreadsheet {
			return f.ResultsDir
		}
		return ""
	}
	return f.Publish.Dirs[kind]
}

// SetPublishDir records dir as kind's folder, migrating a legacy ResultsDir
// into Publish first so nothing recorded before is lost.
func (f *FinishLog) SetPublishDir(kind, dir string) {
	f.migratePublish()
	if f.Publish.Dirs == nil {
		f.Publish.Dirs = map[string]string{}
	}
	f.Publish.Dirs[kind] = dir
}

// SetPublishDestinations records the enabled destination kinds, migrating a
// legacy ResultsDir into Publish first.
// SchoolList is the configured school list's path, or "" for none.
func (f *FinishLog) SchoolList() string {
	if f == nil || f.Publish == nil {
		return ""
	}
	return f.Publish.SchoolList
}

// SetSchoolList records the school list's path ("" for none).
func (f *FinishLog) SetSchoolList(path string) {
	f.migratePublish()
	f.Publish.SchoolList = path
}

func (f *FinishLog) SetPublishDestinations(kinds []string) {
	f.migratePublish()
	f.Publish.Destinations = append([]string(nil), kinds...)
}

func (f *FinishLog) migratePublish() {
	if f.Publish != nil {
		return
	}
	f.Publish = &PublishSettings{Destinations: []string{DestinationSpreadsheet}}
	if f.ResultsDir != "" {
		f.Publish.Dirs = map[string]string{DestinationSpreadsheet: f.ResultsDir}
	}
	f.ResultsDir = ""
}

// Clone is a deep copy, so a caller can roll back a failed save.
func (p *PublishSettings) Clone() *PublishSettings {
	if p == nil {
		return nil
	}
	out := &PublishSettings{Destinations: append([]string(nil), p.Destinations...), SchoolList: p.SchoolList}
	if p.Dirs != nil {
		out.Dirs = maps.Clone(p.Dirs)
	}
	return out
}

// RaceResult carries everything needed to rehydrate the clock window exactly as
// the finish timer left it.
type RaceResult struct {
	RaceNumber int

	// StartedAt is a copy of the ST record actually used, with the ST's offset,
	// so the winning time can be recomputed or audited later.
	StartedAt      *time.Time
	StartedAtClock timesync.ClockRef

	// FirstFinishAt is the FT's Start click - the first boat crossing the line
	// in this app, not the beginning of the race.
	FirstFinishAt    *time.Time
	FirstFinishClock timesync.ClockRef

	// StoppedAt is when the primary FT clicked Stop, done collecting times and
	// awaiting Referee Approval - the "Pending Approval" signal other personas
	// can observe. Never set for the secondary team (no approval gate to await).
	StoppedAt *time.Time

	// ClearedAt is when the primary FT pressed Clear on a timing run that
	// had a first finish: the FT is starting the race over. Clear writes
	// only this stamp - the run itself stays on disk, so a mistaken Clear
	// loses nothing - and the next First Finish press drops it. Readers that
	// show a live winning time (the Streamer) blank it while a run is
	// cleared (TimingCleared). Never set for the secondary team.
	ClearedAt *time.Time `json:",omitempty"`

	WinningTime string // referee time; auto-filled but user-editable
	Rows        []LapRow

	// LaneMapHash fingerprints the schedule lane assignments for this race that
	// were in force when these results were last written
	// (ScheduleRace.LaneMapHash). Empty on results written before this field
	// existed. Phase 8 compares it to the live schedule to flag results approved
	// against an older lane map (persona-plan.md 3c).
	LaneMapHash string

	Approved   bool
	ApprovedAt *time.Time
	UpdatedAt  time.Time

	// Note is the primary finish timer's remark about the race, published
	// with it ("Restarted after equipment failure in lane 3"). Empty when
	// none (docs/features/heat-sheet-metadata.md).
	Note string `json:",omitempty"`

	// Cancelled is set when the primary finish timer cancels the race
	// (weather, course conditions). It is published in place of results;
	// any timing already recorded is kept, unpublished, for an un-cancel.
	Cancelled *Cancellation `json:",omitempty"`
}

// LapRow is one finish-order row. It is a one-to-one mirror of the in-memory
// lapRow in internal/clock so save and restore are field copies.
type LapRow struct {
	Lane  int    // OOF lane assignment; 0 = unassigned
	Place string // "1".."6" or DQ / DNF / DNS / EXH
	Split string
	Time  string
	// DeadHeat - this boat tied with the placed boat above it in the order of
	// finish and shares its place (2, 2, 4). Place already holds the shared
	// number; the flag keeps the tie through a later re-placing (a DQ, an
	// order-of-finish change) and a reopened clock.
	DeadHeat bool `json:",omitempty"`
}

// TrimCleared drops the oldest cleared-start entries beyond MaxClearedPerRace.
func (r *StartRecord) TrimCleared() {
	if len(r.Cleared) > MaxClearedPerRace {
		r.Cleared = r.Cleared[len(r.Cleared)-MaxClearedPerRace:]
	}
}

// LoadStart reads this session's team's start.json - the ST's own file, or the
// peer file a FT reads for start times. Missing file: errors.Is(err,
// fs.ErrNotExist). Unparseable: errors.Is(err, ErrCorrupt).
func LoadStart(s persona.Session) (*StartLog, error) {
	return loadLog[StartLog](s.StartPath(), "start")
}

// LoadFinish reads this session's team's finish.json.
func LoadFinish(s persona.Session) (*FinishLog, error) {
	return loadLog[FinishLog](s.FinishPath(), "finish")
}

// SaveStart durably stages the whole StartLog to a local write-ahead journal,
// then flushes it to the ST's start.json in the background - an SMB outage or
// a cloud-sync stall never blocks the caller (persona-plan.md section 13,
// shared-storage-options.md sections 5 and 8). The caller updates only
// log.Races[n] in memory and passes the full map; this stamps the envelope
// and bumps the sequence. The returned error reflects only the local staging
// write; a failure to reach the shared path becomes a journal.Manager Status
// transition instead - see journal.For.
func SaveStart(s persona.Session, log *StartLog) error {
	if s.Role != persona.RoleStart {
		return ErrWrongPersona
	}
	stampEnvelope(&log.Envelope, s)
	return saveLog(s, "start", log, log.Envelope.RegattaKey, len(log.Races))
}

// SaveFinish durably stages the whole FinishLog to a local write-ahead
// journal, then flushes it to the FT's finish.json in the background - see
// SaveStart's comment for what the returned error does and does not cover.
func SaveFinish(s persona.Session, log *FinishLog) error {
	if s.Role != persona.RoleFinish {
		return ErrWrongPersona
	}
	stampEnvelope(&log.Envelope, s)
	return saveLog(s, "finish", log, log.Envelope.RegattaKey, len(log.Races))
}

func loadLog[T any](path, kind string) (*T, error) {
	var log T
	if err := loadJSON(path, &log); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Error(kind+" log load failed", "component", "store", "file", path, "err", err)
		}
		return nil, err
	}
	applog.Info(kind+" log hydrated", "component", "store", "file", path)
	return &log, nil
}

func saveLog(s persona.Session, kind string, log any, regattaKey string, races int) error {
	path := s.WritePath()
	j, err := journal.For(s, regattaKey)
	if err != nil {
		applog.Error(kind+" journal unavailable", "component", "store", "file", path, "err", err)
		return err
	}
	if err := j.Write(log); err != nil {
		applog.Error(kind+" log write failed", "component", "store", "file", path, "err", err)
		return err
	}
	applog.Info(kind+" log written", "component", "store", "file", path, "races", races)
	return nil
}

func stampEnvelope(e *Envelope, s persona.Session) {
	e.Version = SchemaVersion
	e.Role = s.Role
	e.Team = s.Team
	e.Sequence++
	e.WrittenAt = time.Now().UTC()
}

// TimingCleared reports whether the primary FT cleared this race's timing
// run after its first finish - it is being timed again, so a winning time
// derived from that first finish no longer stands.
func (r RaceResult) TimingCleared() bool {
	return r.ClearedAt != nil && (r.FirstFinishAt == nil || r.ClearedAt.After(*r.FirstFinishAt))
}
