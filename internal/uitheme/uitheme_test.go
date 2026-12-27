package uitheme

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestThemedColor_PrimaryIsAccentOnBothVariants(t *testing.T) {
	for _, v := range []fyne.ThemeVariant{theme.VariantLight, theme.VariantDark} {
		got := Themed(v).Color(theme.ColorNamePrimary, v)
		if got != color.Color(LogoWaterBlue) {
			t.Errorf("variant %d primary = %v, want LogoWaterBlue", v, got)
		}
	}
}

func TestThemedColor_DarkRetintsSurfaces(t *testing.T) {
	dark := Themed(theme.VariantDark)

	if got := dark.Color(theme.ColorNameBackground, theme.VariantDark); got != color.Color(BrandNavy) {
		t.Errorf("dark background = %v, want BrandNavy", got)
	}

	// A surface that is retinted goes through shade(); assert it changed from the
	// default theme's neutral grey and stayed a shade of navy (blue dominant).
	def := theme.DefaultTheme().Color(theme.ColorNameButton, theme.VariantDark)
	got := dark.Color(theme.ColorNameButton, theme.VariantDark)
	if got == def {
		t.Fatalf("dark button colour was not retinted: %v", got)
	}
	r, g, b, _ := got.RGBA()
	if b <= r || b <= g {
		t.Errorf("retinted button %v is not blue-dominant (r=%d g=%d b=%d)", got, r, g, b)
	}

	// Error stays semantic (not in darkSurfaces), so it is untouched.
	if got, want := dark.Color(theme.ColorNameError, theme.VariantDark),
		theme.DefaultTheme().Color(theme.ColorNameError, theme.VariantDark); got != want {
		t.Errorf("dark error = %v, want the default %v (semantic colours are not retinted)", got, want)
	}
}

func TestThemedColor_LightDefersToDefault(t *testing.T) {
	light := Themed(theme.VariantLight)
	got := light.Color(theme.ColorNameBackground, theme.VariantLight)
	want := theme.DefaultTheme().Color(theme.ColorNameBackground, theme.VariantLight)
	if got != want {
		t.Errorf("light background = %v, want the default %v (surfaces retint in dark only)", got, want)
	}
}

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

// TestThemedColor_LightMatchesDarkControlContrast: the light theme keeps the
// dark theme's contrast between a button and the window, enabled text and
// the button, disabled text and the button, and enabled and disabled text -
// so an active button reads as active in both (within 0.5 of dark, and the
// enabled text at least WCAG AA).
func TestThemedColor_LightMatchesDarkControlContrast(t *testing.T) {
	ratios := func(v fyne.ThemeVariant) map[string]float64 {
		th := Themed(v)
		c := func(n fyne.ThemeColorName) color.Color { return th.Color(n, v) }
		return map[string]float64{
			"button vs window":    contrast(c(theme.ColorNameButton), c(theme.ColorNameBackground)),
			"enabled text":        contrast(c(theme.ColorNameForeground), c(theme.ColorNameButton)),
			"disabled text":       contrast(c(theme.ColorNameDisabled), c(theme.ColorNameDisabledButton)),
			"enabled vs disabled": contrast(c(theme.ColorNameForeground), c(theme.ColorNameDisabled)),
		}
	}
	dark, light := ratios(theme.VariantDark), ratios(theme.VariantLight)
	for name, d := range dark {
		if l := light[name]; math.Abs(l-d) > 0.5 && !(name == "enabled text" && l > d) {
			t.Errorf("%s: light %.2f, dark %.2f - want the light theme within 0.5 of dark", name, l, d)
		}
	}
	if light["enabled text"] < 4.5 {
		t.Errorf("light enabled text contrast %.2f, want >= 4.5", light["enabled text"])
	}
}

func TestThemedColor_LightKeepsWindowAndSemanticColours(t *testing.T) {
	light := Themed(theme.VariantLight)
	for _, n := range []fyne.ThemeColorName{theme.ColorNameBackground, theme.ColorNameOverlayBackground,
		theme.ColorNameError, theme.ColorNameWarning, theme.ColorNameSuccess} {
		if got, want := light.Color(n, theme.VariantLight), theme.DefaultTheme().Color(n, theme.VariantLight); got != want {
			t.Errorf("light %s = %v, want the default %v", n, got, want)
		}
	}
}

func TestReverseCardColors_SwapByVariant(t *testing.T) {
	card, ink := ReverseCardColors(theme.VariantLight)
	if card != color.Color(BrandNavy) || ink != color.Color(White) {
		t.Errorf("light card/ink = %v/%v, want navy/white", card, ink)
	}
	card, ink = ReverseCardColors(theme.VariantDark)
	if card != color.Color(White) || ink != color.Color(BrandNavy) {
		t.Errorf("dark card/ink = %v/%v, want white/navy", card, ink)
	}
}

func TestLightCard_LightBackgroundAndPalette(t *testing.T) {
	test.NewApp()

	card := LightCard(Rule(1, theme.ColorNameForeground))
	if len(card.Objects) != 2 {
		t.Fatalf("LightCard should stack a fill under an override, got %d objects", len(card.Objects))
	}
	rect, ok := card.Objects[0].(*canvas.Rectangle)
	if !ok {
		t.Fatal("first object should be the card fill rectangle")
	}
	// The light theme's own window background - no new colour.
	if want := Themed(theme.VariantLight).Color(theme.ColorNameBackground, theme.VariantLight); rect.FillColor != want {
		t.Errorf("card fill = %v, want the light background %v", rect.FillColor, want)
	}
	over, ok := card.Objects[1].(*container.ThemeOverride)
	if !ok {
		t.Fatal("body should be wrapped in a ThemeOverride")
	}
	if over.Theme != LightOverride {
		t.Error("body should be forced to the light palette (dark text)")
	}
}

func TestRule_SetsMinHeight(t *testing.T) {
	r := Rule(3, theme.ColorNameForeground)
	if h := r.MinSize().Height; h != 3 {
		t.Errorf("rule min height = %v, want 3", h)
	}
}

func TestColor_ResolvesAgainstLiveTheme(t *testing.T) {
	app := test.NewApp()
	app.Settings().SetTheme(Themed(theme.VariantDark))

	if got := Color(theme.ColorNamePrimary); got != color.Color(LogoWaterBlue) {
		t.Errorf("Color(primary) = %v, want LogoWaterBlue", got)
	}
}

func TestFramingHelpers_Build(t *testing.T) {
	test.NewApp() // a fyne app must exist for theme.Padding()

	if c := FullBleed(Rule(2, theme.ColorNameSeparator)); c == nil || len(c.Objects) != 1 {
		t.Fatal("FullBleed should wrap exactly one object")
	}
	if b := AccentBand(Rule(1, theme.ColorNameForeground), 4); b == nil {
		t.Fatal("AccentBand returned nil")
	}
	if b := CautionBand(Rule(1, theme.ColorNameForeground), 4); b == nil {
		t.Fatal("CautionBand returned nil")
	}
	strip := CautionStrip(Rule(1, theme.ColorNameForeground))
	if strip == nil || strip.Hidden {
		t.Fatal("CautionStrip should return a visible container")
	}
}

func TestCautionBand_FilledAmber(t *testing.T) {
	test.NewApp()
	rects := 0
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *canvas.Rectangle:
			if v.FillColor == color.Color(BannerAmber) {
				rects++
			}
		case *fyne.Container:
			for _, c := range v.Objects {
				walk(c)
			}
		case *container.ThemeOverride:
			walk(v.Content)
		}
	}
	walk(CautionBand(Rule(1, theme.ColorNameForeground), 4))
	if rects != 1 {
		t.Errorf("CautionBand should carry exactly one BannerAmber fill, found %d", rects)
	}
}

// The chosen-lane outline is yellow on the dark theme, the accent on the light.
func TestChosenOutline(t *testing.T) {
	if got := chosenOutline(theme.VariantDark); got != BannerAmber {
		t.Errorf("dark = %v, want BannerAmber", got)
	}
	if got := chosenOutline(theme.VariantLight); got != LogoWaterBlue {
		t.Errorf("light = %v, want LogoWaterBlue", got)
	}
}

// The event box is a light outline on the dark theme, the accent on the
// light, and never the chosen crew's yellow.
func TestEventOutline(t *testing.T) {
	if got := eventOutline(theme.VariantLight); got != LogoWaterBlue {
		t.Errorf("light = %v", got)
	}
	if got := eventOutline(theme.VariantDark); got == BannerAmber || got == LogoWaterBlue {
		t.Errorf("dark = %v, want a light outline", got)
	}
}
