package clock

import (
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
)

// placeSelection - presents options for place with current value selected.
// Dead Heat is offered only when the row has a placed boat above it to tie
// with (deadHeatAbove).
func (c *Clock) placeSelection(row, lane int) *widget.Select {
	options := []string{common.RaceDidNotStart, common.RaceDidNotFinish, common.RaceDisqualification, nextPlace}
	if _, ok := c.deadHeatAbove(row); ok || c.laps[row].deadHeat {
		options = append(options, common.RaceDeadHeat)
	}
	selection := widget.NewSelect(
		options,
		c.placeSelectionFunc(row, lane),
	)

	currentPlace := c.results.place(lane)
	if c.laps[row].deadHeat {
		currentPlace = common.RaceDeadHeat
	}

	// Set the current value if it exists in options
	for _, option := range options {
		if option == currentPlace {
			selection.SetSelected(option)
			break
		}
	}
	return selection
}

// placeSelectionCell sizes the Place dialog's selector to its longest
// option, so the chosen value (Dead Heat's label is the longest) reads in
// full instead of truncating.
func placeSelectionCell(sel *widget.Select) fyne.CanvasObject {
	w := sel.MinSize().Width
	for _, o := range sel.Options {
		// text width + the select's padding and drop-down icon
		if ow := fyne.MeasureText(o, theme.TextSize(), fyne.TextStyle{}).Width + 8*theme.Padding() + 2*theme.IconInlineSize(); ow > w {
			w = ow
		}
	}
	return container.NewGridWrap(fyne.NewSize(w, sel.MinSize().Height), sel)
}

// placeSelectionFunc - function used for place selection, which updates laps
// and resultsTable based on what is selected, then re-places every lane
// (renumberPlaces).
func (c *Clock) placeSelectionFunc(row, lane int) func(newPlace string) {
	laneNumAsStr := strconv.Itoa(lane)
	return func(newPlace string) {
		switch newPlace {
		case nextPlace, common.RaceDeadHeat:
			above, ok := c.deadHeatAbove(row)
			deadHeat := newPlace == common.RaceDeadHeat && ok
			if newPlace == common.RaceDeadHeat && !ok {
				return // nothing above to tie with
			}
			c.laps[row].deadHeat = deadHeat

			// A tied boat crossed with the one above: same split, so the same
			// time (refreshContent below). The split stays editable.
			if deadHeat {
				c.laps.setSplit(row, c.laps.split(above))
			}

			c.results.updatePlace(lane, nextPlace)

			// Restore Split and Time values from the lap table
			if lRow := c.laps.getLapRowByLaneNum(laneNumAsStr); lRow != (lapRow{}) {
				c.results.updateSplit(lane, lRow.split.Text)
				c.results.updateTime(lane, lRow.calculatedTime.Text)
			}

		default: // DQ / DNF / DNS
			c.laps[row].deadHeat = false

			// Update the place value in the results table
			c.results.updatePlace(lane, newPlace)
			c.laps.setPlace(row, newPlace)

			// A DQ'd boat keeps its captured Split and Time on show (coaches
			// want how it finished); DNF / DNS clear them (keepsTime).
			split, tm := common.EmptyString, common.EmptyString
			if keepsTime(newPlace) {
				if lRow := c.laps.getLapRowByLaneNum(laneNumAsStr); lRow != (lapRow{}) {
					split, tm = lRow.split.Text, lRow.calculatedTime.Text
				}
			}
			c.results.updateSplit(lane, split)
			c.results.updateTime(lane, tm)
		}

		c.renumberPlaces()
		c.refreshContent() // recompute times, e.g. a dead heat's copied split
		c.window.Content().Refresh()
	}
}
