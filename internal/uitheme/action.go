package uitheme

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// ActionAmberDark / ActionAmberLight - the "needs action" text colour for a
// button the operator should click (the PFT's Publish and Re-publish): the
// banner amber on the dark theme's navy buttons, and a darker amber that
// keeps its contrast on the light theme's pale buttons.
var (
	ActionAmberDark  = BannerAmber
	ActionAmberLight = color.NRGBA{R: 0x8A, G: 0x5A, B: 0x00, A: 0xFF}
)

// liveTheme defers every lookup to the app's current theme, read on each
// call, so a container.ThemeOverride built on it follows a Light/Dark switch
// without being rebuilt. action recolours the foreground (enabled text) only.
type liveTheme struct {
	action bool
}

// ActionText - for a container.ThemeOverride around a button that needs the
// operator's attention: its enabled text is amber, everything else is the
// live app theme. A disabled button keeps the theme's muted text colour.
var ActionText fyne.Theme = liveTheme{action: true}

// LiveText - the live app theme unchanged: the override's theme when the
// button no longer needs attention.
var LiveText fyne.Theme = liveTheme{}

func current() fyne.Theme {
	if app := fyne.CurrentApp(); app != nil && app.Settings().Theme() != nil {
		return app.Settings().Theme()
	}
	return theme.DefaultTheme()
}

func (l liveTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	base := current()
	if l.action && name == theme.ColorNameForeground {
		return ActionAmber(themeVariant(base, variant))
	}
	return base.Color(name, variant)
}

func (liveTheme) Font(s fyne.TextStyle) fyne.Resource     { return current().Font(s) }
func (liveTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return current().Icon(n) }
func (liveTheme) Size(n fyne.ThemeSizeName) float32       { return current().Size(n) }

// ActionAmber is the needs-action text colour for variant.
func ActionAmber(variant fyne.ThemeVariant) color.Color {
	if variant == theme.VariantLight {
		return ActionAmberLight
	}
	return ActionAmberDark
}

// themeVariant is the variant base draws in: the brand Theme is pinned to the
// in-app Light/Dark choice and ignores the variant Fyne passes (which tracks
// the OS appearance), so read it from there when it is one.
func themeVariant(base fyne.Theme, fallback fyne.ThemeVariant) fyne.ThemeVariant {
	if t, ok := base.(*Theme); ok {
		return t.variant
	}
	return fallback
}
