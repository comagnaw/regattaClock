package regatta

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The Draft tab's edits (step 3b). In By race, clicking a race card chooses
// the race and clicking a crew's cell chooses that lane; the edit bar above
// the running list acts on the choice. Every edit goes through applyEdit,
// which saves the draft and redraws it with the edited race still chosen.

// editBar is the row of edits above the running list.
type editBar struct {
	root *fyne.Container
	what *widget.Label // what is chosen
	note *widget.Label // in By event: where editing happens
	// renumbered says which rounds the last edit renumbered, until the next
	// edit.
	renumbered *widget.Label
	// raceLine is the chosen race in full: number, time, class, round and
	// advance rule with the races it sends boats to.
	raceLine *widget.Label
	race     []*widget.Button
	lane     []*widget.Button
	place    *widget.Button
	// placeholder writes a later round's placeholder in an empty lane.
	placeholder *widget.Button
	// exh and scr mark the chosen crew, as on the Entries tab: what a coach
	// says while the draft is on show. syncing is set while they are
	// ticked to match the crew, so that doesn't count as a change.
	exh, scr *widget.Check
	syncing  bool
	up       *widget.Button
	down     *widget.Button
	remove   *widget.Button
}

func (v *hscView) newEditBar() *editBar {
	e := &editBar{what: text.Truncating(common.HSCEditNothing), note: text.Note(common.HSCEditByEventNote)}
	e.renumbered = text.NoteWrapping("")
	e.renumbered.Importance = widget.WarningImportance
	e.renumbered.Hide()
	// Up and down are arrow buttons, so the race row fits the window with
	// Move To... beside them; the ? help names them.
	e.up = widget.NewButtonWithIcon("", theme.MoveUpIcon(), func() { v.withRace(v.moveRace(-1)) })
	e.down = widget.NewButtonWithIcon("", theme.MoveDownIcon(), func() { v.withRace(v.moveRace(+1)) })
	e.remove = widget.NewButton(common.HSCRemoveRace, func() { v.withRace(v.removeRace) })
	e.race = []*widget.Button{
		e.up, e.down,
		widget.NewButton(common.HSCMoveTo, func() { v.withRace(v.moveTo) }),
		widget.NewButton(common.HSCAddRace, func() { v.withRace(v.addRace) }),
		widget.NewButton(common.HSCRelabel, func() { v.withRace(v.relabel) }),
		widget.NewButton(common.HSCMergeInto, func() { v.withRace(v.mergeInto) }),
		e.remove,
		widget.NewButton(common.HSCRedeal, func() { v.withRace(v.redeal) }),
		widget.NewButton(common.HSCFillFromHeats, func() { v.withRace(v.fillFromHeats) }),
	}
	e.place = widget.NewButton(common.HSCPlace, func() { v.withRace(v.placeBoat) })
	e.placeholder = widget.NewButton(common.HSCSetPlaceholder, func() { v.withRace(v.setPlaceholder) })
	e.exh = widget.NewCheck(common.HSCExhibitionToggle, func(on bool) { v.markChosen(&v.settings.Exhibition, on) })
	e.scr = widget.NewCheck(common.HSCScratchedToggle, func(on bool) { v.markChosen(&v.settings.Scratched, on) })
	e.lane = []*widget.Button{
		widget.NewButton(common.HSCMoveBoat, func() { v.withRace(v.moveBoat) }),
		widget.NewButton(common.HSCUnplace, func() { v.withRace(v.unplaceBoat) }),
	}
	raceRow := container.NewHBox()
	for _, b := range e.race {
		raceRow.Add(b)
	}
	laneButtons := container.NewHBox()
	for _, b := range e.lane {
		laneButtons.Add(b)
	}
	laneButtons.Add(e.place)
	laneButtons.Add(e.placeholder)
	laneButtons.Add(e.exh)
	laneButtons.Add(e.scr)
	// What is chosen takes the width the crew buttons leave, clipping if
	// it must, so it never runs under them.
	laneRow := container.NewBorder(nil, nil, nil, laneButtons, e.what)
	// The chosen race in full - its advance rule is cut short on the card.
	e.raceLine = text.Truncating("")
	e.root = container.NewVBox(raceRow, laneRow, e.raceLine, e.renumbered, e.note)
	return e
}

// refreshEditBar shows the bar in By race only, says what is chosen, and
// enables the edits that apply to it.
func (v *hscView) refreshEditBar() {
	e := v.edit
	if e == nil {
		return
	}
	if !v.draftByRace || v.file == nil {
		for _, o := range e.root.Objects[:2] {
			o.Hide()
		}
		e.renumbered.Hide()
		e.raceLine.Hide()
		e.note.Show()
		if v.file == nil {
			e.note.Hide()
		}
		return
	}
	e.note.Hide()
	if e.renumbered.Text != "" {
		e.renumbered.Show()
	}
	for _, o := range e.root.Objects[:2] {
		o.Show()
	}
	race, lane := v.chosen()
	e.raceLine.Hide()
	if race != nil {
		e.raceLine.SetText(raceLineText(*race, v.draftRefs))
		e.raceLine.Show()
	}
	switch {
	case race == nil && v.filter.on():
		e.what.SetText(common.HSCFilterMoveNote)
	case race == nil:
		e.what.SetText(common.HSCEditNothing)
	case lane == 0:
		e.what.SetText(fmt.Sprintf(common.HSCEditRaceFormat, race.Number))
	case race.Lanes[lane].School == "":
		e.what.SetText(fmt.Sprintf(common.HSCEditEmptyLaneFormat, race.Number, lane))
	default:
		e.what.SetText(fmt.Sprintf(common.HSCEditLaneFormat, race.Number, lane, race.Lanes[lane].School))
	}
	enable := func(b *widget.Button, on bool) {
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	for _, b := range e.race {
		enable(b, race != nil)
	}
	if race != nil {
		enable(e.up, race.Number > 1)
		enable(e.down, v.draft != nil && race.Number < len(v.draft.Races))
		enable(e.remove, race.Boats() == 0)
	}
	hasBoat := race != nil && lane != 0 && race.Lanes[lane].School != ""
	for _, b := range e.lane {
		enable(b, hasBoat)
	}
	enable(e.place, race != nil && lane != 0 && race.Lanes[lane].School == "" &&
		v.draft != nil && len(v.draft.Unplaced) > 0)
	enable(e.placeholder, race != nil && lane != 0 && race.Number > 1 &&
		(race.Lanes[lane].School == "" || race.Lanes[lane].Placeholder))
	crew := 0
	if race != nil && lane != 0 {
		crew = race.Lanes[lane].EntryID
	}
	e.syncing = true
	e.exh.SetChecked(crew != 0 && v.settings.Exhibition[crew])
	e.scr.SetChecked(crew != 0 && v.settings.Scratched[crew])
	e.syncing = false
	for _, c := range []*widget.Check{e.exh, e.scr} {
		if crew != 0 {
			c.Enable()
		} else {
			c.Disable()
		}
	}
}

// chosen is the race and lane chosen in the running list, as drawn.
func (v *hscView) chosen() (*hsc.Race, int) {
	if v.draft == nil || v.draftRaceNum < 1 || v.draftRaceNum > len(v.draft.Races) {
		return nil, 0
	}
	return &v.draft.Races[v.draftRaceNum-1], v.draftLane
}

// selectLane chooses a crew's lane, tapped in the running list.
func (v *hscView) selectLane(race, lane int) {
	v.draftRaceNum, v.draftLane = race, lane
	for i, row := range v.draftRows {
		if row.race != nil && row.race.Number == race {
			v.draftRunning.Select(i)
			v.followEvent(row.race.Class)
		}
	}
	v.draftRunning.Refresh()
	v.refreshEditBar()
}

// followEvent highlights class in the events list, and marks its races,
// without moving the running list: the race chosen stays in view.
func (v *hscView) followEvent(class string) {
	if class == v.draftEvent {
		return
	}
	v.draftEvent = class
	for i, ev := range v.draftEvents {
		if ev.class == class {
			v.draftFollowing = true
			v.draftSplit.list.Select(i)
			v.draftFollowing = false
		}
	}
	v.draftRunning.Refresh()
}

// withRace runs an edit on the chosen race, building the draft first (after
// asking) when it isn't built: edits work on a built draft.
func (v *hscView) withRace(edit func(n int)) {
	if v.file == nil || v.draftRaceNum == 0 {
		return
	}
	if v.file.Placed != nil {
		edit(v.draftRaceNum)
		return
	}
	dialog.ShowConfirm(common.HSCBuildFirstTitle, common.HSCBuildFirstMessage, func(yes bool) {
		if !yes {
			return
		}
		v.buildDraft()
		if v.file.Placed != nil {
			edit(v.draftRaceNum)
		}
	}, v.r.window)
}

// applyEdit makes an edit on the draft file, then saves and redraws it with
// race and lane chosen. Breaks and center changes may have shifted with the
// races: the window takes them back from the file before saving, so the
// save doesn't put the old ones back.
func (v *hscView) applyEdit(do func(f *hsc.File) error, race, lane int) {
	if err := do(v.file); err != nil {
		dialog.ShowError(err, v.r.window)
		return
	}
	v.showRenumbered(v.file.Renumbered())
	v.settings.Breaks, v.settings.Centers = v.file.Settings.Breaks, v.file.Settings.Centers
	v.breaks.set(v.settings.Breaks)
	v.centers.set(v.settings.Centers)
	v.draftRaceNum, v.draftLane = race, lane
	v.writeFile()
	v.refreshSchedule()
	v.preview()
	v.scrollToRace(race)
	v.refreshEditBar()
}

// markChosen marks or unmarks the chosen crew - Exhibition or Scratched -
// as the Entries tab does, then redraws the draft with the crew still
// chosen.
func (v *hscView) markChosen(marks *map[int]bool, on bool) {
	if v.edit == nil || v.edit.syncing {
		return
	}
	race, lane := v.chosen()
	if race == nil || lane == 0 || race.Lanes[lane].EntryID == 0 {
		return
	}
	n := race.Number
	v.markEntry(marks, race.Lanes[lane].EntryID, on)
	v.draftRaceNum, v.draftLane = n, lane
	v.preview()
	v.scrollToRace(n)
	v.draftLane = lane
	v.draftRunning.Refresh()
	v.refreshEditBar()
}

// showRenumbered says in the edit bar which rounds an edit renumbered -
// "Renumbered W-2x: #12 is now Heat 1, #13 is now Heat 2." - or clears it.
func (v *hscView) showRenumbered(renames []hsc.Rename) {
	if v.edit == nil {
		return
	}
	v.edit.renumbered.SetText(renumberedText(renames))
	if len(renames) == 0 {
		v.edit.renumbered.Hide()
	} else {
		v.edit.renumbered.Show()
	}
}

// raceLineText is a race in full for the edit bar: "#14  09:31  W-2x
// Heat 2  -  Top 3 to Final (#61)".
func raceLineText(r hsc.Race, refs map[int]string) string {
	parts := []string{fmt.Sprintf("#%d", r.Number), raceTime(r), r.Class}
	if r.Flight != "" {
		parts = append(parts, r.Flight)
	}
	line := strings.Join(parts, "   ")
	if rule := raceRule(r, refs); rule != "" {
		line += "   -   " + rule
	}
	return line
}

// renumberedText describes renames, event by event.
func renumberedText(renames []hsc.Rename) string {
	var parts []string
	by := map[string][]string{}
	var classes []string
	for _, r := range renames {
		if _, ok := by[r.Class]; !ok {
			classes = append(classes, r.Class)
		}
		by[r.Class] = append(by[r.Class], fmt.Sprintf(common.HSCRenumberedItemFormat, r.Race, r.To))
	}
	for _, c := range classes {
		parts = append(parts, fmt.Sprintf(common.HSCRenumberedFormat, c, strings.Join(by[c], ", ")))
	}
	return strings.Join(parts, " ")
}

// moveRace moves the chosen race one place up (-1) or down (+1).
func (v *hscView) moveRace(by int) func(n int) {
	return func(n int) {
		v.applyEdit(func(f *hsc.File) error { return f.MoveRace(n, n+by) }, n+by, 0)
	}
}

// moveTo moves the chosen race - or its event's whole round, say its four
// heats - to a slot picked from a dropdown, warning if a round would then
// race before the round that feeds it.
func (v *hscView) moveTo(n int) {
	if v.draft == nil || n < 1 || n > len(v.draft.Races) {
		return
	}
	races := v.draft.Races
	race := races[n-1]
	group := hsc.RoundGroup(races, n)
	choices := []string{fmt.Sprintf(common.HSCMoveThisFormat, n)}
	if len(group) > 1 {
		choices = append(choices, fmt.Sprintf(common.HSCMoveGroupFormat, race.Class,
			plural(hsc.RoundBase(race.Flight)), len(group), raceList(group)))
	}
	what := widget.NewRadioGroup(choices, nil)
	what.Required = true
	to := widget.NewSelect(nil, nil)
	warn := text.NoteWrapping("")
	warn.Importance = widget.WarningImportance
	var befores []int
	moving := func() []int {
		if what.Selected == choices[0] {
			return []int{n}
		}
		return group
	}
	check := func() {
		warn.SetText("")
		if i := to.SelectedIndex(); i >= 0 {
			if out, _, err := hsc.MovedRaces(races, moving(), befores[i]); err == nil {
				if later, earlier := hsc.OutOfOrder(out, race.Class); later != "" {
					warn.SetText(fmt.Sprintf(common.HSCMoveOrderWarning, race.Class, later, race.Class, earlier))
				}
			}
		}
	}
	fill := func() {
		var titles []string
		titles, befores = moveSlots(races, moving())
		to.SetOptions(titles)
		to.SetSelectedIndex(0)
		check()
	}
	what.OnChanged = func(string) { fill() }
	to.OnChanged = func(string) { check() }
	what.SetSelected(choices[len(choices)-1]) // the whole round, when there is one
	v.form(common.HSCMoveTo, []*widget.FormItem{
		widget.NewFormItem(common.HSCMoveWhatLabel, what),
		widget.NewFormItem(common.HSCMoveToLabel, to),
		widget.NewFormItem("", warn),
	}, func() {
		if i := to.SelectedIndex(); i >= 0 {
			v.doMoveTo(moving(), befores[i])
		}
	})
}

// doMoveTo moves races to just before race before, choosing the first of
// them where it lands.
func (v *hscView) doMoveTo(move []int, before int) {
	if v.draft == nil {
		return
	}
	_, first, err := hsc.MovedRaces(v.draft.Races, move, before)
	if err != nil {
		dialog.ShowError(err, v.r.window)
		return
	}
	v.applyEdit(func(f *hsc.File) error {
		_, err := f.MoveRaces(move, before)
		return err
	}, first, 0)
}

// plural is a round's name for several races: "Heats", "Semi Finals".
func plural(round string) string {
	if round == "" || strings.HasSuffix(round, "s") {
		return round
	}
	return round + "s"
}

// addRace adds an empty race after the chosen one, of the class and round
// the HSC picks or types.
func (v *hscView) addRace(n int) {
	class := ""
	if race, _ := v.chosen(); race != nil {
		class = race.Class
	}
	items, read := v.labelFields(class, "", "", 0, false)
	v.form(common.HSCAddRace, items, func() {
		c, r, _ := read()
		v.doAddRace(n, c, r)
	})
}

func (v *hscView) doAddRace(n int, class, round string) {
	v.applyEdit(func(f *hsc.File) error {
		_, err := f.AddRace(n, class, round)
		return err
	}, n+1, 0)
}

// relabel changes the chosen race's class, round and advance rule.
func (v *hscView) relabel(n int) {
	race, _ := v.chosen()
	if race == nil {
		return
	}
	items, read := v.labelFields(race.Class, race.Flight, race.Progression, n, true)
	v.form(common.HSCRelabel, items, func() {
		c, r, p := read()
		v.doRelabel(n, c, r, p)
	})
}

func (v *hscView) doRelabel(n int, class, round, rule string) {
	v.applyEdit(func(f *hsc.File) error { return f.SetRaceLabel(n, class, round, rule) }, n, 0)
}

// labelFields are the Class, Round and (withRule) Advance rule fields of
// race except (0 for a new race): dropdowns that can still be typed in.
// Round suggests the class's next numbers and follows a class change; a
// note warns when the round repeats one the class already has. read gives
// the fields as applied.
func (v *hscView) labelFields(class, round, rule string, except int, withRule bool) (items []*widget.FormItem, read func() (string, string, string)) {
	var races []hsc.Race
	var events []hsc.Event
	if v.draft != nil {
		races = v.draft.Races
	}
	if v.file != nil {
		events = v.file.Regatta.Events
	}
	classField := widget.NewSelectEntry(classChoices(events, races))
	roundField := widget.NewSelectEntry(roundChoices(races, class, except))
	ruleField := widget.NewSelectEntry(ruleChoices())
	clash := text.NoteWrapping("")
	clash.Importance = widget.WarningImportance
	update := func() {
		clash.SetText(clashText(races, classField.Text, roundField.Text, except))
	}
	classField.SetText(class)
	roundField.SetText(round)
	ruleField.SetText(rule)
	classField.OnChanged = func(c string) {
		roundField.SetOptions(roundChoices(races, strings.TrimSpace(c), except))
		update()
	}
	roundField.OnChanged = func(string) { update() }
	update()

	items = []*widget.FormItem{
		widget.NewFormItem(common.HSCClassLabel, classField),
		widget.NewFormItem(common.HSCRoundLabel, roundField),
	}
	if withRule {
		items = append(items, widget.NewFormItem(common.HSCRuleLabel, ruleField))
	}
	items = append(items, widget.NewFormItem("", clash))
	return items, func() (string, string, string) {
		return classField.Text, chosenText(roundField.Text), chosenText(ruleField.Text)
	}
}

// mergeInto moves the chosen race's crews into the race the HSC names: the
// chosen race (say 15) is merged away into that one (13), which keeps its
// class; the merged-in crews print theirs.
// The race is picked from a dropdown of the others, titled as in the
// running list.
func (v *hscView) mergeInto(n int) {
	if v.draft == nil {
		return
	}
	titles, nums, first := raceChoices(v.draft.Races, n)
	if len(nums) == 0 {
		return
	}
	pick := widget.NewSelect(titles, nil)
	pick.SetSelectedIndex(first)
	v.form(common.HSCMergeInto, []*widget.FormItem{widget.NewFormItem(common.HSCMergeIntoLabel, pick)},
		func() { v.doMerge(n, nums[pick.SelectedIndex()]) })
}

// doMerge merges race n into race m, and chooses race m - numbered one
// lower afterwards when n came before it.
func (v *hscView) doMerge(n, m int) {
	keep := m
	if n < m {
		keep-- // the merged-away race was before it
	}
	v.applyEdit(func(f *hsc.File) error { return f.MergeRaces(m, n) }, keep, 0)
}

// removeRace removes the chosen race, which holds no crews, after asking.
func (v *hscView) removeRace(n int) {
	dialog.ShowConfirm(common.HSCRemoveRaceTitle, fmt.Sprintf(common.HSCRemoveRaceFormat, n), func(yes bool) {
		if yes {
			v.doRemoveRace(n)
		}
	}, v.r.window)
}

func (v *hscView) doRemoveRace(n int) {
	next := n
	if v.draft != nil && n >= len(v.draft.Races) {
		next = n - 1
	}
	v.applyEdit(func(f *hsc.File) error { return f.RemoveRace(n) }, next, 0)
}

// redeal places the chosen race's event again from its seeds, after asking.
func (v *hscView) redeal(n int) {
	race, _ := v.chosen()
	if race == nil {
		return
	}
	id := 0
	for _, ev := range v.file.Regatta.Events {
		if ev.Class == race.Class {
			id = ev.ID
		}
	}
	dialog.ShowConfirm(common.HSCRedealTitle, fmt.Sprintf(common.HSCRedealFormat, race.Class), func(yes bool) {
		if yes {
			v.doRedeal(n, id)
		}
	}, v.r.window)
}

func (v *hscView) doRedeal(n, eventID int) {
	v.applyEdit(func(f *hsc.File) error {
		if eventID == 0 {
			return fmt.Errorf("hsc: race %d mixes events; move its crews by hand", n)
		}
		return f.RedealEvent(eventID)
	}, n, 0)
}

// moveBoat moves the chosen crew to another lane, swapping with a crew
// there: the race and lane are picked from dropdowns, each lane showing
// what is in it.
func (v *hscView) moveBoat(n int) {
	lane := v.draftLane
	if v.draft == nil {
		return
	}
	titles, nums := raceTitles(v.draft.Races)
	toLane := widget.NewSelect(nil, nil)
	toRace := widget.NewSelect(titles, nil)
	toRace.OnChanged = func(string) {
		i := toRace.SelectedIndex()
		if i < 0 {
			return
		}
		at := toLane.SelectedIndex()
		toLane.SetOptions(laneChoices(v.draft.Races[nums[i]-1]))
		if at < 0 {
			at = lane - 1
		}
		toLane.SetSelectedIndex(at)
	}
	toRace.SetSelectedIndex(n - 1)
	v.form(common.HSCMoveBoat, []*widget.FormItem{
		widget.NewFormItem(common.HSCToRaceLabel, toRace),
		widget.NewFormItem(common.HSCToLaneLabel, toLane),
	}, func() {
		if toRace.SelectedIndex() < 0 || toLane.SelectedIndex() < 0 {
			return
		}
		v.doMoveBoat(hsc.Spot{Race: n, Lane: lane}, hsc.Spot{Race: nums[toRace.SelectedIndex()], Lane: toLane.SelectedIndex() + 1})
	})
}

func (v *hscView) doMoveBoat(from, to hsc.Spot) {
	v.applyEdit(func(f *hsc.File) error { return f.MoveBoat(from, to) }, to.Race, to.Lane)
}

// unplaceBoat takes the chosen crew out of its race, onto the unplaced list.
func (v *hscView) unplaceBoat(n int) {
	lane := v.draftLane
	v.applyEdit(func(f *hsc.File) error { return f.Unplace(hsc.Spot{Race: n, Lane: lane}) }, n, lane)
}

// placeBoat puts an unplaced crew, chosen from a list, in the chosen empty
// lane.
func (v *hscView) placeBoat(n int) {
	lane := v.draftLane
	if v.draft == nil || len(v.draft.Unplaced) == 0 {
		dialog.ShowInformation(common.HSCPlace, common.HSCNoUnplaced, v.r.window)
		return
	}
	options := make([]string, len(v.draft.Unplaced))
	for i, l := range v.draft.Unplaced {
		options[i] = fmt.Sprintf(common.HSCUnplacedItemFormat, l.School, l.Rower, v.eventOf(l.EntryID))
	}
	pick := widget.NewSelect(options, nil)
	pick.SetSelectedIndex(0)
	v.form(common.HSCPlace, []*widget.FormItem{widget.NewFormItem(common.HSCBoatLabel, pick)},
		func() { v.doPlace(pick.SelectedIndex(), hsc.Spot{Race: n, Lane: lane}) })
}

func (v *hscView) doPlace(i int, at hsc.Spot) {
	v.applyEdit(func(f *hsc.File) error { return f.Place(i, at) }, at.Race, at.Lane)
}

// fillFromHeats fills the chosen race's lanes with progression
// placeholders from the earlier races the HSC ticks: the event's heats (or
// semi-finals) start ticked.
func (v *hscView) fillFromHeats(n int) {
	if v.draft == nil {
		return
	}
	titles, nums, ticked := fillChoices(v.draft.Races, n)
	if len(nums) == 0 {
		dialog.ShowInformation(common.HSCFillFromHeats, common.HSCFillNoSources, v.r.window)
		return
	}
	group := widget.NewCheckGroup(titles, nil)
	group.SetSelected(ticked)
	scroll := container.NewVScroll(group)
	scroll.SetMinSize(fyne.NewSize(0, min(float32(len(titles)), 8)*40))
	v.form(common.HSCFillFromHeats, []*widget.FormItem{
		widget.NewFormItem("", text.NoteWrapping(common.HSCFillFromNote)),
		widget.NewFormItem(common.HSCFillFromLabel, scroll),
	}, func() {
		var from []int
		for i, t := range titles {
			for _, s := range group.Selected {
				if s == t {
					from = append(from, nums[i])
				}
			}
		}
		v.doFill(n, from)
	})
}

func (v *hscView) doFill(n int, from []int) {
	v.applyEdit(func(f *hsc.File) error { return f.FillFromRaces(n, from) }, n, 0)
}

// setPlaceholder writes one placeholder in the chosen empty lane: the place
// to finish, and the earlier race, picked from dropdowns.
func (v *hscView) setPlaceholder(n int) {
	lane := v.draftLane
	if v.draft == nil || lane == 0 {
		return
	}
	titles, nums, first := earlierChoices(v.draft.Races, n)
	if len(nums) == 0 {
		dialog.ShowInformation(common.HSCSetPlaceholder, common.HSCPlaceholderNeedsFrom, v.r.window)
		return
	}
	places := make([]string, hsc.Lanes)
	for i := range places {
		places[i] = placeName(i + 1)
	}
	place, from := widget.NewSelect(places, nil), widget.NewSelect(titles, nil)
	place.SetSelectedIndex(0)
	from.SetSelectedIndex(first)
	if cur := v.draft.Races[n-1].Lanes[lane]; cur.Placeholder {
		place.SetSelected(cur.School)
	}
	v.form(common.HSCSetPlaceholder, []*widget.FormItem{
		widget.NewFormItem(common.HSCPlaceholderPlace, place),
		widget.NewFormItem(common.HSCPlaceholderFrom, from),
	}, func() {
		v.doSetPlaceholder(hsc.Spot{Race: n, Lane: lane}, place.SelectedIndex()+1, nums[from.SelectedIndex()])
	})
}

func (v *hscView) doSetPlaceholder(at hsc.Spot, place, from int) {
	v.applyEdit(func(f *hsc.File) error { return f.SetPlaceholder(at, place, from) }, at.Race, at.Lane)
}

// placeName is a finishing place as the sheet prints it: "1st".
func placeName(n int) string {
	switch n {
	case 1:
		return "1st"
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return fmt.Sprintf("%dth", n)
}

// eventOf is the class of the RC event an entry belongs to.
func (v *hscView) eventOf(entryID int) string {
	for _, ev := range v.file.Regatta.Events {
		for _, e := range ev.Entries {
			if e.ID == entryID {
				return ev.Class
			}
		}
	}
	return ""
}

// form shows a small form with Apply and Cancel.
func (v *hscView) form(title string, items []*widget.FormItem, apply func()) {
	d := dialog.NewForm(title, common.HSCApply, common.CancelButtonText, items, func(ok bool) {
		if ok {
			apply()
		}
	}, v.r.window)
	d.Resize(fyne.NewSize(420, d.MinSize().Height))
	d.Show()
}

// tapCell is a lane cell that can be clicked to choose its crew.
type tapCell struct {
	widget.BaseWidget
	content fyne.CanvasObject
	onTap   func()
	// onDrag and onDragEnd, when set, carry a drag that starts on the cell:
	// the pointer's position in the window, then the drag ending.
	onDrag    func(pos fyne.Position)
	onDragEnd func()
}

// Dragged passes a drag on the cell on, with the pointer's window position.
func (t *tapCell) Dragged(e *fyne.DragEvent) {
	if t.onDrag != nil {
		t.onDrag(e.AbsolutePosition)
	}
}

// DragEnd says the drag is over.
func (t *tapCell) DragEnd() {
	if t.onDragEnd != nil {
		t.onDragEnd()
	}
}

func newTapCell(content fyne.CanvasObject, onTap func()) *tapCell {
	t := &tapCell{content: content, onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *tapCell) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(t.content) }

// Tapped chooses the cell's crew.
func (t *tapCell) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}
