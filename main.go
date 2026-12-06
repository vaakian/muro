// Muro is a wall for photos and videos: a library of folders shown as a
// wall in the layout of your choice, walls of your own composed on a free
// canvas, a live wall of every video playing at once, and a viewer with
// slideshows. Its interface is native UI that MyGo draws on the GPU.
package main

import (
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
		app.SetMenu(a.menu())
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
	_ = time.Second
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// menu is the application's menu bar.
func (a *app) menu() *mygo.Menu {
	do := func(id string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.win.Update(func() { a.run(id) }) }
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "Add Folder…", Accelerator: "CmdOrCtrl+O", Click: do("add-folder")},
			{Label: "Add Files…", Accelerator: "CmdOrCtrl+Shift+O", Click: do("add-files")},
			{Label: "New Wall", Accelerator: "CmdOrCtrl+N", Click: do("new-wall")},
			mygo.Separator(),
			{Label: "Rescan Library", Accelerator: "CmdOrCtrl+R", Click: do("rescan")},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "Wall", Submenu: []*mygo.MenuItem{
			{Label: "Undo", Click: do("undo")},
			{Label: "Redo", Click: do("redo")},
			mygo.Separator(),
			{Label: "Tidy into Grid", Click: do("tool-grid")},
			{Label: "Tidy into Masonry", Click: do("tool-masonry")},
			{Label: "Tidy into Rows", Click: do("tool-rows")},
			{Label: "Scatter", Click: do("tool-scatter")},
			{Label: "Spread Apart", Click: do("tool-unoverlap")},
			mygo.Separator(),
			{Label: "Zoom to Fit", Click: do("fit")},
			{Label: "Toggle Snapping", Click: do("snap")},
			mygo.Separator(),
			{Label: "Present Wall", Click: do("slideshow")},
			mygo.Separator(),
			{Label: "Clear Wall", Click: do("clear-wall")},
		}},
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Toggle Sidebar", Click: do("sidebar")},
			{Label: "Toggle Library", Accelerator: "CmdOrCtrl+Shift+L", Click: do("drawer")},
			{Label: "Names: Off / On Hover / Always", Accelerator: "CmdOrCtrl+Alt+N", Click: do("names")},
			{Label: "Toggle Light / Dark", Click: do("theme")},
			{Label: "Command Palette…", Click: func(*mygo.MenuItem, *mygo.Window) {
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
