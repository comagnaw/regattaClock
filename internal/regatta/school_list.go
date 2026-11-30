package regatta

import (
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish"
	"github.com/comagnaw/regattaClock/internal/schools"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The optional school list (docs/features/heat-sheet-metadata.md, "The
// school list"): chosen in Publish Destinations, recorded in finish.json, and
// used only by the destinations that take one (the web results). Without a
// list, school names publish as the Heat Sheet prints them.

// schoolListRow is the Publish Destinations dialog's School list row: the
// chosen file (or none), a button to choose one and one to clear it.
func (r *Regatta) schoolListRow(draft *publishDraft) fyne.CanvasObject {
	label := text.Truncating(schoolListText(draft.schoolList))
	var clear *widget.Button
	choose := widget.NewButton(common.ChooseFileButtonText, func() {
		fd := dialog.NewFileOpen(func(f fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, r.window)
				return
			}
			if f == nil {
				return // cancelled
			}
			_ = f.Close()
			draft.schoolList = filepath.FromSlash(f.URI().Path())
			label.SetText(schoolListText(draft.schoolList))
			clear.Enable()
		}, r.window)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
		fd.Show()
	})
	clear = widget.NewButton(common.ClearButtonText, func() {
		draft.schoolList = common.EmptyString
		label.SetText(schoolListText(draft.schoolList))
		clear.Disable()
	})
	if draft.schoolList == common.EmptyString {
		clear.Disable()
	}
	return container.NewVBox(
		text.Wrapping(common.SchoolListIntro),
		container.NewBorder(nil, nil, text.BoldLabel(common.SchoolListLabel), container.NewHBox(choose, clear), label),
	)
}

func schoolListText(path string) string {
	if path == common.EmptyString {
		return common.NoSchoolListText
	}
	return path
}

// setSchoolList records the school list's path in finish.json, guarded like
// the publish settings. Reports whether it was recorded.
func (r *Regatta) setSchoolList(path string) bool {
	if !r.isPublisher() || r.finishLog == nil {
		return false
	}
	if path == r.finishLog.SchoolList() {
		return true
	}
	if r.writesBlocked {
		r.showPublishError(common.PublishSettingsNotRecordedMessage)
		return false
	}
	prev := r.finishLog.Publish.Clone()
	r.finishLog.SetSchoolList(path)
	if err := store.SaveFinish(r.session, r.finishLog); err != nil {
		r.finishLog.Publish = prev
		applog.Error("school list not recorded", "component", "publish", "path", path, "error", err)
		r.showPublishError(common.PublishSettingsNotRecordedMessage)
		return false
	}
	applog.Info("school list set", "component", "publish", "path", path)
	return true
}

// schoolMapper returns the function a publish applies to the races it writes
// for a destination that takes the school list, or nil when no list is
// configured. A list that can't be loaded is an error: those destinations are
// not written rather than written with different names.
func (r *Regatta) schoolMapper() (func([]publish.PublishableRace) ([]publish.PublishableRace, []string), error) {
	path := r.finishLog.SchoolList()
	if path == common.EmptyString {
		return nil, nil
	}
	list, err := schools.Load(path)
	if err != nil {
		return nil, err
	}
	date := r.schedule.Date
	return func(races []publish.PublishableRace) ([]publish.PublishableRace, []string) {
		return publish.WithSchools(races, list, date)
	}, nil
}
