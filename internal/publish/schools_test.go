package publish

import (
	"testing"

	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/schools"
)

func TestWithSchools(t *testing.T) {
	list, err := schools.Parse([]byte(`{
	  "schools": {"Snoopy High": ["Snoopy"], "Linus Academy": []},
	  "renamed": {"Snoopy High": [{"name": "Beagle High", "until": "2021-07-01"}]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	in := []PublishableRace{{
		RaceNumber: 1,
		Lanes: map[int]store.ScheduleEntry{
			1: {SchoolName: "Snoopy A"}, 2: {SchoolName: "linus academy"}, 3: {SchoolName: "Woodstock"},
		},
		Rows: []Row{{Place: "1", Lane: "1", School: "Snoopy A"}, {Place: "2", Lane: "3", School: "Woodstock"}},
	}}

	out, unknown := WithSchools(in, list, "Saturday, May 1, 2019")
	got := out[0]
	if got.Lanes[1].SchoolName != "Snoopy High A" || got.Lanes[2].SchoolName != "Linus Academy" || got.Lanes[3].SchoolName != "Woodstock" {
		t.Errorf("lanes = %+v", got.Lanes)
	}
	if got.FormerNames[1] != "Beagle High" || got.FormerNames[2] != "" {
		t.Errorf("former names = %+v, want Beagle High for the renamed school only", got.FormerNames)
	}
	if got.Rows[0].School != "Snoopy High A" || got.Rows[0].FormerName != "Beagle High" || got.Rows[1].School != "Woodstock" {
		t.Errorf("rows = %+v", got.Rows)
	}
	if len(unknown) != 1 || unknown[0] != "Woodstock" {
		t.Errorf("unknown = %q, want [Woodstock]", unknown)
	}
	// The races passed in are left as printed.
	if in[0].Lanes[1].SchoolName != "Snoopy A" || in[0].Rows[0].School != "Snoopy A" {
		t.Error("WithSchools changed the races passed in")
	}
	// After the rename took effect, no former name.
	if out, _ := WithSchools(in, list, "2026-05-01"); out[0].FormerNames[1] != "" {
		t.Errorf("former name after the rename = %q", out[0].FormerNames[1])
	}
}
