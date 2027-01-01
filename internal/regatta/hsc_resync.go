package regatta

import (
	"context"
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/regattacentral"
	"github.com/comagnaw/regattaClock/internal/secretstore"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Re-sync on screen (hsc/resync.go): Check RC for changes... downloads the
// open regatta again, lists how it differs from the draft's download -
// grouped, a tick box each - and takes the ticked changes into the draft,
// keeping the HSC's work.

// checkRC downloads the open draft's regatta again and shows what changed.
func (v *hscView) checkRC() {
	if v.file == nil {
		return
	}
	c, err := newHSCClient()
	if err != nil {
		v.downloadStatus.Warn(common.HSCNeedSignIn)
		return
	}
	id := v.file.RegattaID
	v.downloadButton.Disable()
	v.checkButton.Disable()
	v.downloadStatus.SetText(common.HSCCheckingRC)
	done := func() {
		v.downloadButton.Enable()
		v.checkButton.Enable()
	}
	hscBackground(func() {
		ctx, cancel := context.WithTimeout(context.Background(), hscDownloadTimeout)
		defer cancel()
		next, err := downloadRegatta(ctx, c, id, func(n, total int) {
			fyne.Do(func() { v.downloadStatus.SetText(fmt.Sprintf(common.HSCDownloadingFormat, n, total)) })
		})
		fyne.Do(func() {
			done()
			if err != nil {
				applog.Warn("RegattaCentral re-sync download failed", "component", "hsc", "error", err)
				user, _ := secretstore.Get(regattacentral.SecretService, regattacentral.KeyUsername)
				v.downloadStatus.Warn(downloadErrorText(err, id, user))
				return
			}
			changes := v.file.Changes(next)
			if len(changes) == 0 {
				v.downloadStatus.SetText(fmt.Sprintf(common.HSCNoChangesFormat, v.file.Downloaded.Local().Format(common.HSCWhenFormat)))
				return
			}
			v.reviewChanges(next, changes)
		})
	})
}

// reviewChanges lists the changes, grouped, each with a tick box (ticked),
// and takes the ticked ones on Accept.
func (v *hscView) reviewChanges(next hsc.Regatta, changes []hsc.Change) {
	checks := make([]*widget.Check, len(changes))
	rows := container.NewVBox(text.NoteWrapping(common.HSCChangesIntro))
	for _, g := range changeGroups(changes) {
		rows.Add(text.BoldLabel(fmt.Sprintf(common.HSCChangeGroupFormat, g.title, len(g.items))))
		for _, i := range g.items {
			checks[i] = widget.NewCheck(changeText(changes[i]), nil)
			checks[i].SetChecked(true)
			rows.Add(checks[i])
		}
	}
	d := dialog.NewCustomConfirm(common.HSCChangesTitle, common.HSCChangesAccept, common.CancelButtonText,
		container.NewVScroll(rows), func(ok bool) {
			if !ok {
				v.downloadStatus.SetText(common.HSCChangesCancelled)
				return
			}
			var accepted []hsc.Change
			for i, c := range changes {
				if checks[i].Checked {
					accepted = append(accepted, c)
				}
			}
			v.acceptChanges(next, accepted, len(changes))
		}, v.r.window)
	d.Resize(fyne.NewSize(640, min(560, rows.MinSize().Height+160)))
	d.Show()
}

// acceptChanges takes the accepted changes into the draft and shows it: a
// draft that follows its settings is built again; a kept one has new boats
// in Unplaced and any event needing other races on the Format changed chip.
func (v *hscView) acceptChanges(next hsc.Regatta, accepted []hsc.Change, of int) {
	v.file.Settings = v.settings
	v.file.Resync(next, accepted, v.schoolList, time.Now())
	v.settings = v.file.Settings
	v.merged = v.file.Entries()
	v.regatta = &v.merged
	applog.Info("RegattaCentral changes taken", "component", "hsc", "accepted", len(accepted), "of", of)
	v.save()
	v.fillSeeds()
	v.fillLevels() // a new event can bring a new level
	if v.draftBand != nil {
		v.preview()
	}
	v.downloadStatus.SetText(fmt.Sprintf(common.HSCChangesTakenFormat, len(accepted), of))
}

// changeGroup is the changes of one kind, by index, under their heading.
type changeGroup struct {
	title string
	items []int
}

// changeGroups groups changes by kind, in the review's order.
func changeGroups(changes []hsc.Change) []changeGroup {
	order := []struct {
		kind  hsc.ChangeKind
		title string
	}{
		{hsc.ChangeRegatta, common.HSCChangeGroupRegatta},
		{hsc.ChangeEventAdded, common.HSCChangeGroupEventAdded},
		{hsc.ChangeEventGone, common.HSCChangeGroupEventGone},
		{hsc.ChangeAdded, common.HSCChangeGroupAdded},
		{hsc.ChangeWithdrawn, common.HSCChangeGroupWithdrawn},
		{hsc.ChangeMoved, common.HSCChangeGroupMoved},
		{hsc.ChangeStroke, common.HSCChangeGroupStroke},
		{hsc.ChangeSchool, common.HSCChangeGroupSchool},
		{hsc.ChangeBoat, common.HSCChangeGroupBoat},
		{hsc.ChangeCrew, common.HSCChangeGroupCrew},
	}
	var out []changeGroup
	for _, o := range order {
		g := changeGroup{title: o.title}
		for i, c := range changes {
			if c.Kind == o.kind {
				g.items = append(g.items, i)
			}
		}
		if len(g.items) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// changeText is one change's line in the review.
func changeText(c hsc.Change) string {
	switch c.Kind {
	case hsc.ChangeRegatta:
		return fmt.Sprintf(common.HSCChangeRegattaFormat, c.Was, c.Now)
	case hsc.ChangeEventAdded:
		return fmt.Sprintf(common.HSCChangeEventAddedFormat, c.Class, c.Now)
	case hsc.ChangeEventGone:
		return fmt.Sprintf(common.HSCChangeEventGoneFormat, c.Class, c.Was)
	case hsc.ChangeAdded:
		return fmt.Sprintf(common.HSCChangeAddedFormat, c.School, c.Class, c.Now)
	case hsc.ChangeWithdrawn:
		return fmt.Sprintf(common.HSCChangeWithdrawnFormat, c.School, c.Class)
	case hsc.ChangeMoved:
		return fmt.Sprintf(common.HSCChangeMovedFormat, c.School, c.Was, c.Now)
	case hsc.ChangeStroke:
		return fmt.Sprintf(common.HSCChangeStrokeFormat, c.School, c.Class, c.Was, c.Now)
	case hsc.ChangeSchool:
		return fmt.Sprintf(common.HSCChangeSchoolFormat, c.Class, c.Was, c.Now)
	case hsc.ChangeBoat:
		return fmt.Sprintf(common.HSCChangeBoatFormat, c.School, c.Class, orNone(c.Was), orNone(c.Now))
	case hsc.ChangeCrew:
		return fmt.Sprintf(common.HSCChangeCrewFormat, c.School, c.Class)
	}
	return ""
}

func orNone(s string) string {
	if s == "" {
		return common.HSCNoneChoice
	}
	return s
}
