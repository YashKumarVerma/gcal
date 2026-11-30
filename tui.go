package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// rawMode puts the terminal in raw mode via stty. ok is false when stdin/stdout aren't a terminal.
func rawMode() (restore func(), ok bool) {
	if !isTTY(os.Stdout) {
		return nil, false
	}
	stty := func(args ...string) (string, error) {
		cmd := exec.Command("stty", args...)
		cmd.Stdin = os.Stdin
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	saved, err := stty("-g")
	if err != nil {
		return nil, false
	}
	if _, err := stty("raw", "-echo"); err != nil {
		return nil, false
	}
	return func() { stty(saved) }, true
}

type view struct {
	day, cursor        time.Time // cursor is the month view's selection
	month, quit, abort bool
	sel                int  // selected meeting in the day view; -1 picks the current/next one
	open               bool // enter pressed on a meeting
}

func (v *view) key(k string) {
	if !v.month {
		switch k {
		case "\x1b[D", "h":
			v.day, v.sel = v.day.AddDate(0, 0, -1), -1
		case "\x1b[C", "l":
			v.day, v.sel = v.day.AddDate(0, 0, 1), -1
		case "\x1b[A", "k":
			if v.sel > 0 {
				v.sel--
			}
		case "\x1b[B", "j":
			if v.sel >= 0 { // -1 until the list has loaded and a meeting is auto-selected
				v.sel++
			}
		case "\r":
			v.open = true
		case "t":
			v.day, v.sel = midnight(time.Now()), -1
		case "m":
			v.month, v.cursor = true, v.day
		case "q", "\x1b":
			v.quit = true
		case "\x03":
			v.quit, v.abort = true, true
		}
		return
	}
	switch k {
	case "\x1b[D", "h":
		v.cursor = v.cursor.AddDate(0, 0, -1)
	case "\x1b[C", "l":
		v.cursor = v.cursor.AddDate(0, 0, 1)
	case "\x1b[A", "k":
		v.cursor = v.cursor.AddDate(0, 0, -7)
	case "\x1b[B", "j":
		v.cursor = v.cursor.AddDate(0, 0, 7)
	case "[", "\x1b[5~":
		v.cursor = v.cursor.AddDate(0, -1, 0)
	case "]", "\x1b[6~":
		v.cursor = v.cursor.AddDate(0, 1, 0)
	case "t":
		v.cursor = midnight(time.Now())
	case "\r", "m":
		v.day, v.month, v.sel = v.cursor, false, -1
	case "\x1b":
		v.month = false
	case "q":
		v.quit = true
	case "\x03":
		v.quit, v.abort = true, true
	}
}

// hints renders "key label" pairs with the keys highlighted.
func hints(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, cyan+pairs[i]+reset+grey+" "+pairs[i+1]+reset)
	}
	return strings.Join(parts, grey+" · "+reset)
}

// ponytail: busyness thresholds are fixed; make them configurable if 7+ meetings is normal for someone
func openURL(u string) {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	exec.Command(cmd, u).Start()
}

func monthGrid(evs []event, cursor, now time.Time) string {
	var sb strings.Builder
	first := time.Date(cursor.Year(), cursor.Month(), 1, 0, 0, 0, 0, time.Local)
	fmt.Fprintf(&sb, "%s%s%s\n%sMo Tu We Th Fr Sa Su%s\n", bold, first.Format("January 2006"), reset, grey, reset)
	sb.WriteString(strings.Repeat("   ", (int(first.Weekday())+6)%7))
	today := midnight(now)
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		n := 0
		for _, it := range dayItems(evs, d) {
			if !it.allDay {
				n++
			}
		}
		style := ""
		switch {
		case d.Equal(today):
			style = green + bold + "\033[4m"
		case n == 0 || d.Before(today):
			style = grey
		case n >= 7:
			style = red + bold
		case n >= 4:
			style = yellow
		}
		if d.Equal(cursor) {
			style += "\033[7m"
		}
		fmt.Fprintf(&sb, "%s%2d%s ", style, d.Day(), reset)
		if d.Weekday() == time.Sunday {
			sb.WriteString("\n")
		}
	}
	out := strings.TrimRight(sb.String(), "\n") + "\n"
	return out + grey + "■ free  " + reset + "■" + grey + " 1–3  " + yellow + "■" + grey + " 4–6  " +
		red + "■" + grey + " 7+  " + green + "■" + grey + " today" + reset + "\n"
}

func interactive(evs []event, fresh bool, refresh func() ([]event, error), restore func()) {
	v := &view{day: midnight(time.Now()), sel: -1}
	type result struct {
		evs []event
		err error
	}
	refreshed := make(chan result, 1)
	refreshing := evs == nil || !fresh
	if refreshing {
		go func() { e, err := refresh(); refreshed <- result{e, err} }()
	}
	keys := make(chan string)
	go func() {
		buf := make([]byte, 16)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			keys <- string(buf[:n])
		}
	}()

	fmt.Print("\033[?1049h\033[?25l") // alternate screen, hide cursor
	exit := func() {
		fmt.Print("\033[?25h\033[?1049l")
		restore()
		if !v.abort {
			fmt.Print(render(dayItems(evs, v.day), v.day, time.Now(), -1))
		}
	}
	defer func() {
		if r := recover(); r != nil {
			exit()
			panic(r)
		}
	}()

	status := ""
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	frame := 0
	for {
		now := time.Now()
		var body string
		var hint string
		if v.month {
			body = monthGrid(evs, v.cursor, now) + "\n" + render(dayItems(evs, v.cursor), v.cursor, now, -1)
			hint = hints("arrows", "move", "[ ]", "month", "enter", "open", "t", "today", "esc", "back", "q", "quit")
		} else {
			items := dayItems(evs, v.day)
			if len(items) > 0 { // keep -1 while loading so the default lands on the current meeting
				if v.sel < 0 {
					v.sel = autoSel(items, v.day, now)
				}
				v.sel = max(0, min(v.sel, len(items)-1))
			}
			join := grey + "no link" + reset
			if len(items) > 0 && v.sel >= 0 && items[v.sel].link != "" {
				join = hints("enter", "join")
				if v.open {
					status = grey + "opening " + items[v.sel].link + reset
					openURL(items[v.sel].link)
				}
			} else if v.open {
				status = grey + "no meeting link" + reset
			}
			v.open = false
			body = render(items, v.day, now, v.sel)
			hint = hints("↑/↓", "select") + grey + " · " + reset + join + grey + " · " + reset + hints("←/→", "day", "t", "today", "m", "month", "q", "quit")
		}
		if evs == nil && refreshing { // first run: nothing cached yet, don't claim "no meetings"
			body = bold + v.day.Format("Mon 02 Jan") + reset + "\n" + grey + "loading…" + reset + "\n"
			hint = hints("q", "quit")
		}
		foot := hint + grey
		if refreshing {
			foot += "   " + frames[frame%len(frames)] + " refreshing…"
		} else if status != "" {
			foot += "   " + status
		}
		out := strings.ReplaceAll(body+"\n"+foot+reset, "\n", "\033[K\r\n")
		fmt.Print("\033[H" + out + "\033[K\033[J")

	wait:
		select {
		case k, ok := <-keys:
			if !ok {
				exit()
				return
			}
			status = ""
			v.key(k)
			if v.quit {
				exit()
				return
			}
		case r := <-refreshed:
			refreshing = false
			if r.evs != nil {
				evs = r.evs
			}
			if r.err != nil {
				status = red + "refresh failed: " + strings.ReplaceAll(r.err.Error(), "\n", "; ")
			}
		case <-tick.C:
			frame++
			if !refreshing && frame%300 != 0 { // redraw every 30s for countdowns
				goto wait
			}
		}
	}
}
