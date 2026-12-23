package regatta

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/regattacentral"
	"github.com/comagnaw/regattaClock/internal/schools"
	"github.com/comagnaw/regattaClock/internal/secretstore"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// startHeatSheetCreator opens the Heat Sheet Creator's view in the main
// window. The HSC binds no regattaData folder: it works from a RegattaCentral
// download and saves the heat sheet wherever the operator chooses.
func (r *Regatta) startHeatSheetCreator() {
	r.mode = modeHeatSheet
	r.window.SetMainMenu(r.makeMenu())
	r.heatSheet = newHSCView(r)
	r.window.SetContent(r.heatSheet.content())
	if size := r.window.Canvas().Size(); size.Height < hscHeight {
		r.window.Resize(fyne.NewSize(max(size.Width, regattaWidth), hscHeight))
	}
	applog.Info("heat sheet creator opened", "component", "hsc")
}

// hscView is the Heat Sheet Creator's window: four tabs that follow the
// workflow - RegattaCentral, Seeds, Format & Times, Draft.
type hscView struct {
	r     *Regatta
	prefs fyne.Preferences

	// RegattaCentral tab.
	signInStatus   *widget.Label
	signInButton   *widget.Button
	signOutButton  *widget.Button
	regattaID      *widget.Entry
	downloadButton *widget.Button
	downloadStatus *widget.Label

	// The download and the settings for its regatta.
	regatta     *hsc.Regatta
	regattaKey  string // the RC regatta id regatta and settings belong to
	settings    hscSettings
	schoolList  *schools.List
	schoolLabel *widget.Label

	// Seeds tab.
	seedSplit *eventSplit
	seedEvent int // the event on show, an index into regatta.Events

	// Format & Times tab.
	split      *widget.RadioGroup
	petite     *widget.Check
	firstStart *widget.Entry
	center     *widget.Entry
	schedule   *infoBand // the live schedule band
	breaks     *gapRows
	centers    *gapRows

	// Draft tab.
	draftBand   *infoBand // races, boats and notes
	draftSplit  *eventSplit
	draftEvents []draftEvent // the draft's events, in race order
	draftEvent  string       // the class on show, kept across rebuilds
	draft       *hsc.Draft

	tabs *container.AppTabs
}

func newHSCView(r *Regatta) *hscView {
	v := &hscView{r: r, prefs: r.App.Preferences()}
	v.regattaKey = strings.TrimSpace(v.prefs.String(common.PrefHSCRegattaID))
	v.settings = loadHSCSettings(v.prefs, v.regattaKey)
	if path := v.prefs.String(common.PrefHSCSchoolsPath); path != "" {
		if list, err := schools.Load(path); err == nil {
			v.schoolList = list
		}
	}
	return v
}

func (v *hscView) content() fyne.CanvasObject {
	v.tabs = container.NewAppTabs(
		container.NewTabItem(common.HSCTabRegattaCentral, v.rcTab()),
		container.NewTabItem(common.HSCTabSeeds, v.seedsTab()),
		container.NewTabItem(common.HSCTabFormat, v.formatTab()),
		container.NewTabItem(common.HSCTabDraft, v.draftTab()),
	)
	v.tabs.SetTabLocation(container.TabLocationTop)
	v.tabs.OnSelected = func(t *container.TabItem) {
		// A theme change repaints only the tab on show; refresh the one
		// coming into view so its text takes the current theme's colours.
		t.Content.Refresh()
		if t.Text == common.HSCTabDraft {
			v.preview()
		}
	}
	return container.NewBorder(text.Header2(common.HSCTitle), nil, nil, nil, v.tabs)
}

// --- RegattaCentral tab -----------------------------------------------------

func (v *hscView) rcTab() fyne.CanvasObject {
	v.signInStatus = widget.NewLabel("")
	v.signInStatus.Wrapping = fyne.TextWrapWord
	v.signInButton = widget.NewButton(common.HSCSignInButton, v.showSignIn)
	v.signOutButton = widget.NewButton(common.HSCSignOutButton, v.confirmSignOut)
	v.refreshSignIn()

	v.regattaID = widget.NewEntry()
	v.regattaID.SetPlaceHolder(common.HSCRegattaIDPlaceholder)
	v.regattaID.SetText(v.regattaKey)
	v.downloadButton = widget.NewButton(common.HSCDownloadButton, v.download)
	v.downloadButton.Importance = widget.HighImportance
	v.downloadStatus = text.Wrapping(common.HSCNothingDownloaded)

	return container.NewVScroll(container.NewVBox(
		v.signInStatus,
		container.NewHBox(v.signInButton, v.signOutButton),
		text.NoteWrapping(common.HSCSignInNote),
		widget.NewSeparator(),
		widget.NewForm(widget.NewFormItem(common.HSCRegattaIDLabel, v.regattaID)),
		container.NewHBox(v.downloadButton),
		v.downloadStatus,
	))
}

// refreshSignIn shows whether a sign-in is saved, and for whom.
func (v *hscView) refreshSignIn() {
	user, err := secretstore.Get(regattacentral.SecretService, regattacentral.KeyUsername)
	switch {
	case err == nil:
		v.signInStatus.SetText(fmt.Sprintf(common.HSCSignedInFormat, user))
		v.signOutButton.Enable()
	case errors.Is(err, secretstore.ErrUnavailable):
		v.signInStatus.SetText(fmt.Sprintf(common.HSCStoreUnavailable, err))
		v.signOutButton.Disable()
	default:
		v.signInStatus.SetText(common.HSCNotSignedIn)
		v.signOutButton.Disable()
	}
}

// showSignIn asks for the four RC credentials, saves them to the OS
// credential store, then checks them with RC off the UI thread.
func (v *hscView) showSignIn() {
	get := func(key string) string {
		s, _ := secretstore.Get(regattacentral.SecretService, key)
		return s
	}
	clientID := widget.NewEntry()
	clientID.SetText(get(regattacentral.KeyClientID))
	clientSecret := widget.NewPasswordEntry()
	username := widget.NewEntry()
	username.SetText(get(regattacentral.KeyUsername))
	password := widget.NewPasswordEntry()

	items := []*widget.FormItem{
		widget.NewFormItem(common.HSCClientIDLabel, clientID),
		widget.NewFormItem(common.HSCClientSecretLabel, clientSecret),
		widget.NewFormItem(common.HSCUsernameLabel, username),
		widget.NewFormItem(common.HSCPasswordLabel, password),
	}
	d := dialog.NewForm(common.HSCSignInTitle, common.HSCSignInSave, common.CancelButtonText, items, func(ok bool) {
		if !ok {
			return
		}
		values := map[string]string{
			regattacentral.KeyClientID:     clientID.Text,
			regattacentral.KeyClientSecret: clientSecret.Text,
			regattacentral.KeyUsername:     username.Text,
			regattacentral.KeyPassword:     password.Text,
		}
		for key, val := range values {
			if err := secretstore.Set(regattacentral.SecretService, key, strings.TrimSpace(val)); err != nil {
				dialog.ShowError(fmt.Errorf(common.HSCStoreUnavailable, err), v.r.window)
				v.refreshSignIn()
				return
			}
		}
		v.refreshSignIn()
		v.checkSignIn()
	}, v.r.window)
	d.Resize(fyne.NewSize(480, d.MinSize().Height))
	d.Show()
}

// checkSignIn asks RC for a token with the saved sign-in.
func (v *hscView) checkSignIn() {
	v.downloadStatus.SetText(common.HSCSignInChecking)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		c, err := newHSCClient()
		if err == nil {
			_, err = c.Token(ctx)
		}
		fyne.Do(func() {
			if err != nil {
				applog.Warn("RegattaCentral sign-in rejected", "component", "hsc", "error", err)
				v.downloadStatus.SetText(fmt.Sprintf(common.HSCSignInFailedFormat, err))
				return
			}
			applog.Info("RegattaCentral sign-in accepted", "component", "hsc")
			v.downloadStatus.SetText(common.HSCSignInOK)
		})
	}()
}

func (v *hscView) confirmSignOut() {
	dialog.ShowConfirm(common.HSCSignOutConfirmTitle, common.HSCSignOutConfirmMessage, func(yes bool) {
		if !yes {
			return
		}
		for _, key := range regattacentral.SecretKeys {
			_ = secretstore.Delete(regattacentral.SecretService, key)
		}
		v.refreshSignIn()
	}, v.r.window)
}

// download fetches the regatta named in the ID field, off the UI thread.
func (v *hscView) download() {
	id := strings.TrimSpace(v.regattaID.Text)
	if id == "" {
		v.downloadStatus.SetText(common.HSCNeedRegattaID)
		return
	}
	c, err := newHSCClient()
	if err != nil {
		v.downloadStatus.SetText(common.HSCNeedSignIn)
		return
	}
	v.downloadButton.Disable()
	v.downloadStatus.SetText(common.HSCDownloadStarting)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), hscDownloadTimeout)
		defer cancel()
		reg, err := downloadRegatta(ctx, c, id, func(done, total int) {
			fyne.Do(func() { v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadingFormat, done, total)) })
		})
		fyne.Do(func() {
			v.downloadButton.Enable()
			if err != nil {
				applog.Warn("RegattaCentral download failed", "component", "hsc", "error", err)
				v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadFailedFormat, err))
				return
			}
			v.loaded(id, reg)
		})
	}()
}

// loaded takes a finished download: the settings switch to that regatta's
// saved ones when the id changed, and every tab is refreshed.
func (v *hscView) loaded(id string, reg hsc.Regatta) {
	if id != v.regattaKey {
		v.regattaKey = id
		v.settings = loadHSCSettings(v.prefs, id)
		v.prefs.SetString(common.PrefHSCRegattaID, id)
		v.loadFormatFields()
	}
	v.regatta = &reg
	events, entries, scratched := regattaCounts(reg)
	applog.Info("RegattaCentral regatta downloaded", "component", "hsc",
		"events", events, "entries", entries, "scratched", scratched)
	v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadedFormat,
		reg.Name, events, entries, scratched, time.Now().Format("15:04")))
	v.fillSeeds()
	v.draft = nil
	v.refreshSchedule()
}

// --- Seeds tab --------------------------------------------------------------

func (v *hscView) seedsTab() fyne.CanvasObject {
	v.seedSplit = newEventSplit(
		func() int {
			if v.regatta == nil {
				return 0
			}
			return len(v.regatta.Events)
		},
		func(i int) (string, string) {
			ev := v.regatta.Events[i]
			racing, seeded := 0, 0
			for _, e := range ev.Entries {
				if e.Scratched {
					continue
				}
				racing++
				if _, ok := v.settings.Seeds[e.ID]; ok {
					seeded++
				}
			}
			return ev.Class, fmt.Sprintf(common.HSCSeededFormat, entriesText(racing), seeded)
		},
		func(i int) { v.seedEvent = i; v.showSeedEvent() },
	)
	v.seedSplit.show(text.Wrapping(common.HSCSeedsEmpty))
	return container.NewBorder(text.NoteWrapping(common.HSCSeedsNote), nil, nil, nil, v.seedSplit.split)
}

// fillSeeds lists the downloaded regatta's events on the left and shows the
// chosen one's entries, with a seed field each, on the right.
func (v *hscView) fillSeeds() {
	if v.regatta == nil {
		v.seedSplit.list.UnselectAll()
		v.seedSplit.list.Refresh()
		v.seedSplit.show(text.Wrapping(common.HSCSeedsEmpty))
		return
	}
	if v.seedEvent >= len(v.regatta.Events) {
		v.seedEvent = 0
	}
	v.seedSplit.list.Refresh()
	v.seedSplit.list.Select(v.seedEvent) // shows it
	v.showSeedEvent()
}

// showSeedEvent fills the right pane with the chosen event's entries.
func (v *hscView) showSeedEvent() {
	if v.regatta == nil || v.seedEvent >= len(v.regatta.Events) {
		return
	}
	ev := v.regatta.Events[v.seedEvent]
	scratched := 0
	grid := container.NewGridWithColumns(3,
		text.BoldLabel(common.HSCSchoolHeader), text.BoldLabel(common.HSCStrokeHeader), text.BoldLabel(common.HSCSeedHeader))
	for _, e := range ev.Entries {
		school := e.School
		if v.schoolList != nil {
			if m := v.schoolList.Match(e.School); m.Known {
				school = m.School
			}
		}
		grid.Add(text.Truncating(school))
		grid.Add(text.Truncating(e.Stroke))
		if e.Scratched {
			scratched++
			grid.Add(text.Note(common.HSCScratched))
			continue
		}
		grid.Add(v.seedEntry(e.ID))
	}
	title := fmt.Sprintf(common.HSCEventTitleFormat, ev.Class, entriesText(len(ev.Entries)))
	if scratched > 0 {
		title = fmt.Sprintf(common.HSCEventScratchedFmt, ev.Class, entriesText(len(ev.Entries)), scratched)
	}
	v.seedSplit.show(container.NewVBox(text.BoldLabel(title), grid))
}

// seedEntry is one entry's seed field, saved for the regatta as it changes.
func (v *hscView) seedEntry(entryID int) *widget.Entry {
	e := widget.NewEntry()
	if s, ok := v.settings.Seeds[entryID]; ok {
		e.SetText(strconv.Itoa(s))
	}
	e.Validator = func(t string) error {
		_, _, err := parseSeed(t)
		return err
	}
	e.OnChanged = func(t string) {
		seed, set, err := parseSeed(t)
		if err != nil {
			return
		}
		if set {
			v.settings.Seeds[entryID] = seed
		} else {
			delete(v.settings.Seeds, entryID)
		}
		v.save()
		v.seedSplit.list.RefreshItem(v.seedEvent) // its seeded count
	}
	return e
}

// --- Format & Times tab -----------------------------------------------------

func (v *hscView) formatTab() fyne.CanvasObject {
	v.schoolLabel = text.Wrapping("")
	v.refreshSchoolLabel()
	choose := widget.NewButton(common.HSCSchoolListChoose, v.chooseSchoolList)

	v.split = widget.NewRadioGroup([]string{common.HSCFlights, common.HSCHeats}, nil)
	v.split.Horizontal = true
	v.petite = widget.NewCheck(common.HSCPetiteFinals, nil)
	v.firstStart = widget.NewEntry()
	v.firstStart.SetPlaceHolder(common.HSCFirstStartHint)
	v.center = widget.NewEntry()
	v.center.SetPlaceHolder(common.HSCCenterHint)

	v.schedule = newInfoBand()
	v.breaks = newGapRows(common.HSCBreaksLabel, common.HSCAddBreak, func(gs []hscGap) { v.settings.Breaks = gs; v.save() })
	v.centers = newGapRows(common.HSCCentersLabel, common.HSCAddCenter, func(gs []hscGap) { v.settings.Centers = gs; v.save() })
	v.loadFormatFields()

	// The schedule band stays pinned above the scrolling fields, so it is in
	// view whichever field is being changed.
	v.schedule.parent = container.NewBorder(v.schedule.band, nil, nil, nil, container.NewVScroll(container.NewVBox(
		text.BoldLabel(common.HSCSchoolListLabel),
		container.NewBorder(nil, nil, nil, choose, v.schoolLabel),
		widget.NewSeparator(),
		text.BoldLabel(common.HSCSplitLabel),
		v.split,
		v.petite,
		text.NoteWrapping(common.HSCSplitNote),
		widget.NewSeparator(),
		widget.NewForm(
			widget.NewFormItem(common.HSCFirstStartLabel, v.firstStart),
			widget.NewFormItem(common.HSCCenterLabel, v.center),
		),
		text.NoteWrapping(common.HSCTimesNote),
		v.breaks.content(),
		v.centers.content(),
	)))
	return v.schedule.parent
}

// loadFormatFields shows the current regatta's settings in the tab's fields.
// Handlers are detached while the fields are set, so loading saves nothing.
func (v *hscView) loadFormatFields() {
	if v.split == nil {
		return
	}
	v.split.OnChanged, v.petite.OnChanged = nil, nil
	v.firstStart.OnChanged, v.center.OnChanged = nil, nil

	s := v.settings
	v.split.SetSelected(splitLabel(s.Split))
	v.petite.SetChecked(s.PetiteFinals)
	v.enablePetite()
	v.firstStart.SetText(s.FirstStart)
	center := ""
	if s.Center > 0 {
		center = strconv.Itoa(s.Center)
	}
	v.center.SetText(center)
	v.breaks.set(s.Breaks)
	v.centers.set(s.Centers)

	v.split.OnChanged = v.onSplit
	v.petite.OnChanged = v.onPetite
	v.firstStart.OnChanged = v.onFirstStart
	v.center.OnChanged = v.onCenter
	v.refreshSchedule()
}

// refreshSchedule rebuilds the schedule readout from the current settings.
// It builds the draft each time; even a large regatta builds in well under
// a millisecond, so every keystroke can afford it.
func (v *hscView) refreshSchedule() {
	if v.schedule == nil {
		return
	}
	var d *hsc.Draft
	var err error
	if v.regatta != nil && v.settings.Split != "" {
		var opts hsc.Options
		if opts, err = settingsOptions(v.settings, nil); err == nil {
			var built hsc.Draft
			if built, err = hsc.Build(*v.regatta, opts); err == nil {
				d = &built
			} else {
				err = fmt.Errorf(common.HSCDraftFailedFormat, err)
			}
		}
	}
	v.schedule.show(scheduleTable(v.regatta, v.settings, d, err))
}

// infoBand is a pinned blue band at the top of a tab: either a message, or
// a table of three rows - heading, value, detail - with one column per
// fact. More facts widen it, scrolling sideways past the window, rather
// than make it taller.
type infoBand struct {
	box    *fyne.Container
	band   fyne.CanvasObject // the AccentBand around box, forcing its palette
	parent *fyne.Container   // the tab layout holding band, re-laid out when it changes height
	msg    string            // what's shown, for tests
	cols   []bandCol
}

func newInfoBand() *infoBand {
	b := &infoBand{box: container.NewStack()}
	b.band = uitheme.AccentBand(b.box, theme.Padding())
	return b
}

// show replaces the band's content with msg, or with cols when msg is "".
func (b *infoBand) show(msg string, cols []bandCol) {
	b.msg, b.cols = msg, cols
	b.box.RemoveAll()
	// The band forces its light-on-blue palette only on what it holds when
	// it is refreshed, so refresh it once the new labels are in; and its
	// height changes between a message and the table, so the tab around it
	// has to lay out again.
	defer func() {
		b.band.Refresh()
		if b.parent != nil {
			b.parent.Refresh()
		}
	}()
	if msg != "" {
		b.box.Add(text.Wrapping(msg))
		return
	}
	row := container.NewHBox()
	for i, c := range cols {
		if i > 0 {
			row.Add(widget.NewSeparator())
		}
		row.Add(container.NewVBox(text.BoldLabel(c.Head), widget.NewLabel(c.Value), text.Note(c.Detail)))
	}
	b.box.Add(container.NewHScroll(row))
}

func (v *hscView) onSplit(sel string) {
	v.settings.Split = splitValue(sel)
	v.enablePetite()
	v.save()
}

// enablePetite offers Petite Finals only with heats. Flights clear the
// choice, so going back to heats starts with it off.
func (v *hscView) enablePetite() {
	if v.settings.Split == hsc.SplitHeats {
		v.petite.Enable()
		return
	}
	v.settings.PetiteFinals = false
	if v.petite.Checked {
		handler := v.petite.OnChanged
		v.petite.OnChanged = nil
		v.petite.SetChecked(false)
		v.petite.OnChanged = handler
	}
	v.petite.Disable()
}

func (v *hscView) onPetite(on bool) {
	v.settings.PetiteFinals = on
	v.save()
}

func (v *hscView) onFirstStart(t string) {
	v.settings.FirstStart = strings.TrimSpace(t)
	v.save()
}

func (v *hscView) onCenter(t string) {
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || n < 1 {
		n = 0
	}
	v.settings.Center = n
	v.save()
}

func (v *hscView) refreshSchoolLabel() {
	if path := v.prefs.String(common.PrefHSCSchoolsPath); path != "" && v.schoolList != nil {
		v.schoolLabel.SetText(fmt.Sprintf(common.HSCSchoolListFormat, filepath.Base(path)))
		return
	}
	v.schoolLabel.SetText(common.HSCSchoolListNone)
}

func (v *hscView) chooseSchoolList() {
	d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil || rc == nil {
			return
		}
		path := rc.URI().Path()
		_ = rc.Close()
		list, err := schools.Load(path)
		if err != nil {
			dialog.ShowError(fmt.Errorf(common.HSCSchoolListBadFormat, err), v.r.window)
			return
		}
		v.schoolList = list
		v.prefs.SetString(common.PrefHSCSchoolsPath, path)
		v.refreshSchoolLabel()
		v.fillSeeds()
		v.draft = nil
	}, v.r.window)
	d.SetFilter(storage.NewExtensionFileFilter(common.HSCSchoolListExtensions))
	d.Show()
}

// save stores the current regatta's settings.
func (v *hscView) save() {
	saveHSCSettings(v.prefs, v.regattaKey, v.settings)
	v.draft = nil
	v.refreshSchedule()
}

// --- Draft tab --------------------------------------------------------------

func (v *hscView) draftTab() fyne.CanvasObject {
	v.draftBand = newInfoBand()
	v.draftBand.show(common.HSCDraftEmpty, nil)
	v.draftSplit = newEventSplit(
		func() int { return len(v.draftEvents) },
		func(i int) (string, string) {
			ev := v.draftEvents[i]
			nums := make([]int, len(ev.races))
			for k, r := range ev.races {
				nums[k] = r.Number
			}
			return ev.class, fmt.Sprintf(common.HSCEventRacesFormat, racesText(len(ev.races)), raceList(nums))
		},
		func(i int) { v.draftEvent = v.draftEvents[i].class; v.showDraftEvent(i) },
	)
	write := widget.NewButton(common.HSCWriteButton, v.write)
	write.Importance = widget.HighImportance

	// Races, boats and notes stay pinned above the events and their lanes.
	top := container.NewVBox(v.draftBand.band, container.NewHBox(write))
	v.draftBand.parent = container.NewBorder(top, nil, nil, nil, v.draftSplit.split)
	return v.draftBand.parent
}

// draftEvent is one event of the draft and its races, first round and
// later rounds alike.
type draftEvent struct {
	class string
	races []hsc.Race
}

// groupDraft gathers the draft's races by event, in the order each event
// first races.
func groupDraft(d *hsc.Draft) []draftEvent {
	var out []draftEvent
	at := map[string]int{}
	for _, r := range d.Races {
		i, ok := at[r.Class]
		if !ok {
			i = len(out)
			at[r.Class] = i
			out = append(out, draftEvent{class: r.Class})
		}
		out[i].races = append(out[i].races, r)
	}
	return out
}

// fillDraft lists the draft's events on the left, keeping the event on show
// if the new draft still has it.
func (v *hscView) fillDraft() {
	v.draftEvents = nil
	if v.draft != nil {
		v.draftEvents = groupDraft(v.draft)
	}
	v.draftSplit.list.Refresh()
	if len(v.draftEvents) == 0 {
		v.draftSplit.list.UnselectAll()
		v.draftSplit.show(nil)
		return
	}
	sel := 0
	for i, ev := range v.draftEvents {
		if ev.class == v.draftEvent {
			sel = i
		}
	}
	v.draftSplit.list.Select(sel)
	v.showDraftEvent(sel)
}

// showDraftEvent fills the right pane with an event's races, each with its
// six lanes: school, info and rower, as the sheet has them.
func (v *hscView) showDraftEvent(i int) {
	if i >= len(v.draftEvents) {
		return
	}
	box := container.NewVBox()
	for k, r := range v.draftEvents[i].races {
		if k > 0 {
			box.Add(widget.NewSeparator())
		}
		t := r.Time
		if t == "" {
			t = common.HSCNoTime
		}
		box.Add(text.BoldLabel(strings.TrimSpace(fmt.Sprintf(common.HSCRaceHeadFormat, r.Number, t, r.Flight))))
		if r.Progression != "" {
			box.Add(text.Note(r.Progression))
		}
		lanes := container.NewGridWithColumns(hsc.Lanes)
		for lane := 1; lane <= hsc.Lanes; lane++ {
			lanes.Add(text.BoldLabel(fmt.Sprintf(common.HSCLaneFormat, lane)))
		}
		for row := range 3 {
			for lane := 1; lane <= hsc.Lanes; lane++ {
				l := r.Lanes[lane]
				switch row {
				case 0:
					lanes.Add(text.Truncating(l.School))
				case 1:
					lanes.Add(text.Truncating(l.Info))
				default:
					lanes.Add(text.Note(l.Rower))
				}
			}
		}
		box.Add(lanes)
	}
	v.draftSplit.show(box)
}

// eventSplit is a list of events on the left and the chosen one's detail on
// the right, so a big regatta is one click per event instead of a long
// scroll.
type eventSplit struct {
	list   *widget.List
	detail *container.Scroll
	split  *container.Split
}

// newEventSplit builds the split. item gives an event's name and a line
// under it; selected is called when an event is chosen.
func newEventSplit(length func() int, item func(i int) (name, sub string), selected func(i int)) *eventSplit {
	s := &eventSplit{}
	s.list = widget.NewList(
		length,
		func() fyne.CanvasObject { return container.NewVBox(text.BoldLabel(""), text.Note("")) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= length() {
				return
			}
			name, sub := item(i)
			rows := o.(*fyne.Container).Objects
			rows[0].(*widget.Label).SetText(name)
			rows[1].(*widget.Label).SetText(sub)
		},
	)
	s.list.OnSelected = func(i widget.ListItemID) { selected(i) }
	s.detail = container.NewVScroll(text.Wrapping(common.HSCPickEvent))
	s.split = container.NewHSplit(s.list, s.detail)
	s.split.Offset = 0.3
	return s
}

// show puts o in the right pane, scrolled to the top; nil empties it.
func (s *eventSplit) show(o fyne.CanvasObject) {
	if o == nil {
		o = container.NewVBox()
	}
	s.detail.Content = o
	s.detail.ScrollToTop()
	s.detail.Refresh()
}

// build drafts the heat sheet from the download and the settings, or returns
// why it can't.
func (v *hscView) build() (*hsc.Draft, error) {
	if v.regatta == nil {
		return nil, fmt.Errorf("%s", common.HSCDraftEmpty)
	}
	if err := v.collectGaps(); err != nil {
		return nil, err
	}
	opts, err := settingsOptions(v.settings, v.schoolList)
	if err != nil {
		return nil, err
	}
	d, err := hsc.Build(*v.regatta, opts)
	if err != nil {
		return nil, fmt.Errorf(common.HSCDraftFailedFormat, err)
	}
	return &d, nil
}

// collectGaps reads the break and center-change rows into the settings.
func (v *hscView) collectGaps() error {
	if v.breaks == nil {
		return nil
	}
	b, err := v.breaks.read()
	if err != nil {
		return err
	}
	c, err := v.centers.read()
	if err != nil {
		return err
	}
	v.settings.Breaks, v.settings.Centers = b, c
	saveHSCSettings(v.prefs, v.regattaKey, v.settings)
	return nil
}

// preview builds the draft and shows its race list and notes. It runs
// whenever the Draft tab is opened and before a write; everything that
// changes the draft is edited on another tab, so no button is needed.
func (v *hscView) preview() {
	d, err := v.build()
	if err != nil {
		v.draft = nil
		v.draftBand.show(err.Error(), nil)
		v.fillDraft()
		return
	}
	v.draft = d
	v.draftBand.show("", draftTable(d))
	v.fillDraft()
}

// write builds the draft and saves it where the operator chooses.
func (v *hscView) write() {
	v.preview()
	if v.draft == nil {
		return
	}
	d := *v.draft
	save := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil || w == nil {
			return
		}
		name := w.URI().Name()
		werr := d.Write(w)
		if cerr := w.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			applog.Warn("heat sheet write failed", "component", "hsc", "error", werr)
			dialog.ShowError(fmt.Errorf(common.HSCSaveFailedFormat, werr), v.r.window)
			return
		}
		applog.Info("heat sheet written", "component", "hsc", "races", len(d.Races))
		dialog.ShowInformation(common.HSCSavedTitle, fmt.Sprintf(common.HSCSavedFormat, name, len(d.Races)), v.r.window)
	}, v.r.window)
	save.SetFileName(fmt.Sprintf(common.HSCFileNameFormat, d.Name))
	save.SetFilter(storage.NewExtensionFileFilter(common.HSCHeatSheetExtensions))
	save.Show()
}

// entriesText is "1 entry" or "N entries".
func entriesText(n int) string {
	if n == 1 {
		return common.HSCOneEntry
	}
	return fmt.Sprintf(common.HSCEntriesFormat, n)
}

// racesText is "1 race" or "N races".
func racesText(n int) string {
	if n == 1 {
		return common.HSCOneRace
	}
	return fmt.Sprintf(common.HSCRacesFormat, n)
}

// boatsText is "1 boat" or "N boats".
func boatsText(n int) string {
	if n == 1 {
		return common.HSCOneBoat
	}
	return fmt.Sprintf(common.HSCBoatsFormat, n)
}

// --- Break and center-change rows -------------------------------------------

// gapRows edits a list of "after race N, M minutes" rows: breaks, or center
// changes. onChange saves the rows that parse whenever one changes; read
// reports a row that doesn't, when the draft is built.
type gapRows struct {
	label    string
	onChange func([]hscGap)
	list     []gapRow
	rows     *fyne.Container
	box      *fyne.Container
}

// gapRow is one row's widgets.
type gapRow struct {
	row            fyne.CanvasObject
	after, minutes *widget.Entry
}

func newGapRows(label, addLabel string, onChange func([]hscGap)) *gapRows {
	g := &gapRows{label: label, onChange: onChange, rows: container.NewVBox()}
	add := widget.NewButton(addLabel, func() { g.addRow(hscGap{}); g.changed() })
	g.box = container.NewVBox(text.BoldLabel(label), g.rows, container.NewHBox(add))
	return g
}

func (g *gapRows) content() fyne.CanvasObject { return g.box }

// set replaces the rows with gs, without calling onChange.
func (g *gapRows) set(gs []hscGap) {
	g.rows.RemoveAll()
	g.list = nil
	for _, gap := range sortedGaps(gs) {
		g.addRow(gap)
	}
}

func (g *gapRows) addRow(gap hscGap) {
	r := gapRow{after: widget.NewEntry(), minutes: widget.NewEntry()}
	r.after.SetPlaceHolder(common.HSCAfterRaceHint)
	r.minutes.SetPlaceHolder(common.HSCMinutesHint)
	if gap.After > 0 {
		r.after.SetText(strconv.Itoa(gap.After))
	}
	if gap.Minutes > 0 {
		r.minutes.SetText(strconv.Itoa(gap.Minutes))
	}
	remove := widget.NewButton(common.HSCRemove, nil)
	r.row = container.NewBorder(nil, nil, nil, remove, container.NewGridWithColumns(2, r.after, r.minutes))
	remove.OnTapped = func() { g.remove(r.row) }
	r.after.OnChanged = func(string) { g.changed() }
	r.minutes.OnChanged = func(string) { g.changed() }
	g.list = append(g.list, r)
	g.rows.Add(r.row)
}

func (g *gapRows) remove(row fyne.CanvasObject) {
	for i, r := range g.list {
		if r.row == row {
			g.list = append(g.list[:i], g.list[i+1:]...)
			break
		}
	}
	g.rows.Remove(row)
	g.changed()
}

// read parses every row; a row with both fields blank is skipped.
func (g *gapRows) read() ([]hscGap, error) {
	var out []hscGap
	for _, r := range g.list {
		gap, ok, err := parseGap(g.label, r.after.Text, r.minutes.Text)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, gap)
		}
	}
	return out, nil
}

// changed saves whatever rows currently parse.
func (g *gapRows) changed() {
	if g.onChange == nil {
		return
	}
	var out []hscGap
	for _, r := range g.list {
		if gap, ok, err := parseGap(g.label, r.after.Text, r.minutes.Text); err == nil && ok {
			out = append(out, gap)
		}
	}
	g.onChange(out)
}
