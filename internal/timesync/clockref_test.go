package timesync

import "testing"

func TestClockRefMeasured(t *testing.T) {
	cases := map[string]bool{
		NTPSourcePrefix + "pool.ntp.org": true,
		SourcePending:                    false,
		SourceNone:                       false,
		"":                               false,
	}
	for src, want := range cases {
		if got := (ClockRef{Source: src}).Measured(); got != want {
			t.Errorf("Measured(%q) = %v, want %v", src, got, want)
		}
	}
}
