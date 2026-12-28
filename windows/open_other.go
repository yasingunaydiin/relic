//go:build !windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
)

// Only for testing RELIC for Windows on a Mac: use --no-window there.
func openWindow(string) error { return errors.New("not on Windows") }
func reveal(string) error     { return nil }
func alert(s string)          { fmt.Println(s) }
func cards() []string {
	out := []string{}
	all, _ := filepath.Glob("/Volumes/*/atmosphere")
	for _, x := range all {
		out = append(out, filepath.Dir(x))
	}
	return out
}
