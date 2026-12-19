package uitheme

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestPulse_RunsOnlyWhileTextsAttached(t *testing.T) {
	test.NewTempApp(t)
	p := NewPulse()
	a, b := canvas.NewText("On the Water", nil), canvas.NewText("On the Water", nil)

	if p.Running() {
		t.Fatal("a new pulse should be idle")
	}
	p.Add(a)
	p.Add(a) // adding twice is a no-op
	p.Add(b)
	if !p.Running() || p.Len() != 2 {
		t.Fatalf("running=%v len=%d, want running with 2 texts", p.Running(), p.Len())
	}
	p.Remove(a)
	if !p.Running() {
		t.Error("the pulse should keep running while a text is attached")
	}
	p.Remove(b)
	if p.Running() || p.Len() != 0 {
		t.Errorf("running=%v len=%d, want idle once the last text detaches", p.Running(), p.Len())
	}
}

func TestPulse_FadesEveryTextTogetherAndResetsOnRemove(t *testing.T) {
	app := test.NewTempApp(t)
	app.Settings().SetTheme(Themed(theme.VariantLight))
	p := NewPulse()
	a, b := canvas.NewText("x", nil), canvas.NewText("y", nil)
	p.Add(a)
	p.Add(b)
	defer p.Clear()

	text := Color(theme.ColorNameForeground)
	p.tick(0)
	if a.Color != PulseColor(text, 0) || a.Color != text {
		t.Errorf("at 0: %v, want the theme text colour %v", a.Color, text)
	}
	p.tick(1)
	if a.Color != color.Color(LogoWaterBlue) || b.Color != a.Color {
		t.Errorf("at 1: a=%v b=%v, want both the brand blue", a.Color, b.Color)
	}
	p.tick(0.5)
	if a.Color == text || a.Color == color.Color(LogoWaterBlue) || b.Color != a.Color {
		t.Errorf("at 0.5: a=%v b=%v, want both a mix", a.Color, b.Color)
	}

	p.Remove(a)
	if a.Color != text {
		t.Errorf("a removed text = %v, want the theme text colour %v", a.Color, text)
	}
}

// The text end of the fade is the live theme's: a Light/Dark switch is
// picked up on the next frame.
func TestPulse_FollowsThemeSwitch(t *testing.T) {
	app := test.NewTempApp(t)
	p := NewPulse()
	a := canvas.NewText("x", nil)
	p.Add(a)
	defer p.Clear()

	app.Settings().SetTheme(Themed(theme.VariantDark))
	p.tick(0)
	dark := a.Color
	app.Settings().SetTheme(Themed(theme.VariantLight))
	p.tick(0)
	if a.Color == dark {
		t.Errorf("text colour %v did not follow the switch to light", a.Color)
	}
	if a.Color != Themed(theme.VariantLight).Color(theme.ColorNameForeground, theme.VariantLight) {
		t.Errorf("light text end = %v, want the light theme's text colour", a.Color)
	}
}

func TestPulse_ClearDetachesAll(t *testing.T) {
	test.NewTempApp(t)
	p := NewPulse()
	p.Add(canvas.NewText("x", nil))
	p.Add(canvas.NewText("y", nil))
	p.Clear()
	if p.Running() || p.Len() != 0 {
		t.Errorf("after Clear: running=%v len=%d", p.Running(), p.Len())
	}
}
