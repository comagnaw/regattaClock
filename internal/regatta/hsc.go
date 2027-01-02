package regatta

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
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
// download, kept with its settings and placement in a draft file in the
// HSC's drafts folder, and exports heat sheets beside it. It starts by
// asking which regatta to work on (chooseRegatta); Cancel goes back to the
// persona picker.
func (r *Regatta) startHeatSheetCreator() {
	r.startHeatSheetCreatorWith(r.showPersonaPicker)
}

// startHeatSheetCreatorWith is startHeatSheetCreator, with back where the
// regatta dialog's Cancel goes: nil stays on the empty window (a host
// pinned to the HSC has no picker).
func (r *Regatta) startHeatSheetCreatorWith(back func()) {
	r.mode = modeHeatSheet
	r.window.SetMainMenu(r.makeMenu())
	r.heatSheet = newHSCView(r)
	// Clear the persona picker, grow the window, then build the tabs, and
	// only then show them. Shown first, the tabs
	// were laid out at the picker's size and again once the window grew;
	// and the picker, left in place while the window grew, stretched with
	// it. Either way the text looked mangled for a moment.
	r.window.SetContent(canvas.NewRectangle(theme.Color(theme.ColorNameBackground)))
	if size := r.window.Canvas().Size(); size.Height < hscHeight || size.Width < hscWidth {
		r.window.Resize(fyne.NewSize(max(size.Width, hscWidth), max(size.Height, hscHeight)))
	}
	content := r.heatSheet.content()
	r.window.SetContent(content)
	cancel := back
	if back != nil {
		cancel = func() { // leaving the HSC: the picker's own menu
			r.mode = modeUnset
			r.window.SetMainMenu(r.makeMenu())
			back()
		}
	}
	r.heatSheet.chooseRegatta(true, cancel)
	applog.Info("heat sheet creator opened", "component", "hsc")
}

// hscView is the Heat Sheet Creator's window: four tabs that follow the
// workflow - RegattaCentral, Seeds, Format & Times, Draft.
type hscView struct {
	r       *Regatta
	prefs   fyne.Preferences
	chooser *chooser // the regatta dialog on show, if any
	// hotDocks is the open Hot Docks window, or nil (hsc_hotdocks.go).
	hotDocks *hotDocksWindow

	// RegattaCentral tab.
	signInStatus   *widget.Label
	signInButton   *widget.Button
	signOutButton  *widget.Button
	regattaID      *widget.Entry
	downloadButton *widget.Button
	checkButton    *widget.Button // Check RC for changes...
	downloadStatus *notice

	// The draft file: the download, the settings and the placement. regatta
	// and settings are the file's, edited in place and saved as they change.
	file        *hsc.File
	filePath    string
	folder      string        // New Regatta...'s folder, until its first download
	folderLabel *widget.Label // the regatta folder, on the RegattaCentral tab
	// The draft bar, above the tabs: what is open, when it was saved, and
	// whether it still follows the settings.
	barName, barFile, barState *widget.Label
	barNames                   *fyne.Container // barName and barFile, laid out again as they change
	version                    *hsc.File       // the open version as saved: unsaved changes are the difference
	rebuilt                    rebuildMark     // the last rebuild, for the bar
	regatta                    *hsc.Regatta
	merged                     hsc.Regatta // the download with the write-ins, which regatta points at
	regattaKey                 string      // the RC regatta id regatta and settings belong to
	settings                   hscSettings
	schoolList                 *schools.List
	schoolLabel                *widget.Label

	// Seeds tab.
	seedSplit *eventSplit
	seedNote  *widget.Label
	seedTab   *fyne.Container // the Entries tab, laid out again when seedNote shows or hides
	seedEvent int             // the event on show, an index into regatta.Events
	// seedFind searches the crews; while it does, seedShown is the events
	// with a match (indexes into regatta.Events, else all of them), and
	// seedMatches what it found.
	seedFind *focusEntry
	// multiBoat are the entries whose school has more than one boat in
	// the event, and rcBoat each entry's letter from RC: the Entries tab's
	// Boat column.
	multiBoat    map[int]bool
	rcBoat       map[int]string
	entryClass   map[int]string    // each entry's event class, for its ranking
	seedFindLine *canvas.Rectangle // outlines the Find box while it searches
	seedShown    []int
	seedMatches  []entryMatch
	// seedRowBg is the highlight behind the entry row last worked on - its
	// seed field focused, or a box ticked - so the eye can follow it across
	// a wide window.
	seedRowBg *canvas.Rectangle

	// Format & Times tab.
	split      *widget.RadioGroup
	levelBox   *fyne.Container // Heats by level's tick boxes, shown with it
	levelGrid  *fyne.Container
	levelNote  *widget.Label
	placedNote *widget.Label // shown once the draft is built
	petite     *widget.Check
	layout     *widget.RadioGroup // race order layout
	recovery   *widget.Entry
	smallRace  *widget.Entry
	firstStart *widget.Entry
	center     *widget.Entry
	hotDock    *widget.Entry   // least minutes between races sharing a rower, cox or hull
	hullList   *fyne.Container // the shared hulls, each with Remove
	schedule   *infoBand       // the live schedule band
	formatNote *fyne.Container // notice strip over the Format & Times fields
	formatMsg  *widget.Label   // its text
	breaks     *gapRows
	centers    *gapRows

	// Draft tab.
	draftBand       *infoBand      // races, boats and notes
	newButton       *widget.Button // New...: an untitled draft from the settings
	exportButton    *widget.Button
	saveButton      *widget.Button // Save: back to the open version
	saveAsButton    *widget.Button // Save As...
	draftEvent      string         // the chosen race's class: its event's races are boxed
	draftRows       []draftRow     // the race-order view's lines
	draftRaceNum    int            // the race on show in the race-order view
	draftRunning    *draftList
	draftRunPane    fyne.CanvasObject // the running list under its lane headings
	draftCards      map[fyne.CanvasObject]*raceCard
	drag            *crewDrag // a crew being dragged in By race
	draftGoto       *widget.Entry
	draftRefs       map[int]string    // each race's advance rule with its target races
	draftBarRows    map[int]bool      // running-list rows given a break strip's height
	draftBarH       float32           // a break strip's height, measured once
	draftSelects    int               // running-list selections, to tell when Select did nothing
	draftFindTimer  *time.Timer       // the crew search waits for a pause in typing
	draftFindLine   *canvas.Rectangle // outlines the crew search while it filters
	draftLane       int               // the crew's lane chosen in draftRaceNum; 0 for none
	hotRaces        map[int]bool      // races in a hot dock, for the cards
	hotEntries      map[int]bool      // crews that need a hot dock, outlined on the cards
	edit            *editBar
	refitForm       func()         // re-sizes the open edit dialog to its content
	filter          draftFilter    // the running list's class and crew filters
	draftRaceFilter *widget.Button // Race: the class filter's menu
	draftFind       *widget.Entry  // the crew filter
	draft           *hsc.Draft

	tabs *container.AppTabs
}

func newHSCView(r *Regatta) *hscView {
	v := &hscView{r: r, prefs: r.App.Preferences(), drag: newCrewDrag()}
	v.regattaKey = strings.TrimSpace(v.prefs.String(common.PrefHSCRegattaID))
	v.settings = loadHSCSettings(v.prefs, "") // empty until a draft is open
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
		if t.Text == common.HSCTabSeeds {
			v.showSeedPane() // marks may have changed on the Draft tab
		}
	}
	// The wordmark and rule head the window as they head the other
	// personas' race tree, at the same size.
	header := container.NewVBox(
		container.New(
			layout.NewCustomPaddedLayout(viewMargin, 0, 0, 0),
			container.NewCenter(banner(treeWordmarkWidth, treeWordmarkHeight)),
		),
		uitheme.FullBleed(uitheme.Rule(treeRuleThickness, theme.ColorNameForeground)),
		text.Header2(common.HSCTitle),
	)
	return container.NewBorder(container.NewVBox(header, v.draftBar(), widget.NewSeparator()), nil, nil, nil, v.tabs)
}

// draftBar heads every tab: the regatta, the open version and whether it
// has unsaved changes and follows the settings - and the actions on the
// draft as a whole.
func (v *hscView) draftBar() fyne.CanvasObject {
	v.barName = text.BoldLabel("")
	v.barFile = text.Note("")
	// The state has a line of its own under the regatta and version, so a
	// long one ("... rebuilt 09:34:03, no change") never runs under the
	// buttons; past even that width it ends in an ellipsis.
	v.barState = text.NoteTruncating(common.HSCNoDraft)
	switchButton := widget.NewButton(common.HSCSwitchButton, v.switchRegatta)
	open := widget.NewButton(common.HSCOpenDraftButton, v.showOpen)
	v.newButton = widget.NewButton(common.HSCNewButton, v.startNew)
	v.saveButton = widget.NewButton(common.HSCSaveButton, v.saveDraft)
	v.saveAsButton = widget.NewButton(common.HSCSaveAsButton, func() { v.saveAsDialog(nil) })
	v.exportButton = widget.NewButton(common.HSCExportButton, v.export)
	v.exportButton.Importance = widget.HighImportance
	v.barNames = container.NewHBox(v.barName, v.barFile)
	// The buttons sit centred beside the two lines, not stretched to them.
	bar := container.NewBorder(nil, nil, nil,
		container.NewCenter(container.NewHBox(switchButton, open, v.newButton, v.saveButton, v.saveAsButton, v.exportButton)),
		tight(container.NewVBox(v.barNames, v.barState)))
	v.applyPlaced() // nothing to save or export until a draft is open
	return bar
}

// tight pulls a stack of labels together: each label pads itself top and
// bottom, so trimming half that off both ends of the stack keeps two lines
// close to one button's height.
func tight(o fyne.CanvasObject) fyne.CanvasObject {
	p := -theme.InnerPadding() / 2
	return container.New(layout.NewCustomPaddedLayout(p, p, 0, 0), o)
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
	v.checkButton = widget.NewButton(common.HSCCheckRC, v.checkRC)
	v.checkButton.Disable() // until a draft is open
	v.downloadStatus = newNotice(text.Wrapping, common.HSCNothingDownloaded)

	v.folderLabel = text.Wrapping("")
	v.refreshFolderLabel()

	// Two columns, as on Format & Times: RegattaCentral - sign in, then
	// download - and the regatta's folder beside it, to read: Switch
	// Regatta... chooses it. What each does is behind ?.
	rc := container.NewVBox(
		sectionHead(common.HSCRCSection),
		v.signInStatus,
		container.NewHBox(v.signInButton, v.signOutButton),
		widget.NewForm(widget.NewFormItem(common.HSCRegattaIDLabel,
			container.NewHBox(fixed(regattaIDWidth, v.regattaID), v.downloadButton))),
		container.NewHBox(v.checkButton),
		v.downloadStatus.box,
	)
	folder := container.NewVBox(
		sectionHead(common.HSCRegattaFolderLabel),
		v.folderLabel,
	)
	columns := container.NewGridWithColumns(2, rc, folder)
	return container.NewVScroll(sideMargins(container.NewBorder(nil, nil, nil,
		container.NewVBox(v.newHelpButton(v.showRCHelp)), columns)))
}

// sideMargins keeps a tab's fields and text off the tab bar above and the
// window's left and right edges, by the views' usual margin.
func sideMargins(o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(viewMargin, 0, viewMargin, viewMargin), o)
}

// sectionHead is a section heading over a column of fields, indented to
// line up with the labels under it.
func sectionHead(s string) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(0, 0, theme.InnerPadding(), 0), text.Header3Leading(s))
}

// regattaIDWidth is the RegattaCentral tab's regatta ID field.
const regattaIDWidth = 120

// refreshSignIn shows whether a sign-in is saved, and for whom.
func (v *hscView) refreshSignIn() {
	if dir := strings.TrimSpace(os.Getenv(HSCReplayEnv)); dir != "" {
		v.signInStatus.SetText(fmt.Sprintf(common.HSCReplayingFormat, dir))
		v.signOutButton.Disable()
		return
	}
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
				v.downloadStatus.Warn(fmt.Sprintf(common.HSCSignInFailedFormat, err))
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
		v.downloadStatus.Warn(common.HSCNeedRegattaID)
		return
	}
	sameDraft := v.file != nil && v.file.RegattaID == id
	if !sameDraft {
		if err := v.folderFor(id); err != nil {
			v.downloadStatus.Warn(err.Error())
			return
		}
	}
	c, err := newHSCClient()
	if err != nil {
		v.downloadStatus.Warn(common.HSCNeedSignIn)
		return
	}
	// The regatta open already: its changes, for the HSC to review - one
	// way in, so a download never overwrites their work.
	if sameDraft {
		v.checkRC()
		return
	}
	v.downloadButton.Disable()
	v.downloadStatus.SetText(common.HSCOverviewStarting)
	failed := func(err error) {
		applog.Warn("RegattaCentral download failed", "component", "hsc", "error", err)
		user, _ := secretstore.Get(regattacentral.SecretService, regattacentral.KeyUsername)
		v.downloadStatus.Warn(downloadErrorText(err, id, user))
		v.downloadButton.Enable()
	}
	// First the overview, one request, for the HSC to confirm it is the
	// regatta they mean; then the entries, one request an event.
	hscBackground(func() {
		ctx, cancel := context.WithTimeout(context.Background(), hscDownloadTimeout)
		defer cancel()
		bulk, events, err := fetchOverview(ctx, c, id)
		fyne.Do(func() {
			if err != nil {
				failed(err)
				return
			}
			v.confirmDownload(id, events, func() {
				v.downloadStatus.SetText(common.HSCDownloadStarting)
				hscBackground(func() {
					ctx, cancel := context.WithTimeout(context.Background(), hscDownloadTimeout)
					defer cancel()
					reg, err := downloadEntries(ctx, c, id, bulk, events, func(done, total int) {
						fyne.Do(func() { v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadingFormat, done, total)) })
					})
					fyne.Do(func() {
						if err != nil {
							failed(err)
							return
						}
						v.downloadButton.Enable()
						v.loaded(id, reg)
					})
				})
			}, func() {
				v.downloadStatus.SetText(common.HSCDownloadCancelled)
				v.downloadButton.Enable()
			})
		})
	})
}

// hscBackground runs the RegattaCentral download's slow work off the UI
// thread. Tests run it in step instead, so what it shows is there when
// they look.
var hscBackground = func(work func()) { go work() }

// confirmDownload shows a regatta's overview and asks before downloading
// its entries: the ID is a number, so this is where the HSC sees it is the
// regatta they mean.
func (v *hscView) confirmDownload(id string, r hsc.Regatta, yes, no func()) {
	body := container.NewVBox(
		text.NoteWrapping(fmt.Sprintf(common.HSCOverviewIntroFormat, id)),
		text.BoldLabel(r.Name),
		text.Wrapping(overviewText(r)),
	)
	d := dialog.NewCustomConfirm(common.HSCOverviewTitle, common.HSCOverviewConfirm, common.CancelButtonText, body,
		func(ok bool) {
			if ok {
				yes()
			} else {
				no()
			}
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// loaded takes a finished download into its draft: the open one when it is
// for the same regatta, the regatta's saved draft, or a new one. A built
// draft keeps its own download (see draftForDownload).
func (v *hscView) loaded(id string, reg hsc.Regatta) {
	folder := v.regattaFolder()
	f, path, applied, err := draftForDownload(v.prefs, folder, id, reg, time.Now(), v.file, v.filePath)
	if err != nil {
		applog.Warn("HSC draft couldn't be opened", "component", "hsc", "error", err)
		if errors.As(err, new(folderTakenError)) {
			v.downloadStatus.Warn(err.Error())
			return
		}
		v.downloadStatus.Warn(v.openError(err))
		return
	}
	events, entries, scratched := regattaCounts(reg)
	applog.Info("RegattaCentral regatta downloaded", "component", "hsc",
		"events", events, "entries", entries, "scratched", scratched, "applied", applied)
	status := fmt.Sprintf(common.HSCDownloadedFormat, reg.Name, events, entries, scratched, time.Now().Format("15:04"))
	if !applied {
		status += " " + common.HSCDownloadNotApplied
	}
	v.useDraft(f, path)
	if applied {
		v.downloadStatus.SetText(status)
	} else {
		v.downloadStatus.Warn(status)
	}
}

// useDraft makes f, saved at path, the open draft and shows it on every tab.
func (v *hscView) useDraft(f *hsc.File, path string) {
	v.file, v.filePath = f, path
	v.loadOpenVersion()
	if f.Settings.Seeds == nil {
		f.Settings.Seeds = map[int]int{}
	}
	if f.Settings.Center <= 0 {
		f.Settings.Center = hscDefaultCenter
	}
	// The unranked boats' random draw is made once per draft and kept, so
	// the preview, the build and every rebuild agree.
	drawn := f.Settings.Draw == 0
	if drawn {
		f.Settings.Draw = newDraw()
	}
	v.merged = f.Entries() // RC's download, with the write-ins joined
	v.regatta = &v.merged
	v.regattaKey = f.RegattaID
	v.settings = f.Settings
	v.prefs.SetString(common.PrefHSCRegattaID, f.RegattaID)
	v.prefs.SetString(hscKey(common.PrefHSCDraftPath), path)
	if drawn {
		v.writeFile()
	}
	if v.regattaID != nil {
		v.regattaID.SetText(f.RegattaID)
	}
	v.draft = nil
	v.rebuilt = rebuildMark{}
	v.refreshFolderLabel() // the regatta folder is the draft's
	v.loadFormatFields()
	v.fillSeeds()
	if f.Placed == nil {
		v.autoBuild()
	}
	v.applyPlaced()
	v.writeFile()
	// Open... is on every tab now, the Draft tab included: show the draft
	// just opened there, not the one before it.
	v.refreshSchedule()
	if v.draftBand != nil {
		v.draftRaceNum, v.draftLane = 0, 0
		v.preview()
		v.refreshEditBar()
	}
}

// autoBuild builds the draft again from the settings while it still
// follows them - built by the window, not edited by hand or exported since
// - so a ranking or format change shows at once. A draft that can't be
// built yet (flights or heats not chosen) is left unbuilt; the Draft band
// says why. It notes the time when the races came out different.
func (v *hscView) autoBuild() {
	if v.file == nil || v.kept() {
		return
	}
	if err := v.collectGaps(); err != nil {
		return
	}
	v.file.Settings = v.settings
	before := v.file.Placed
	if err := v.file.Build(v.schoolList, time.Now()); err != nil {
		v.file.Placed = nil
		return
	}
	v.file.Placed.Auto = true
	v.rebuilt = markRebuild(before, v.file.Placed, time.Now())
}

// kept reports whether the draft's placement is kept as it is: edited by
// hand or exported since it was built. A kept draft is built again only
// when the HSC says so.
func (v *hscView) kept() bool {
	return v.file != nil && v.file.Placed != nil && !v.file.Placed.Auto
}

// writeFile saves the open draft with the window's settings.
func (v *hscView) writeFile() {
	if v.file == nil {
		return
	}
	v.file.Settings = v.settings
	if err := v.file.SaveFile(v.filePath); err != nil {
		applog.Warn("HSC draft save failed", "component", "hsc", "error", err)
		if v.barState != nil {
			v.barState.SetText(fmt.Sprintf(common.HSCDraftSaveFailedFormat, err))
		}
		return
	}
	v.refreshDraftStatus()
}

// refreshDraftStatus shows on the draft bar which draft is open, when it
// was saved, and whether it follows the settings.
func (v *hscView) refreshDraftStatus() {
	if v.barState == nil {
		return
	}
	if v.file == nil {
		v.barName.SetText("")
		v.barFile.SetText("")
		v.barState.SetText(common.HSCNoDraft)
		return
	}
	v.barName.SetText(v.file.Regatta.Name)
	name := v.file.Open
	if name == "" {
		name = common.HSCUntitled
	}
	v.barFile.SetText(name)
	v.barNames.Refresh() // the name's width changed; move the version along
	unsaved := v.unsavedChanges()
	v.barState.SetText(draftBarState(v.file.Placed, v.file.Open != "", unsaved, v.rebuilt))
	if v.saveButton != nil {
		if unsaved {
			v.saveButton.Enable()
		} else {
			v.saveButton.Disable()
		}
	}
}

// openError is the message for a draft that couldn't be opened.
func (v *hscView) openError(err error) string {
	if errors.Is(err, hsc.ErrNewerFile) {
		return common.HSCDraftNewerFile
	}
	return fmt.Sprintf(common.HSCDraftOpenFailedFormat, err)
}

// openFile shows a draft opened from disk, with what its download held. A
// version file (from Browse, or left open by an older regattaClock) is
// opened in its regatta's draft, asking first about that draft's unsaved
// changes.
func (v *hscView) openFile(f *hsc.File, path string) {
	if f.Copy != "" {
		draft, draftPath, err := draftOfVersion(f, path)
		if err != nil {
			dialog.ShowError(errors.New(v.openError(err)), v.r.window)
			return
		}
		v.openFile(draft, draftPath)
		v.askSave(func() { v.openVersion(path) })
		return
	}
	v.useDraft(f, path)
	events, entries, scratched := regattaCounts(f.Regatta)
	v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadedFormat,
		f.Regatta.Name, events, entries, scratched, f.Downloaded.Local().Format(common.HSCWhenFormat)))
}

// openDraft lets the HSC open a saved draft, starting in the drafts folder.
func (v *hscView) openDraft() {
	d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil || rc == nil {
			return
		}
		path := rc.URI().Path()
		_ = rc.Close()
		f, err := hsc.LoadFile(path)
		if err != nil {
			dialog.ShowError(errors.New(v.openError(err)), v.r.window)
			return
		}
		v.openFile(f, path)
	}, v.r.window)
	d.SetFilter(storage.NewExtensionFileFilter(common.HSCDraftExtensions))
	if folder := v.regattaFolder(); folder != "" {
		if l, err := storage.ListerForURI(storage.NewFileURI(folder)); err == nil {
			d.SetLocation(l)
		}
	}
	d.Show()
}

// folderFor says why regatta id can't be downloaded into the regatta
// folder: there is none, or it holds another regatta (one per folder).
func (v *hscView) folderFor(id string) error {
	folder := v.regattaFolder()
	if folder == "" {
		return errors.New(common.HSCNeedRegattaFolder)
	}
	if v.file != nil && v.file.RegattaID != id {
		return folderTakenError{v.file.Regatta.Name}
	}
	for _, d := range folderDrafts(folder) {
		if d.file.RegattaID != id {
			return folderTakenError{d.file.Regatta.Name}
		}
	}
	return nil
}

func (v *hscView) refreshFolderLabel() {
	if v.folderLabel == nil {
		return
	}
	if folder := v.regattaFolder(); folder != "" {
		v.folderLabel.SetText(folder)
		return
	}
	v.folderLabel.SetText(common.HSCRegattaFolderNone)
}

// applyPlaced shows whether the draft is built: once it is, the choices
// that would move boats (flights or heats, Petite Finals, seeds) are
// locked until the HSC rebuilds, and the Draft tab offers a rebuild.
func (v *hscView) applyPlaced() {
	placed := v.kept()
	// The format stays open on a kept draft: changing it asks, then
	// rebuilds (onSplit, onPetite).
	if v.split != nil {
		if placed {
			v.placedNote.Show()
		} else {
			v.placedNote.Hide()
		}
	}
	if v.seedNote != nil {
		// What a ranking change does is in the ? help; the tab says so
		// only once it no longer moves boats.
		if placed != v.seedNote.Visible() {
			if placed {
				v.seedNote.Show()
			} else {
				v.seedNote.Hide()
			}
			v.seedTab.Refresh() // the note's line comes and goes
		}
		v.showSeedEvent()
	}
	if v.checkButton != nil {
		if v.file == nil {
			v.checkButton.Disable()
		} else {
			v.checkButton.Enable()
		}
	}
	if v.exportButton != nil {
		for _, b := range []*widget.Button{v.exportButton, v.saveButton, v.saveAsButton} {
			if v.file == nil {
				b.Disable()
			} else {
				b.Enable()
			}
		}
	}
	if v.newButton != nil {
		if v.file == nil {
			v.newButton.Disable()
		} else {
			v.newButton.Enable()
		}
	}
	v.refreshDraftStatus()
}

// --- Seeds tab --------------------------------------------------------------

func (v *hscView) seedsTab() fyne.CanvasObject {
	v.seedSplit = newEventSplit(
		func() int {
			if v.regatta == nil {
				return 0
			}
			return len(v.seedShown)
		},
		func(i int) (string, string) {
			ev := v.regatta.Events[v.seedShown[i]]
			if v.seedMatches != nil {
				n := 0
				for _, m := range v.seedMatches {
					if m.event == v.seedShown[i] {
						n++
					}
				}
				return ev.Class, matchesText(n)
			}
			racing, seeded := 0, 0
			for _, e := range ev.Entries {
				if e.Scratched {
					continue
				}
				racing++
				if _, ok := v.settings.Seeds[e.ID]; ok && !v.settings.Exhibition[e.ID] {
					seeded++ // an exhibition crew's ranking is off
				}
			}
			if !v.rankable(ev.Class) {
				return ev.Class, entriesText(racing) // a flight event isn't ranked
			}
			return ev.Class, fmt.Sprintf(common.HSCSeededFormat, entriesText(racing), seeded)
		},
		// An event with no crew racing - none entered, or all scratched -
		// is greyed: nothing in it is placed.
		func(i int) bool {
			if v.seedMatches != nil {
				return false
			}
			for _, e := range v.regatta.Events[v.seedShown[i]].Entries {
				if !e.Scratched {
					return false
				}
			}
			return true
		},
		func(i int) {
			if i < len(v.seedShown) {
				v.seedEvent = v.seedShown[i]
				v.showSeedEvent()
			}
		},
	)
	v.seedSplit.show(text.Wrapping(common.HSCSeedsEmpty))
	v.seedNote = text.NoteWrapping(common.HSCSeedsPlacedNote)
	v.seedNote.Hide()
	v.seedFind = newFocusEntry(nil)
	v.seedFind.SetPlaceHolder(common.HSCFindPlaceholder)
	v.seedFind.ActionItem = widget.NewButtonWithIcon("", theme.CancelIcon(), func() { v.seedFind.SetText("") })
	v.seedFind.OnChanged = func(t string) {
		v.fillSeeds()
		showFindLine(v.seedFindLine, findActive(t))
	}
	v.seedFindLine = newFindLine()
	find := container.NewBorder(nil, nil, nil, v.newHelpButton(v.showEntriesHelp), container.NewStack(v.seedFind, v.seedFindLine))
	v.seedTab = container.NewBorder(container.NewVBox(v.seedNote, find), nil, nil, nil, v.seedSplit.split)
	// Find and the event list run to the tab's top and left edges; the
	// entries have a margin above them and between them and the list (see
	// newEventSplit), and the tab one on the right.
	return container.New(layout.NewCustomPaddedLayout(0, 0, 0, viewMargin), v.seedTab)
}

// sheetSchool is the heat sheet's name for an RC school, from the school
// list when it knows it.
func (v *hscView) sheetSchool(rcName string) string {
	if v.schoolList != nil {
		if m := v.schoolList.Match(rcName); m.Known {
			return m.School
		}
	}
	return rcName
}

// fillSeeds lists the downloaded regatta's events on the left and shows the
// chosen one's entries, with a seed field each, on the right.
// While a search is on, the list narrows to the events with a match and
// the right pane lists the matches.
func (v *hscView) fillSeeds() {
	v.seedShown, v.seedMatches = nil, nil
	v.multiBoat, v.rcBoat, v.entryClass = nil, map[int]string{}, map[int]string{}
	if v.regatta != nil {
		v.multiBoat = hsc.MultiBoat(*v.regatta, v.schoolList)
		for _, ev := range v.regatta.Events {
			for _, e := range ev.Entries {
				v.rcBoat[e.ID] = e.Boat
				v.entryClass[e.ID] = ev.Class
			}
		}
	}
	if v.regatta == nil {
		v.seedSplit.list.UnselectAll()
		v.seedSplit.list.Refresh()
		v.seedSplit.show(text.Wrapping(common.HSCSeedsEmpty))
		v.chainSeeds(nil)
		return
	}
	if v.seedEvent >= len(v.regatta.Events) {
		v.seedEvent = 0
	}
	query := ""
	if v.seedFind != nil {
		query = v.seedFind.Text
	}
	if findActive(query) {
		v.seedMatches = findEntries(v.regatta.Events, v.sheetSchool, query)
		if v.seedMatches == nil {
			v.seedMatches = []entryMatch{} // searching, with nothing found
		}
		for _, m := range v.seedMatches {
			if n := len(v.seedShown); n == 0 || v.seedShown[n-1] != m.event {
				v.seedShown = append(v.seedShown, m.event)
			}
		}
	} else {
		for i := range v.regatta.Events {
			v.seedShown = append(v.seedShown, i)
		}
	}
	v.seedSplit.list.Refresh()
	v.seedSplit.fit()
	if v.seedMatches != nil {
		v.seedSplit.list.UnselectAll()
		v.showMatches(query)
		return
	}
	v.seedSplit.list.Select(v.seedEvent) // shows it
	v.showSeedEvent()
}

// showSeedPane redraws the right pane as it is: the matches, or the event.
func (v *hscView) showSeedPane() {
	if v.regatta == nil || v.seedSplit == nil {
		return
	}
	if v.seedMatches != nil {
		v.fillSeeds()
		return
	}
	v.showSeedEvent()
}

// showMatches lists the crews a search found, across events, each with
// its controls as in an event's list - up to findMax of them.
func (v *hscView) showMatches(query string) {
	query = strings.TrimSpace(query)
	if len(v.seedMatches) == 0 {
		v.seedSplit.show(text.Wrapping(fmt.Sprintf(common.HSCNoMatchesFormat, query)))
		v.chainSeeds(nil)
		return
	}
	ctlSize := v.entryControls(0).MinSize()
	row := func(a, b, c, d fyne.CanvasObject) fyne.CanvasObject {
		return container.NewBorder(nil, nil, nil, container.NewGridWrap(ctlSize, d), container.NewGridWithColumns(3, a, b, c))
	}
	rows := container.NewVBox(row(text.BoldLabel(common.HSCClassHeader), text.BoldLabel(common.HSCSchoolHeader),
		text.BoldLabel(common.HSCStrokeHeader), controlsHeader()))
	shown := v.seedMatches
	if len(shown) > findMax {
		shown = shown[:findMax]
	}
	var seeds []*focusEntry
	for _, m := range shown {
		bg := entryRowBg()
		ctl := fyne.CanvasObject(text.Note(common.HSCScratched))
		if !m.entry.Scratched {
			ctl = v.entryControlsFor(m.entry.ID, func() { v.highlightSeedRow(bg) })
			seeds = append(seeds, seedOf(ctl))
		}
		// The text the search found is drawn in amber, as on the Draft tab.
		cells := make([]fyne.CanvasObject, 3)
		for i, s := range []string{v.regatta.Events[m.event].Class, m.school, m.entry.Stroke} {
			l := text.Truncating(s)
			if foundIn(s, query) {
				l.Importance = widget.WarningImportance
			}
			cells[i] = l
		}
		rows.Add(container.NewStack(bg, row(cells[0], cells[1], cells[2], ctl)))
	}
	title := fmt.Sprintf(common.HSCMatchesTitleFmt, matchesText(len(v.seedMatches)), query)
	if len(v.seedMatches) > findMax {
		title = fmt.Sprintf(common.HSCMatchesCappedFmt, findMax, len(v.seedMatches), query)
	}
	v.seedSplit.show(container.NewVBox(sectionHead(title), rows)) // headed as the other tabs' sections are
	v.chainSeeds(seeds)
}

// showSeedEvent fills the right pane with the chosen event's entries.
func (v *hscView) showSeedEvent() {
	if v.regatta == nil || v.seedEvent >= len(v.regatta.Events) {
		return
	}
	ev := v.regatta.Events[v.seedEvent]
	scratched := 0
	// School and stroke are as wide as the regatta's longest (so the
	// columns hold still from event to event), with a margin; the controls
	// follow straight after, under their headings.
	ctlSize := v.entryControls(0).MinSize()
	schoolW, strokeW := v.entryColumnWidths()
	row := func(a, b, c fyne.CanvasObject) fyne.CanvasObject {
		return container.NewHBox(fixed(schoolW, a), fixed(strokeW, b), container.NewGridWrap(ctlSize, c))
	}
	rows := container.NewVBox(row(text.BoldLabel(common.HSCSchoolHeader), text.BoldLabel(common.HSCStrokeHeader), controlsHeader()))
	var seeds []*focusEntry
	for _, e := range sortedEntries(ev.Entries, v.sheetSchool) {
		school := v.sheetSchool(e.School)
		bg := entryRowBg()
		ctl := fyne.CanvasObject(text.Note(common.HSCScratched))
		if e.Scratched {
			scratched++
		} else {
			ctl = v.entryControlsFor(e.ID, func() { v.highlightSeedRow(bg) })
			seeds = append(seeds, seedOf(ctl))
		}
		line := row(text.Truncating(school), text.Truncating(e.Stroke), ctl)
		if hsc.IsWriteIn(e.ID) {
			line = container.NewHBox(line, v.writeInTools(ev.ID, e.ID))
		}
		rows.Add(container.NewStack(bg, line))
	}
	title := fmt.Sprintf(common.HSCEventTitleFormat, ev.Class, entriesText(len(ev.Entries)))
	if scratched > 0 {
		title = fmt.Sprintf(common.HSCEventScratchedFmt, ev.Class, entriesText(len(ev.Entries)), scratched)
	}
	add := widget.NewButtonWithIcon(common.HSCAddWriteIn, theme.ContentAddIcon(), func() { v.writeInDialog(ev.ID, 0) })
	v.seedSplit.show(container.NewVBox(sectionHead(title), rows, container.NewHBox(add))) // headed as the other tabs' sections are
	v.chainSeeds(seeds)
}

// entryColumnMax caps the School and Stroke columns: a longer name is
// truncated.
const entryColumnMax = 320

// entryColumnMargin is the room left after the longest name in a column.
const entryColumnMargin = 24

// entryColumnWidths are the Entries tab's School and Stroke column widths:
// the regatta's longest school (as printed) and stroke, or the heading,
// plus a margin, each at most entryColumnMax.
func (v *hscView) entryColumnWidths() (school, stroke float32) {
	measure := func(s string, bold bool) float32 {
		return fyne.MeasureText(s, theme.TextSize(), fyne.TextStyle{Bold: bold}).Width + 2*theme.InnerPadding()
	}
	school, stroke = measure(common.HSCSchoolHeader, true), measure(common.HSCStrokeHeader, true)
	if v.regatta != nil {
		for _, ev := range v.regatta.Events {
			for _, e := range ev.Entries {
				school = max(school, measure(v.sheetSchool(e.School), false))
				stroke = max(stroke, measure(e.Stroke, false))
			}
		}
	}
	return min(school+entryColumnMargin, entryColumnMax), min(stroke+entryColumnMargin, entryColumnMax)
}

// entryRowBg is an entry row's highlight, clear until the row is worked on.
func entryRowBg() *canvas.Rectangle {
	return canvas.NewRectangle(color.Transparent)
}

// highlightSeedRow moves the entry-row highlight to bg.
func (v *hscView) highlightSeedRow(bg *canvas.Rectangle) {
	if v.seedRowBg == bg {
		return
	}
	if v.seedRowBg != nil {
		v.seedRowBg.FillColor = color.Transparent
		v.seedRowBg.Refresh()
	}
	v.seedRowBg = bg
	bg.FillColor = uitheme.Color(theme.ColorNameSelection)
	bg.Refresh()
}

// focusEntry is an Entry that says when it gains focus - clicked or
// tabbed into - and hands the Up and Down arrows to onUp and onDown, when
// set, to move between rows.
type focusEntry struct {
	widget.Entry
	onFocus      func()
	onUp, onDown func()
}

// TypedKey moves to the row above or below on Up or Down; other keys edit
// the field as usual.
func (e *focusEntry) TypedKey(k *fyne.KeyEvent) {
	switch {
	case k.Name == fyne.KeyUp && e.onUp != nil:
		e.onUp()
	case k.Name == fyne.KeyDown && e.onDown != nil:
		e.onDown()
	default:
		e.Entry.TypedKey(k)
	}
}

// chainSeeds links the seed fields of the rows on show, top to bottom: Up
// and Down move to the field above or below, and Enter to the one below,
// each brought into view; the last stays put. Down or Enter in the Find
// box goes to the first, and Up from the first back to the Find box.
func (v *hscView) chainSeeds(seeds []*focusEntry) {
	focus := func(i int) func() {
		return func() {
			if i == -1 && v.seedFind != nil {
				v.r.window.Canvas().Focus(v.seedFind)
				return
			}
			if i < 0 || i >= len(seeds) {
				return
			}
			v.r.window.Canvas().Focus(seeds[i])
			if i == 0 { // the top: the title and headings come back too
				v.seedSplit.detail.ScrollToTop()
				return
			}
			scrollIntoView(v.seedSplit.detail, seeds[i])
		}
	}
	for i, s := range seeds {
		s.onUp, s.onDown = focus(i-1), focus(i+1)
		s.OnSubmitted = func(string) { focus(i + 1)() }
	}
	if v.seedFind != nil {
		v.seedFind.onDown = focus(0)
		v.seedFind.OnSubmitted = func(string) { focus(0)() }
	}
}

// scrollIntoView scrolls s, if need be, so o is in view.
func scrollIntoView(s *container.Scroll, o fyne.CanvasObject) {
	d := fyne.CurrentApp().Driver()
	top := d.AbsolutePositionForObject(o).Y - d.AbsolutePositionForObject(s).Y
	bottom := top + o.Size().Height
	switch {
	case top < 0:
		s.Offset.Y += top
	case bottom > s.Size().Height:
		s.Offset.Y += bottom - s.Size().Height
	default:
		return
	}
	s.Offset.Y = max(s.Offset.Y, 0)
	s.Refresh()
}

// seedOf is the ranking field in an entry's controls: after the Boat
// slot.
func seedOf(controls fyne.CanvasObject) *focusEntry {
	return controls.(*fyne.Container).Objects[1].(*fyne.Container).Objects[0].(*focusEntry)
}

func newFocusEntry(onFocus func()) *focusEntry {
	e := &focusEntry{onFocus: onFocus}
	e.ExtendBaseWidget(e)
	return e
}

// FocusGained tells onFocus, then focuses the field as usual.
func (e *focusEntry) FocusGained() {
	if e.onFocus != nil {
		e.onFocus()
	}
	e.Entry.FocusGained()
}

// seedEntry is one entry's seed field, saved for the regatta as it changes.
func (v *hscView) seedEntry(entryID int) *focusEntry {
	return v.seedEntryFor(entryID, nil)
}

// seedEntryFor is seedEntry, calling onFocus when the field gains focus.
func (v *hscView) seedEntryFor(entryID int, onFocus func()) *focusEntry {
	e := newFocusEntry(onFocus)
	if s, ok := v.settings.Seeds[entryID]; ok {
		e.SetText(strconv.Itoa(s))
	}
	if !v.rankable(v.entryClass[entryID]) || v.settings.Exhibition[entryID] {
		e.Disable() // flights aren't ranked; an exhibition crew seeds last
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
		v.seedSplit.list.Refresh() // the event's seeded count
	}
	return e
}

// entryControls is an entry's row of controls: its seed, and the
// Exhibition and Scratched toggles, each saved as it changes.
func (v *hscView) entryControls(entryID int) fyne.CanvasObject {
	return v.entryControlsFor(entryID, nil)
}

// entryControlsFor is entryControls, calling worked when the seed field
// gains focus or a box is ticked or unticked: the row is being worked on.
func (v *hscView) entryControlsFor(entryID int, worked func()) fyne.CanvasObject {
	if worked == nil {
		worked = func() {}
	}
	seed := v.seedEntryFor(entryID, worked)
	seedBox := container.NewGridWrap(fyne.NewSize(seedFieldWidth, seed.MinSize().Height), seed)
	// The Boat letter, for a school with more than one boat in the event;
	// a blank of the same width otherwise, so the column lines up.
	boat := fyne.CanvasObject(canvas.NewRectangle(color.Transparent))
	if v.multiBoat[entryID] {
		sel := widget.NewSelect(hsc.BoatLetters, nil)
		sel.PlaceHolder = " "
		cur := v.rcBoat[entryID]
		if o := v.settings.Boats[entryID]; o != "" {
			cur = o
		}
		sel.SetSelected(cur)
		sel.OnChanged = func(s string) { worked(); v.setBoat(entryID, s) }
		boat = sel
	}
	exh := widget.NewCheck(common.HSCExhibitionToggle, nil)
	exh.SetChecked(v.settings.Exhibition[entryID])
	exh.OnChanged = func(on bool) {
		worked()
		v.markEntry(&v.settings.Exhibition, entryID, on)
		// An exhibition crew is seeded last, so its ranking is off while
		// it's ticked; the number is kept for when it's cleared.
		if on || !v.rankable(v.entryClass[entryID]) {
			seed.Disable()
		} else {
			seed.Enable()
		}
		if v.seedSplit != nil {
			v.seedSplit.list.Refresh() // the event's ranked count
		}
	}
	scr := widget.NewCheck(common.HSCScratchedToggle, nil)
	scr.SetChecked(v.settings.Scratched[entryID])
	scr.OnChanged = func(on bool) { worked(); v.markEntry(&v.settings.Scratched, entryID, on) }
	return container.NewHBox(fixed(boatFieldWidth, boat), seedBox, exh, scr)
}

// boatFieldWidth fits a one-letter dropdown.
const boatFieldWidth = 64

// controlsHeader heads the entry controls: Boat over the letters, Ranking
// over the ranking fields.
func controlsHeader() fyne.CanvasObject {
	return container.NewHBox(fixed(boatFieldWidth, text.BoldLabel(common.HSCBoatHeader)), text.BoldLabel(common.HSCSeedHeader))
}

// setBoat saves an entry's boat letter: a letter other than RC's is kept
// in the settings; RC's own clears the HSC's.
func (v *hscView) setBoat(entryID int, letter string) {
	if letter == v.rcBoat[entryID] {
		delete(v.settings.Boats, entryID)
	} else {
		if v.settings.Boats == nil {
			v.settings.Boats = map[int]string{}
		}
		v.settings.Boats[entryID] = letter
	}
	v.save()
}

// seedFieldWidth fits a seed of three digits beside the field's
// validation mark.
const seedFieldWidth = 84

// markEntry sets or clears one entry's mark and saves.
func (v *hscView) markEntry(marks *map[int]bool, entryID int, on bool) {
	if *marks == nil {
		*marks = map[int]bool{}
	}
	if on {
		(*marks)[entryID] = true
	} else {
		delete(*marks, entryID)
	}
	if !on && marks == &v.settings.Scratched && v.file != nil {
		// A crew whose race was removed while it was scratched waits in
		// Unplaced again.
		v.file.Settings = v.settings
		v.file.Unscratched(entryID, v.schoolList)
	}
	v.save()
}

// --- Format & Times tab -----------------------------------------------------

func (v *hscView) formatTab() fyne.CanvasObject {
	v.schoolLabel = text.Wrapping("")
	v.refreshSchoolLabel()
	choose := widget.NewButton(common.HSCSchoolListChoose, v.chooseSchoolList)
	redraw := widget.NewButton(common.HSCRedraw, v.redraw)

	v.split = widget.NewRadioGroup([]string{common.HSCFlights, common.HSCHeats, common.HSCHeatsByLevel}, nil)
	v.levelGrid = container.NewGridWithColumns(4)
	v.levelNote = text.NoteWrapping("")
	v.levelBox = container.NewVBox(text.BoldLabel(common.HSCHeatLevelsLabel), v.levelGrid, v.levelNote)
	v.levelBox.Hide()
	v.petite = widget.NewCheck(common.HSCPetiteFinals, nil)
	v.layout = widget.NewRadioGroup([]string{common.HSCLayoutRC, common.HSCLayoutSmall, common.HSCLayoutLongest, common.HSCLayoutHeats}, nil)
	v.layout.Required = true
	v.placedNote = text.NoteWrapping(common.HSCFormatPlacedNote)
	v.placedNote.Hide()
	v.firstStart = widget.NewEntry()
	v.firstStart.SetPlaceHolder(common.HSCFirstStartHint)
	v.center = widget.NewEntry()
	v.center.SetPlaceHolder(common.HSCCenterHint)
	v.hotDock = widget.NewEntry()
	v.hotDock.SetPlaceHolder(common.HSCHotDockHint)
	v.recovery = widget.NewEntry()
	v.recovery.SetPlaceHolder(common.HSCRecoveryHint)
	v.smallRace = widget.NewEntry()
	v.smallRace.SetPlaceHolder(common.HSCSmallRaceHint)
	v.hullList = container.NewVBox()

	v.schedule = newInfoColumn()
	v.formatMsg = text.Wrapping("")
	v.formatNote = uitheme.CautionStrip(container.NewPadded(v.formatMsg))
	v.formatNote.Hide()
	v.breaks = newGapRows(common.HSCBreaksLabel, common.HSCAddBreak, func(gs []hscGap) { v.settings.Breaks = gs; v.save() })
	v.centers = newGapRows(common.HSCCentersLabel, common.HSCAddCenter, func(gs []hscGap) { v.settings.Centers = gs; v.save() })
	v.loadFormatFields()

	// Three columns - Format, Times, Accommodations - each field only as
	// wide as its value, so the tab fits the window without scrolling; what
	// each does is behind ?. The schedule runs down the left beside them.
	minutes := func(e *widget.Entry) fyne.CanvasObject {
		return container.NewHBox(fixed(shortFieldWidth, e), widget.NewLabel(common.HSCMinutesUnit))
	}
	format := container.NewVBox(
		sectionHead(common.HSCFormatSection),
		text.BoldLabel(common.HSCSplitLabel),
		v.split,
		v.levelBox,
		v.petite,
		text.BoldLabel(common.HSCLayoutLabel),
		v.layout,
		v.placedNote,
		container.NewHBox(redraw),
		widget.NewSeparator(),
		text.BoldLabel(common.HSCSchoolListLabel),
		container.NewBorder(nil, nil, nil, choose, v.schoolLabel),
	)
	times := container.NewVBox(
		sectionHead(common.HSCTimesSection),
		widget.NewForm(
			widget.NewFormItem(common.HSCFirstStartLabel, container.NewHBox(fixed(timeFieldWidth, v.firstStart))),
			widget.NewFormItem(common.HSCCenterLabel, minutes(v.center)),
		),
		v.breaks.content(),
		v.centers.content(),
	)
	accommodations := container.NewVBox(
		sectionHead(common.HSCAccommodationsLabel),
		widget.NewForm(
			widget.NewFormItem(common.HSCHotDockLabel, minutes(v.hotDock)),
			widget.NewFormItem(common.HSCRecoveryLabel, minutes(v.recovery)),
			widget.NewFormItem(common.HSCSmallRaceLabel, container.NewHBox(fixed(shortFieldWidth, v.smallRace), widget.NewLabel(common.HSCSmallRaceUnit))),
		),
		text.BoldLabel(common.HSCHullsLabel),
		v.hullList,
		container.NewHBox(widget.NewButton(common.HSCAddHull, v.addHull)),
	)
	columns := container.NewGridWithColumns(3, format, times, accommodations)
	// The schedule column runs to the window's edge, as the bands do; the
	// fields beside it keep a margin.
	v.schedule.parent = container.NewBorder(nil, nil, v.schedule.band, nil, container.NewVScroll(sideMargins(
		container.NewBorder(v.formatNote, nil, nil, container.NewVBox(v.newHelpButton(v.showFormatHelp)), columns))))
	return v.schedule.parent
}

// Field widths on the Format & Times tab: a time, a number of minutes, and
// a race number.
const (
	timeFieldWidth  = 90
	shortFieldWidth = 70
	gapFieldWidth   = 120
)

// loadFormatFields shows the current regatta's settings in the tab's fields.
// Handlers are detached while the fields are set, so loading saves nothing.
func (v *hscView) loadFormatFields() {
	if v.split == nil {
		return
	}
	v.split.OnChanged, v.petite.OnChanged, v.layout.OnChanged = nil, nil, nil
	v.firstStart.OnChanged, v.center.OnChanged, v.hotDock.OnChanged, v.recovery.OnChanged, v.smallRace.OnChanged = nil, nil, nil, nil, nil

	s := v.settings
	v.split.SetSelected(splitLabel(s.Split))
	v.fillLevels()
	v.petite.SetChecked(s.PetiteFinals)
	v.enablePetite()
	v.firstStart.SetText(s.FirstStart)
	center := ""
	if s.Center > 0 {
		center = strconv.Itoa(s.Center)
	}
	v.center.SetText(center)
	hot := ""
	if s.HotDock > 0 {
		hot = strconv.Itoa(s.HotDock)
	}
	v.hotDock.SetText(hot)
	rec := ""
	if s.Recovery > 0 {
		rec = strconv.Itoa(s.Recovery)
	}
	v.recovery.SetText(rec)
	small := ""
	if s.SmallRace > 0 {
		small = strconv.Itoa(s.SmallRace)
	}
	v.smallRace.SetText(small)
	v.layout.SetSelected(layoutLabel(s.Layout))
	v.fillHulls()
	v.breaks.set(s.Breaks)
	v.centers.set(s.Centers)

	v.split.OnChanged = v.onSplit
	v.petite.OnChanged = v.onPetite
	v.layout.OnChanged = v.onLayout
	v.recovery.OnChanged = v.onRecovery
	v.smallRace.OnChanged = v.onSmallRace
	v.firstStart.OnChanged = v.onFirstStart
	v.center.OnChanged = v.onCenter
	v.hotDock.OnChanged = v.onHotDock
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
	if v.file != nil && v.settings.Split != "" {
		v.file.Settings = v.settings
		var built hsc.Draft
		if built, err = v.file.Draft(nil); err == nil {
			d = &built
		} else {
			err = fmt.Errorf(common.HSCDraftFailedFormat, err)
		}
	}
	notice, cols := scheduleTable(v.regatta, v.settings, d, err)
	v.formatMsg.SetText(notice)
	if notice == "" {
		v.formatNote.Hide()
	} else {
		v.formatNote.Show()
	}
	if len(cols) == 0 {
		v.schedule.show(common.HSCScheduleNone, nil)
	} else {
		v.schedule.show("", cols)
	}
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
	facts  string         // a strip's facts line, for tests
	warns  []draftWarning // a strip's warnings, for tests
	// vertical lays the facts out down a column at the tab's left - one
	// fact a row - rather than across the top.
	vertical bool
}

func newInfoBand() *infoBand {
	b := &infoBand{box: container.NewStack()}
	b.band = uitheme.AccentBand(b.box, theme.Padding())
	return b
}

// infoColumnWidth is a vertical band's width: a fact's heading and value
// on one line ("Break 1   08:07-08:27"), its detail under.
const infoColumnWidth = 220

// newInfoColumn is an info band down the left of a tab, as wide as
// infoColumnWidth.
func newInfoColumn() *infoBand {
	b := &infoBand{box: container.NewStack(), vertical: true}
	b.band = uitheme.AccentBand(fixed(infoColumnWidth, b.box), theme.Padding())
	return b
}

// showStrip replaces the band's content with one line: facts on the left,
// chips on the right.
func (b *infoBand) showStrip(facts string, warns []draftWarning, chips fyne.CanvasObject) {
	b.msg, b.cols, b.facts, b.warns = "", nil, facts, warns
	b.box.RemoveAll()
	b.box.Add(container.NewBorder(nil, nil, nil, chips, middle(text.Truncating(facts))))
	b.band.Refresh()
	if b.parent != nil {
		b.parent.Refresh()
	}
}

// show replaces the band's content with msg, or with cols when msg is "".
func (b *infoBand) show(msg string, cols []bandCol) {
	b.msg, b.cols, b.facts, b.warns = msg, cols, "", nil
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
	if b.vertical {
		rows := container.NewVBox()
		for i, c := range cols {
			if i > 0 {
				rows.Add(widget.NewSeparator())
			}
			fact := container.NewVBox(container.NewBorder(nil, nil, text.BoldLabel(c.Head), widget.NewLabel(c.Value)))
			if c.Detail != "" {
				fact.Add(text.Note(c.Detail))
			}
			rows.Add(fact)
		}
		b.box.Add(container.NewVScroll(rows))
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
	next := splitValue(sel)
	if !v.kept() {
		v.settings.Split = next
		v.enablePetite()
		v.fillLevels()
		v.save()
		v.fillSeeds() // rankings are on for heats, off for flights
		return
	}
	prev := v.settings.Split
	revert := func() {
		handler := v.split.OnChanged
		v.split.OnChanged = nil
		v.split.SetSelected(splitLabel(prev))
		v.split.OnChanged = handler
	}
	if next == prev {
		return
	}
	if next == "" { // a built draft keeps a format
		revert()
		return
	}
	v.confirmFormat(sel, func() {
		v.settings.Split = next
		v.enablePetite()
		v.fillLevels()
		v.save()
		v.fillSeeds()
		v.buildDraft()
	}, revert)
}

// newDraw is a fresh random draw for the unranked boats: any value but 0,
// which means "not drawn yet".
// Tests set a fixed one.
var newDraw = func() int64 { return rand.Int64N(math.MaxInt64-1) + 1 }

// redraw draws the unranked boats again. A built draft is built again to
// place them, after asking, as any rebuild does.
func (v *hscView) redraw() {
	if v.file == nil {
		return
	}
	apply := func() {
		v.settings.Draw = newDraw()
		v.save()
	}
	if !v.kept() {
		apply()
		return
	}
	v.confirmRebuildWith(common.HSCRedrawTitle, common.HSCRedrawConfirm, func() {
		apply()
		v.buildDraft()
	}, nil)
}

// confirmFormat asks before a format change rebuilds a built draft:
// rebuild applies it, cancel puts the choice back.
func (v *hscView) confirmFormat(to string, rebuild, cancel func()) {
	v.confirmRebuildWith(common.HSCFormatChangeTitle, fmt.Sprintf(common.HSCFormatChangeFormat, to), rebuild, cancel)
}

// fillLevels lays out Heats by level's tick boxes, one for each level in
// the download, ticked as the draft has them, and shows them only while
// Heats by level is chosen.
func (v *hscView) fillLevels() {
	if v.levelBox == nil {
		return
	}
	v.levelGrid.RemoveAll()
	var levels []string
	if v.regatta != nil {
		levels = hsc.Levels(*v.regatta)
	}
	on := v.settings.HeatLevelsInForce()
	for _, l := range levels {
		c := widget.NewCheck(l, nil)
		c.SetChecked(slices.ContainsFunc(on, func(x string) bool { return strings.EqualFold(x, l) }))
		c.OnChanged = func(bool) { v.onLevel(c) }
		v.levelGrid.Add(c)
	}
	if len(levels) == 0 {
		v.levelNote.SetText(common.HSCHeatLevelsNone)
	} else {
		v.levelNote.SetText(common.HSCHeatLevelsNote)
	}
	if v.settings.Split == hsc.SplitByLevel {
		v.levelBox.Show()
	} else {
		v.levelBox.Hide()
	}
	v.levelBox.Refresh()
}

// tickedLevels are the levels ticked under Heats by level, in the order
// they are shown; never nil, so an empty list is kept as none ticked.
func (v *hscView) tickedLevels() []string {
	out := []string{}
	for _, o := range v.levelGrid.Objects {
		if c, ok := o.(*widget.Check); ok && c.Checked {
			out = append(out, c.Text)
		}
	}
	return out
}

// onLevel takes a level's tick as a format change: a draft that follows
// its settings is built again, and a kept one asks first, as the Format
// choice does; cancel puts the tick back.
func (v *hscView) onLevel(c *widget.Check) {
	next := v.tickedLevels()
	apply := func() {
		v.settings.HeatLevels = next
		v.save()
		v.fillSeeds() // rankings follow each event's heats or flights
	}
	if !v.kept() {
		apply()
		return
	}
	to := common.HSCFormatLevelsNone
	if len(next) > 0 {
		to = fmt.Sprintf(common.HSCFormatLevelsFormat, strings.Join(next, ", "))
	}
	v.confirmFormat(to, func() {
		apply()
		v.buildDraft()
	}, func() {
		handler := c.OnChanged
		c.OnChanged = nil
		c.SetChecked(!c.Checked)
		c.OnChanged = handler
	})
}

// rankable reports whether an event of class takes rankings: it races
// heats, or the format isn't chosen yet.
func (v *hscView) rankable(class string) bool {
	return v.settings.Split == "" || v.settings.HeatsFor(class)
}

// enablePetite offers Petite Finals only with heats. Flights clear the
// choice, so going back to heats starts with it off.
func (v *hscView) enablePetite() {
	if v.settings.AnyHeats() {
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
	if !v.kept() {
		v.settings.PetiteFinals = on
		v.save()
		return
	}
	to := common.HSCFormatPetiteOff
	if on {
		to = common.HSCFormatPetiteOn
	}
	v.confirmFormat(to, func() {
		v.settings.PetiteFinals = on
		v.save()
		v.buildDraft()
	}, func() {
		handler := v.petite.OnChanged
		v.petite.OnChanged = nil
		v.petite.SetChecked(!on)
		v.petite.OnChanged = handler
	})
}

func (v *hscView) onFirstStart(t string) {
	v.settings.FirstStart = strings.TrimSpace(t)
	v.save()
}

// onLayout saves the race order layout. A draft that follows the settings
// is laid out again at once; a kept one asks first, as a format change does,
// and the choice goes back on Cancel.
func (v *hscView) onLayout(sel string) {
	next := layoutValue(sel)
	prev := v.settings.Layout
	if next == prev {
		return
	}
	if !v.kept() {
		v.settings.Layout = next
		v.save()
		return
	}
	v.confirmFormat(sel, func() {
		v.settings.Layout = next
		v.save()
		v.buildDraft()
	}, func() {
		handler := v.layout.OnChanged
		v.layout.OnChanged = nil
		v.layout.SetSelected(layoutLabel(prev))
		v.layout.OnChanged = handler
	})
}

// onRecovery saves the recovery time; blank or not a number uses the
// default. It lays a draft that follows the settings out again (save does),
// and the Recovery warning follows either way.
func (v *hscView) onRecovery(t string) {
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || n < 1 {
		n = 0
	}
	v.settings.Recovery = n
	v.save()
}

// onSmallRace saves the small-race size; blank or not a number uses the
// default. The Small Races chip follows.
func (v *hscView) onSmallRace(t string) {
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || n < 1 {
		n = 0
	}
	v.settings.SmallRace = n
	v.save()
}

// onHotDock saves the hot-dock gap; blank or not a number uses the default.
func (v *hscView) onHotDock(t string) {
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || n < 1 {
		n = 0
	}
	v.settings.HotDock = n
	v.save()
}

// crewChoices lists the regatta's racing crews for a picker, in event
// order: "M-1x - Lakeside Crew B - A. Stone", with each one's entry id.
func (v *hscView) crewChoices() (titles []string, ids []int) {
	if v.regatta == nil {
		return nil, nil
	}
	letters := hsc.PrintedBoats(*v.regatta, v.settings.Boats, v.schoolList)
	for _, ev := range v.regatta.Events {
		for _, e := range sortedEntries(ev.Entries, v.sheetSchool) {
			if e.Scratched {
				continue
			}
			school := hsc.Lane{School: v.sheetSchool(e.School), Boat: letters[e.ID]}.SchoolText()
			titles = append(titles, strings.Join([]string{ev.Class, school, e.Stroke}, " - "))
			ids = append(ids, e.ID)
		}
	}
	return titles, ids
}

// fillHulls lists the shared hulls, each with a Remove button.
func (v *hscView) fillHulls() {
	if v.hullList == nil {
		return
	}
	v.hullList.RemoveAll()
	titles, ids := v.crewChoices()
	name := map[int]string{}
	for i, id := range ids {
		name[id] = titles[i]
	}
	if len(v.settings.Hulls) == 0 {
		v.hullList.Add(text.Note(common.HSCHullsNone))
	}
	for i, h := range v.settings.Hulls {
		i := i
		remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			v.settings.Hulls = append(v.settings.Hulls[:i:i], v.settings.Hulls[i+1:]...)
			v.save()
			v.fillHulls()
		})
		v.hullList.Add(container.NewBorder(nil, nil, nil, remove,
			text.Truncating(name[h.A]+"   +   "+name[h.B])))
	}
	v.hullList.Refresh()
}

// addHull asks for two crews that share a hull.
func (v *hscView) addHull() {
	titles, ids := v.crewChoices()
	if len(ids) < 2 {
		return
	}
	a, b := newRaceSelect(titles, nil), newRaceSelect(titles, nil)
	a.SetSelectedIndex(0)
	b.SetSelectedIndex(1)
	v.form(common.HSCHullTitle, []*widget.FormItem{
		widget.NewFormItem(common.HSCHullFirst, a),
		widget.NewFormItem(common.HSCHullSecond, b),
	}, func() {
		v.doAddHull(ids[a.SelectedIndex()], ids[b.SelectedIndex()])
	})
}

// doAddHull records that crews x and y share a hull, once.
func (v *hscView) doAddHull(x, y int) {
	if x == y {
		dialog.ShowInformation(common.HSCHullTitle, common.HSCHullSame, v.r.window)
		return
	}
	for _, h := range v.settings.Hulls {
		if (h.A == x && h.B == y) || (h.A == y && h.B == x) {
			return
		}
	}
	v.settings.Hulls = append(v.settings.Hulls, hsc.HullPair{A: x, B: y})
	v.save()
	v.fillHulls()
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
	// Built or not can change here (a format chosen, or one that can't be
	// built); refresh the tabs only then, so typing a ranking keeps its focus.
	was := v.file != nil && v.file.Placed != nil
	v.autoBuild()
	if now := v.file != nil && v.file.Placed != nil; now != was {
		v.applyPlaced()
	}
	v.writeFile()
	v.draft = nil
	v.refreshSchedule()
}

// --- Draft tab --------------------------------------------------------------

func (v *hscView) draftTab() fyne.CanvasObject {
	v.draftBand = newInfoBand()
	v.draftBand.show(common.HSCDraftEmpty, nil)
	v.draftRunPane = v.newRunningList()
	v.applyPlaced()

	v.edit = v.newEditBar()
	// Races, boats and notes stay pinned above the running list; the edit
	// bar under them acts on what is chosen in it, with the help at its
	// right.
	whole := container.NewVBox(v.helpButton(), widget.NewButton(common.HSCHotDocksButton, v.openHotDocks))
	top := container.NewVBox(v.draftBand.band,
		container.NewBorder(nil, nil, nil, whole, v.edit.root))
	v.draftBand.parent = container.NewBorder(top, nil, nil, nil, v.draftRunPane)
	v.refreshEditBar()
	// The dragged crew's ghost floats above the tab, in a layer of its own.
	return container.NewStack(v.draftBand.parent, v.drag.layer)
}

// filterRow sits over the lane headings, each control above the column it
// works on: Go to over # and Time, the class menu over Race, and the crew
// search over the lanes.
func (v *hscView) filterRow() fyne.CanvasObject {
	v.draftGoto = widget.NewEntry()
	v.draftGoto.SetPlaceHolder(common.HSCGotoRacePlaceholder)
	v.draftGoto.OnSubmitted = func(t string) { v.gotoRace(t) }
	v.draftRaceFilter = widget.NewButtonWithIcon(common.HSCFilterAllRaces, theme.MenuDropDownIcon(), v.showRaceFilter)
	v.draftRaceFilter.IconPlacement = widget.ButtonIconTrailingText
	v.draftFind = widget.NewEntry()
	v.draftFind.SetPlaceHolder(common.HSCDraftFindPlaceholder)
	v.draftFind.ActionItem = widget.NewButtonWithIcon("", theme.CancelIcon(), func() { v.draftFind.SetText("") })
	v.draftFind.OnChanged = v.onDraftFind
	v.draftFindLine = newFindLine()
	block := container.NewHBox(fixed(raceNumWidth+raceTimeWidth+theme.Padding(), v.draftGoto),
		fixed(raceInfoWidth, v.draftRaceFilter))
	return sheetRow(block, container.NewStack(v.draftFind, v.draftFindLine), 0)
}

// draftFindDelay is how long the crew search waits after a keystroke before
// filtering, so typing a school's name redraws the list once, not per
// letter. Tests set it to 0.
var draftFindDelay = 250 * time.Millisecond

// onDraftFind filters by the crew search once typing pauses.
func (v *hscView) onDraftFind(string) {
	if v.draftFindTimer != nil {
		v.draftFindTimer.Stop()
	}
	apply := func() {
		t := v.draftFind.Text // the latest, should an older wait fire late
		was := findActive(v.filter.find)
		v.filter.find = t
		if was || findActive(t) {
			v.fillDraft()
		}
		v.showFilterState()
	}
	if draftFindDelay == 0 {
		apply()
		return
	}
	v.draftFindTimer = time.AfterFunc(draftFindDelay, func() { fyne.Do(apply) })
}

// showFilterState colours the filters that are narrowing the list: the
// Race button filled, the crew search outlined, in the warning colour.
func (v *hscView) showFilterState() {
	if v.draftRaceFilter == nil {
		return
	}
	imp := widget.MediumImportance
	if v.filter.class != "" || v.filter.boat != "" || v.filter.gender != "" {
		imp = widget.WarningImportance
	}
	if v.draftRaceFilter.Importance != imp {
		v.draftRaceFilter.Importance = imp
		v.draftRaceFilter.Refresh()
	}
	showFindLine(v.draftFindLine, findActive(v.filter.find))
}

// newFindLine is the amber outline a search box wears while it filters.
func newFindLine() *canvas.Rectangle {
	r := canvas.NewRectangle(color.Transparent)
	r.CornerRadius = theme.InputRadiusSize()
	r.StrokeWidth = 2
	r.Hide()
	return r
}

// showFindLine shows or hides a search box's outline, in the theme's
// warning colour.
func showFindLine(r *canvas.Rectangle, on bool) {
	if on {
		r.StrokeColor = uitheme.Color(theme.ColorNameWarning)
		r.Show()
	} else {
		r.Hide()
	}
	r.Refresh()
}

// showRaceFilter opens the class menu under the Race button.
func (v *hscView) showRaceFilter() {
	c := fyne.CurrentApp().Driver().CanvasForObject(v.draftRaceFilter)
	if c == nil {
		return
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.draftRaceFilter)
	pos.Y += v.draftRaceFilter.Size().Height
	widget.ShowPopUpMenuAtPosition(v.raceFilterMenu(), c, pos)
}

// raceFilterMenu is All races, then a submenu per boat size in the draft:
// every level of it, each gender's, then each class.
func (v *hscView) raceFilterMenu() *fyne.Menu {
	pick := func(f draftFilter) func() {
		return func() { v.setRaceFilter(f) }
	}
	items := []*fyne.MenuItem{fyne.NewMenuItem(common.HSCFilterAllRaces, pick(draftFilter{}))}
	var races []hsc.Race
	if v.draft != nil {
		races = v.draft.Races
	}
	for _, g := range filterGroups(races) {
		sub := []*fyne.MenuItem{fyne.NewMenuItem(fmt.Sprintf(common.HSCFilterAllSizeFmt, g.size), pick(draftFilter{boat: g.size}))}
		if len(g.genders) > 1 {
			for _, gender := range g.genders {
				f := draftFilter{boat: g.size, gender: gender}
				sub = append(sub, fyne.NewMenuItem(f.label(), pick(f)))
			}
		}
		sub = append(sub, fyne.NewMenuItemSeparator())
		for _, class := range g.classes {
			sub = append(sub, fyne.NewMenuItem(class, pick(draftFilter{class: class})))
		}
		item := fyne.NewMenuItem(g.size, nil)
		item.ChildMenu = fyne.NewMenu("", sub...)
		items = append(items, item)
	}
	return fyne.NewMenu("", items...)
}

// setRaceFilter applies a class filter, keeping the crew search.
func (v *hscView) setRaceFilter(f draftFilter) {
	f.find, f.only = v.filter.find, v.filter.only
	v.filter = f
	v.draftRaceFilter.SetText(f.label())
	v.fillDraft()
	v.showFilterState()
}

// fillDraft fills the running list, keeping the race and crew chosen if
// they are still shown, or else choosing the first race shown.
func (v *hscView) fillDraft() {
	v.draftRows, v.draftRefs, v.hotRaces, v.hotEntries = nil, nil, map[int]bool{}, map[int]bool{}
	if v.draft != nil {
		for _, h := range v.draft.Notes.HotDocks {
			v.hotRaces[h.First], v.hotRaces[h.Second] = true, true
			for _, e := range h.Entries {
				v.hotEntries[e] = true
			}
		}
		v.draftRows = v.filter.filterRows(raceOrderRows(v.draft))
		v.draftRefs = progressionRefs(v.draft.Races)
	}
	v.refreshRunning()
	race, lane := v.draftRaceNum, v.draftLane
	if v.rowOf(race) < 0 {
		race, lane = 0, 0
		for _, row := range v.draftRows {
			if row.race != nil {
				race = row.race.Number
				break
			}
		}
	}
	if race == 0 {
		v.draftRaceNum, v.draftLane, v.draftEvent = 0, 0, ""
		v.draftRunning.UnselectAll()
		v.draftRunning.Refresh()
		v.refreshEditBar()
		return
	}
	v.draftEvent = v.draft.Races[race-1].Class
	v.draftRaceNum, v.draftLane = race, lane
	v.showRow(v.rowOf(race)) // keep the race on show
	v.refreshEditBar()
}

// showRow chooses running-list line i and keeps it in view with a single
// redraw. Fyne's Select, ScrollTo and Refresh each redraw every card on
// screen, so a refill doing all three stalled as the crew search was typed.
func (v *hscView) showRow(i int) {
	before := v.draftSelects
	v.draftRunning.Select(i) // scrolls and redraws, unless i is already chosen
	if v.draftSelects == before {
		v.draftRunning.Refresh()
	}
}

// rowOf is race n's line in the running list, or -1 when it isn't shown.
func (v *hscView) rowOf(n int) int {
	for i, row := range v.draftRows {
		if n != 0 && row.race != nil && row.race.Number == n {
			return i
		}
	}
	return -1
}

// gotoRace shows race n, typed in the Go to field, choosing it; a race the
// filters hide clears them first.
func (v *hscView) gotoRace(t string) {
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || v.draft == nil || n < 1 || n > len(v.draft.Races) {
		return
	}
	v.draftRaceNum, v.draftLane = n, 0
	if v.rowOf(n) < 0 {
		v.draftFind.SetText("") // refills, keeping race n if it is now shown
		if v.filter.only != nil {
			v.filter.only = nil
			v.showDraftStrip()
		}
		v.setRaceFilter(draftFilter{})
	}
	v.draftEvent = v.draft.Races[n-1].Class
	v.scrollToRace(n)
	v.draftRunning.Refresh()
	v.refreshEditBar()
}

// raceCard is one line of the running list: a race as the sheet prints it,
// or a break strip. The list reuses cards as it scrolls, so only what's on
// screen is drawn - a regatta of 70-odd races scrolls without rebuilding.
type raceCard struct {
	raceNum int                  // the race on show, for a tap on a lane
	onLane  func(race, lane int) // a lane was tapped; nil where cards don't edit
	// onDrag is a lane's crew being dragged, the pointer at pos in the
	// window; onDrop is the drag ending. Nil where cards don't edit.
	onDrag func(race, lane int, pos fyne.Position)
	onDrop func()
	// onHead is the heading clicked, choosing the race; onHeadDrag the
	// heading dragged, to move the race. Nil where cards don't edit.
	onHead     func(race int)
	onHeadDrag func(race int, pos fyne.Position)
	barAfter   int                    // for a break strip, the race before it
	found      func(hsc.Lane) bool    // a crew the crew search matches, drawn in colour
	hot        map[int]bool           // races in a hot dock: their number in amber
	hotCrews   map[int]bool           // crews that need a hot dock: their lane outlined in red
	frame      *eventFrame            // this card\'s part of the chosen event's box
	run        eventRun               // how the card sits in a run of the event's races
	taps       [3][hsc.Lanes]*tapCell // the lane cells, row by row
	drop       hsc.Spot               // the lane a dragged crew would drop on
	root       *fyne.Container
	race       *fyne.Container
	// num, time and info are the race block: #, Time, and Race's class,
	// round and advance rule.
	num, time *widget.Label
	handle    *tapCell // the race block, as a click / drag handle
	info      [3]*widget.Label
	cells     [3][hsc.Lanes]*widget.Label
	lines     []*canvas.Rectangle // the cell borders
	bar       fyne.CanvasObject
	barTxt    *widget.Label
}

func (v *hscView) newRunningList() fyne.CanvasObject {
	v.draftCards = map[fyne.CanvasObject]*raceCard{}
	v.draftRunning = newDraftList(
		func() int { return len(v.draftRows) },
		func() fyne.CanvasObject {
			c := newRaceCard()
			c.onLane = func(n, lane int) { v.selectLane(n, lane); v.focusDraft() }
			c.onDrag, c.onDrop = v.dragCrew, v.dropCrew
			c.onHead = func(n int) { v.selectLane(n, 0); v.focusDraft() }
			c.onHeadDrag = v.dragRace
			v.draftCards[c.root] = c
			return c.root
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if c := v.draftCards[o]; c != nil && i < len(v.draftRows) {
				c.drop = v.drag.target
				c.run = eventRunAt(v.draftRows, i, v.draftEvent)
				c.found = v.filter.laneFound
				c.hot, c.hotCrews = v.hotRaces, v.hotEntries
				c.show(v.draftRows[i], v.draftEvent, v.draftRefs, hsc.Spot{Race: v.draftRaceNum, Lane: v.draftLane})
			}
		},
	)
	v.draftRunning.onKey = v.draftKey
	v.draftRunning.OnSelected = func(i widget.ListItemID) {
		v.draftSelects++
		if i < len(v.draftRows) && v.draftRows[i].race != nil {
			if n := v.draftRows[i].race.Number; n != v.draftRaceNum {
				v.draftRaceNum, v.draftLane = n, 0 // another race: no crew chosen
				v.draftRunning.Refresh()
			}
			v.followEvent(v.draftRows[i].race.Class)
			v.refreshEditBar()
		}
	}
	// The filters and lane headings once, above the list, lined up with
	// the cards' columns.
	return container.NewBorder(container.NewVBox(v.filterRow(), laneHeadings()), nil, nil, nil, v.draftRunning)
}

// laneMargin keeps Lane 1 and Lane 6 off the card's edges.
func laneMargin() float32 { return 2 * theme.Padding() }

// The race block's columns, as the sheet's: # and Time narrow, Race (class,
// round, advance rule) wider.
const (
	raceNumWidth  = float32(40)
	raceTimeWidth = float32(60)
	raceInfoWidth = float32(150)
)

// raceBlockFill is the race block's light grey, the same in both themes,
// with the light palette's dark text: it picks each race out of the list
// without the glare of white on the dark theme.
var raceBlockFill = uitheme.LightOverride.Color(theme.ColorNameButton, theme.VariantLight)

// fixedWidth lays its objects out at a set width.
type fixedWidth struct{ w float32 }

func (f *fixedWidth) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Resize(size)
		o.Move(fyne.Position{})
	}
}

func (f *fixedWidth) MinSize(objs []fyne.CanvasObject) fyne.Size {
	h := float32(0)
	for _, o := range objs {
		h = max(h, o.MinSize().Height)
	}
	return fyne.NewSize(f.w, h)
}

func fixed(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(&fixedWidth{w}, o)
}

// middle centres o vertically in its space.
func middle(o fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(layout.NewSpacer(), o, layout.NewSpacer())
}

// sheetRow is a race block beside its lanes, inset from the card's edges
// like every card and the headings, so all of them line up.
func sheetRow(block, lanes fyne.CanvasObject, bottom float32) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(0, bottom, laneMargin(), laneMargin()),
		container.NewBorder(nil, nil, block, nil, lanes))
}

// cell boxes a lane cell in a thin border; the border is returned so its
// colour can follow the theme.
func cell(o fyne.CanvasObject) (fyne.CanvasObject, *canvas.Rectangle) {
	line := canvas.NewRectangle(color.Transparent)
	line.StrokeWidth = 1
	line.StrokeColor = uitheme.Color(theme.ColorNameInputBorder)
	return container.NewStack(line, o), line
}

// laneHeadings is the sheet's heading row - "# | Time | Race | Lane 1 ...
// Lane 6" - boxed and lined up with the cards.
func laneHeadings() fyne.CanvasObject {
	box := func(s string) fyne.CanvasObject { b, _ := cell(text.BoldLabelCenter(s)); return b }
	heads := container.NewGridWithColumns(hsc.Lanes)
	for lane := 1; lane <= hsc.Lanes; lane++ {
		heads.Add(box(fmt.Sprintf(common.HSCLaneFormat, lane)))
	}
	block := container.NewHBox(fixed(raceNumWidth, box(common.HSCHeadNumber)),
		fixed(raceTimeWidth, box(common.HSCHeadTime)), fixed(raceInfoWidth, box(common.HSCHeadRace)))
	return sheetRow(block, heads, 0)
}

func newRaceCard() *raceCard {
	c := &raceCard{barTxt: widget.NewLabel("")}
	lanes := container.NewGridWithColumns(hsc.Lanes)
	for row := range 3 {
		for lane := range hsc.Lanes {
			// Centred, school and info bold so a lane reads at a glance;
			// the rower row plain italic, as on the sheet.
			l := text.BoldTruncatingCenter("")
			if row == 2 {
				l = text.NoteTruncatingCenter("")
			}
			c.cells[row][lane] = l
			box, line := cell(l)
			c.lines = append(c.lines, line) // row by row: lines[row*Lanes+lane]
			ln := lane + 1
			tc := newTapCell(box, func() {
				if c.onLane != nil && c.raceNum != 0 {
					c.onLane(c.raceNum, ln)
				}
			})
			tc.onDrag = func(pos fyne.Position) {
				if c.onDrag != nil && c.raceNum != 0 {
					c.onDrag(c.raceNum, ln, pos)
				}
			}
			tc.onDragEnd = func() {
				if c.onDrop != nil {
					c.onDrop()
				}
			}
			c.taps[row][lane] = tc
			lanes.Add(tc)
		}
	}
	// The race block, as on the sheet: # and Time over the three rows,
	// then the class, round and advance rule level with the lanes' school,
	// info and rower. Light grey with dark text in both themes, its borders
	// the light palette's, so a theme switch leaves it as it is.
	c.num, c.time = text.BoldLabelCenter(""), text.TruncatingCenter("")
	c.info = [3]*widget.Label{text.BoldTruncatingCenter(""), text.TruncatingCenter(""), text.NoteTruncatingCenter("")}
	boxed := func(o fyne.CanvasObject) fyne.CanvasObject {
		b, line := cell(o)
		line.StrokeColor = uitheme.LightOverride.Color(theme.ColorNameInputBorder, theme.VariantLight)
		return b
	}
	info := container.NewGridWithRows(3)
	for _, l := range c.info {
		info.Add(boxed(l))
	}
	block := container.NewHBox(fixed(raceNumWidth, boxed(middle(c.num))),
		fixed(raceTimeWidth, boxed(middle(c.time))), fixed(raceInfoWidth, info))
	shaded := container.NewStack(canvas.NewRectangle(raceBlockFill), container.NewThemeOverride(block, uitheme.LightOverride))
	// The block is the race's handle: a click chooses the race, a drag
	// moves it.
	handle := newTapCell(shaded, func() {
		if c.onHead != nil && c.raceNum != 0 {
			c.onHead(c.raceNum)
		}
	})
	handle.onDrag = func(pos fyne.Position) {
		if c.onHeadDrag != nil && c.raceNum != 0 {
			c.onHeadDrag(c.raceNum, pos)
		}
	}
	handle.onDragEnd = func() {
		if c.onDrop != nil {
			c.onDrop()
		}
	}
	c.handle = handle
	c.race = container.NewStack(sheetRow(handle, lanes, 0))
	c.bar = uitheme.AccentBand(c.barTxt, theme.Padding())
	c.frame = newEventFrame()
	c.root = container.NewStack(c.race, container.NewVBox(c.bar), c.frame.root)
	return c
}

// show fills the card with a race (marked when it is in the chosen event)
// or a break.
func (c *raceCard) show(row draftRow, event string, refs map[int]string, sel hsc.Spot) {
	c.raceNum, c.barAfter = 0, 0
	if row.bar != nil {
		c.barAfter = row.bar.After
		name, sub := rowText(row)
		c.barTxt.SetText(name + "   (" + sub + ")")
		c.race.Hide()
		c.bar.Show()
		c.frame.set(c.run)
		return
	}
	c.bar.Hide()
	c.race.Show()
	r := row.race
	c.raceNum = r.Number
	c.num.SetText(strconv.Itoa(r.Number))
	imp := widget.MediumImportance
	if c.hot[r.Number] {
		imp = widget.WarningImportance
	}
	if c.num.Importance != imp {
		c.num.Importance = imp
		c.num.Refresh()
	}
	c.time.SetText(raceTime(*r))
	c.info[0].SetText(r.Class)
	c.info[1].SetText(r.Flight)
	c.info[2].SetText(raceRule(*r, refs))
	for lane := 1; lane <= hsc.Lanes; lane++ {
		l := r.Lanes[lane]
		// A crew the search found is drawn in the warning colour, the
		// search box's outline, so it stands out among the six lanes.
		imp := widget.MediumImportance
		if c.found != nil && c.found(l) {
			imp = widget.WarningImportance
		}
		for row, s := range []string{l.SchoolText(), l.InfoText(), l.Rower} {
			cl := c.cells[row][lane-1]
			if cl.Importance != imp {
				cl.Importance = imp
				cl.Text = s
				cl.Refresh()
			} else {
				cl.SetText(s)
			}
		}
	}
	c.frame.set(c.run)
	// The borders take the theme in force, so a reused card follows a
	// switch; the heading's light band is the same in both themes.
	// The chosen crew's lane is outlined: yellow on the dark theme, where
	// the accent blue is lost on the list's blue selection.
	// Two boats of one school side by side are outlined in amber, the
	// band's Side by Side warning; a crew that needs a hot dock in red, so
	// the boat to move stands out from the race's others.
	apart := map[int]bool{}
	for _, l := range r.SideBySide() {
		apart[l], apart[l+1] = true, true
	}
	for i, line := range c.lines {
		line.StrokeColor = uitheme.Color(theme.ColorNameInputBorder)
		line.StrokeWidth = 1
		lane := i%hsc.Lanes + 1
		if apart[lane] {
			line.StrokeColor = uitheme.Color(theme.ColorNameWarning)
			line.StrokeWidth = 2
		}
		if id := r.Lanes[lane].EntryID; id != 0 && c.hotCrews[id] {
			line.StrokeColor = uitheme.Color(theme.ColorNameError)
			line.StrokeWidth = 2
		}
		if sel.Race == r.Number && i%hsc.Lanes == sel.Lane-1 {
			line.StrokeColor = uitheme.ChosenOutline()
			line.StrokeWidth = 2
		}
		if c.drop.Race == r.Number && i%hsc.Lanes == c.drop.Lane-1 {
			line.StrokeColor = uitheme.ChosenOutline() // where a dragged crew would land
			line.StrokeWidth = 4
		}
		line.Refresh()
	}
}

// raceTime is a race's start, or "--:--" without one.
func raceTime(r hsc.Race) string {
	if r.Time == "" {
		return common.HSCNoTime
	}
	return r.Time
}

// raceRule is a race's advance rule as the draft shows it: with the races it
// sends boats to ("Top 3 to Final (#61)") when it has them.
func raceRule(r hsc.Race, refs map[int]string) string {
	if p, ok := refs[r.Number]; ok {
		return p
	}
	return r.Progression
}

// refreshRunning gives break strips their own, shorter height; the caller
// redraws the list.
func (v *hscView) refreshRunning() {
	if v.draftRunning == nil {
		return
	}
	// Race rows keep the list's own height (its card's); only break strips,
	// a handful, get theirs. Each height change re-lays the whole list, so
	// setting one per race made a large regatta's Draft tab stall.
	if v.draftBarH == 0 {
		v.draftBarH = newRaceCard().bar.MinSize().Height
	}
	barH := v.draftBarH
	raceH := v.draftRunning.MinSize().Height
	bars := map[int]bool{}
	for i, row := range v.draftRows {
		if row.bar != nil {
			bars[i] = true
			v.draftRunning.SetItemHeight(i, barH)
		}
	}
	for i := range v.draftBarRows {
		if !bars[i] {
			v.draftRunning.SetItemHeight(i, raceH) // was a strip, now a race
		}
	}
	v.draftBarRows = bars
}

// scrollToRace brings race n to the middle of the running list and
// chooses it. Fyne's ScrollTo scrolls only as far as it must, leaving a
// race further down at the bottom edge; this sets the offset itself, from
// the cards' and break strips' heights. Near either end of the day the
// race sits as close to the middle as the list allows.
func (v *hscView) scrollToRace(n int) {
	i := v.rowOf(n)
	if i < 0 {
		return
	}
	v.draftRaceNum = n // keeping a race in view isn't choosing another
	at, h, total := v.rowSpan(i)
	view := v.draftRunning.Size().Height
	// A race already in full view stays where it is, so an edit doesn't
	// move the list under the HSC's eyes; only one out of view is brought
	// to the middle.
	if cur := v.draftRunning.GetScrollOffset(); at < cur || at+h > cur+view {
		off := at - (view-h)/2
		off = max(0, min(off, total-theme.Padding()-view))
		v.draftRunning.ScrollToOffset(off)
	}
	v.draftRunning.Select(i)    // in view now, so Select doesn't scroll again
	v.draftRunning.Highlight(i) // the keyboard's place too, in view already
}

// rowSpan gives the draft list's row i: its top, its height, and the height
// of every row together, each row followed by the list's separator.
func (v *hscView) rowSpan(i int) (at, h, total float32) {
	gap := theme.Padding() // the list's separator between rows
	raceH := v.draftRunning.MinSize().Height
	for k, row := range v.draftRows {
		rh := raceH
		if row.bar != nil && v.draftBarH > 0 {
			rh = v.draftBarH
		}
		if k < i {
			at += rh + gap
		}
		if k == i {
			h = rh
		}
		total += rh + gap
	}
	return at, h, total
}

// eventSplit is a list of events on the left and the chosen one's detail on
// the right, so a big regatta is one click per event instead of a long
// scroll. The list is as wide as its widest entry (see fit) and the right
// side takes the rest.
type eventSplit struct {
	list   *keySelectList
	detail *container.Scroll
	right  *fyne.Container   // the right pane: detail, or a view's own pane
	strut  *canvas.Rectangle // sets the list's width
	split  fyne.CanvasObject // list | right
	length func() int
	item   func(i int) (name, sub string)
}

// newEventSplit builds the split. item gives an event's name and a line
// under it, dim whether to grey it; selected is called when an event is
// chosen.
func newEventSplit(length func() int, item func(i int) (name, sub string), dim func(i int) bool, selected func(i int)) *eventSplit {
	s := &eventSplit{length: length, item: item}
	s.list = newKeySelectList(
		length,
		func() fyne.CanvasObject { return container.NewVBox(text.BoldLabel(""), text.Note("")) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= length() {
				return
			}
			name, sub := item(i)
			rows := o.(*fyne.Container).Objects
			imp := widget.MediumImportance
			if dim(i) {
				imp = widget.LowImportance
			}
			for j, t := range []string{name, sub} {
				l := rows[j].(*widget.Label)
				l.Importance = imp
				l.SetText(t) // refreshes, with the importance
			}
		},
	)
	s.list.OnSelected = func(i widget.ListItemID) {
		s.list.follow(i)
		selected(i)
	}
	s.detail = container.NewVScroll(text.Wrapping(common.HSCPickEvent))
	s.right = container.NewStack(s.detail)
	s.strut = canvas.NewRectangle(color.Transparent)
	s.strut.SetMinSize(fyne.NewSize(eventListMinWidth, 0))
	// The views' margin sits above the pane beside the list, and between
	// them.
	s.split = container.NewBorder(nil, nil, container.NewHBox(container.NewStack(s.strut, s.list), widget.NewSeparator()), nil,
		container.New(layout.NewCustomPaddedLayout(viewMargin, 0, viewMargin, 0), s.right))
	return s
}

// keySelectList is a List whose Up and Down keys choose the item above or
// below - Fyne's own only move a keyboard highlight, leaving Space to
// choose - and whose highlight follows the chosen item, however it was
// chosen, so the keys carry on from there.
type keySelectList struct {
	widget.List
	keying bool // Up or Down is moving the highlight
}

func newKeySelectList(length func() int, create func() fyne.CanvasObject, update func(widget.ListItemID, fyne.CanvasObject)) *keySelectList {
	l := &keySelectList{}
	l.Length, l.CreateItem, l.UpdateItem = length, create, update
	// The highlight also moves when the pointer hovers an item; only a
	// key choosing it selects.
	l.OnHighlighted = func(id widget.ListItemID) {
		if l.keying {
			l.Select(id)
		}
	}
	l.ExtendBaseWidget(l)
	return l
}

// TypedKey chooses the item above or below on Up or Down.
func (l *keySelectList) TypedKey(k *fyne.KeyEvent) {
	l.keying = k.Name == fyne.KeyUp || k.Name == fyne.KeyDown
	defer func() { l.keying = false }()
	l.List.TypedKey(k)
}

// follow moves the keyboard highlight to the chosen item i, unless a key
// put it there already.
func (l *keySelectList) follow(i widget.ListItemID) {
	if !l.keying {
		l.Highlight(i)
	}
}

// eventListMinWidth is the list's width when it has nothing to measure.
const eventListMinWidth = 120

// fit sets the list's width to its widest entry - the bold name or the line
// under it - plus the label and list padding and the scroll bar, so the
// right pane gets the rest of the window.
func (s *eventSplit) fit() {
	size := theme.TextSize()
	w := float32(0)
	for i := 0; i < s.length(); i++ {
		name, sub := s.item(i)
		w = max(w,
			fyne.MeasureText(name, size, fyne.TextStyle{Bold: true}).Width,
			fyne.MeasureText(sub, size, fyne.TextStyle{Italic: true}).Width)
	}
	w += 2*theme.InnerPadding() + 2*theme.Padding() + theme.ScrollBarSize()
	s.strut.SetMinSize(fyne.NewSize(max(w, eventListMinWidth), 0))
	s.split.Refresh()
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
	if v.file == nil {
		return nil, fmt.Errorf("%s", common.HSCDraftEmpty)
	}
	if err := v.collectGaps(); err != nil {
		return nil, err
	}
	v.file.Settings = v.settings
	d, err := v.file.Draft(v.schoolList)
	switch {
	case errors.Is(err, hsc.ErrNoSplit):
		return nil, fmt.Errorf("%s", common.HSCNeedSplit)
	case err != nil:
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
	v.writeFile()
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
		v.refreshHotDocks()
		return
	}
	v.draft = d
	v.showDraftStrip()
	v.fillDraft()
	v.refreshHotDocks()
}

// buildDraft places the races: from now on the draft holds its placement.
func (v *hscView) buildDraft() {
	if v.file == nil {
		return
	}
	if err := v.collectGaps(); err != nil {
		v.draftBand.show(err.Error(), nil)
		return
	}
	v.file.Settings = v.settings
	before := v.file.Placed
	if err := v.file.Build(v.schoolList, time.Now()); err != nil {
		if errors.Is(err, hsc.ErrNoSplit) {
			err = errors.New(common.HSCNeedSplit)
		}
		v.draftBand.show(err.Error(), nil)
		return
	}
	v.file.Placed.Auto = true // follows the settings again, until edited or exported
	v.rebuilt = markRebuild(before, v.file.Placed, time.Now())
	applog.Info("HSC draft built", "component", "hsc", "races", len(v.file.Placed.Races))
	v.writeFile()
	v.applyPlaced()
	v.preview()
}

// startNew is New...: it asks, then asks about unsaved changes, then starts
// an untitled draft from the rankings, format and times (newDraft).
func (v *hscView) startNew() {
	if v.file == nil {
		return
	}
	d := dialog.NewCustomConfirm(common.HSCNewTitle, common.HSCNewConfirm, common.CancelButtonText,
		text.Wrapping(common.HSCNewMessage), func(yes bool) {
			if yes {
				v.askSave(v.newDraft)
			}
		}, v.r.window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// newDraft makes the draft untitled and lays out every race again from the
// rankings, format and times. The version that was open is left as saved.
func (v *hscView) newDraft() {
	v.file.Open, v.version = "", nil
	applog.Info("HSC new draft", "component", "hsc")
	v.buildDraft()
	v.refreshDraftStatus()
}

// export writes the next version of the heat sheet beside the draft. The
// first export builds the draft if it isn't built: once a sheet has gone
// out, the placement should hold.
func (v *hscView) export() {
	if v.file == nil {
		dialog.ShowInformation(common.HSCExportButton, common.HSCNoDraftToExport, v.r.window)
		return
	}
	if v.file.Placed == nil {
		v.buildDraft()
		if v.file.Placed == nil {
			return // the band says why
		}
	}
	if err := v.collectGaps(); err != nil {
		v.draftBand.show(err.Error(), nil)
		return
	}
	v.file.Settings = v.settings
	dir := filepath.Dir(v.filePath)
	path, err := v.file.Export(dir, v.schoolList, time.Now())
	if err != nil {
		applog.Warn("heat sheet export failed", "component", "hsc", "error", err)
		dialog.ShowError(fmt.Errorf(common.HSCExportFailedFormat, err), v.r.window)
		return
	}
	applog.Info("heat sheet exported", "component", "hsc", "version", len(v.file.Exports))
	// Once a sheet has gone out, its placement is kept: a ranking change
	// no longer moves boats without asking.
	v.file.Placed.Auto = false
	v.applyPlaced()
	v.writeFile()
	v.preview()
	dialog.ShowInformation(common.HSCExportedTitle, fmt.Sprintf(common.HSCExportedFormat, filepath.Base(path), dir), v.r.window)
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
	remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
	remove.Importance = widget.LowImportance
	r.row = container.NewHBox(fixed(gapFieldWidth, r.after), fixed(gapFieldWidth, r.minutes), remove)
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
