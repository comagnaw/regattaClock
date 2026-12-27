// Package uitheme holds the app's brand theme and the small set of framing
// helpers (full-bleed bands, rules, reverse-contrast cards, caution strips) that
// depend on the brand palette. It is shared by every window package so the race
// tree, the clock, and any future surface read as one product.
package uitheme

import (
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
)

var (
	// BrandNavy - the deep blue of the branding banner, used as the window
	// background. The exact brand value rather than a shade derived from it, so
	// the background matches the artwork instead of merely approximating it.
	BrandNavy = color.NRGBA{R: 33, G: 53, B: 76, A: 0xFF}

	// LogoWaterBlue - the mid tone that covered most of the water in the original
	// banner artwork, kept as the accent color.
	LogoWaterBlue = color.NRGBA{R: 0x05, G: 0x69, B: 0xA6, A: 0xFF}

	// BannerAmber - caution fill for notice strips (clock-skew, staleness,
	// stale-lane-map, schedule-conflict, origin-change), so they stand out above
	// the content they sit over. Paired with LightOverride for dark text on the
	// tint in both app themes.
	BannerAmber = color.NRGBA{R: 0xF2, G: 0xC7, B: 0x44, A: 0xFF}

	// White - plain white, the reverse-contrast card fill / ink on the dark and
	// light themes respectively.
	White = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	// OnAirKey - the Streamer's on-air window background: broadcast chroma
	// green (#00B140), so OBS's Chroma Key filter keys every on-air window
	// out with its standard green preset. Not a brand colour; used nowhere else.
	OnAirKey = color.NRGBA{R: 0x00, G: 0xB1, B: 0x40, A: 0xFF}
)

// Theme is the app's brand theme: the primary accent is LogoWaterBlue on both
// variants, and in dark mode every neutral grey surface Fyne would draw is
// restated as a shade of BrandNavy. Construct with Themed.
type Theme struct {
	fyne.Theme

	variant fyne.ThemeVariant
}

// Themed returns the brand Theme pinned to variant.
func Themed(variant fyne.ThemeVariant) *Theme {
	return &Theme{Theme: theme.DefaultTheme(), variant: variant}
}

// LightOverride / DarkOverride - fixed-variant brand themes for the
// container.NewThemeOverride wrappers that must render one way regardless of the
// app's current theme choice (a caution strip's dark text on amber; a coloured
// band's light text on blue).
var (
	LightOverride = Themed(theme.VariantLight)
	DarkOverride  = Themed(theme.VariantDark)
)

// darkSurfaces - every color the default dark theme draws as a neutral grey,
// restated as a shade of BrandNavy. The offsets preserve Fyne's own ordering, so
// separators still sit below the background and controls still sit above it.
// Semantic colors (error, warning, success) are deliberately absent so they keep
// their meaning.
var darkSurfaces = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          BrandNavy,
	theme.ColorNameHeaderBackground:    shade(BrandNavy, 0.02),
	theme.ColorNameOverlayBackground:   shade(BrandNavy, 0.03),
	theme.ColorNameInputBackground:     shade(BrandNavy, 0.05),
	theme.ColorNameScrollBarBackground: shade(BrandNavy, 0.05),
	theme.ColorNameButton:              shade(BrandNavy, 0.09),
	theme.ColorNameDisabledButton:      shade(BrandNavy, 0.09),
	theme.ColorNameMenuBackground:      shade(BrandNavy, 0.09),
	theme.ColorNameInputBorder:         shade(BrandNavy, 0.18),
	theme.ColorNameDisabled:            shade(BrandNavy, 0.28),
	theme.ColorNameSeparator:           shade(BrandNavy, -0.09),
}

// disabledLight - Fyne's default light-theme disabled color (#E3E3E3) is
// nearly indistinguishable from a white background, which made read-only
// fields like the RD's xlsx/directory readouts (widget.Entry.Disable()) hard
// to read. A neutral dark grey, not tied to BrandNavy since the light theme's
// other surfaces stay neutral (see the dark-mode-only comment below).

// lightSurfaces - light mode's counterpart to darkSurfaces: Fyne's neutral
// greys restated as tints of BrandNavy, chosen so the light theme keeps the
// dark theme's contrast between controls, text and the window (WCAG ratios,
// dark -> light): a button against the window 1.40 -> 1.40, enabled text on
// a button 8.1 -> 8.9, disabled text on a button 2.0 -> 2.2, and enabled vs
// disabled text 4.0 -> 4.0. Fyne's own light palette had a button barely off
// the white window (1.09) and, with the old disabled override (#5C5C5C),
// disabled text indistinguishable from enabled (1.1).
//
// The window background and dialogs stay white; semantic colours (error,
// warning, success) are absent so they keep their meaning.
var lightSurfaces = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameForeground:          BrandNavy,
	theme.ColorNameButton:              lightButton,
	theme.ColorNameDisabledButton:      lightButton,
	theme.ColorNameDisabled:            lightDisabled,
	theme.ColorNameHeaderBackground:    color.NRGBA{R: 0xF5, G: 0xF7, B: 0xFA, A: 0xFF},
	theme.ColorNameInputBackground:     color.NRGBA{R: 0xEE, G: 0xF2, B: 0xF6, A: 0xFF},
	theme.ColorNameMenuBackground:      color.NRGBA{R: 0xEE, G: 0xF2, B: 0xF6, A: 0xFF},
	theme.ColorNameScrollBarBackground: color.NRGBA{R: 0xE4, G: 0xE9, B: 0xEF, A: 0xFF},
	theme.ColorNameInputBorder:         color.NRGBA{R: 0xC3, G: 0xCD, B: 0xD8, A: 0xFF},
	theme.ColorNameSeparator:           lightButton,
}

var (
	// lightButton - a light BrandNavy tint for buttons, enabled or not, as the
	// dark theme draws both in one navy shade.
	lightButton = color.NRGBA{R: 0xD2, G: 0xDB, B: 0xE5, A: 0xFF}

	// lightDisabled - muted navy-grey text for a disabled control: clearly
	// quieter than the BrandNavy enabled text, still legible on lightButton.
	lightDisabled = color.NRGBA{R: 0x84, G: 0x94, B: 0xA7, A: 0xFF}
)

// Color on Theme resolves the brand overrides, then defers to the default theme.
func (t *Theme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	// The accent is branding rather than a surface, so it applies to both variants.
	if name == theme.ColorNamePrimary {
		return LogoWaterBlue
	}

	// Each variant retints Fyne's neutral greys in the brand navy - deep shades
	// in dark mode, light tints in light mode - so both read as one product
	// with the same control contrast, while the window itself stays navy or
	// white so the Light and Dark buttons remain a real choice.
	surfaces := darkSurfaces
	if t.variant == theme.VariantLight {
		surfaces = lightSurfaces
	}
	if tinted, ok := surfaces[name]; ok {
		return tinted
	}

	return t.Theme.Color(name, t.variant)
}

// Color resolves a semantic theme colour against the live app theme and its
// current variant, for the raw canvas.Rectangle fills that do not re-theme
// themselves (a caller that rebuilds its container on every navigation
// re-resolves the fill then).
func Color(name fyne.ThemeColorName) color.Color {
	s := fyne.CurrentApp().Settings()
	return s.Theme().Color(name, s.ThemeVariant())
}

// ChosenOutline - the outline of the thing chosen in a list whose selection
// is already drawn in the accent blue (a crew's lane on a chosen race
// card): BannerAmber on the dark theme, where a blue outline is lost on the
// blue selection; the accent on the light theme, where it stands out.
func ChosenOutline() color.Color {
	return chosenOutline(liveVariant())
}

func chosenOutline(variant fyne.ThemeVariant) color.Color {
	if variant == theme.VariantLight {
		return LogoWaterBlue
	}
	return BannerAmber
}

// EventOutline - the box around the races of the event chosen in a list:
// a light outline on the dark theme, where the accent blue is lost on the
// navy and blue, distinct from ChosenOutline's yellow for the chosen crew;
// the accent on the light theme.
func EventOutline() color.Color {
	return eventOutline(liveVariant())
}

func eventOutline(variant fyne.ThemeVariant) color.Color {
	if variant == theme.VariantLight {
		return LogoWaterBlue
	}
	return eventOutlineDark
}

// eventOutlineDark - a near-white navy tint for EventOutline on the dark
// theme.
var eventOutlineDark = color.NRGBA{R: 0xE6, G: 0xEC, B: 0xF2, A: 0xFF}

// FullBleed - stretch o out to the window edges. The window canvas insets all
// content by theme.Padding() on every side (glCanvas is created padded), so a
// coloured band otherwise stops a few pixels short and leaks the window colour
// down each edge; a matching negative horizontal margin cancels that.
func FullBleed(o fyne.CanvasObject) *fyne.Container {
	pad := theme.Padding()
	return container.New(layout.NewCustomPaddedLayout(0, 0, -pad, -pad), o)
}

// Rule - a full-width horizontal rule h pixels tall in a theme surface colour,
// heavier than widget.NewSeparator()'s 1px hairline.
func Rule(h float32, name fyne.ThemeColorName) fyne.CanvasObject {
	rule := canvas.NewRectangle(Color(name))
	rule.SetMinSize(fyne.NewSize(0, h))

	return rule
}

// AccentBand - put row on a solid LogoWaterBlue band so it reads as a table head
// with real contrast against the window in both themes. The band bleeds to the
// window edges; the row inside is re-inset by theme.Padding() (plus vpad top and
// bottom) so its columns still line up with non-bled content elsewhere. Labels
// in the row are forced to the light palette so they read on the blue.
func AccentBand(row fyne.CanvasObject, vpad float32) fyne.CanvasObject {
	return band(row, vpad, LogoWaterBlue, DarkOverride)
}

// CautionBand - AccentBand in the amber warning fill, with the label forced to
// the light palette so it reads dark on the tint. For a surface that must not be
// mistaken for the primary one (the read-only Compare Secondary window).
func CautionBand(row fyne.CanvasObject, vpad float32) fyne.CanvasObject {
	return band(row, vpad, BannerAmber, LightOverride)
}

func band(row fyne.CanvasObject, vpad float32, fill color.Color, override fyne.Theme) fyne.CanvasObject {
	pad := theme.Padding()
	return FullBleed(container.NewStack(
		canvas.NewRectangle(fill),
		container.New(
			layout.NewCustomPaddedLayout(vpad, vpad, pad, pad),
			container.NewThemeOverride(row, override),
		),
	))
}

// CautionStrip - wrap inner in the amber caution fill with the light palette
// forced over it, so its label and buttons read dark on the tint on both app
// themes. Routing every notice strip through here keeps them from drifting apart
// cosmetically. Returned visible; a strip that starts hidden calls Hide() on it.
func CautionStrip(inner fyne.CanvasObject) *fyne.Container {
	return container.NewStack(
		canvas.NewRectangle(BannerAmber),
		container.NewThemeOverride(inner, LightOverride),
	)
}

// ReverseCardColors - the (card, ink) pair for a panel drawn in reverse contrast
// against the window: a BrandNavy card with white text on the light theme, a
// white card with BrandNavy text on the dark theme, so it stands clearly apart
// from the plain surfaces around it. The colours key off the passed variant (the
// in-app theme choice), not Fyne's builtin palette, which tracks the OS
// appearance and can disagree.
func ReverseCardColors(variant fyne.ThemeVariant) (card, ink color.Color) {
	if variant == theme.VariantLight {
		return BrandNavy, White
	}
	return White, BrandNavy
}

// LightCard - draw body on the light theme's own background (white) with the
// light palette forced over it (BrandNavy text, navy-tinted controls), in both
// app themes: the clock's Results grid and the Compare Secondary pane read
// dark-on-light everywhere. On the dark theme it stands apart from the navy
// window; on the light theme it is the window's own palette, set off by the
// band above it. Unlike AccentBand this does not bleed to the window edges;
// wrap the result in FullBleed if that is wanted.
func LightCard(body fyne.CanvasObject) *fyne.Container {
	return container.NewStack(
		canvas.NewRectangle(LightOverride.Color(theme.ColorNameBackground, theme.VariantLight)),
		container.NewThemeOverride(body, LightOverride),
	)
}

// shade - return c with its HSL lightness moved by delta, keeping hue and
// saturation intact. Blending toward white instead would desaturate the navy into
// grey, which is what makes a tinted theme look washed out.
func shade(c color.NRGBA, delta float64) color.NRGBA {
	h, s, l := toHSL(c)

	return fromHSL(h, s, math.Min(1, math.Max(0, l+delta)), c.A)
}

func toHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	max := math.Max(r, math.Max(g, b))
	min := math.Min(r, math.Min(g, b))
	l = (max + min) / 2

	span := max - min
	if span == 0 {
		return 0, 0, l
	}

	if l > 0.5 {
		s = span / (2 - max - min)
	} else {
		s = span / (max + min)
	}

	switch max {
	case r:
		h = math.Mod((g-b)/span+6, 6)
	case g:
		h = (b-r)/span + 2
	default:
		h = (r-g)/span + 4
	}

	return h / 6, s, l
}

func fromHSL(h, s, l float64, alpha uint8) color.NRGBA {
	if s == 0 {
		v := uint8(l*255 + 0.5)
		return color.NRGBA{R: v, G: v, B: v, A: alpha}
	}

	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q

	channel := func(t float64) uint8 {
		t = math.Mod(t+1, 1)
		switch {
		case t < 1.0/6.0:
			return uint8((p+(q-p)*6*t)*255 + 0.5)
		case t < 1.0/2.0:
			return uint8(q*255 + 0.5)
		case t < 2.0/3.0:
			return uint8((p+(q-p)*(2.0/3.0-t)*6)*255 + 0.5)
		default:
			return uint8(p*255 + 0.5)
		}
	}

	return color.NRGBA{R: channel(h + 1.0/3.0), G: channel(h), B: channel(h - 1.0/3.0), A: alpha}
}
