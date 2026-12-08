package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app's Liquid Glass, drawn by MyGo's shader over what the window
// painted under it (the system's NSGlassEffectView would only show what is
// under the window, not the wall).
var (
	// barGlass is the glass of bars and panels floating over the wall:
	// frosted, so that the app's colors read on it.
	barGlass = glass.Glass{}
	// panelGlass is the glass of panels full of controls and small text,
	// as popovers and the Settings sheet: tinted to the app's background,
	// so that what shows through only colors it.
	panelGlass = glass.Glass{Tint: pal.bg.Alpha(0.72)}
	// mediaGlass is the glass of what floats over photos and video:
	// clear, and darkened so that white reads on it in either look.
	mediaGlass = glass.Glass{Style: glass.Clear, Tint: s.RGBA(0, 0, 0, 0.4)}
	// mediaButtonGlass is mediaGlass of a button on its own, which grows
	// a little as it is pressed and lights its rim on hover.
	mediaButtonGlass = glass.Glass{Style: glass.Clear, Tint: s.RGBA(0, 0, 0, 0.3), Interactive: true}
)

// glassPanel makes a popover's panel of panelGlass, rounded to hold its
// content's corners inside its own.
func glassPanel(panel ui.Element) {
	panel.Style(s.Radius(20), s.BorderWidth(0)).Material(panelGlass)
}
