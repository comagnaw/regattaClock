package uitheme

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

// PulsePeriod is one fade of a Pulse, bright to accent or back: slow and
// eased, like a street lamp, and far below the three-flashes-a-second limit
// in accessibility guidance (WCAG 2.3.1).
const PulsePeriod = 1200 * time.Millisecond

// Pulse fades a set of canvas.Text between the live theme's text colour and
// the brand accent (LogoWaterBlue), together, so every row that needs
// attention pulses in step. One animation drives them all, and it runs only
// while at least one text is attached: Add the text when its row needs
// attention, Remove it when it no longer does. Use on the UI goroutine.
type Pulse struct {
	texts map[*canvas.Text]struct{}
	anim  *fyne.Animation
	at    float32 // the animation's last position, 0 (text colour) to 1 (accent)
}

// NewPulse returns an idle Pulse.
func NewPulse() *Pulse {
	return &Pulse{texts: map[*canvas.Text]struct{}{}}
}

// Add starts pulsing t, starting the animation if t is the first.
func (p *Pulse) Add(t *canvas.Text) {
	if _, ok := p.texts[t]; ok {
		return
	}
	p.texts[t] = struct{}{}
	p.paint(t)
	if p.anim == nil {
		p.anim = fyne.NewAnimation(PulsePeriod, p.tick)
		p.anim.AutoReverse = true
		p.anim.RepeatCount = fyne.AnimationRepeatForever
		p.anim.Curve = fyne.AnimationEaseInOut
		p.anim.Start()
	}
}

// Remove stops pulsing t and leaves it in the theme's text colour; the
// animation stops with the last text.
func (p *Pulse) Remove(t *canvas.Text) {
	if _, ok := p.texts[t]; !ok {
		return
	}
	delete(p.texts, t)
	t.Color = Color(theme.ColorNameForeground)
	t.Refresh()
	if len(p.texts) == 0 {
		p.stop()
	}
}

// Clear detaches every text and stops the animation - for a rebuilt race
// list, whose old rows are gone.
func (p *Pulse) Clear() {
	for t := range p.texts {
		p.Remove(t)
	}
	p.stop()
}

// Running reports whether the animation is running.
func (p *Pulse) Running() bool { return p.anim != nil }

// Len is the number of texts pulsing.
func (p *Pulse) Len() int { return len(p.texts) }

func (p *Pulse) stop() {
	if p.anim != nil {
		p.anim.Stop()
		p.anim = nil
	}
	p.at = 0
}

// tick is the animation step: f runs 0 -> 1 -> 0 (AutoReverse, eased).
func (p *Pulse) tick(f float32) {
	p.at = f
	for t := range p.texts {
		p.paint(t)
	}
}

// paint colours t for the current position, resolving the text colour from
// the live theme so a Light/Dark switch is picked up on the next frame.
func (p *Pulse) paint(t *canvas.Text) {
	t.Color = PulseColor(Color(theme.ColorNameForeground), p.at)
	t.Refresh()
}

// PulseColor is the colour f of the way from text to the accent.
func PulseColor(text color.Color, f float32) color.Color {
	return blend(text, LogoWaterBlue, f)
}

// blend mixes a and b linearly in RGB: f = 0 is a, f = 1 is b.
func blend(a, b color.Color, f float32) color.Color {
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	mix := func(x, y uint32) uint8 {
		return uint8((float32(x)*(1-f) + float32(y)*f) / 257)
	}
	return color.NRGBA{R: mix(ar, br), G: mix(ag, bg), B: mix(ab, bb), A: mix(aa, ba)}
}
