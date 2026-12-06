package main

import (
	"fmt"
	msg "github.com/vaakian/muro/locales"
	"time"

	"github.com/egoist/mygo/ui"
)

// toolGroup is a group of the arrange panel.
type toolGroup struct {
	name  func() string
	tools []toolInfo
	// min is how many items the tools want chosen, 0 for any.
	min int
}

type toolInfo struct {
	tool Tool
	name func() string
	ic   *ui.SVG
}

var toolGroups = []toolGroup{
	{name: msg.GroupLayout, tools: []toolInfo{
		{ToolGrid, msg.ToolGrid, icGrid},
		{ToolMasonry, msg.ToolMasonry, icMasonry},
		{ToolRows, msg.ToolRows, icRows},
		{ToolRow, msg.ToolLine, icRow},
		{ToolColumn, msg.ToolColumn, icColumn},
		{ToolCircle, msg.ToolCircle, icCircle},
		{ToolFan, msg.ToolFan, icFan},
		{ToolStack, msg.ToolPile, icPile},
		{ToolScatter, msg.ToolScatter, icScatter},
	}},
	{name: msg.GroupTidy, tools: []toolInfo{
		{ToolUnoverlap, msg.ToolSpread, icSpread},
		{ToolStraighten, msg.Straighten, icStraighten},
		{ToolTilt, msg.ToolTilt, icTilt},
		{ToolSameWidth, msg.ToolSameWidth, icSameW},
		{ToolSameHeight, msg.ToolSameHeight, icSameH},
		{ToolSmaller, msg.ToolSmaller, icSmaller},
		{ToolLarger, msg.ToolLarger, icLarger},
	}},
	{name: msg.GroupAlign, min: 2, tools: []toolInfo{
		{ToolAlignLeft, msg.AlignLeft, icAlignL},
		{ToolAlignCenter, msg.AlignCenter, icAlignC},
		{ToolAlignRight, msg.AlignRight, icAlignR},
		{ToolAlignTop, msg.AlignTop, icAlignT},
		{ToolAlignMiddle, msg.AlignMiddle, icAlignM},
		{ToolAlignBottom, msg.AlignBottom, icAlignB},
		{ToolDistributeH, msg.DistributeH, icDistH},
		{ToolDistributeV, msg.DistributeV, icDistV},
	}},
}

// pill is the look of the wall's floating bars.
func pill(c *ui.Context, key string, k colors) ui.Element {
	return ui.Row(c.Key(key)).Padding(4).Gap(2).Radius(12).AlignItems(ui.Center).
		Background(k.raised.Alpha(0.96)).Border(1, k.line).
		Shadow(0, 8, 28, 0, ui.RGBA(0, 0, 0, b2f(k.dark, 0.45, 0.14)))
}

func divider(c *ui.Context, k colors) {
	ui.Box(c).Width(1).Height(18).Background(k.line).Margin(0, 4)
}

// selectionToolbar floats above the wall while items are chosen, with
// what can be done to them.
func (a *app) selectionToolbar(c *ui.Context, k colors, b *Board) {
	items := a.selectedItems(b)
	if len(items) == 0 || (a.cv.drag != nil && a.cv.drag.moved) || a.cv.marquee != nil {
		return
	}
	n := len(items)
	allLocked := true
	frame := items[0].Frame
	for _, p := range items {
		allLocked = allLocked && p.Locked
		if p.Frame != frame {
			frame = 255
		}
	}
	ui.Row(c.Key("selbar-wrap")).Absolute().Top(12).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
		bar := pill(c, "selbar", k)
		bar.Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0, Y: -8}, Exit: &ui.Motion{Opacity: 0, Y: -8}, Animation: &ui.Snappy})
		bar.Children(func() {
			label := msg.WallItems(n)
			if n == 1 {
				if m := a.itemMedia(items[0]); m != nil {
					label = trimExt(m.Name)
				}
			}
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(k.muted).SingleLine().MaxWidth(160).Padding(0, 8)
			divider(c, k)
			if a.iconButton(c, "sel-front", icFront, tip(msg.BringToFront(), "⌘]"), false, k).Clicked() {
				a.layer(b, 2)
			}
			if a.iconButton(c, "sel-back", icBack, tip(msg.SendToBack(), "⌘["), false, k).Clicked() {
				a.layer(b, -2)
			}
			if moving := a.movingItems(b); len(moving) > 0 {
				anyPlays := false
				for i := range b.Items {
					if moving[b.Items[i].UID] && a.plays(&b.Items[i]) {
						anyPlays = true
					}
				}
				ic, label := icPause, tip(msg.Pause(), "K")
				if !anyPlays {
					ic, label = icPlay, tip(msg.Play(), "K")
				}
				if a.iconButton(c, "sel-play", ic, label, false, k).Clicked() {
					a.togglePlayback(b, moving)
				}
			}
			divider(c, k)
			if a.iconButton(c, "sel-rotate", icRotate, msg.Rotate90(), false, k).Clicked() {
				a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 90) })
			}
			if a.iconButton(c, "sel-straight", icStraighten, msg.Straighten(), false, k).Clicked() {
				a.edit(b, func(q *Placement, _ *Media) { q.Rot = 0 })
			}
			if a.iconButton(c, "sel-flip", icFlip, tip(msg.Flip(), "H"), false, k).Clicked() {
				a.edit(b, func(q *Placement, _ *Media) { q.Flip = !q.Flip })
			}
			fr := a.iconButton(c, "sel-frame", icFrame, tip(msg.Frame(), "⌥1–5"), false, k)
			fr.Menu(func(mn *ui.Menu) {
				for i, f := range frames {
					name := f.name()
					if mn.Item(name).Checked(frame == Frame(i)).Shortcut(ui.Alt, ui.Key1+ui.Key(i)).Chosen() {
						a.edit(b, func(q *Placement, _ *Media) { q.Frame = Frame(i) })
					}
				}
			})
			if n >= 2 {
				divider(c, k)
				al := a.iconButton(c, "sel-align", icAlignL, msg.AlignAndSpace(), false, k)
				al.Menu(func(mn *ui.Menu) {
					for _, t := range toolGroups[2].tools {
						if (t.tool == ToolDistributeH || t.tool == ToolDistributeV) && n < 3 {
							continue
						}
						if mn.Item(t.name()).Chosen() {
							a.applyTool(b, t.tool)
						}
					}
				})
				if a.iconButton(c, "sel-tidy", icGrid, msg.TidyGrid(), false, k).Clicked() {
					a.applyTool(b, ToolGrid)
				}
			}
			divider(c, k)
			lic, ltip := icLock, tip(msg.Lock(), "⌘L")
			if allLocked {
				lic, ltip = icUnlock, tip(msg.Unlock(), "⌘L")
			}
			if a.iconButton(c, "sel-lock", lic, ltip, allLocked, k).Clicked() {
				a.edit(b, func(q *Placement, _ *Media) { q.Locked = !allLocked })
			}
			if a.iconButton(c, "sel-dup", icCopy, tip(msg.Duplicate(), "⌘D"), false, k).Clicked() {
				a.duplicateSelected(b)
			}
			if n == 1 {
				if a.iconButton(c, "sel-open", icExpand, tip(msg.Open(), "↩"), false, k).Clicked() {
					list := a.boardMedia(b)
					a.openViewer(list, indexIn(list, items[0].MediaID), false)
				}
			}
			if a.iconButton(c, "sel-del", icTrash, tip(msg.RemoveFromWall(), "⌫"), false, k).Clicked() {
				a.deleteSelected(b)
			}
		})
	})
}

// canvasToolbar is the bar at the foot of the wall: history, arranging,
// zoom.
func (a *app) canvasToolbar(c *ui.Context, k colors, b *Board, cm *camera) {
	cv := a.cv
	sb := cv.stageBounds
	_ = cv
	ui.Row(c.Key("cbar-wrap")).Absolute().Bottom(16).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
		pill(c, "cbar", k).Children(func() {
			u := a.iconButton(c, "undo", icUndo, tip(msg.Undo(), "⌘Z"), false, k)
			if !a.canUndo(b) {
				u.Disabled(true).Opacity(0.4)
			}
			if u.Clicked() {
				a.undo(b)
			}
			r := a.iconButton(c, "redo", icRedo, tip(msg.Redo(), "⇧⌘Z"), false, k)
			if !a.canRedo(b) {
				r.Disabled(true).Opacity(0.4)
			}
			if r.Clicked() {
				a.redo(b)
			}
			divider(c, k)
			a.arrangeButton(c, k, b)
			if a.iconButton(c, "snap", icMagnet, msg.SnapTip(), a.set().Snap, k).Clicked() {
				a.store.Settings.Snap = !a.store.Settings.Snap
				a.store.save()
			}
			divider(c, k)
			if a.iconButton(c, "zoom-out", icZoomOut, tip(msg.ZoomOut(), "−"), false, k).Clicked() {
				cm.zoomAt(0.8, sb.W/2, (sb.H-56)/2)
			}
			z := ui.ButtonBase(c.Key("zoom-level")).Padding(4, 6).Radius(7).Label(msg.ZoomTo100()).Tooltip(tip(msg.ZoomTo100(), "⌘0")).Width(52).Center()
			if z.Hovered() {
				z.Background(k.hover)
			}
			z.Children(func() {
				ui.Text(c, fmt.Sprintf("%.0f%%", cm.zoom*100)).FontSize(12).FontWeight(550).TextColor(k.muted).FontFeatures("tnum")
			})
			if z.Clicked() {
				cm.zoomAt(1/cm.zoom, sb.W/2, (sb.H-56)/2)
			}
			if a.iconButton(c, "zoom-in", icZoomIn, tip(msg.ZoomIn(), "+"), false, k).Clicked() {
				cm.zoomAt(1.25, sb.W/2, (sb.H-56)/2)
			}
			if a.iconButton(c, "fit", icFit, tip(msg.ZoomToFit(), "⇧1"), false, k).Clicked() {
				a.flyFit(b, cm, nil)
			}
			divider(c, k)
			add := a.iconButton(c, "add", icPlus, msg.AddMedia(), false, k)
			add.Menu(func(mn *ui.Menu) {
				if mn.Item(msg.AddFiles()).Chosen() {
					a.chooseFiles()
				}
				if mn.Item(msg.AddFolderToLibrary()).Chosen() {
					a.chooseFolders()
				}
				mn.Separator()
				if mn.Item(msg.Paste()).Shortcut(ui.Cmd, ui.KeyV).Disabled(len(a.cv.clip) == 0).Chosen() {
					a.paste(b)
				}
			})
		})
	})
}

// arrangeButton opens the panel of arranging tools.
func (a *app) arrangeButton(c *ui.Context, k colors, b *Board) {
	cv := a.cv
	btn := ui.ButtonBase(c.Key("arrange")).Padding(5, 10, 5, 8).Radius(7).Gap(6).AlignItems(ui.Center).Label(msg.Arrange()).Tooltip(msg.ArrangeTip())
	switch {
	case cv.arrangeOpen:
		btn.Background(k.accentSoft)
	case btn.Hovered():
		btn.Background(k.hover)
	}
	btn.Children(func() {
		col := k.text
		if cv.arrangeOpen {
			col = k.accent
		}
		ui.Icon(c, icWand).Size(16, 16).TextColor(col)
		ui.Text(c, msg.Arrange()).FontSize(13).FontWeight(550).TextColor(col)
	})
	if btn.Clicked() {
		cv.arrangeOpen = !cv.arrangeOpen
	}
	ui.Popover(c, btn, &cv.arrangeOpen, func() {
		n := len(cv.sel)
		ui.Column(c).Width(340).Padding(14).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, msg.Arrange()).FontWeight(650).FontSize(14).Grow(1)
				who := msg.ArrangeAll(len(b.Items))
				if n >= 2 {
					who = msg.ArrangeSelected(n)
				}
				ui.Text(c, who).FontSize(12).TextColor(k.faint)
			})
			// The order the layouts put the items in.
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, msg.OrderBy()).FontSize(12).TextColor(k.muted)
				ob := ui.ButtonBase(c.Key("order")).Padding(4, 10).Radius(7).Background(k.hover).Gap(6).AlignItems(ui.Center).Label(msg.OrderBy())
				ob.Children(func() {
					ui.Text(c, orders[a.set().Order].name()).FontSize(12).FontWeight(600)
					ui.Text(c, "▾").FontSize(10).TextColor(k.faint)
				})
				ob.Menu(func(mn *ui.Menu) {
					for i, o := range orders {
						name := o.name()
						if mn.Item(name).Checked(a.set().Order == Order(i)).Chosen() {
							a.store.Settings.Order = Order(i)
							a.store.save()
						}
					}
				})
			})
			for _, g := range toolGroups {
				if g.min > 0 && n < g.min {
					continue
				}
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, g.name()).FontSize(11).FontWeight(600).TextColor(k.faint).LetterSpacing(0.4)
					ui.Row(c).Wrap().Gap(4).Children(func() {
						for _, t := range g.tools {
							if (t.tool == ToolDistributeH || t.tool == ToolDistributeV) && n < 3 {
								continue
							}
							a.toolTile(c, k, b, t)
						}
					})
				})
			}
			ui.Text(c, msg.ArrangeHint()).
				FontSize(11).TextColor(k.faint).LineHeight(1.4)
		})
	})
}

func (a *app) toolTile(c *ui.Context, k colors, b *Board, t toolInfo) {
	tile := ui.ButtonBase(c.Key("tool-"+string(t.tool))).Width(74).Padding(8, 2, 6, 2).Radius(8).Gap(5).
		Column().AlignItems(ui.Center).Label(t.name())
	switch {
	case tile.Pressed():
		tile.Background(k.accentSoft)
	case tile.Hovered():
		tile.Background(k.hover)
	}
	tile.Transition(ui.ElementTransition{Colors: true, Duration: 100 * time.Millisecond})
	tile.Children(func() {
		col := k.muted
		if tile.Hovered() {
			col = k.text
		}
		ui.Icon(c, t.ic).Size(20, 20).TextColor(col)
		ui.Text(c, t.name()).FontSize(11).TextColor(col).SingleLine()
	})
	if tile.Clicked() {
		a.applyTool(b, t.tool)
	}
}

// picMatch ties a picture on the wall to the viewer's, which flies out of
// it.
type picMatch struct{ id string }

func b2f(b bool, yes, no float32) float32 {
	if b {
		return yes
	}
	return no
}

// tip is a tooltip naming an action and its keys.
func tip(label, keys string) string { return label + " (" + keys + ")" }
