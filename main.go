// Muro is a wall for photos and videos: a library of folders shown as a
// wall in the layout of your choice, walls of your own composed on a free
// canvas, a live wall of every video playing at once, and a viewer with
// slideshows. Its interface is native UI that MyGo draws on the GPU.
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	msg "github.com/vaakian/muro/locales"
	"github.com/vaakian/muro/modules/av"
)

func main() {
	app := mygo.App
	app.SetName("Muro")

	dataDir, err := app.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	cacheDir, err := app.Path(mygo.PathCache)
	if err != nil {
		log.Fatal(err)
	}
	store := loadStore(dataDir)
	lib := newLibrary(cacheDir)
	pics := newPictures(cacheDir)
	a := newApp(store, lib, pics)

	// Paths given on the command line join the library.
	var args []string
	for _, p := range os.Args[1:] {
		if _, err := os.Stat(p); err == nil {
			args = append(args, p)
		}
	}

	app.WhenReady(func() {
		if t, err := av.NewTools(); err == nil {
			avTools = t
		} else {
			log.Printf("HDR and system posters are off: %v", err)
		}
		a.lang = app.ChosenLocale()
		if v := app.Version(); v != "" {
			a.version = v
		}
		a.setLocale = app.SetLocale
		app.SetMenu(a.menu())
		// The menus say their items in the language shown.
		app.OnLocaleChanged(func(string) {
			app.SetMenu(a.menu())
			if a.win != nil {
				a.win.Update(func() {})
			}
		})
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Muro",
			Width:           1280,
			Height:          820,
			MinWidth:        640,
			MinHeight:       440,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  52,
			BackgroundColor: "#0c0c0e",
			Content:         ui.View(a.view),
		})
		pics.start(a.win)
		a.rescan()
		if len(args) > 0 {
			a.addPaths(args)
		}
	})
	app.OnWillQuit(func(*mygo.QuitEvent) {
		a.play.closeAll()
		if a.viewer != nil {
			a.viewer.close()
		}
		store.flush()
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// menu is the application's menu bar, in the language the app shows.
func (a *app) menu() *mygo.Menu {
	do := func(id string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.win.Update(func() { a.run(id) }) }
	}
	chosen := mygo.App.ChosenLocale()
	langs := []*mygo.MenuItem{{Label: msg.LanguageSystem(), Type: mygo.MenuItemRadio, Checked: chosen == "",
		Click: func(*mygo.MenuItem, *mygo.Window) { a.win.Update(func() { a.chooseLocale("") }) }}}
	for _, t := range msg.Catalog.Languages() {
		langs = append(langs, &mygo.MenuItem{Label: i18n.Autonym(t), Type: mygo.MenuItemRadio, Checked: chosen == t,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.win.Update(func() { a.chooseLocale(t) }) }})
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Muro", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			mygo.Separator(),
			{Label: msg.Settings(), Accelerator: "CmdOrCtrl+,", Click: do("settings")},
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: msg.MenuFile(), Submenu: []*mygo.MenuItem{
			{Label: msg.AddFolder(), Accelerator: "CmdOrCtrl+O", Click: do("add-folder")},
			{Label: msg.AddFiles(), Accelerator: "CmdOrCtrl+Shift+O", Click: do("add-files")},
			{Label: msg.NewWall(), Accelerator: "CmdOrCtrl+N", Click: do("new-wall")},
			mygo.Separator(),
			{Label: msg.RescanLibrary(), Accelerator: "CmdOrCtrl+R", Click: do("rescan")},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: msg.MenuWall(), Submenu: []*mygo.MenuItem{
			{Label: msg.Undo(), Click: do("undo")},
			{Label: msg.Redo(), Click: do("redo")},
			mygo.Separator(),
			{Label: msg.MenuTidyGrid(), Click: do("tool-grid")},
			{Label: msg.MenuTidyMasonry(), Click: do("tool-masonry")},
			{Label: msg.MenuTidyRows(), Click: do("tool-rows")},
			{Label: msg.ToolScatter(), Click: do("tool-scatter")},
			{Label: msg.ToolSpread(), Click: do("tool-unoverlap")},
			mygo.Separator(),
			{Label: msg.ZoomToFit(), Click: do("fit")},
			{Label: msg.CmdToggleSnapping(), Click: do("snap")},
			mygo.Separator(),
			{Label: msg.PresentWall(), Click: do("slideshow")},
			mygo.Separator(),
			{Label: msg.CmdClearWall(), Click: do("clear-wall")},
		}},
		{Label: msg.MenuView(), Submenu: []*mygo.MenuItem{
			{Label: msg.ToggleSidebar(), Click: do("sidebar")},
			{Label: msg.CmdToggleLibrary(), Accelerator: "CmdOrCtrl+Shift+L", Click: do("drawer")},
			{Label: msg.CmdNames(), Accelerator: "CmdOrCtrl+Alt+N", Click: do("names")},
			{Label: msg.CmdToggleTheme(), Click: do("theme")},
			{Label: msg.Language(), Submenu: langs},
			{Label: msg.CommandPalette(), Click: func(*mygo.MenuItem, *mygo.Window) {
				a.win.Update(func() { a.palette.Open = true })
			}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// openInFinder opens a folder in the file manager.
func openInFinder(path string) { _ = mygo.Shell.OpenPath(path) }
