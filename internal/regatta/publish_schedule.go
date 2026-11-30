package regatta

import (
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/publish/destinations"
)

// Publish Schedule and its refresh (docs/features/heat-sheet-metadata.md,
// "Every scheduled race in the web results"): the primary finish timer can
// publish every scheduled race before any has results, so parents and coaches
// can follow the day on the results page; when the RD's schedule changes
// afterwards, a banner offers a one-click refresh. Neither happens without
// the PFT's click.

// scheduleKinds is the enabled destinations Publish Schedule writes: those
// available that list every scheduled race (destinations.Kind.TakesSchedule).
// RegattaCentral is never one of them.
func (r *Regatta) scheduleKinds() []destinations.Kind {
	var out []destinations.Kind
	for _, k := range r.enabledKinds() {
		if k.Available && k.TakesSchedule {
			out = append(out, k)
		}
	}
	return out
}

// publishSchedule writes the schedule to every schedule destination, asking
// for any missing folder first, like a race's Publish. No race's results are
// added; races already published keep theirs.
func (r *Regatta) publishSchedule() {
	if r.publishing || r.schedule == nil {
		return
	}
	var missing []string
	for _, k := range r.scheduleKinds() {
		if k.NeedsFolder && r.resultsPath(k.ID) == common.EmptyString {
			missing = append(missing, k.ID)
		}
	}
	if len(missing) > 0 {
		r.ensureResultsDirs(missing, nil, func() { r.publishTargets(0, true) })
		return
	}
	r.publishTargets(0, true)
}

// publishScheduleBar is the race tree's Publish Schedule button, right-aligned
// under the title. Only the primary finish timer's tree has it.
func (r *Regatta) publishScheduleBar() fyne.CanvasObject {
	r.publishScheduleBtn = widget.NewButton(common.PublishScheduleButtonText, r.publishSchedule)
	r.refreshPublishScheduleButton()
	return container.New(
		layout.NewCustomPaddedLayout(viewMargin/2, 0, viewMargin, viewMargin),
		container.NewHBox(layout.NewSpacer(), r.publishScheduleBtn),
	)
}

// refreshPublishScheduleButton enables Publish Schedule when a schedule
// destination is chosen and no publish is in flight.
func (r *Regatta) refreshPublishScheduleButton() {
	if r.publishScheduleBtn == nil {
		return
	}
	setEnabled(r.publishScheduleBtn, !r.publishing && r.schedule != nil && len(r.scheduleKinds()) > 0)
}

// scheduleRefreshBannerWidget builds the (hidden) banner that offers the
// one-click refresh. showRaceTree rebuilds it with the tree, so its state
// lives in r.scheduleRefreshPending.
func (r *Regatta) scheduleRefreshBannerWidget() fyne.CanvasObject {
	r.scheduleRefreshBanner = newActionBanner(common.RefreshPublishedScheduleButtonText, r.publishSchedule, func() {
		r.scheduleRefreshPending = false
		r.refreshScheduleRefreshBanner()
	})
	r.refreshScheduleRefreshBanner()
	return r.scheduleRefreshBanner.root
}

func (r *Regatta) refreshScheduleRefreshBanner() {
	if r.scheduleRefreshBanner == nil {
		return
	}
	if r.scheduleRefreshPending {
		r.scheduleRefreshBanner.show(common.PublishedScheduleChangedBanner)
		return
	}
	r.scheduleRefreshBanner.hide()
}

// noteScheduleChangeForPublish offers the refresh when the schedule changed
// and it has already been published somewhere. A schedule never published
// is left to Publish Schedule (or a race's Publish) to write the first time.
func (r *Regatta) noteScheduleChangeForPublish(changed bool) {
	if !changed || !r.isPublisher() || !r.schedulePublished() {
		return
	}
	r.scheduleRefreshPending = true
	r.refreshScheduleRefreshBanner()
}

// schedulePublished reports whether any schedule destination's output
// already exists for this regatta.
func (r *Regatta) schedulePublished() bool {
	for _, k := range r.scheduleKinds() {
		if path := r.resultsPath(k.ID); path != common.EmptyString {
			if _, err := os.Stat(path); err == nil {
				return true
			}
		}
	}
	return false
}
