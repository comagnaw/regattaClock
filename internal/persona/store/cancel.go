package store

import (
	"time"

	"github.com/comagnaw/regattaClock/internal/common"
)

// The cancellation reasons, stored by ID in finish.json and the published
// results ("weather", "water", "other"), so their labels can change without
// migrating data.
const (
	CancelWeather = "weather"
	CancelWater   = "water"
	CancelOther   = "other"
)

// CancelReasons is every reason, in the order the PFT is offered them.
var CancelReasons = []string{CancelWeather, CancelWater, CancelOther}

// Cancellation records why a race did not happen. Note is required for
// CancelOther and optional otherwise; At is when it was cancelled.
type Cancellation struct {
	Reason string
	Note   string `json:",omitempty"`
	At     time.Time
}

// ReasonLabel is reason's display name ("Weather"); an unknown ID - written
// by a newer build - shows as stored.
func ReasonLabel(reason string) string {
	switch reason {
	case CancelWeather:
		return common.CancelWeatherLabel
	case CancelWater:
		return common.CancelWaterLabel
	case CancelOther:
		return common.CancelOtherLabel
	default:
		return reason
	}
}

// Why is the cancellation's reason as shown: "Weather", "Weather (lightning)",
// or an Other cancellation's note. It matches the results pages' wording.
func (c Cancellation) Why() string {
	if c.Reason == CancelOther && c.Note != "" {
		return c.Note
	}
	if c.Note != "" {
		return ReasonLabel(c.Reason) + " (" + c.Note + ")"
	}
	return ReasonLabel(c.Reason)
}

// Text is the cancellation as one line: "Cancelled: Weather".
func (c Cancellation) Text() string {
	return common.CancelledPrefix + c.Why()
}
