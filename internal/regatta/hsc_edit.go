package regatta

import (
	"errors"
	"fmt"
	"slices"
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

// editBar is the edits above the running list: a RACE row and a CREW row,
// each led by a tag naming what is chosen - "RACE #60", "CREW Lane 3" -
// then the buttons that act on it. The highlighted card and cell show the
// rest. The race row ends with the race's advance rule, which the card's
// narrow Race column cuts short.
type editBar struct {
	root *fyne.Container
	// raceTag and crewTag lead their rows; raceNote ends the race row
	// with the advance rule, or a hint; crewNote is the crew row's hint.
	raceTag, crewTag   *widget.Label
	raceNote, crewNote *notice
	raceButtons        *fyne.Container
	crewButtons        *fyne.Container
	rows               []*fyne.Container // laid out again as buttons show and hide
	// renumbered says which rounds the last edit renumbered, until the next
	// edit.
	renumbered *notice
	race       []*widget.Button
	lane       []*widget.Button // a crew's (or a placeholder's) lane: Move / Swap, Unplace
	place      *widget.Button   // an empty lane: put an unplaced crew in it
	// placeholder writes a later round's placeholder in an empty lane.
	placeholder *widget.Button
	// exh and scr mark the chosen crew, as on the Entries tab: what a coach
	// says while the draft is on show. syncing is set while they are
	// ticked to match the crew, so that doesn't count as a change.
	exh, scr *widget.Check
	marks    *widget.Separator // between the lane buttons and exh / scr
	syncing  bool
	up       *widget.Button
	down     *widget.Button
	remove   *widget.Button
}

// editTagWidth fits the widest tag, "CREW Lane 6 (empty)", so both rows'
// buttons start in line.
func editTagWidth() float32 {
	w := float32(0)
	for _, t := range []string{common.HSCTagRace + " #999", common.HSCTagCrew + " " + fmt.Sprintf(common.HSCEditEmptyLaneFormat, hsc.Lanes)} {
		w = max(w, fyne.MeasureText(t, theme.TextSize(), fyne.TextStyle{Bold: true}).Width)
	}
	return w + 2*theme.InnerPadding()
}

func (v *hscView) newEditBar() *editBar {
	e := &editBar{
		raceTag: text.BoldLabel(common.HSCTagRace), crewTag: text.BoldLabel(common.HSCTagCrew),
		raceNote: newNotice(text.NoteTruncating, ""), crewNote: newNotice(text.NoteTruncating, ""),
	}
	e.renumbered = newNotice(text.NoteWrapping, "")
	e.renumbered.Hide()
	// Up and down are arrow buttons, so the race row fits the window; the
	// ? help names them.
	e.up = widget.NewButtonWithIcon("", theme.MoveUpIcon(), func() { v.withRace(v.moveRace(-1)) })
	e.down = widget.NewButtonWithIcon("", theme.MoveDownIcon(), func() { v.withRace(v.moveRace(+1)) })
	e.remove = widget.NewButton(common.HSCRemoveRace, func() { v.withRace(v.removeRace) })
	redeal := widget.NewButton(common.HSCRedeal, func() { v.withRace(v.redeal) })
	fill := widget.NewButton(common.HSCFillFromHeats, func() { v.withRace(v.fillFromHeats) })
	e.race = []*widget.Button{
		e.up, e.down,
		widget.NewButton(common.HSCMoveTo, func() { v.withRace(v.moveTo) }),
		widget.NewButton(common.HSCAddRace, func() { v.withRace(v.addRace) }),
		widget.NewButton(common.HSCRelabel, func() { v.withRace(v.relabel) }),
		widget.NewButton(common.HSCMergeInto, func() { v.withRace(v.mergeInto) }),
		e.remove, redeal, fill,
	}
	e.place = widget.NewButton(common.HSCPlace, func() { v.withRace(v.placeBoat) })
	e.placeholder = widget.NewButton(common.HSCSetPlaceholder, func() { v.withRace(v.setPlaceholder) })
	e.exh = widget.NewCheck(common.HSCExhibitionToggle, func(on bool) { v.markChosen(&v.settings.Exhibition, on) })
	e.scr = widget.NewCheck(common.HSCScratchedToggle, func(on bool) { v.markChosen(&v.settings.Scratched, on) })
	e.lane = []*widget.Button{
		widget.NewButton(common.HSCMoveBoat, func() { v.withRace(v.moveBoat) }),
		widget.NewButton(common.HSCUnplace, func() { v.withRace(v.unplaceBoat) }),
	}
	e.marks = widget.NewSeparator()
	// This race's own edits, then - past a divider - those reaching its
	// event or other races.
	e.raceButtons = container.NewHBox(e.race[0], e.race[1])
	for _, b := range e.race[2:7] {
		e.raceButtons.Add(b)
	}
	e.raceButtons.Add(widget.NewSeparator())
	e.raceButtons.Add(redeal)
	e.raceButtons.Add(fill)
	e.crewButtons = container.NewHBox(e.lane[0], e.lane[1], e.place, e.placeholder, e.marks, e.exh, e.scr)
	tag := func(l *widget.Label) fyne.CanvasObject { return fixed(editTagWidth(), l) }
	// The note takes what width the buttons leave, clipping if it must.
	raceRow := container.NewBorder(nil, nil, container.NewHBox(tag(e.raceTag), e.raceButtons), nil, e.raceNote.box)
	crewRow := container.NewBorder(nil, nil, container.NewHBox(tag(e.crewTag), e.crewButtons), nil, e.crewNote.box)
	e.rows = []*fyne.Container{e.raceButtons, e.crewButtons, raceRow.Objects[1].(*fyne.Container), crewRow.Objects[1].(*fyne.Container), raceRow, crewRow}
	e.root = container.NewVBox(raceRow, crewRow, e.renumbered.box)
	return e
}

// refreshEditBar shows the bar once there is a draft: the tags name what is
// chosen, and each row offers only the edits that fit it.
func (v *hscView) refreshEditBar() {
	e := v.edit
	if e == nil {
		return
	}
	// The rows show once a draft is open. Showing or hiding them changes
	// the bar's height, so the tab is laid out again - or the bar would
	// overlap the filter row under it.
	open := v.file != nil
	if open != e.root.Objects[0].Visible() {
		defer func() {
			e.root.Refresh()
			if v.draftBand != nil && v.draftBand.parent != nil {
				v.draftBand.parent.Refresh()
			}
		}()
	}
	if !open {
		for _, o := range e.root.Objects[:2] {
			o.Hide()
		}
		e.renumbered.Hide()
		return
	}
	if e.renumbered.Text != "" {
		e.renumbered.Show()
	}
	for _, o := range e.root.Objects[:2] {
		o.Show()
	}
	race, lane := v.chosen()
	show := func(o fyne.CanvasObject, on bool) {
		if on {
			o.Show()
		} else {
			o.Hide()
		}
	}
	enable := func(b fyne.Disableable, on bool) {
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}

	// The race row.
	show(e.raceButtons, race != nil)
	switch {
	case race == nil:
		e.raceTag.SetText(common.HSCTagRace)
		e.raceNote.SetText(common.HSCEditPickRace)
		if v.filter.on() {
			e.raceNote.SetText(common.HSCFilterMoveNote)
		}
	default:
		e.raceTag.SetText(fmt.Sprintf("%s #%d", common.HSCTagRace, race.Number))
		e.raceNote.SetText(raceRule(*race, v.draftRefs))
		// A hot dock takes the note's place: which race, and how close.
		// The advance rule is on the card.
		var warn []string
		for _, t := range []string{hotDockText(v.draft, race.Number), recoveryText(v.draft, race.Number, v.settings.RecoveryMinutes())} {
			if t != "" {
				warn = append(warn, t)
			}
		}
		if len(warn) > 0 {
			e.raceNote.Warn(strings.Join(warn, ";  "))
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

	// The crew row: a crew's lane offers moving it and marking it; an
	// empty lane, placing a crew or a placeholder in it.
	var l hsc.Lane
	if race != nil && lane != 0 {
		l = race.Lanes[lane]
	}
	chosen := race != nil && lane != 0
	hasBoat := chosen && l.School != ""
	empty := chosen && l.School == ""
	crew := l.EntryID
	switch {
	case !chosen:
		e.crewTag.SetText(common.HSCTagCrew)
		e.crewNote.SetText(common.HSCEditPickCrew)
	case empty:
		e.crewTag.SetText(common.HSCTagCrew + " " + fmt.Sprintf(common.HSCEditEmptyLaneFormat, lane))
		e.crewNote.SetText("")
	default:
		e.crewTag.SetText(common.HSCTagCrew + " " + fmt.Sprintf(common.HSCEditLaneFormat, lane))
		if t := crewHotDockText(v.draft, race.Number, crew); t != "" {
			e.crewNote.Warn(t)
		} else {
			e.crewNote.SetText("")
		}
	}
	for _, b := range e.lane {
		enable(b, hasBoat)
		show(b, hasBoat)
	}
	enable(e.place, empty && v.draft != nil && len(v.draft.Unplaced) > 0)
	show(e.place, empty)
	onPlaceholder := chosen && race.Number > 1 && (empty || l.Placeholder)
	enable(e.placeholder, onPlaceholder)
	show(e.placeholder, onPlaceholder)
	show(e.marks, crew != 0)
	e.syncing = true
	e.exh.SetChecked(crew != 0 && v.settings.Exhibition[crew])
	e.scr.SetChecked(crew != 0 && v.settings.Scratched[crew])
	e.syncing = false
	for _, c := range []*widget.Check{e.exh, e.scr} {
		enable(c, crew != 0)
		show(c, crew != 0)
	}
	// Showing and hiding buttons changes the rows' widths: lay them out
	// again, innermost first.
	for _, r := range e.rows {
		r.Refresh()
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
			v.draftRunning.Highlight(i) // the keyboard's place too
			v.followEvent(row.race.Class)
		}
	}
	v.draftRunning.Refresh()
	v.refreshEditBar()
}

// followEvent boxes class's races, without moving the running list: the
// race chosen stays in view.
func (v *hscView) followEvent(class string) {
	if class == v.draftEvent {
		return
	}
	v.draftEvent = class
	v.draftRunning.Refresh()
}

// withRace runs an edit on the chosen race, building the draft first (after
// asking) when it isn't built: edits work on a built draft.
func (v *hscView) withRace(edit func(n int)) {
	if v.file == nil || v.draftRaceNum == 0 {
		return
	}
	if v.file.Placed == nil {
		v.buildDraft() // a draft not built yet: the band says why
	}
	if v.file.Placed != nil {
		edit(v.draftRaceNum)
	}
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
	// A hand edit keeps the placement: rankings and format no longer
	// rebuild it without asking.
	if p := v.file.Placed; p != nil {
		p.Auto, p.Edited = false, true
	}
	v.showRenumbered(v.file.Renumbered())
	v.applyPlaced()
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
	v.edit.renumbered.Warn(renumberedText(renames))
	if len(renames) == 0 {
		v.edit.renumbered.Hide()
	} else {
		v.edit.renumbered.Show()
	}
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
	to := newRaceSelect(nil, nil)
	warn := newNotice(text.NoteWrapping, "")
	warn.Hide()
	var befores []int
	moving := func() []int {
		if what.Selected == choices[0] {
			return []int{n}
		}
		return group
	}
	check := func() {
		warn.warnIf("")
		if i := to.SelectedIndex(); i >= 0 {
			if out, _, err := hsc.MovedRaces(races, moving(), befores[i]); err == nil {
				if later, earlier := hsc.OutOfOrder(out, race.Class); later != "" {
					warn.warnIf(fmt.Sprintf(common.HSCMoveOrderWarning, race.Class, later, race.Class, earlier))
				}
			}
		}
	}
	fill := func() {
		var titles []string
		titles, befores = moveSlots(races, moving())
		to.SetOptions(titles)
		// Start where the races are now - the slot after them - so the
		// list opens there, not at race 1.
		last := slices.Max(moving())
		at := len(befores) - 1
		for i, b := range befores {
			if b > last {
				at = i
				break
			}
		}
		to.SetSelectedIndex(at)
		check()
	}
	what.OnChanged = func(string) { fill() }
	to.OnChanged = func(string) { check() }
	what.SetSelected(choices[len(choices)-1]) // the whole round, when there is one
	v.form(common.HSCMoveTo, []*widget.FormItem{
		widget.NewFormItem(common.HSCMoveWhatLabel, what),
		widget.NewFormItem(common.HSCMoveToLabel, to),
		widget.NewFormItem("", warn.box),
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

// addRace adds an empty race of the class and round the HSC picks or
// types. It goes after the chosen race - or, for another class that
// already races, after that class's last race by default, so an 8+ Final
// added from a 4x race lands with the 8+ event.
func (v *hscView) addRace(n int) {
	class := ""
	if race, _ := v.chosen(); race != nil {
		class = race.Class
	}
	var races []hsc.Race
	if v.draft != nil {
		races = v.draft.Races
	}
	place := widget.NewRadioGroup(nil, nil)
	place.Required = true
	var afters []int
	follow := func(c string) {
		chosen := fmt.Sprintf(common.HSCPlaceAfterChosenFmt, n)
		afters = []int{n}
		opts := []string{chosen}
		if c = strings.TrimSpace(c); c != class {
			if last := lastRaceOf(races, c); last != 0 && last != n {
				opts = []string{fmt.Sprintf(common.HSCPlaceAfterClassFormat, c, last), chosen}
				afters = []int{last, n}
			}
		}
		place.Options = opts
		place.SetSelected(opts[0])
		place.Refresh()
		v.refit()
	}
	items, read := v.labelFields(class, "", "", 0, false, follow)
	follow(class)
	items = append(items[:2:2], append([]*widget.FormItem{widget.NewFormItem(common.HSCPlaceLabel, place)}, items[2:]...)...)
	v.form(common.HSCAddRaceTitle, items, func() {
		c, r, _ := read()
		after := n
		for i, o := range place.Options {
			if o == place.Selected {
				after = afters[i]
			}
		}
		v.doAddRace(after, c, r)
	})
}

// doAddRace adds the race after race n and chooses it. A Final or Petite
// Final added to an event with heats or semi-finals is empty: the note
// points at Fill From Heats.
func (v *hscView) doAddRace(n int, class, round string) {
	v.applyEdit(func(f *hsc.File) error {
		_, err := f.AddRace(n, class, round)
		return err
	}, n+1, 0)
	if v.edit != nil && v.draft != nil && isFinal(round) && feedsFinal(v.draft.Races, class) {
		v.edit.renumbered.Warn(fmt.Sprintf(common.HSCFillNextFormat, n+1))
		v.edit.renumbered.Show()
	}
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
//
// onClass, when given, is told each class the field takes, the first
// included.
func (v *hscView) labelFields(class, round, rule string, except int, withRule bool, onClass ...func(string)) (items []*widget.FormItem, read func() (string, string, string)) {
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
	clash := newNotice(text.NoteWrapping, "")
	clash.Hide()
	update := func() {
		clash.warnIf(clashText(races, classField.Text, roundField.Text, except))
		v.refit()
	}
	classField.SetText(class)
	roundField.SetText(round)
	ruleField.SetText(rule)
	classField.OnChanged = func(c string) {
		roundField.SetOptions(roundChoices(races, strings.TrimSpace(c), except))
		update()
		for _, f := range onClass {
			f(c)
		}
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
	items = append(items, widget.NewFormItem("", clash.box))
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
	if _, every, _ := mergeChoices(v.draft.Races, n, true); len(every) == 0 {
		v.noMergeTarget(n)
		return
	}
	// The pick lists races of this race's gender and boat size; the tick
	// box below it shows every race. With none of its size, every race from the start.
	// Under them: whether the crews fit, or will be dealt into two races
	// side by side (hsc.MergeSplit).
	note := newNotice(text.NoteWrapping, "")
	pick := newRaceSelect(nil, nil)
	var nums []int
	pick.OnChanged = func(string) {
		if i := pick.SelectedIndex(); i >= 0 && i < len(nums) {
			m := nums[i]
			p, err := v.file.PlanMerge(m, n)
			v.showMergePlan(note, p, err, m)
			v.refit()
		}
	}
	list := func(all bool) {
		var titles []string
		var first int
		titles, nums, first = mergeChoices(v.draft.Races, n, all)
		pick.SetOptions(titles)
		pick.SetSelectedIndex(first)
	}
	label := common.HSCMergeAllRaces
	class := v.draft.Races[n-1].Class
	if g, k := genderOf(class), kindOf(class); g != "" && k != "" {
		label = fmt.Sprintf(common.HSCMergeAllGenderFormat, g, k)
	} else if k != "" {
		label = fmt.Sprintf(common.HSCMergeAllRacesFormat, k)
	}
	all := widget.NewCheck(label, list)
	if _, same, _ := mergeChoices(v.draft.Races, n, false); len(same) == 0 {
		all.SetChecked(true) // calls list
	} else {
		list(false)
	}
	v.form(common.HSCMergeInto, []*widget.FormItem{
		widget.NewFormItem(common.HSCMergeIntoLabel, pick),
		widget.NewFormItem("", all),
		widget.NewFormItem("", note.box),
	}, func() {
		if i := pick.SelectedIndex(); i >= 0 && i < len(nums) {
			v.confirmMerge(n, nums[i])
		}
	})
}

// noMergeTarget says, in amber, that race n has no race to merge into: no
// other race of its gender (a men's and a women's event are never merged).
func (v *hscView) noMergeTarget(n int) {
	if n < 1 || n > len(v.draft.Races) {
		return
	}
	msg := fmt.Sprintf(common.HSCMergeNoTargetFormat, n)
	if g := genderOf(v.draft.Races[n-1].Class); g != "" {
		msg = fmt.Sprintf(common.HSCMergeNoGenderFormat, g, n)
	}
	note := newNotice(text.NoteWrapping, "")
	note.Warn(msg)
	d := dialog.NewCustom(common.HSCMergeInto, common.CloseButtonText, note.box, v.r.window)
	d.Resize(fyne.NewSize(420, d.MinSize().Height))
	d.Show()
}

// confirmMerge merges race n into race m, first asking when n is a heat:
// a Final usually merges into another Final or a heat, so a heat merged
// away is more likely a slip than meant.
func (v *hscView) confirmMerge(n, m int) {
	if n < 1 || n > len(v.draft.Races) || !isHeat(v.draft.Races[n-1]) {
		v.doMerge(n, m)
		return
	}
	r := v.draft.Races[n-1]
	d := dialog.NewConfirm(common.HSCMergeHeatTitle, fmt.Sprintf(common.HSCMergeHeatFormat, n, r.Class, r.Flight, n, m), func(yes bool) {
		if yes {
			v.doMerge(n, m)
		}
	}, v.r.window)
	d.SetConfirmText(common.HSCMergeHeatConfirm)
	d.SetDismissText(common.CancelButtonText)
	d.Show()
}

// showMergePlan says in note what merging into race m will do.
func (v *hscView) showMergePlan(note *notice, p hsc.MergePlan, err error, m int) {
	switch {
	case errors.Is(err, hsc.ErrMergeRound):
		note.Warn(common.HSCMergeSplitRoundNote)
	case errors.Is(err, hsc.ErrMergePlaceholders):
		note.Warn(common.HSCMergeSplitPlacesNote)
	case err != nil:
		note.Warn(err.Error())
	case !p.Split:
		note.SetText(fmt.Sprintf(common.HSCMergeFitsFormat, p.Boats, m))
	default:
		kind := common.HSCMergeFlights
		if p.Heats {
			kind = common.HSCMergeHeats
		}
		s := fmt.Sprintf(common.HSCMergeSplitFormat, p.Boats, m, p.Sizes[0], p.Sizes[1], kind)
		if p.Final {
			s += fmt.Sprintf(common.HSCMergeFinalFormat, v.settings.RecoveryMinutes())
		}
		note.Warn(s)
	}
}

// doMerge merges race n into race m, and chooses race m - numbered one
// lower afterwards when n came before it.
func (v *hscView) doMerge(n, m int) {
	keep := m
	if n < m {
		keep-- // the merged-away race was before it
	}
	// Crews that don't fit in one race are dealt into two (hsc.MergeSplit).
	v.applyEdit(func(f *hsc.File) error { return f.MergeSplit(m, n, v.schoolList) }, keep, 0)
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
	events, pick := raceEvents(v.file, *race)
	if len(events) <= 1 {
		id, class := 0, race.Class
		if len(events) == 1 {
			id, class = events[0].ID, events[0].Class
		}
		dialog.ShowConfirm(common.HSCRedealTitle, fmt.Sprintf(common.HSCRedealFormat, class), func(yes bool) {
			if yes {
				v.doRedeal(n, id)
			}
		}, v.r.window)
		return
	}
	// A merged race: which event?
	classes := make([]string, len(events))
	for i, ev := range events {
		classes[i] = ev.Class
	}
	which := widget.NewRadioGroup(classes, nil)
	which.Required = true
	which.SetSelected(classes[pick])
	v.form(common.HSCRedealTitle, []*widget.FormItem{
		widget.NewFormItem(common.HSCRedealWhichLabel, which),
		widget.NewFormItem("", text.NoteWrapping(common.HSCRedealWhichNote)),
	}, func() {
		if i := slices.Index(classes, which.Selected); i >= 0 {
			v.doRedeal(n, events[i].ID)
		}
	})
}

// raceEvents is the events with crews in race r - the one its class names
// first - and which to offer first: an event with a crew waiting to be
// placed (a write-in), else the race's own.
func raceEvents(f *hsc.File, r hsc.Race) (events []hsc.Event, pick int) {
	reg := f.Entries()
	eventOf := map[int]hsc.Event{}
	for _, ev := range reg.Events {
		for _, e := range ev.Entries {
			eventOf[e.ID] = ev
		}
	}
	seen := map[int]bool{}
	add := func(ev hsc.Event) {
		if !seen[ev.ID] {
			seen[ev.ID] = true
			events = append(events, ev)
		}
	}
	for _, ev := range reg.Events {
		if ev.Class == r.Class {
			for _, l := range r.Lanes[1:] {
				if eventOf[l.EntryID].ID == ev.ID {
					add(ev)
				}
			}
		}
	}
	for _, l := range r.Lanes[1:] {
		if ev, ok := eventOf[l.EntryID]; ok && l.EntryID != 0 {
			add(ev)
		}
	}
	if f.Placed != nil {
		for i, ev := range events {
			for _, w := range f.Placed.Unplaced {
				if eventOf[w.EntryID].ID == ev.ID {
					return events, i
				}
			}
		}
	}
	return events, 0
}

func (v *hscView) doRedeal(n, eventID int) {
	v.applyEdit(func(f *hsc.File) error {
		if eventID == 0 {
			return fmt.Errorf("hsc: race %d mixes events; move its crews by hand", n)
		}
		return f.RedealEvent(eventID, v.schoolList)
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
	toRace := newRaceSelect(titles, nil)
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
	place, from := widget.NewSelect(places, nil), newRaceSelect(titles, nil)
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
	for _, ev := range v.file.Entries().Events { // write-ins too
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
	v.refitForm = func() { d.Resize(fyne.NewSize(420, d.MinSize().Height)) }
	v.refitForm()
	d.Show()
}

// refit re-sizes the open edit dialog to its content, after a warning or
// another choice appears in it.
func (v *hscView) refit() {
	if v.refitForm != nil {
		v.refitForm()
	}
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

// hotDockText says which races are too close to race n for a rower, cox
// or hull they share: "Hot dock: #15 (12 min)", one after another.
// crewHotDockText is the crew row's note for a crew that needs a hot dock:
// the other race it is in and how far apart they start - "Hot dock: also
// in #5, 7 min apart". Empty when it needs none.
func crewHotDockText(d *hsc.Draft, n, entryID int) string {
	if d == nil || entryID == 0 {
		return ""
	}
	var parts []string
	for _, h := range d.Notes.HotDocks {
		if !slices.Contains(h.Entries, entryID) {
			continue
		}
		other := h.Second
		if n == h.Second {
			other = h.First
		} else if n != h.First {
			continue
		}
		format := common.HSCCrewHotDockFormat
		if h.Hull {
			format = common.HSCCrewHotDockHullFormat
		}
		parts = append(parts, fmt.Sprintf(format, other, raceName(d, other), h.Minutes))
	}
	return strings.Join(parts, ";  ")
}

// recoveryText is the race note for a race in a round too close to the
// round feeding it, or fed by: "Recovery: #12 W-1x Heat 2 starts 40 min
// before this race, 60 needed". need is the recovery time in force.
func recoveryText(d *hsc.Draft, n, need int) string {
	if d == nil {
		return ""
	}
	var parts []string
	for _, g := range d.Notes.Recovery {
		switch n {
		case g.Race:
			parts = append(parts, fmt.Sprintf(common.HSCRecoveryBeforeFormat, g.Feeder, raceName(d, g.Feeder), g.Minutes, need))
		case g.Feeder:
			parts = append(parts, fmt.Sprintf(common.HSCRecoveryAfterFormat, g.Race, raceName(d, g.Race), g.Minutes, need))
		}
	}
	return strings.Join(parts, ";  ")
}

// raceName is race n's class and round, "M-2x Heat 1", for naming the other
// race of a hot dock.
func raceName(d *hsc.Draft, n int) string {
	if n < 1 || n > len(d.Races) {
		return ""
	}
	r := d.Races[n-1]
	return strings.TrimSpace(r.Class + " " + r.Flight)
}

// hotDockText is the race note for a race in a hot dock: each other race,
// by number, class and round, and how far apart they start - "Hot dock
// with #22 M-2x Heat 1, 20 min apart".
func hotDockText(d *hsc.Draft, n int) string {
	if d == nil {
		return ""
	}
	var parts []string
	for _, h := range d.Notes.HotDocks {
		other := 0
		switch n {
		case h.First:
			other = h.Second
		case h.Second:
			other = h.First
		default:
			continue
		}
		format := common.HSCHotDockWithFormat
		if h.Hull {
			format = common.HSCHotDockHullFormat
		}
		parts = append(parts, fmt.Sprintf(format, other, raceName(d, other), h.Minutes))
	}
	return strings.Join(parts, ";  ")
}
