//go:build !windows

package main

// attachConsole has nothing to do outside Windows, where hako always has
// its terminal.
func attachConsole() {}
