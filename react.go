package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app keeps its state in plain fields of its structs, as the store
// saves them. rev counts their changes: what the window shows reads it
// through r in its bindings, which run again as it moves, and handlers
// call dirty once they changed the state. Work done off the main thread
// comes back with post, which does both.

// r reads the state's revision, so that the binding reading it follows
// every change of the state.
func (a *app) r() int { return a.rev.Get() }

// dirty tells the window the state changed, from a handler.
func (a *app) dirty() {
	a.rev.Set(a.rev.Peek() + 1)
	// A new generation of what the bindings ask for: the pictures and
	// players none asks for again go once it has run.
	a.pics.tick()
	a.play.tick()
	a.sweepSoon()
}

// post runs fn on the main thread, from any goroutine, as a handler
// whose changes the window shows.
func (a *app) post(fn func()) {
	switch {
	case a.c != nil:
		a.c.Post(func() { fn(); a.dirty() })
	case a.win != nil:
		a.win.Update(func() { fn(); a.dirty() })
	}
}

// onMain runs fn on the main thread, from any goroutine, without telling
// the window: fn tells it if it changed what it shows.
func (a *app) onMain(fn func()) {
	if a.c != nil {
		a.c.Post(fn)
	}
}

// sweepSoon closes the players no binding asked for lately, soon: they
// stay a moment, for an item that shows again at once.
func (a *app) sweepSoon() {
	if a.sweeping || a.c == nil {
		return
	}
	a.sweeping = true
	a.c.After(700*time.Millisecond, func() {
		a.sweeping = false
		w1 := a.play.sweep()
		w2 := a.sweepWallHDR()
		if w1 || w2 {
			a.sweepSoon()
		}
	})
}

// do returns fn as a handler that tells the window of what it changed.
func (a *app) do(fn func()) func() { return func() { fn(); a.dirty() } }

// act is do for handlers given a value.
func act[T any](a *app, fn func(T)) func(T) { return func(v T) { fn(v); a.dirty() } }

// actOK is act for handlers that report whether they took the event.
func actOK[T any](a *app, fn func(T) bool) func(T) bool {
	return func(v T) bool {
		ok := fn(v)
		if ok {
			a.dirty()
		}
		return ok
	}
}

// str binds a text to the state.
func (a *app) str(fn func() string) func() string { return func() string { a.r(); return fn() } }

// is binds a condition to the state.
func (a *app) is(fn func() bool) func() bool { return func() bool { a.r(); return fn() } }

// num binds a number to the state.
func (a *app) num(fn func() float32) func() float32 { return func() float32 { a.r(); return fn() } }

// col binds a color to the state.
func (a *app) col(fn func() s.Color) func() s.Color { return func() s.Color { a.r(); return fn() } }

// dyn binds attributes to the state.
func (a *app) dyn(fn func() s.Attr) s.Attr { return s.Dynamic(func() s.Attr { a.r(); return fn() }) }

// show makes then while cond holds, else otherwise.
func (a *app) show(cond func() bool, then func(), otherwise ...func()) {
	ui.Show(a.is(cond), then, otherwise...)
}

// rebuild makes the elements fn makes for what key says, anew as it
// changes: for parts that change their shape seldom, written as plain
// code of the state.
func rebuild[K comparable](a *app, key func() K, fn func(K)) {
	ui.DynamicOn(func() K { a.r(); return key() }, fn)
}

// list makes row for each of the keys items gives, keeping a key's row
// as long as it stays.
func list[K comparable](a *app, items func() []K, row func(K)) {
	ui.For(func() []K { a.r(); return items() }, func(k K) K { return k }, row)
}

// modal reports whether a modal dialog shows over the window: Settings or
// the command palette.
func (a *app) modal() bool { return a.prefs.Get() || a.palette.Open.Get() }
