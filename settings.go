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
	"github.com/egoist/mygo/ui"
	msg "github.com/vaakian/muro/locales"
)

// ---- The sidebar folded to a rail ----

// sideRail is the sidebar folded: the walls as covers, the library as
// icons, and Settings at the foot.
func (a *app) sideRail(c *ui.Context, k colors) {
	bar := c.TitleBar()
	// The title bar's room stays the window's color, so that the traffic
	// lights, which reach past the rail, sit on one surface.
	ui.Row(c).Height(max(bar.Bottom+10, 44)).Shrink(0).DragWindow()
	ui.Column(c.Key("side-rail")).Width(railW).Grow(1).Background(k.side).BorderWidth(1, 1, 0, 0).BorderColor(k.line).
		Radius(0, 12, 0, 0).Children(func() {
		ui.Scroll(c.Key("rail")).Grow(1).Padding(10, 0, 12, 0).Gap(6).AlignItems(ui.Center).DragWindow().Children(func() {
			for _, b := range a.store.Boards {
				a.railBoard(c, k, b)
			}
			if a.railButton(c, k, "rail-new", icPlus, tip(msg.NewWall(), "⌘N"), false).Clicked() {
				a.run("new-wall")
			}
			ui.Box(c).Width(24).Height(1).Background(k.line).Margin(6, 0).Shrink(0)
			for _, s := range []struct {
				src   source
				ic    *ui.SVG
				label string
			}{
				{source{srcAll, ""}, icAll, msg.SourceAll()},
				{source{srcPhotos, ""}, icImage, msg.SourcePhotos()},
				{source{srcVideos, ""}, icFilm, msg.SourceVideos()},
				{source{srcFavorites, ""}, icHeart, msg.SourceFavorites()},
			} {
				on := a.set().Drawer && a.src == s.src
				if a.railButton(c, k, "rail-"+s.src.id(), s.ic, s.label, on).Clicked() {
					if on {
						a.store.Settings.Drawer = false
					} else {
						a.goTo(s.src)
					}
					a.store.save()
				}
			}
		})
		ui.Column(c).Padding(8, 0, 12, 0).Gap(6).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
			if a.lib.scanning > 0 {
				ui.Spinner(c).Size(12, 12).Margin(4).Tooltip(msg.Scanning(a.lib.scanned))
			}
			if a.railButton(c, k, "rail-prefs", icGear, tip(msg.SettingsTitle(), "⌘,"), a.prefs).Clicked() {
				a.prefs = true
			}
		})
	})
}

// railButton is an icon button of the rail.
func (a *app) railButton(c *ui.Context, k colors, key string, ic *ui.SVG, label string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Width(38).Height(38).Radius(10).Shrink(0).Label(label).Tooltip(label).
		AlignItems(ui.Center).Justify(ui.Center)
	switch {
	case on:
		b.Background(k.accentSoft)
	case b.Hovered():
		b.Background(k.hover)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	b.Children(func() {
		col := k.muted
		if on {
			col = k.accent
		} else if b.Hovered() {
			col = k.text
		}
		ui.Icon(c, ic).Size(18, 18).TextColor(col)
	})
	return b
}

// railBoard is a wall on the rail: the cover of its top item, else its
// initial.
func (a *app) railBoard(c *ui.Context, k colors, b *Board) {
	on := a.set().LastBoard == b.ID
	label := b.Name + " · " + msg.WallItems(len(b.Items))
	row := ui.ButtonBase(c.Key("rail-board-" + b.ID)).Width(40).Height(40).Radius(11).Shrink(0).Padding(3).Label(label).Tooltip(label)
	if on {
		row.Background(k.accent)
	} else if row.Hovered() {
		row.Background(k.line.Mix(k.text, 0.15))
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	var cover *Media
	top := -1 << 31
	for i := range b.Items {
		if p := &b.Items[i]; p.Z > top {
			if m := a.itemMedia(p); m != nil {
				cover, top = m, p.Z
			}
		}
	}
	row.Children(func() {
		tile := ui.Box(c).Fill().Radius(8).Background(k.raised).AlignItems(ui.Center).Justify(ui.Center).Clip()
		tile.Children(func() {
			if cover != nil {
				if bmp := a.pics.get(cover, picSmall); bmp != nil {
					ui.Image(c.Key("cover"), bmp).Fill().Fit(ui.Cover).Transition(ui.ElementTransition{Colors: true})
					return
				}
			}
			ui.Text(c, initial(b.Name)).FontSize(15).FontWeight(650).TextColor(k.muted)
		})
	})
	if row.Clicked() {
		a.openBoard(b.ID)
	}
	if row.DoubleClicked() {
		a.store.Settings.Sidebar = true
		a.renaming, a.draftName = b.ID, b.Name
		a.store.save()
	}
	if d, ok := ui.Drop[*dragMedia](row); ok {
		a.place(b, d.ids, a.emptySpot(b))
		a.toast(msg.AddedToWall(len(d.ids), b.Name))
	}
	if _, ok := ui.DragOver[*dragMedia](row); ok {
		row.Background(k.accent)
	}
	row.ContextMenu(func(m *ui.Menu) { a.boardMenu(m, b) })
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
func (a *app) prefsSheet(c *ui.Context, k colors) {
	if !a.prefs && a.cacheSize >= 0 {
		a.cacheSize = -1 // measured again on the next opening
	}
	ui.DialogBase(c, &a.prefs, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		w, h := c.Size()
		panel.Width(min(720, w-48)).Height(min(540, h-48)).Radius(14).
			Background(k.panel).Border(1, k.line).Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, 0.35)).Clip().
			Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0, Scale: 0.96}, Exit: &ui.Motion{Opacity: 0, Scale: 0.96}, Duration: 160 * time.Millisecond}).
			Label(msg.SettingsTitle())
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			a.prefsNav(c, k)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Scroll(c.Key("prefs-page")).Grow(1).Padding(26, 28, 24, 28).Gap(22).Children(func() {
					switch a.prefsTab {
					case 1:
						a.prefsWalls(c, k)
					case 2:
						a.prefsLibrary(c, k)
					case 3:
						a.prefsAbout(c, k)
					default:
						a.prefsGeneral(c, k)
					}
				})
				ui.Row(c).Padding(12, 16).Justify(ui.End).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
					if ui.PrimaryButton(c, msg.Done()).Clicked() {
						a.prefs = false
					}
				})
			})
		})
	})
}

// prefsNav is the list of the pages of Settings.
func (a *app) prefsNav(c *ui.Context, k colors) {
	ui.Column(c).Width(184).Shrink(0).Padding(18, 10).Gap(2).Background(k.side).BorderWidth(0, 1, 0, 0).BorderColor(k.line).Children(func() {
		ui.Text(c, msg.SettingsTitle()).FontSize(18).FontWeight(700).Padding(2, 10, 14, 10)
		for i, p := range []struct {
			ic    *ui.SVG
			label string
		}{
			{icGear, msg.SettingsGeneral()},
			{icBoard, msg.SettingsWalls()},
			{icFolder, msg.SettingsLibrary()},
			{icInfo, msg.SettingsAbout()},
		} {
			if a.sideRow(c, k, "prefs-tab-"+p.label, p.ic, p.label, 0, a.prefsTab == i).Clicked() {
				a.prefsTab = i
			}
		}
	})
}

// prefSection is a titled group of settings.
func prefSection(c *ui.Context, k colors, title, hint string, body func()) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(650)
			if hint != "" {
				ui.Text(c, hint).FontSize(12).TextColor(k.muted).Wrap()
			}
		})
		body()
	})
}

// prefRow is a setting: a label with its control at the right.
func prefRow(c *ui.Context, k colors, label string, control func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).MinHeight(30).Children(func() {
		ui.Text(c, label).FontSize(13).Grow(1).Shrink(1)
		control()
	})
}

// segments is a segmented control of choices, which says whether one was
// chosen.
func segments(c *ui.Context, key, label string, at *int, names []string) bool {
	return ui.Segmented(c.Key(key), at, names...).Label(label).FillEqually().Changed()
}

func (a *app) prefsGeneral(c *ui.Context, k colors) {
	s := &a.store.Settings
	prefSection(c, k, msg.Language(), msg.LanguageHint(), func() {
		tags := append([]string{""}, msg.Catalog.Languages()...)
		names := make([]string, len(tags))
		at := 0
		for i, t := range tags {
			if t == "" {
				names[i] = msg.LanguageSystem()
			} else {
				names[i] = i18n.Autonym(t)
			}
			if t == a.lang {
				at = i
			}
		}
		if segments(c, "prefs-lang", msg.Language(), &at, names) {
			a.chooseLocale(tags[at])
		}
	})
	prefSection(c, k, msg.Appearance(), "", func() {
		at := int(s.Appearance)
		names := make([]string, len(appearances))
		for i, ap := range appearances {
			names[i] = ap.name()
		}
		if segments(c, "prefs-appearance", msg.Appearance(), &at, names) {
			s.Appearance = Appearance(at)
			a.store.save()
		}
	})
}

func (a *app) prefsWalls(c *ui.Context, k colors) {
	s := &a.store.Settings
	changed := false
	prefSection(c, k, msg.Names(), msg.NamesHint(), func() {
		at := int(s.Names)
		names := make([]string, len(nameModes))
		for i, n := range nameModes {
			names[i] = n.name()
		}
		if segments(c, "prefs-names", msg.Names(), &at, names) {
			s.Names = NameMode(at)
			changed = true
		}
	})
	prefSection(c, k, msg.DefaultFrame(), "", func() {
		at := int(s.Frame)
		names := make([]string, len(frames))
		for i, f := range frames {
			names[i] = f.name()
		}
		if segments(c, "prefs-frame", msg.DefaultFrame(), &at, names) {
			s.Frame = Frame(at)
			changed = true
		}
	})
	prefSection(c, k, msg.SettingsWalls(), "", func() {
		for _, t := range []struct {
			label string
			v     *bool
		}{
			{msg.OptionSnap(), &s.Snap},
			{msg.OptionGrid(), &s.Grid},
			{msg.OptionPlayWall(), &s.WallVideos},
		} {
			prefRow(c, k, t.label, func() {
				if ui.Switch(c.Key("prefs-"+t.label), t.v).Label(t.label).Changed() {
					if t.v == &s.WallVideos {
						a.wallVideosChanged()
					}
					changed = true
				}
			})
		}
	})
	prefSection(c, k, msg.Viewing(), "", func() {
		prefRow(c, k, msg.OptionKenBurns(), func() {
			if ui.Switch(c.Key("prefs-kenburns"), &s.KenBurns).Label(msg.OptionKenBurns()).Changed() {
				changed = true
			}
		})
		prefRow(c, k, msg.SecondsPerSlide(), func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if ui.Slider(c.Key("prefs-interval"), &s.Interval, 2, 15).Step(1).Width(180).Label(msg.SecondsPerSlide()).Changed() {
					changed = true
				}
				ui.Text(c, msg.Seconds(int(s.Interval+0.5))).FontSize(12).TextColor(k.muted).FontFeatures("tnum").Width(40)
			})
		})
	})
	if changed {
		a.store.save()
	}
}

func (a *app) prefsLibrary(c *ui.Context, k colors) {
	_, _, _, _, roots := a.counts()
	prefSection(c, k, msg.SideFolders(), "", func() {
		ui.Column(c).Radius(10).Border(1, k.line).Clip().Children(func() {
			if len(a.store.Roots) == 0 {
				ui.Text(c, msg.NoFolders()).FontSize(12).TextColor(k.muted).Padding(14)
			}
			for i, r := range a.store.Roots {
				row := ui.Row(c.Key("prefs-root-"+r)).Padding(10, 12).Gap(10).AlignItems(ui.Center)
				if i > 0 {
					row.BorderWidth(1, 0, 0, 0).BorderColor(k.line)
				}
				row.Children(func() {
					ui.Icon(c, icFolder).Size(16, 16).TextColor(k.muted)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, filepath.Base(r)).FontSize(13).FontWeight(550).SingleLine()
						ui.Text(c, shortPath(r)+" · "+msg.WallItems(roots[r])).FontSize(11).TextColor(k.faint).SingleLine()
					})
					if a.iconButton(c, "prefs-reveal-"+r, icReveal, msg.RevealInFinder(), false, k).Clicked() {
						go openInFinder(r)
					}
					if a.iconButton(c, "prefs-rescan-"+r, icRefresh, msg.Rescan(), false, k).Clicked() {
						a.scanRoot(r, nil)
					}
					if a.iconButton(c, "prefs-remove-"+r, icTrash, msg.RemoveFromLibrary(), false, k).Clicked() {
						a.removeRoot(r)
					}
				})
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, msg.AddFolder()).Clicked() {
				a.chooseFolders()
			}
			if ui.Button(c, msg.RescanLibrary()).Disabled(a.lib.scanning > 0).Clicked() {
				a.rescan()
			}
			if a.lib.scanning > 0 {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(12, 12)
					ui.Text(c, msg.Scanning(a.lib.scanned)).FontSize(12).TextColor(k.muted)
				})
			}
		})
	})
	prefSection(c, k, msg.ThumbCache(), msg.ThumbCacheHint(), func() {
		a.measureCache()
		prefRow(c, k, a.cacheLabel(), func() {
			if ui.Button(c, msg.ClearCache()).Disabled(a.cacheSize <= 0).Clicked() {
				a.clearCache()
			}
		})
	})
	prefSection(c, k, msg.HdrTitle(), "", func() {
		text := msg.HdrOn()
		if avTools == nil {
			text = msg.HdrOff()
		}
		ui.Text(c, text).FontSize(12).TextColor(k.muted).Wrap()
	})
	prefSection(c, k, msg.VideoTools(), "", func() {
		on := findTool("ffmpeg") != ""
		ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
			ic, col, text := icCheck, ui.Hex("#3fb950"), msg.FfmpegOn()
			if !on {
				ic, col, text = icInfo, k.muted, msg.FfmpegOff()
			}
			ui.Icon(c, ic).Size(15, 15).TextColor(col).MarginTop(1)
			ui.Text(c, text).FontSize(12).TextColor(k.muted).Wrap().Grow(1).Selectable()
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
	if a.cacheSize != -1 || a.win == nil {
		return
	}
	a.cacheSize = -2 // measuring
	dir := a.pics.dir
	go func() {
		n := dirSize(dir)
		a.win.Update(func() { a.cacheSize = n })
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
		if a.win != nil {
			a.win.Update(func() {
				a.cacheSize = n
				a.toast(msg.CacheCleared())
			})
		}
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

func (a *app) prefsAbout(c *ui.Context, k colors) {
	ui.Column(c).Gap(14).AlignItems(ui.Center).PaddingTop(28).Children(func() {
		ui.Box(c).Width(72).Height(72).Radius(18).Background(k.accentSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icLogo).Size(40, 40).TextColor(k.accent)
		})
		ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Muro").FontSize(24).FontWeight(700).LetterSpacing(-0.4)
			ui.Text(c, msg.AboutVersion(a.version)).FontSize(12).TextColor(k.muted).FontFeatures("tnum").Selectable()
		})
		ui.Text(c, msg.AboutTagline()).FontSize(14).TextAlign(ui.Center)
		ui.Text(c, msg.AboutBuiltWith()).FontSize(12).TextColor(k.muted).TextAlign(ui.Center)
		ui.Row(c).Gap(18).MarginTop(6).Children(func() {
			ui.Link(c, msg.SourceCode(), "https://github.com/vaakian/muro").FontSize(13)
			ui.Link(c, msg.ReleaseNotes(), "https://github.com/vaakian/muro/releases").FontSize(13)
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
