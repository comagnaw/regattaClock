package regatta

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
)

// dialogText is every label on the dialogs on show, joined.
func dialogText(t *testing.T, v *hscView) string {
	t.Helper()
	return strings.Join(hscLabelTexts(dialogWidgets[*widget.Label](t, v)), " | ")
}

// At start-up the HSC names the last regatta and asks before opening it;
// with none, it offers only to open or start one.
func TestHSCStartupDialog(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	if hasDialogButton(t, r.heatSheet, common.HSCStartContinue) {
		t.Error("Continue offered with no last regatta")
	}
	loadTestRegatta(t, r.heatSheet)
	folder := filepath.Dir(r.heatSheet.filePath)

	r.startHeatSheetCreator()
	v := r.heatSheet
	if v.file != nil {
		t.Fatal("a draft opened before Continue")
	}
	got := dialogText(t, v)
	for _, want := range []string{"Test Spring Regatta", "2 events, 4 entries", "Folder: " + folder, "Version: Untitled"} {
		if !strings.Contains(got, want) {
			t.Errorf("dialog %q lacks %q", got, want)
		}
	}
	test.Tap(dialogButton(t, v, common.HSCStartContinue))
	if v.file == nil || v.regatta == nil || v.regatta.Name != "Test Spring Regatta" {
		t.Fatal("Continue didn't open the last draft")
	}
	if v.folderLabel.Text != folder {
		t.Errorf("regatta folder = %q, want %q", v.folderLabel.Text, folder)
	}

	// Cancel at start-up goes back to the persona picker.
	r.startHeatSheetCreator()
	test.Tap(dialogButton(t, r.heatSheet, common.CancelButtonText))
	if r.mode != modeUnset {
		t.Error("Cancel stayed in the HSC")
	}
}

// hasDialogButton reports whether a dialog on show has the button.
func hasDialogButton(t *testing.T, v *hscView, label string) bool {
	t.Helper()
	for _, b := range dialogWidgets[*widget.Button](t, v) {
		if b.Text == label {
			return true
		}
	}
	return false
}

// Switch Regatta... to a new regatta clears every tab; opening a folder
// opens the regatta in it.
func TestHSCSwitchRegatta(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.seedEntry(11).SetText("1")
	first := v.filePath

	v.switchRegatta()
	if !strings.Contains(dialogText(t, v), common.HSCSwitchOpenNow) {
		t.Errorf("switch dialog = %q", dialogText(t, v))
	}
	v.chooser.close()
	dir := t.TempDir()
	v.newInFolder(dir, func() {})
	w := r.heatSheet
	if w == v || w.file != nil || w.regatta != nil || w.regattaID.Text != "" || w.tabs.SelectedIndex() != 0 {
		t.Fatalf("new regatta: file %v, id %q, tab %d", w.file, w.regattaID.Text, w.tabs.SelectedIndex())
	}
	if w.regattaFolder() != dir || w.folderLabel.Text != dir || w.barState.Text != common.HSCNoDraft {
		t.Errorf("folder %q, line %q, bar %q", w.regattaFolder(), w.folderLabel.Text, w.barState.Text)
	}

	// The first regatta's folder: one draft, confirmed, then open.
	w.openFolder(filepath.Dir(first), func() {})
	if !strings.Contains(dialogText(t, w), "Test Spring Regatta") {
		t.Errorf("confirm = %q", dialogText(t, w))
	}
	test.Tap(dialogButton(t, w, common.HSCOpenButton))
	x := r.heatSheet
	if x.file == nil || x.filePath != first || x.settings.Seeds[11] != 1 {
		t.Errorf("opened %q with seeds %v", x.filePath, x.settings.Seeds)
	}

	// A new regatta in a folder that holds one offers to open it instead.
	x.newInFolder(filepath.Dir(first), func() {})
	if !strings.Contains(dialogText(t, x), "already holds Test Spring Regatta") {
		t.Errorf("taken = %q", dialogText(t, x))
	}
}
