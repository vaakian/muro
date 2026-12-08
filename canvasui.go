package main

import (
	"fmt"
	msg "github.com/vaakian/muro/locales"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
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

// pill is the look of the wall's floating bars, which are of glass
// (barGlass): a capsule the wall shows through.
var pill = s.Of(s.Direction(s.Horizontal), s.Padding(4), s.Gap(2), s.Radius(99), s.Align(s.Center),
	s.Shadow(s.BoxShadow{Y: 6, Blur: 24, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.4))}))

// barGlass is the Liquid Glass of the wall's floating bars.
var barGlass = glass.Glass{}

func divider() {
	ui.Box().Style(s.Width(1), s.Height(18), s.Background(pal.line), s.Margin(0, 4), s.NoShrink(true))
}

// selectionToolbar floats above the wall while items are chosen, with
// what can be done to them.
func (a *app) selectionToolbar(id string) {
	b := func() *Board { return a.boardOf(id) }
	shown := func() bool {
		return len(a.selectedItems(b())) > 0 && !(a.cv.drag != nil && a.cv.drag.moved) && a.cv.marquee == nil
	}
	a.show(shown, func() {
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Top(12), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(pill, s.Enter(s.Opacity(0), s.Y(-8)), s.Exit(s.Opacity(0), s.Y(-8)),
				ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Snappy})).Material(barGlass).Children(func() {
				// The bar changes its buttons with the number chosen.
				rebuild(a, func() int { return min(len(a.cv.sel), 3) }, func(n int) { a.selectionButtons(b, n) })
			})
		})
	})
}

// selectionButtons are the buttons of the selection's bar, for n items
// chosen (3 for more).
func (a *app) selectionButtons(b func() *Board, n int) {
	items := func() []*Placement { return a.selectedItems(b()) }
	allLocked := func() bool {
		for _, p := range items() {
			if !p.Locked {
				return false
			}
		}
		return true
	}
	ui.Text(a.str(func() string {
		its := items()
		if len(its) == 1 {
			if m := a.itemMedia(its[0]); m != nil {
				return trimExt(m.Name)
			}
		}
		return msg.WallItems(len(its))
	})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text), s.SingleLine(true), s.MaxWidth(160), s.Padding(0, 8))
	divider()
	a.barButton(icFront, tip(msg.BringToFront(), "⌘]"), nil).OnClick(a.do(func() { a.layer(b(), 2) }))
	a.barButton(icBack, tip(msg.SendToBack(), "⌘["), nil).OnClick(a.do(func() { a.layer(b(), -2) }))
	anyPlays := func() bool {
		bb := b()
		moving := a.movingItems(bb)
		for i := range bb.Items {
			if moving[bb.Items[i].UID] && a.plays(&bb.Items[i]) {
				return true
			}
		}
		return false
	}
	a.show(func() bool { return len(a.movingItems(b())) > 0 }, func() {
		a.barButton(func() *ui.SVG {
			a.r()
			if anyPlays() {
				return icPause
			}
			return icPlay
		}, a.str(func() string {
			if anyPlays() {
				return tip(msg.Pause(), "K")
			}
			return tip(msg.Play(), "K")
		}), nil).OnClick(a.do(func() { a.togglePlayback(b(), a.movingItems(b())) }))
	})
	divider()
	a.barButton(icRotate, msg.Rotate90(), nil).OnClick(a.do(func() { a.edit(b(), func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 90) }) }))
	a.barButton(icStraighten, msg.Straighten(), nil).OnClick(a.do(func() { a.edit(b(), func(q *Placement, _ *Media) { q.Rot = 0 }) }))
	a.barButton(icFlip, tip(msg.Flip(), "H"), nil).OnClick(a.do(func() { a.edit(b(), func(q *Placement, _ *Media) { q.Flip = !q.Flip }) }))
	a.barButton(icFrame, tip(msg.Frame(), "⌥1–5"), nil).Menu(func(mn *ui.Menu) {
		its := items()
		frame := Frame(255)
		if len(its) > 0 {
			frame = its[0].Frame
		}
		for _, p := range its {
			if p.Frame != frame {
				frame = 255
			}
		}
		for i, f := range frames {
			mn.Item(f.name()).Checked(frame == Frame(i)).Shortcut(ui.Alt, ui.Key1+ui.Key(i)).OnClick(a.do(func() {
				a.edit(b(), func(q *Placement, _ *Media) { q.Frame = Frame(i) })
			}))
		}
	})
	if n >= 2 {
		divider()
		a.barButton(icAlignL, msg.AlignAndSpace(), nil).Menu(func(mn *ui.Menu) {
			k := len(items())
			for _, t := range toolGroups[2].tools {
				if (t.tool == ToolDistributeH || t.tool == ToolDistributeV) && k < 3 {
					continue
				}
				mn.Item(t.name()).OnClick(a.do(func() { a.applyTool(b(), t.tool) }))
			}
		})
		a.barButton(icGrid, msg.TidyGrid(), nil).OnClick(a.do(func() { a.applyTool(b(), ToolGrid) }))
	}
	divider()
	a.barButton(func() *ui.SVG {
		a.r()
		if allLocked() {
			return icUnlock
		}
		return icLock
	}, a.str(func() string {
		if allLocked() {
			return tip(msg.Unlock(), "⌘L")
		}
		return tip(msg.Lock(), "⌘L")
	}), allLocked).OnClick(a.do(func() {
		on := !allLocked()
		a.edit(b(), func(q *Placement, _ *Media) { q.Locked = on })
	}))
	a.barButton(icCopy, tip(msg.Duplicate(), "⌘D"), nil).OnClick(a.do(func() { a.duplicateSelected(b()) }))
	if n == 1 {
		a.barButton(icExpand, tip(msg.Open(), "↩"), nil).OnClick(a.do(func() {
			if its := items(); len(its) > 0 {
				list := a.boardMedia(b())
				a.openViewer(list, indexIn(list, its[0].MediaID), false)
			}
		}))
	}
	a.barButton(icTrash, tip(msg.RemoveFromWall(), "⌫"), nil).OnClick(a.do(func() { a.deleteSelected(b()) }))
}

// canvasToolbar is the bar at the foot of the wall: history, arranging,
// zoom.
func (a *app) canvasToolbar(id string, cm *camera) {
	b := func() *Board { return a.boardOf(id) }
	zoomBy := func(f func() float32) func() {
		return a.do(func() {
			sb := a.cv.stageBounds
			cm.zoomAt(f(), sb.W/2, (sb.H-56)/2)
		})
	}
	ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Bottom(16), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(pill).Material(barGlass).Children(func() {
			noUndo := a.is(func() bool { return !a.canUndo(b()) })
			a.barButton(icUndo, tip(msg.Undo(), "⌘Z"), nil).Disabled(noUndo).Style(s.When(noUndo, s.Opacity(0.4))).
				OnClick(a.do(func() { a.undo(b()) }))
			noRedo := a.is(func() bool { return !a.canRedo(b()) })
			a.barButton(icRedo, tip(msg.Redo(), "⇧⌘Z"), nil).Disabled(noRedo).Style(s.When(noRedo, s.Opacity(0.4))).
				OnClick(a.do(func() { a.redo(b()) }))
			divider()
			a.arrangeButton(b)
			a.barButton(icMagnet, msg.SnapTip(), func() bool { return a.set().Snap }).OnClick(a.do(func() {
				a.store.Settings.Snap = !a.store.Settings.Snap
				a.store.save()
			}))
			divider()
			a.barButton(icZoomOut, tip(msg.ZoomOut(), "−"), nil).OnClick(zoomBy(func() float32 { return 0.8 }))
			ui.ButtonBase().Label(msg.ZoomTo100()).Tooltip(tip(msg.ZoomTo100(), "⌘0")).
				Style(s.Padding(4, 6), s.Radius(99), s.Width(52), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(pal.hover))).
				OnClick(zoomBy(func() float32 { return 1 / cm.zoom })).
				Children(func() {
					ui.Text(a.str(func() string { return fmt.Sprintf("%.0f%%", cm.zoom*100) })).
						Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.text), s.FontFeatures("tnum"))
				})
			a.barButton(icZoomIn, tip(msg.ZoomIn(), "+"), nil).OnClick(zoomBy(func() float32 { return 1.25 }))
			a.barButton(icFit, tip(msg.ZoomToFit(), "⇧1"), nil).OnClick(a.do(func() { a.flyFit(b(), cm, nil) }))
			divider()
			a.barButton(icPlus, msg.AddMedia(), nil).Menu(func(mn *ui.Menu) {
				mn.Item(msg.AddFiles()).OnClick(a.chooseFiles)
				mn.Item(msg.AddFolderToLibrary()).OnClick(a.chooseFolders)
				mn.Separator()
				mn.Item(msg.Paste()).Shortcut(ui.Cmd, ui.KeyV).Disabled(len(a.cv.clip) == 0).OnClick(a.do(func() { a.paste(b()) }))
			})
		})
	})
}

// arrangeButton opens the panel of arranging tools.
func (a *app) arrangeButton(b func() *Board) {
	cv := a.cv
	open := cv.arrangeOpen
	on := open.Get
	btn := ui.ButtonBase().Label(msg.Arrange()).Tooltip(msg.ArrangeTip()).
		Style(s.Direction(s.Horizontal), s.Padding(5, 10, 5, 8), s.Radius(99), s.Gap(6), s.Align(s.Center),
			s.Hover(s.Background(pal.hover)), s.When(on, s.Background(pal.accentSoft), s.Hover(s.Background(pal.accentSoft)))).
		OnClick(func() { open.Set(!open.Peek()) }).
		Children(func() {
			ui.Icon(icWand).Style(s.Width(16), s.Height(16), s.TextColor(pal.text), s.When(on, s.TextColor(pal.accent)))
			ui.Text(msg.Arrange()).Style(s.FontSize(13), s.FontWeight(550), s.TextColor(pal.text), s.When(on, s.TextColor(pal.accent)))
		})
	ui.Popover(btn, open, func(ui.Element) {
		ui.Column().Style(s.Width(340), s.Padding(14), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text(msg.Arrange()).Style(s.FontWeight(650), s.FontSize(14), s.Grow(1))
				ui.Text(a.str(func() string {
					if n := len(cv.sel); n >= 2 {
						return msg.ArrangeSelected(n)
					}
					return msg.ArrangeAll(len(b().Items))
				})).Style(s.FontSize(12), s.TextColor(pal.faint))
			})
			// The order the layouts put the items in.
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(msg.OrderBy()).Style(s.FontSize(12), s.TextColor(pal.muted))
				ui.ButtonBase().Label(msg.OrderBy()).
					Style(s.Direction(s.Horizontal), s.Padding(4, 10), s.Radius(7), s.Background(pal.hover), s.Gap(6), s.Align(s.Center)).
					Menu(func(mn *ui.Menu) {
						for i, o := range orders {
							mn.Item(o.name()).Checked(a.set().Order == Order(i)).OnClick(a.do(func() {
								a.store.Settings.Order = Order(i)
								a.store.save()
							}))
						}
					}).
					Children(func() {
						ui.Text(a.str(func() string { return orders[a.set().Order].name() })).Style(s.FontSize(12), s.FontWeight(600))
						ui.Text("▾").Style(s.FontSize(10), s.TextColor(pal.faint))
					})
			})
			// The groups shown change with the number chosen.
			rebuild(a, func() int { return min(len(cv.sel), 3) }, func(n int) {
				for _, g := range toolGroups {
					if g.min > 0 && n < g.min {
						continue
					}
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text(g.name()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(pal.faint), s.LetterSpacing(0.4))
						ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
							for _, t := range g.tools {
								if (t.tool == ToolDistributeH || t.tool == ToolDistributeV) && n < 3 {
									continue
								}
								a.toolTile(b, t)
							}
						})
					})
				}
			})
			ui.Text(msg.ArrangeHint()).Style(s.FontSize(11), s.TextColor(pal.faint), s.LineHeight(1.4))
		})
	})
}

func (a *app) toolTile(b func() *Board, t toolInfo) {
	ui.ButtonBase().Label(t.name()).Group().
		Style(s.Width(74), s.Padding(8, 2, 6, 2), s.Radius(8), s.Gap(5), s.Direction(s.Vertical), s.Align(s.Center),
			s.Hover(s.Background(pal.hover)), s.Pressed(s.Background(pal.accentSoft)),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}})).
		OnClick(a.do(func() { a.applyTool(b(), t.tool) })).
		Children(func() {
			ui.Icon(t.ic).Style(s.Width(20), s.Height(20), s.TextColor(pal.muted), s.GroupHover(s.TextColor(pal.text)))
			ui.Text(t.name()).Style(s.FontSize(11), s.TextColor(pal.muted), s.SingleLine(true), s.GroupHover(s.TextColor(pal.text)))
		})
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
