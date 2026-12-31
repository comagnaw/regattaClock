package regatta

import (
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/text"
)

// A notice is plain text until it warns, then the amber strip; its text
// reads the same either way, and Show/Hide act on the whole of it.
func TestNotice(t *testing.T) {
	test.NewTempApp(t)
	n := newNotice(text.Note, "plain")
	if n.Text != "plain" || n.warn || !n.Label.Visible() || n.strip.Visible() {
		t.Errorf("new: %q warn=%v label=%v strip=%v", n.Text, n.warn, n.Label.Visible(), n.strip.Visible())
	}
	n.Warn("act on this")
	if n.Text != "act on this" || n.inStrip.Text != "act on this" || !n.warn || n.Label.Visible() || !n.strip.Visible() {
		t.Errorf("warn: %q/%q warn=%v label=%v strip=%v", n.Text, n.inStrip.Text, n.warn, n.Label.Visible(), n.strip.Visible())
	}
	n.SetText("done")
	if n.Text != "done" || n.warn || !n.Label.Visible() || n.strip.Visible() {
		t.Errorf("back to plain: %q warn=%v label=%v strip=%v", n.Text, n.warn, n.Label.Visible(), n.strip.Visible())
	}
	n.warnIf("")
	if n.Visible() || n.box.Visible() {
		t.Error("warnIf(\"\") left it shown")
	}
	n.warnIf("clash")
	if !n.Visible() || !n.warn || n.Text != "clash" {
		t.Errorf("warnIf: shown=%v warn=%v %q", n.Visible(), n.warn, n.Text)
	}
}
