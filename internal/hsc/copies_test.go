package hsc

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSaveCopy(t *testing.T) {
	dir := t.TempDir()
	f := builtFile(t)
	f.Settings.Seeds = map[int]int{101: 1}
	orig := filepath.Join(dir, FileName(f.Regatta.Name))
	if err := f.SaveFile(orig); err != nil {
		t.Fatal(err)
	}
	at := fileTime.Add(time.Hour)
	path, err := f.SaveCopy(dir, " Before merging 1x ", at, false)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != CopyFileName(f.Regatta.Name, "Before merging 1x") {
		t.Errorf("copy file = %q", filepath.Base(path))
	}
	c, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Copy != "Before merging 1x" || !c.Copied.Equal(at) || c.RegattaID != f.RegattaID {
		t.Errorf("copy = %q %v %q", c.Copy, c.Copied, c.RegattaID)
	}
	if !reflect.DeepEqual(c.Placed.Races, f.Placed.Races) || c.Settings.Seeds[101] != 1 {
		t.Error("the copy doesn't hold the draft")
	}
	if f.Copy != "" {
		t.Error("SaveCopy marked the draft itself as a copy")
	}
	// Separate: an edit to the draft leaves the copy alone.
	if err := f.MoveBoat(Spot{1, 3}, Spot{1, 1}); err != nil {
		t.Fatal(err)
	}
	if c2, _ := LoadFile(path); c2.Placed.Races[0].Lanes[3].EntryID != 101 {
		t.Error("the copy followed an edit to the draft")
	}
	// The same name: refused, unless replacing.
	if _, err := f.SaveCopy(dir, "Before merging 1x", at, false); !errors.Is(err, ErrCopyExists) {
		t.Errorf("same name: %v", err)
	}
	if _, err := f.SaveCopy(dir, "Before merging 1x", at, true); err != nil {
		t.Errorf("replace: %v", err)
	}
	if _, err := f.SaveCopy(dir, "  ", at, false); err == nil {
		t.Error("a copy with no name")
	}
}

// A copy's exports carry its name, so they never replace the draft's.
func TestCopyExportName(t *testing.T) {
	f := builtFile(t)
	f.Exports = []Export{{Version: 2}}
	draft := f.NextExportName()
	f.Copy = "Before: merge"
	got := f.NextExportName()
	if got == draft || got != draft[:len(draft)-len(".xlsx")]+" - Before- merge.xlsx" {
		t.Errorf("copy export = %q (draft's %q)", got, draft)
	}
}

func TestRegattaDrafts(t *testing.T) {
	dir := t.TempDir()
	f := builtFile(t)
	if err := f.SaveFile(filepath.Join(dir, FileName(f.Regatta.Name))); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SaveCopy(dir, "Older", fileTime, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SaveCopy(dir, "Newer", fileTime.Add(time.Hour), false); err != nil {
		t.Fatal(err)
	}
	other := NewFile("555", fileRegatta(), fileTime)
	other.Regatta.Name = "Another Regatta"
	if err := other.SaveFile(filepath.Join(dir, FileName("Another Regatta"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "junk"+FileExt), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := RegattaDrafts(dir, f.RegattaID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range list {
		names = append(names, d.Copy)
	}
	if !reflect.DeepEqual(names, []string{"", "Newer", "Older"}) {
		t.Errorf("drafts = %q", names)
	}
	if list[0].Races != len(f.Placed.Races) {
		t.Errorf("races = %d", list[0].Races)
	}
}

// Restore brings back everything a version holds but the export history,
// which stays the draft's so numbering carries on.
func TestRestore(t *testing.T) {
	draft := &File{RegattaID: "1", Exports: []Export{{Version: 1}, {Version: 2}}}
	draft.Settings.FirstStart = "09:00"
	v := &File{RegattaID: "1", Copy: "Version 2", Copied: time.Now(), Exports: []Export{{Version: 1}},
		Placed: &Placement{Races: []Race{{Number: 1}}}}
	v.Settings.FirstStart = "08:00"
	r := draft.Restore(v)
	if r.Copy != "" || !r.Copied.IsZero() || r.Restored != "Version 2" {
		t.Errorf("restored names = %q %v %q", r.Copy, r.Copied, r.Restored)
	}
	if r.Settings.FirstStart != "08:00" || r.Placed == nil || len(r.Exports) != 2 {
		t.Errorf("restored = %+v", r)
	}
	if v.Copy != "Version 2" {
		t.Error("the version itself changed")
	}
}

// SameWork: a version holds the draft's work when the download and settings
// match, and - for a placement edited by hand - the races too.
func TestSameWork(t *testing.T) {
	at := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	races := []Race{{Number: 1, Class: "M-1x"}}
	draft := &File{Downloaded: at, Placed: &Placement{Races: races, Edited: true}}
	draft.Settings.Seeds = map[int]int{11: 1}
	ver := &File{Downloaded: at, Copy: "Two", Placed: &Placement{Races: races}}
	ver.Settings.Seeds = map[int]int{11: 1}
	ver.Settings.Center = DefaultCenter // the default, set
	if !draft.SameWork(ver) {
		t.Error("an identical version isn't the same work")
	}
	moved := &File{Downloaded: at, Settings: ver.Settings, Placed: &Placement{Races: []Race{{Number: 1, Class: "W-1x"}}}}
	if draft.SameWork(moved) {
		t.Error("different races are the same work for a hand-edited draft")
	}
	draft.Placed.Auto, draft.Placed.Edited = true, false
	if !draft.SameWork(moved) {
		t.Error("a placement that follows the settings was compared")
	}
	ranked := &File{Downloaded: at, Placed: moved.Placed}
	ranked.Settings.Seeds = map[int]int{11: 2}
	if draft.SameWork(ranked) {
		t.Error("different rankings are the same work")
	}
	if draft.SameWork(&File{Downloaded: at.Add(time.Hour), Settings: ver.Settings}) {
		t.Error("a different download is the same work")
	}
}
