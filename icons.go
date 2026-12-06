package main

import "github.com/egoist/mygo/ui"

// icon makes a 24×24 line icon, drawn in the color of the text.
func icon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// solid makes a filled icon.
func solid(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="none">` + body + `</svg>`))
}

var (
	icMasonry   = icon(`<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>`)
	icJustified = icon(`<rect x="3" y="4" width="10" height="7" rx="1.5"/><rect x="16" y="4" width="5" height="7" rx="1.5"/><rect x="3" y="14" width="5" height="6" rx="1.5"/><rect x="11" y="14" width="10" height="6" rx="1.5"/>`)
	icGrid      = icon(`<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`)
	icMosaic    = icon(`<rect x="3" y="3" width="11" height="11" rx="1.5"/><rect x="17" y="3" width="4" height="4" rx="1"/><rect x="17" y="10" width="4" height="4" rx="1"/><rect x="3" y="17" width="4" height="4" rx="1"/><rect x="10" y="17" width="11" height="4" rx="1"/>`)
	icLive      = icon(`<rect x="2" y="4" width="20" height="14" rx="2"/><path d="M8 21h8"/><path d="M10 8.5v5l4.5-2.5z"/>`)
	icCanvas    = icon(`<rect x="3" y="5" width="8" height="10" rx="1" transform="rotate(-6 7 10)"/><rect x="12" y="4" width="9" height="7" rx="1" transform="rotate(5 16 7)"/><rect x="10" y="13" width="9" height="8" rx="1" transform="rotate(-2 14 17)"/>`)

	icImage    = icon(`<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>`)
	icFilm     = icon(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M7 4v16M17 4v16M2 9h5M2 15h5M17 9h5M17 15h5"/>`)
	icAll      = icon(`<rect x="3" y="7" width="14" height="14" rx="2"/><path d="M7 3h12a2 2 0 0 1 2 2v12"/>`)
	icHeart    = icon(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7Z"/>`)
	icHeartOn  = solid(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7Z"/>`)
	icFolder   = icon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	icFolderAd = icon(`<path d="M12 10v6M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	icBoard    = icon(`<path d="M12 2 2 7l10 5 10-5-10-5Z"/><path d="m2 17 10 5 10-5"/><path d="m2 12 10 5 10-5"/>`)
	icPlus     = icon(`<path d="M12 5v14M5 12h14"/>`)
	icSearch   = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	icPlay     = solid(`<path d="M7 4.5v15a1 1 0 0 0 1.5.86l12.5-7.5a1 1 0 0 0 0-1.72L8.5 3.64A1 1 0 0 0 7 4.5Z"/>`)
	icPause    = solid(`<rect x="6" y="4" width="4" height="16" rx="1.2"/><rect x="14" y="4" width="4" height="16" rx="1.2"/>`)
	icVolume   = icon(`<path d="M11 5 6 9H2v6h4l5 4V5Z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a10 10 0 0 1 0 14"/>`)
	icMuted    = icon(`<path d="M11 5 6 9H2v6h4l5 4V5Z"/><path d="m22 9-6 6M16 9l6 6"/>`)
	icRepeat   = icon(`<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)
	icLeft     = icon(`<path d="m15 18-6-6 6-6"/>`)
	icRight    = icon(`<path d="m9 18 6-6-6-6"/>`)
	icClose    = icon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	icInfo     = icon(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>`)
	icExpand   = icon(`<path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/>`)
	icShrink   = icon(`<path d="m14 10 7-7M20 10h-6V4M3 21l7-7M4 14h6v6"/>`)
	icTrash    = icon(`<path d="M3 6h18M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
	icReveal   = icon(`<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	icSidebar  = icon(`<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M9 3v18"/>`)
	icShuffle  = icon(`<path d="M2 18h1.4c1.3 0 2.5-.6 3.3-1.7l6.1-8.6c.7-1.1 2-1.7 3.3-1.7H22"/><path d="m18 2 4 4-4 4"/><path d="M2 6h1.9c1.5 0 2.9.9 3.6 2.2"/><path d="M22 18h-5.9c-1.3 0-2.6-.7-3.3-1.8l-.5-.8"/><path d="m18 14 4 4-4 4"/>`)
	icSliders  = icon(`<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>`)
	icCheck    = icon(`<path d="M20 6 9 17l-5-5"/>`)
	icSun      = icon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M6.3 17.7l-1.4 1.4M19.1 4.9l-1.4 1.4"/>`)
	icMoon     = icon(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icZoomIn   = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5M11 8v6M8 11h6"/>`)
	icZoomOut  = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5M8 11h6"/>`)
	icFit      = icon(`<path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2"/><rect x="7" y="7" width="10" height="10" rx="1"/>`)
	icPresent  = icon(`<path d="M2 3h20M21 3v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V3M7 21l5-5 5 5"/><path d="m10 7 4 2.5-4 2.5z"/>`)
	icWand     = icon(`<path d="m15 4-1.5 1.5M20 9l-1.5 1.5M21 3l-9.5 9.5M3 21l9-9M14 2v2M22 10h-2M18.5 2.5 17 4"/>`)
	icCommand  = icon(`<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/>`)
	icStack    = icon(`<rect x="2" y="6" width="14" height="14" rx="2"/><path d="M8 2h12a2 2 0 0 1 2 2v12"/>`)
	icRefresh  = icon(`<path d="M3 12a9 9 0 0 1 15-6.7L21 8M21 3v5h-5M21 12a9 9 0 0 1-15 6.7L3 16M3 21v-5h5"/>`)
	icDots     = solid(`<circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/>`)
	icGauge    = icon(`<path d="m12 14 4-4"/><path d="M3.3 19a10 10 0 1 1 17.4 0"/>`)
	icLogo     = solid(`<rect x="2" y="2" width="9" height="12" rx="2.5" opacity=".95"/><rect x="13" y="2" width="9" height="7" rx="2.5" opacity=".7"/><rect x="13" y="11" width="9" height="11" rx="2.5" opacity=".85"/><rect x="2" y="16" width="9" height="6" rx="2.5" opacity=".6"/>`)
)

var layoutIcons = []*ui.SVG{icMasonry, icJustified, icGrid, icMosaic, icLive, icCanvas}
