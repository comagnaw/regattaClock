package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestTimingCleared - a run is cleared while its ClearedAt stamp is newer
// than its first finish (or there is none); a first finish after the stamp
// stands again.
func TestTimingCleared(t *testing.T) {
	at := func(s int) *time.Time { v := time.Date(2026, 5, 9, 10, 0, s, 0, time.UTC); return &v }
	cases := []struct {
		name string
		res  RaceResult
		want bool
	}{
		{"never cleared", RaceResult{FirstFinishAt: at(1)}, false},
		{"cleared after the first finish", RaceResult{FirstFinishAt: at(1), ClearedAt: at(5)}, true},
		{"cleared, no first finish", RaceResult{ClearedAt: at(5)}, true},
		{"first finish after the clear", RaceResult{FirstFinishAt: at(9), ClearedAt: at(5)}, false},
		{"empty", RaceResult{}, false},
	}
	for _, c := range cases {
		if got := c.res.TimingCleared(); got != c.want {
			t.Errorf("%s: TimingCleared = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestClearedAtOptionalInJSON - ClearedAt is left out of finish.json when
// unset, and a file written before it existed reads as never cleared.
func TestClearedAtOptionalInJSON(t *testing.T) {
	b, err := json.Marshal(RaceResult{RaceNumber: 1})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "ClearedAt") {
		t.Errorf("unset ClearedAt written: %s", b)
	}
	var old RaceResult
	if err := json.Unmarshal([]byte(`{"RaceNumber":1,"FirstFinishAt":"2026-05-09T10:00:01Z"}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.ClearedAt != nil || old.TimingCleared() {
		t.Errorf("an older finish.json reads as cleared: %+v", old)
	}
}
