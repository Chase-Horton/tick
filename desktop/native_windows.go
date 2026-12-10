//go:build windows

package main

import (
	_ "embed"
	"time"

	"github.com/energye/systray"
	"golang.design/x/hotkey"
)

//go:embed build/tray.ico
var trayIcon []byte

//go:embed build/tray-running.ico
var trayRunning []byte

// native owns the tray icon (the focus bar's stand-in) and the global hotkeys.
type native struct {
	b     *bridge
	end   func()
	keys  []*hotkey.Hotkey
	menu  *trayMenu
	stopC chan struct{}
}

// trayMenu is filled in when the tray is ready, after startNative returns.
type trayMenu struct {
	pause, done *systray.MenuItem
}

func startNative(b *bridge) native {
	n := native{b: b, menu: &trayMenu{}, stopC: make(chan struct{})}
	start, end := systray.RunWithExternalLoop(func() {
		systray.SetIcon(trayIcon)
		systray.SetTooltip("tk")
		systray.SetOnClick(func(systray.IMenu) { b.openRunning() })
		open := systray.AddMenuItem("Open tk", "")
		open.Click(b.openRunning)
		systray.AddSeparator()
		n.menu.pause = systray.AddMenuItem("Pause", "Stop the timer")
		n.menu.pause.Click(b.pause)
		n.menu.done = systray.AddMenuItem("Complete", "Complete the running task")
		n.menu.done.Click(b.complete)
		systray.AddSeparator()
		systray.AddMenuItem("Quick add", "Ctrl+Shift+A").Click(b.quickAdd)
	}, nil)
	start()
	n.end = end

	for _, k := range []struct {
		key hotkey.Key
		fn  func()
	}{{hotkey.KeySpace, b.toggleTimer}, {hotkey.KeyA, b.quickAdd}} {
		hk := hotkey.New([]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, k.key)
		if err := hk.Register(); err != nil {
			continue // another app owns the chord; the in-app keys still work
		}
		n.keys = append(n.keys, hk)
		go func(fn func()) {
			for range hk.Keydown() {
				fn()
			}
		}(k.fn)
	}

	// The tooltip shows the running time, so refresh it each minute.
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-n.stopC:
				return
			case <-t.C:
				n.update()
			}
		}
	}()
	return n
}

func (n native) update() {
	if n.b == nil {
		return
	}
	systray.SetTooltip(n.b.tooltip())
	m := n.menu
	if n.b.timer() != nil {
		systray.SetIcon(trayRunning)
		if m.pause != nil {
			m.pause.Enable()
			m.done.Enable()
		}
	} else {
		systray.SetIcon(trayIcon)
		if m.pause != nil {
			m.pause.Disable()
			m.done.Disable()
		}
	}
}

func (n native) stop() {
	for _, k := range n.keys {
		k.Unregister()
	}
	if n.stopC != nil {
		close(n.stopC)
	}
	if n.end != nil {
		n.end()
	}
}

func (n native) hasTray() bool { return true }
