package regatta

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// notice is a message line on an HSC tab that is plain text for progress
// and confirmations, and the app's amber notice strip (uitheme.CautionStrip)
// for something the HSC should act on - a hot dock, a failed download, a
// field still to fill in. Put box in the layout, never the notice itself.
//
// It holds two labels with the same text - the plain one, embedded so Text
// reads either way, and one inside the strip - because a label once drawn
// under the strip's forced light palette keeps it.
type notice struct {
	*widget.Label
	inStrip *widget.Label
	strip   *fyne.Container
	box     *fyne.Container
	warn    bool
}

// newNotice makes a plain notice of msg; style is the internal/text factory
// both its labels come from.
func newNotice(style func(string) *widget.Label, msg string) *notice {
	n := &notice{Label: style(msg), inStrip: style(msg)}
	pad := theme.Padding()
	n.strip = uitheme.CautionStrip(container.New(layout.NewCustomPaddedLayout(0, 0, pad, pad), n.inStrip))
	n.strip.Hide()
	n.box = container.NewStack(n.Label, n.strip)
	return n
}

// SetText shows s as plain text.
func (n *notice) SetText(s string) { n.set(s, false) }

// Warn shows s in the amber strip.
func (n *notice) Warn(s string) { n.set(s, true) }

func (n *notice) set(s string, warn bool) {
	n.warn = warn
	n.Label.SetText(s)
	n.inStrip.SetText(s)
	if warn {
		n.Label.Hide()
		n.strip.Show()
	} else {
		n.strip.Hide()
		n.Label.Show()
	}
	n.box.Refresh()
}

// Show, Hide and Visible act on the whole notice, not the plain label.
func (n *notice) Show()         { n.box.Show() }
func (n *notice) Hide()         { n.box.Hide() }
func (n *notice) Visible() bool { return n.box.Visible() }
func (n *notice) Refresh()      { n.box.Refresh() }

// warnIf shows s in the amber strip, or hides the notice when s is "".
func (n *notice) warnIf(s string) {
	n.Warn(s)
	if s == "" {
		n.Hide()
	} else {
		n.Show()
	}
}
