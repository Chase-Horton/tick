//go:build !windows

package main

// Tray and global hotkeys exist only in the Windows build.
type native struct{}

func startNative(*bridge) native { return native{} }
func (native) stop()             {}
func (native) update()           {}
func (native) hasTray() bool     { return false }
