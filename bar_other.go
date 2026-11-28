//go:build !darwin

package main

import (
	"fmt"
	"os"
	"time"
)

func runBar(evs []event, fresh bool, refresh func() ([]event, error), ttl time.Duration, fg bool) {
	fmt.Fprintln(os.Stderr, "gcal bar: the menu bar is macOS-only. Pipe `gcal` into your status bar instead.")
	os.Exit(1)
}
