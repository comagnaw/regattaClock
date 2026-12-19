package uitheme

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// contrast is the WCAG 2 contrast ratio between two colours.
func contrast(a, b color.Color) float64 {
	lum := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		ch := func(v uint32) float64 {
			s := float64(v) / 0xFFFF
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(bl)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// The amber must read as normal-size text (WCAG AA, 4.5:1) on each theme's
// button.
func TestActionAmber_Contrast(t *testing.T) {
	for _, v := range []struct {
		name    string
		variant fyne.ThemeVariant
	}{{"dark", theme.VariantDark}, {"light", theme.VariantLight}} {
		btn := Themed(v.variant).Color(theme.ColorNameButton, v.variant)
		if c := contrast(ActionAmber(v.variant), btn); c < 4.5 {
			t.Errorf("%s: amber on button contrast %.2f, want >= 4.5", v.name, c)
		}
	}
}

func TestActionText_FollowsAppTheme(t *testing.T) {
	app := test.NewTempApp(t)

	app.Settings().SetTheme(Themed(theme.VariantDark))
	if got := ActionText.Color(theme.ColorNameForeground, theme.VariantLight); got != ActionAmberDark {
		t.Errorf("dark app theme: foreground = %v, want the dark amber (the in-app choice, not the OS variant)", got)
	}
	if got, want := ActionText.Color(theme.ColorNameButton, theme.VariantDark), Themed(theme.VariantDark).Color(theme.ColorNameButton, theme.VariantDark); got != want {
		t.Errorf("button colour = %v, want the app theme's %v", got, want)
	}
	if got, want := ActionText.Color(theme.ColorNameDisabled, theme.VariantDark), Themed(theme.VariantDark).Color(theme.ColorNameDisabled, theme.VariantDark); got != want {
		t.Errorf("disabled text = %v, want the app theme's muted %v", got, want)
	}

	app.Settings().SetTheme(Themed(theme.VariantLight))
	if got := ActionText.Color(theme.ColorNameForeground, theme.VariantDark); got != ActionAmberLight {
		t.Errorf("light app theme: foreground = %v, want the light amber", got)
	}
	if got, want := LiveText.Color(theme.ColorNameForeground, theme.VariantLight), Themed(theme.VariantLight).Color(theme.ColorNameForeground, theme.VariantLight); got != want {
		t.Errorf("LiveText foreground = %v, want the app theme's %v", got, want)
	}
}
