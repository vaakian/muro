package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	msg "github.com/vaakian/muro/locales"
)

// ---- The sidebar folded to a rail ----

// sideRail is the sidebar folded: the walls as covers, the library as
// icons, and Settings at the foot.
func (a *app) sideRail() {
	bar := a.c.TitleBar()
	// The title bar's room stays the window's color, so that the traffic
	// lights, which reach past the rail, sit on one surface.
	ui.Row().DragWindow().Style(s.NoShrink(true), s.Height(func() float32 { return max(bar.Get().Bottom+10, 44) }))
	ui.Column().Style(s.Width(railW), s.Grow(1), s.Background(pal.side), s.BorderWidth(1, 1, 0, 0), s.BorderColor(pal.line),
		s.Radius(0, 12, 0, 0)).Children(func() {
		ui.ScrollView().DragWindow().Style(s.Grow(1), s.Padding(10, 0, 12, 0), s.Gap(6), s.Align(s.Center)).Children(func() {
			list(a, a.boardIDs, a.railBoard)
			a.railButton(icPlus, tip(msg.NewWall(), "⌘N"), nil).OnClick(func() { a.run("new-wall") })
			ui.Box().Style(s.Width(24), s.Height(1), s.Background(pal.line), s.Margin(6, 0), s.NoShrink(true))
			for _, it := range librarySources() {
				on := func() bool { return a.set().Drawer && a.src == it.src }
				a.railButton(it.ic, it.label, on).OnClick(a.do(func() {
					if on() {
						a.store.Settings.Drawer = false
					} else {
						a.goTo(it.src)
					}
					a.store.save()
				}))
			}
		})
		ui.Column().Style(s.Padding(8, 0, 12, 0), s.Gap(6), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line)).Children(func() {
			a.show(func() bool { return a.lib.scanning > 0 }, func() {
				ui.Spinner().Tooltip(a.str(func() string { return msg.Scanning(a.lib.scanned) })).Style(s.Width(12), s.Height(12), s.Margin(4))
			})
			a.railButton(icGear, tip(msg.SettingsTitle(), "⌘,"), a.prefs.Get).OnClick(func() { a.prefs.Set(true) })
		})
	})
}

// railButton is an icon button of the rail, chosen while on says so (nil:
// never).
func (a *app) railButton(ic *ui.SVG, label string, on func() bool) ui.Element {
	b := ui.ButtonBase().Label(label).Tooltip(label).Group().
		Style(s.Width(38), s.Height(38), s.Radius(10), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(pal.hover)),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	if on != nil {
		on = a.is(on)
		b.Style(s.When(on, s.Background(pal.accentSoft), s.Hover(s.Background(pal.accentSoft))))
	}
	return b.Children(func() {
		i := ui.Icon(ic).Style(s.Width(18), s.Height(18), s.TextColor(pal.muted), s.GroupHover(s.TextColor(pal.text)))
		if on != nil {
			i.Style(s.When(on, s.TextColor(pal.accent), s.GroupHover(s.TextColor(pal.accent))))
		}
	})
}

// railHover is the color of a wall on the rail under the pointer.
var railHover = s.LightDark(lightColors.line.Mix(lightColors.text, 0.15), darkColors.line.Mix(darkColors.text, 0.15))

// railBoard is a wall on the rail: the cover of its top item, else its
// initial.
func (a *app) railBoard(id string) {
	key := "rail-" + id
	label := a.str(func() string {
		b := a.boardOf(id)
		return b.Name + " · " + msg.WallItems(len(b.Items))
	})
	on := a.is(func() bool { return a.set().LastBoard == id || a.dropOn == key })
	cover := func() *Media {
		b := a.boardOf(id)
		var cover *Media
		top := -1 << 31
		for i := range b.Items {
			if p := &b.Items[i]; p.Z > top {
				if m := a.itemMedia(p); m != nil {
					cover, top = m, p.Z
				}
			}
		}
		return cover
	}
	row := ui.ButtonBase().Label(label).Tooltip(label).
		Style(s.Width(40), s.Height(40), s.Radius(11), s.NoShrink(true), s.Padding(3),
			s.Hover(s.Background(railHover)), s.When(on, s.Background(pal.accent), s.Hover(s.Background(pal.accent))),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	row.OnClick(a.do(func() { a.openBoard(id) }))
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
			if b := a.store.board(id); b != nil {
				a.startRename(b)
				a.store.save()
				a.dirty()
			}
		}
	})
	row.OnDrop(act2(a, func(d *dragMedia, _ ui.Point) {
		a.dropOn = ""
		if b := a.store.board(id); b != nil {
			a.place(b, d.ids, a.emptySpot(b))
			a.toast(msg.AddedToWall(len(d.ids), b.Name))
		}
	}))
	row.OnDragOver(act2(a, func(_ *dragMedia, over bool) { a.dropOver(key, over) }))
	row.ContextMenu(func(m *ui.Menu) { a.boardMenu(m, id) })
	row.Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Background(pal.raised), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip)).Children(func() {
			ui.Text(a.str(func() string { return initial(a.boardOf(id).Name) })).
				Style(s.FontSize(15), s.FontWeight(650), s.TextColor(pal.muted))
			ui.Image(func() ui.ImageSource {
				a.r()
				if m := cover(); m != nil {
					if bmp := a.pics.get(m, picSmall); bmp != nil {
						return bmp
					}
				}
				return nil
			}).Fit(ui.Cover).Style(absFill, ui.Animate(&ui.Transition{Colors: true}))
		})
	})
}

// initial is the first letter of a name, as a capital.
func initial(name string) string {
	name = strings.TrimSpace(name)
	r, _ := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError {
		return "·"
	}
	return string(unicode.ToUpper(r))
}

// ---- Settings ----

// prefsSheet is the Settings sheet: General, Walls, Library and About.
func (a *app) prefsSheet() {
	size := a.c.Size()
	ui.Watch(a.prefs.Get, func(open, _ bool) {
		if !open {
			a.cacheSize = -1 // measured again on the next opening
		}
	})
	ui.DialogBase(a.prefs, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.4)))
		panel.Label(msg.SettingsTitle()).Style(s.Radius(14), s.Background(pal.panel), s.BorderWidth(1), s.BorderColor(pal.line),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.35)}), s.Overflow(s.Clip),
			s.Enter(s.Opacity(0), s.Scale(0.96)), s.Exit(s.Opacity(0), s.Scale(0.96)),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}}),
			s.Dynamic(func() s.Attr {
				sz := size.Get()
				return s.Of(s.Width(min(720, sz.Width-48)), s.Height(min(540, sz.Height-48)))
			}))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			a.prefsNav()
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.ScrollView().Style(s.Grow(1), s.Padding(26, 28, 24, 28), s.Gap(22)).Children(func() {
					rebuild(a, func() int { return a.prefsTab }, func(tab int) {
						switch tab {
						case 1:
							a.prefsWalls()
						case 2:
							a.prefsLibrary()
						case 3:
							a.prefsAbout()
						default:
							a.prefsGeneral()
						}
					})
				})
				ui.Row().Style(s.Padding(12, 16), s.Justify(s.End), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line)).Children(func() {
					ui.PrimaryButton(msg.Done()).OnClick(func() { a.prefs.Set(false) })
				})
			})
		})
	})
}

// prefsNav is the list of the pages of Settings.
func (a *app) prefsNav() {
	ui.Column().Style(s.Width(184), s.NoShrink(true), s.Padding(18, 10), s.Gap(2), s.Background(pal.side), s.BorderWidth(0, 1, 0, 0), s.BorderColor(pal.line)).Children(func() {
		ui.Text(msg.SettingsTitle()).Style(s.FontSize(18), s.FontWeight(700), s.Padding(2, 10, 14, 10))
		for i, p := range []struct {
			ic    *ui.SVG
			label string
		}{
			{icGear, msg.SettingsGeneral()},
			{icBoard, msg.SettingsWalls()},
			{icFolder, msg.SettingsLibrary()},
			{icInfo, msg.SettingsAbout()},
		} {
			a.sideRow(p.ic, func() string { return p.label }, func() int { return 0 }, func() bool { return a.prefsTab == i }).
				OnClick(a.do(func() { a.prefsTab = i }))
		}
	})
}

// prefSection is a titled group of settings.
func prefSection(title, hint string, body func()) {
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(650))
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(12), s.TextColor(pal.muted))
			}
		})
		body()
	})
}

// prefRow is a setting: a label with its control at the right.
func prefRow(label string, control func()) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinHeight(30)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.Grow(1), s.Shrink(1))
		control()
	})
}

// segments is a segmented control of choices: get says which is chosen,
// and set is told of the one the user chooses.
func (a *app) segments(label string, names []string, get func() int, set func(int)) {
	at := ui.NewSignal(get())
	ui.Watch(func() int { a.r(); return get() }, func(v, _ int) { at.Set(v) })
	ui.Segmented(at, names...).FillEqually().Label(label).OnChange(a.do(func() { set(at.Peek()) }))
}

func (a *app) prefsGeneral() {
	st := &a.store.Settings
	prefSection(msg.Language(), msg.LanguageHint(), func() {
		tags := append([]string{""}, msg.Catalog.Languages()...)
		names := make([]string, len(tags))
		for i, t := range tags {
			if t == "" {
				names[i] = msg.LanguageSystem()
			} else {
				names[i] = i18n.Autonym(t)
			}
		}
		a.segments(msg.Language(), names, func() int {
			for i, t := range tags {
				if t == a.lang {
					return i
				}
			}
			return 0
		}, func(i int) { a.chooseLocale(tags[i]) })
	})
	prefSection(msg.Appearance(), "", func() {
		names := make([]string, len(appearances))
		for i, ap := range appearances {
			names[i] = ap.name()
		}
		a.segments(msg.Appearance(), names, func() int { return int(st.Appearance) }, func(i int) {
			st.Appearance = Appearance(i)
			a.store.save()
		})
	})
}

func (a *app) prefsWalls() {
	st := &a.store.Settings
	prefSection(msg.Names(), msg.NamesHint(), func() {
		names := make([]string, len(nameModes))
		for i, n := range nameModes {
			names[i] = n.name()
		}
		a.segments(msg.Names(), names, func() int { return int(st.Names) }, func(i int) {
			st.Names = NameMode(i)
			a.store.save()
		})
	})
	prefSection(msg.DefaultFrame(), "", func() {
		names := make([]string, len(frames))
		for i, f := range frames {
			names[i] = f.name()
		}
		a.segments(msg.DefaultFrame(), names, func() int { return int(st.Frame) }, func(i int) {
			st.Frame = Frame(i)
			a.store.save()
		})
	})
	prefSection(msg.SettingsWalls(), "", func() {
		for _, t := range []struct {
			label string
			v     *bool
			after func()
		}{
			{msg.OptionSnap(), &st.Snap, nil},
			{msg.OptionGrid(), &st.Grid, nil},
			{msg.OptionPlayWall(), &st.WallVideos, a.wallVideosChanged},
		} {
			prefRow(t.label, func() { a.settingSwitch(t.label, t.v, t.after) })
		}
	})
	prefSection(msg.Viewing(), "", func() {
		prefRow(msg.OptionKenBurns(), func() { a.settingSwitch(msg.OptionKenBurns(), &st.KenBurns, nil) })
		prefRow(msg.SecondsPerSlide(), func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				a.settingSlider(msg.SecondsPerSlide(), &st.Interval, 2, 15, 1).Style(s.Width(180))
				ui.Text(a.str(func() string { return msg.Seconds(int(st.Interval + 0.5)) })).
					Style(s.FontSize(12), s.TextColor(pal.muted), s.FontFeatures("tnum"), s.Width(40))
			})
		})
	})
}

func (a *app) prefsLibrary() {
	prefSection(msg.SideFolders(), "", func() {
		ui.Column().Style(s.Radius(10), s.BorderWidth(1), s.BorderColor(pal.line), s.Overflow(s.Clip)).Children(func() {
			a.show(func() bool { return len(a.store.Roots) == 0 }, func() {
				ui.Text(msg.NoFolders()).Style(s.FontSize(12), s.TextColor(pal.muted), s.Padding(14))
			})
			list(a, func() []string { return a.store.Roots }, func(r string) {
				first := a.is(func() bool { return len(a.store.Roots) > 0 && a.store.Roots[0] == r })
				ui.Row().Style(s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line),
					s.When(first, s.BorderWidth(0))).Children(func() {
					ui.Icon(icFolder).Style(s.Width(16), s.Height(16), s.TextColor(pal.muted), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(filepath.Base(r)).Style(s.FontSize(13), s.FontWeight(550), s.SingleLine(true))
						ui.Text(a.str(func() string { return shortPath(r) + " · " + msg.WallItems(a.counts().roots[r]) })).
							Style(s.FontSize(11), s.TextColor(pal.faint), s.SingleLine(true))
					})
					a.iconButton(icReveal, msg.RevealInFinder(), nil).OnClick(func() { go openInFinder(r) })
					a.iconButton(icRefresh, msg.Rescan(), nil).OnClick(a.do(func() { a.scanRoot(r, nil) }))
					a.iconButton(icTrash, msg.RemoveFromLibrary(), nil).OnClick(a.do(func() { a.removeRoot(r) }))
				})
			})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(msg.AddFolder()).OnClick(a.chooseFolders)
			ui.Button(msg.RescanLibrary()).Disabled(a.is(func() bool { return a.lib.scanning > 0 })).OnClick(a.do(a.rescan))
			a.show(func() bool { return a.lib.scanning > 0 }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.Width(12), s.Height(12))
					ui.Text(a.str(func() string { return msg.Scanning(a.lib.scanned) })).Style(s.FontSize(12), s.TextColor(pal.muted))
				})
			})
		})
	})
	prefSection(msg.ThumbCache(), msg.ThumbCacheHint(), func() {
		a.measureCache()
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinHeight(30)).Children(func() {
			ui.Text(a.str(a.cacheLabel)).Style(s.FontSize(13), s.Grow(1), s.Shrink(1))
			ui.Button(msg.ClearCache()).Disabled(a.is(func() bool { return a.cacheSize <= 0 })).OnClick(a.do(a.clearCache))
		})
	})
	prefSection(msg.HdrTitle(), "", func() {
		text := msg.HdrOn()
		if avTools == nil {
			text = msg.HdrOff()
		}
		ui.Text(text).Style(s.FontSize(12), s.TextColor(pal.muted))
	})
	prefSection(msg.VideoTools(), "", func() {
		on := findTool("ffmpeg") != ""
		ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
			ic, col, text := icCheck, s.Hex("#3fb950"), msg.FfmpegOn()
			if !on {
				ic, col, text = icInfo, pal.muted, msg.FfmpegOff()
			}
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(col), s.MarginTop(1), s.NoShrink(true))
			ui.Text(text).Selectable().Style(s.FontSize(12), s.TextColor(pal.muted), s.Grow(1), s.Shrink(1))
		})
	})
}

// shortPath writes a path with ~ for the home folder.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

// cacheLabel says how big the thumbnail cache is.
func (a *app) cacheLabel() string {
	if a.cacheSize < 0 {
		return msg.Calculating()
	}
	return humanSize(a.cacheSize)
}

// measureCache finds the size of the thumbnail cache off the main thread,
// once per opening of Settings.
func (a *app) measureCache() {
	if a.cacheSize != -1 || (a.win == nil && a.c == nil) {
		return
	}
	a.cacheSize = -2 // measuring
	dir := a.pics.dir
	go func() {
		n := dirSize(dir)
		a.post(func() { a.cacheSize = n })
	}()
}

// clearCache deletes the thumbnails on disk; those in memory stay, and
// the rest are made again as they are needed.
func (a *app) clearCache() {
	dir := a.pics.dir
	a.cacheSize = -2
	go func() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.IsDir() {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
		n := dirSize(dir)
		a.post(func() {
			a.cacheSize = n
			a.toast(msg.CacheCleared())
		})
	}()
}

// dirSize adds up the sizes of the files in dir.
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func (a *app) prefsAbout() {
	ui.Column().Style(s.Gap(14), s.Align(s.Center), s.PaddingTop(28)).Children(func() {
		ui.Box().Style(s.Width(72), s.Height(72), s.Radius(18), s.Background(pal.accentSoft), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(icLogo).Style(s.Width(40), s.Height(40), s.TextColor(pal.accent))
		})
		ui.Column().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Text("Muro").Style(s.FontSize(24), s.FontWeight(700), s.LetterSpacing(-0.4))
			ui.Text(msg.AboutVersion(a.version)).Selectable().Style(s.FontSize(12), s.TextColor(pal.muted), s.FontFeatures("tnum"))
		})
		ui.Text(msg.AboutTagline()).Style(s.FontSize(14), s.TextAlign(s.Center))
		ui.Text(msg.AboutBuiltWith()).Style(s.FontSize(12), s.TextColor(pal.muted), s.TextAlign(s.Center))
		ui.Row().Style(s.Gap(18), s.MarginTop(6)).Children(func() {
			ui.Link(msg.SourceCode(), "https://github.com/vaakian/muro").Style(s.FontSize(13))
			ui.Link(msg.ReleaseNotes(), "https://github.com/vaakian/muro/releases").Style(s.FontSize(13))
		})
	})
}

// chooseLocale shows the language of tag, "" to follow the system.
func (a *app) chooseLocale(tag string) {
	a.lang = tag
	if a.setLocale != nil {
		a.setLocale(tag)
	}
}
