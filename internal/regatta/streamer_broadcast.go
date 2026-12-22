package regatta

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer's Broadcast panel (docs/features/personas/streamer-overlays.md)
// holds the words the stream shows that no timing file carries: the title -
// organiser, regatta and date - on every overlay's title bar and on the
// Title Overlay's title page, and the Intermission Overlay's break message.
// The STM types them on the race tree; every overlay follows as they type.
// They are kept in the app's preferences - the organiser for every regatta,
// the rest per regatta - so a restart keeps them and the Streamer still
// writes no regatta file.

// Title Overlay and break message spots and sizes, in canvas pixels: where
// the hand-made OBS text sat.
const (
	titlePageSize    = float32(128)
	titlePageTop     = float32(352)
	breakMessageSize = float32(70)
	breakMessageTop  = float32(744)
)

// titlePageLines - the title page's lines: organiser, regatta, date.
const titlePageLines = 3

// onAirTitle is the Title Overlay's kind, apart from windows[] like the
// Intermission Overlay's.
const onAirTitle = onAirIntermission + 1

// The per-regatta broadcast preferences' fields (common.PrefBroadcastFormat).
const (
	broadcastRegatta = "Regatta"
	broadcastDate    = "Date"
	broadcastReason  = "Reason"
	broadcastResume  = "Resume"
)

// broadcast is what the STM has typed for the stream, with the Heat
// Sheet's name and date standing in for a regatta or date never typed.
type broadcast struct {
	organiser, regatta, date string
	reason, resume           string
}

// title is the stream's title: its non-empty parts.
func (b broadcast) title() []string { return titleParts(b.organiser, b.regatta, b.date) }

// message is the Intermission Overlay's break message: the reason, then
// " - Resuming at 13:37" when a valid resume time is set; empty with no
// reason.
func (b broadcast) message() string {
	reason := strings.TrimSpace(b.reason)
	if reason == common.EmptyString {
		return common.EmptyString
	}
	if at, ok := parseResume(b.resume); ok && at != common.EmptyString {
		return fmt.Sprintf(common.OverlayBreakResumeFormat, reason, at)
	}
	return reason
}

// parseResume reads a resume time, 24-hour "13:37" (or "9:05"), as the
// overlay writes it. An empty time is valid and shows none; ok is false for
// anything else.
func parseResume(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == common.EmptyString {
		return common.EmptyString, true
	}
	t, err := time.Parse(common.BreakResumeLayout, s)
	if err != nil {
		return common.EmptyString, false
	}
	return t.Format(common.BreakResumeLayout), true
}

// broadcastPref is a per-regatta broadcast preference's key.
func (r *Regatta) broadcastPref(field string) string {
	key := common.EmptyString
	if r.schedule != nil {
		key = store.RegattaKey(r.schedule.Name, r.schedule.Date)
	}
	return fmt.Sprintf(common.PrefBroadcastFormat, key, field)
}

// broadcastSettings is the broadcast as saved, with its defaults: the Heat
// Sheet's name and date (as overlayDate writes it), and a scheduled break.
func (r *Regatta) broadcastSettings() broadcast {
	p := r.App.Preferences()
	name, date := common.EmptyString, common.EmptyString
	if r.schedule != nil {
		name, date = strings.TrimSpace(r.schedule.Name), overlayDate(r.schedule.Date)
	}
	return broadcast{
		organiser: p.String(common.PrefBroadcastOrganiser),
		regatta:   p.StringWithFallback(r.broadcastPref(broadcastRegatta), name),
		date:      p.StringWithFallback(r.broadcastPref(broadcastDate), date),
		reason:    p.StringWithFallback(r.broadcastPref(broadcastReason), common.BreakReasonScheduled),
		resume:    p.String(r.broadcastPref(broadcastResume)),
	}
}

// refreshBroadcast writes the broadcast into every overlay: the title bars,
// the title page and the break message.
func (r *Regatta) refreshBroadcast() {
	s := r.onAir
	if s == nil {
		return
	}
	b := r.broadcastSettings()
	bar := titleBarText(b.title()...)
	for _, o := range []*overlayStage{s.race.overlayStage, s.results.overlayStage, s.slides.overlay.overlayStage} {
		if o.title.Text != bar {
			o.setTitle(bar)
			o.stage.Refresh()
		}
	}
	s.titlePage.set(b.title())
	s.slides.overlay.setMessage(b.message())
	if r.broadcastItem != nil {
		r.broadcastItem.Title = fmt.Sprintf(common.BroadcastPanelTitleFormat, bar)
		r.broadcastAccordion.Refresh()
	}
}

// titleOverlay is the Title Overlay: the title page, the title's parts one
// per line, centred, for the regatta title scene. It has no title bar.
type titleOverlay struct {
	*overlayStage
	win   *onAirWindow
	lines []*canvas.Text
	block *overlayPart
}

// newTitleOverlay builds the Title Overlay at scale k, blank.
func newTitleOverlay(k float32) *titleOverlay {
	o := &titleOverlay{overlayStage: newOverlayStage(k, false)}
	box := container.New(layout.NewCustomPaddedVBoxLayout(overlayRowGap * k))
	for range titlePageLines {
		l := text.OverlayLineCenter(common.EmptyString, titlePageSize*k)
		l.Color = uitheme.White
		l.Hide()
		o.lines = append(o.lines, l)
		box.Add(l)
	}
	o.block = o.add(&overlayPart{obj: box, anchor: anchorTopCentre, x: canvasWidth / 2, y: titlePageTop})
	return o
}

// set writes the title page, one part per line from the top; an unused line
// is hidden, and a line too long for the safe width is drawn smaller.
func (o *titleOverlay) set(parts []string) {
	for i, l := range o.lines {
		t := common.EmptyString
		if i < len(parts) {
			t = parts[i]
		}
		l.Text, l.TextSize = t, o.fit(t, titlePageSize)
		if t == common.EmptyString {
			l.Hide()
		} else {
			l.Show()
		}
	}
	o.stage.Refresh()
}

// setMessage writes the Intermission Overlay's break message, drawn smaller
// if too long for the safe width.
func (o *intermissionOverlay) setMessage(t string) {
	if o.message.Text == t {
		return
	}
	o.message.Text, o.message.TextSize = t, o.fit(t, breakMessageSize)
	o.stage.Refresh()
}

// broadcastPanel is the Streamer's Broadcast panel in the race-tree header:
// a collapsed strip whose heading shows the title bar, opening onto the
// title's three fields and the intermission's reason and resume time.
// Every change is saved and drawn at once; there is no Apply. Beside it,
// always in reach, is Show Clock (clockToggle).
func (r *Regatta) broadcastPanel() fyne.CanvasObject {
	b := r.broadcastSettings()
	prefs := r.App.Preferences()
	field := func(e *widget.Entry, value, pref string) *widget.Entry {
		e.SetText(value) // before OnChanged: showing a default does not save it
		e.OnChanged = func(s string) {
			prefs.SetString(pref, s)
			r.refreshBroadcast()
		}
		return e
	}
	organiser := field(widget.NewEntry(), b.organiser, common.PrefBroadcastOrganiser)
	organiser.SetPlaceHolder(common.BroadcastOrganiserPlaceholder)
	regatta := field(widget.NewEntry(), b.regatta, r.broadcastPref(broadcastRegatta))
	date := field(widget.NewEntry(), b.date, r.broadcastPref(broadcastDate))
	reason := widget.NewSelectEntry([]string{common.BreakReasonScheduled, common.BreakReasonWeather})
	field(&reason.Entry, b.reason, r.broadcastPref(broadcastReason))
	resume := field(widget.NewEntry(), b.resume, r.broadcastPref(broadcastResume))
	resume.SetPlaceHolder(common.BreakResumePlaceholder)
	resume.Validator = func(s string) error {
		if _, ok := parseResume(s); !ok {
			return errors.New(common.BreakResumeInvalid)
		}
		return nil
	}

	title := widget.NewForm(
		widget.NewFormItem(common.BroadcastOrganiserLabel, organiser),
		widget.NewFormItem(common.BroadcastRegattaLabel, regatta),
		widget.NewFormItem(common.BroadcastDateLabel, date),
	)
	intermission := widget.NewForm(
		widget.NewFormItem(common.BreakReasonLabel, reason),
		widget.NewFormItem(common.BreakResumeLabel, resume),
	)
	r.broadcastItem = widget.NewAccordionItem(
		fmt.Sprintf(common.BroadcastPanelTitleFormat, titleBarText(b.title()...)),
		container.NewGridWithColumns(2, title, intermission))
	r.broadcastAccordion = widget.NewAccordion(r.broadcastItem)
	return container.New(layout.NewCustomPaddedLayout(viewMargin/2, 0, viewMargin, viewMargin),
		container.NewBorder(nil, nil, nil, r.clockToggle(), r.broadcastAccordion))
}

// clockToggle is Show Clock: unticked, the Race Overlay hides its running
// clock and winning-time line for every race, until it is ticked again. It
// is not saved - every session starts with the clock shown, so a clock
// hidden for one moment is never missing at the next regatta.
func (r *Regatta) clockToggle() *widget.Check {
	c := widget.NewCheck(common.ShowClockLabel, nil)
	c.SetChecked(r.onAir == nil || !r.onAir.clockHidden) // the panel is rebuilt with the race tree
	c.OnChanged = r.setClockShown
	return c
}

// setClockShown shows or hides the Race Overlay's clock and winning-time
// line. The clock keeps running while hidden, so it comes back showing the
// right time.
func (r *Regatta) setClockShown(shown bool) {
	s := r.onAir
	if s == nil || s.clockHidden == !shown {
		return
	}
	s.clockHidden = !shown
	if shown {
		s.race.clock.obj.Show()
	} else {
		s.race.clock.obj.Hide()
	}
	s.race.stage.Refresh()
	applog.Info("overlay clock shown", "component", "streamer", "shown", shown)
}
