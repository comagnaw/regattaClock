package regatta

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The Hot Docks window lists every pair of races sharing a rower, coxswain
// or hull (Draft.Links), tightest first, beside the draft: an HSC moving
// races by hand sees which races are tied to the one they move and how
// much room each link has. It doesn't judge a move; that is the HSC's call.

// hotDocksWindow is the open Hot Docks window.
type hotDocksWindow struct {
	w     fyne.Window
	close *widget.Check // only pairs under twice the hot dock time
	count *widget.Label
	list  *fyne.Container
}

// hotDocksWindowSize fits a pair's line and its crews without crowding the
// draft beside it.
var hotDocksWindowSize = fyne.NewSize(560, 520)

// openHotDocks opens the Hot Docks window, or brings it forward.
func (v *hscView) openHotDocks() {
	if v.hotDocks != nil {
		v.hotDocks.w.RequestFocus()
		return
	}
	w := v.r.App.NewWindow(fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, common.HSCHotDocksTitle))
	h := &hotDocksWindow{w: w, count: text.NoteWrapping(""), list: container.NewVBox()}
	h.close = widget.NewCheck("", func(bool) { v.refreshHotDocks() })
	h.close.SetChecked(true)
	top := container.NewVBox(h.close, h.count, widget.NewSeparator())
	w.SetContent(container.NewBorder(top, nil, nil, nil, container.NewVScroll(h.list)))
	w.Resize(hotDocksWindowSize)
	w.SetOnClosed(func() {
		if v.hotDocks == h {
			v.hotDocks = nil
		}
	})
	v.hotDocks = h
	v.refreshHotDocks()
	w.Show()
}

// closeHotDocks closes the window, as a regatta closes.
func (v *hscView) closeHotDocks() {
	if v.hotDocks != nil {
		h := v.hotDocks
		v.hotDocks = nil
		h.w.Close()
	}
}

// refreshHotDocks fills the window from the draft, when it is open.
func (v *hscView) refreshHotDocks() {
	h := v.hotDocks
	if h == nil {
		return
	}
	need := v.settings.HotDockMinutes()
	h.close.Text = fmt.Sprintf(common.HSCHotDocksCloseFormat, 2*need)
	h.close.Refresh()
	h.list.RemoveAll()
	var links []hsc.HotDock
	if v.draft != nil {
		links = hotDockRows(v.draft.Links, h.close.Checked, need)
	}
	total, under := 0, 0
	if v.draft != nil {
		total = len(v.draft.Links)
		for _, l := range v.draft.Links {
			if l.Minutes < need {
				under++
			}
		}
	}
	h.count.SetText(fmt.Sprintf(common.HSCHotDocksCountFormat, total, under, need))
	if len(links) == 0 {
		h.list.Add(text.NoteWrapping(common.HSCHotDocksNone))
	}
	for _, l := range links {
		first := l.First
		pair := widget.NewButton(hotDockPairText(v.draft, l, need), func() { v.gotoRace(strconv.Itoa(first)) })
		pair.Alignment = widget.ButtonAlignLeading
		pair.Importance = widget.LowImportance
		if l.Minutes < need {
			pair.Importance = widget.WarningImportance
		}
		h.list.Add(pair)
		for _, line := range hotDockCrewLines(v.draft, l) {
			h.list.Add(text.Note(line))
		}
	}
	h.list.Refresh()
}

// hotDockRows are the links to list, tightest first (then by race): with
// close, only those under twice need minutes apart.
func hotDockRows(all []hsc.HotDock, close bool, need int) []hsc.HotDock {
	var out []hsc.HotDock
	for _, l := range all {
		if !close || l.Minutes < 2*need {
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Minutes != out[j].Minutes {
			return out[i].Minutes < out[j].Minutes
		}
		if out[i].First != out[j].First {
			return out[i].First < out[j].First
		}
		return out[i].Second < out[j].Second
	})
	return out
}

// hotDockPairText is a pair's line: "#12 W-1x Heat 1 - #18 W-2x Final ·
// 45 min (40 needed) · shared rower or cox".
func hotDockPairText(d *hsc.Draft, l hsc.HotDock, need int) string {
	by := common.HSCHotDocksByPerson
	if l.Hull {
		by = common.HSCHotDocksByHull
	}
	return fmt.Sprintf(common.HSCHotDocksPairFormat, l.First, raceName(d, l.First), l.Second, raceName(d, l.Second), l.Minutes, need, by)
}

// hotDockCrewLines name the pair's crews as the sheet does, each where it
// races: "#12 lane 3: Lakeside Crew, I. Surname (W-1x)".
func hotDockCrewLines(d *hsc.Draft, l hsc.HotDock) []string {
	var out []string
	for _, id := range l.Entries {
		for _, n := range []int{l.First, l.Second} {
			if n < 1 || n > len(d.Races) {
				continue
			}
			r := d.Races[n-1]
			for lane := 1; lane <= hsc.Lanes; lane++ {
				ln := r.Lanes[lane]
				if ln.EntryID != id {
					continue
				}
				who := ln.School
				if ln.Rower != "" {
					who += ", " + ln.Rower
				}
				event := r.Class
				if ln.Event != "" {
					event = ln.Event
				}
				out = append(out, strings.TrimSpace(fmt.Sprintf(common.HSCHotDocksCrewFormat, n, lane, who, event)))
			}
		}
	}
	return out
}
