//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
)

const barMax = 16

var barLock *os.File

// runBar puts gcal in the macOS menu bar. Without --fg it re-launches itself detached and returns the terminal.
func runBar(evs []event, fresh bool, refresh func() ([]event, error), ttl time.Duration, fg bool) {
	if !fg {
		exe, err := os.Executable()
		if err == nil {
			cmd := exec.Command(exe, "bar", "--fg")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if err = cmd.Start(); err == nil {
				fmt.Println("gcal is in your menu bar. Quit it from its menu.")
				return
			}
		}
		fmt.Fprintln(os.Stderr, "gcal bar:", err)
		os.Exit(1)
	}
	dir, _ := os.UserCacheDir()
	if f, err := os.OpenFile(filepath.Join(dir, "gcal-bar.lock"), os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			return // already running
		}
		barLock = f // held for the life of the process; a collected *os.File closes and drops the lock
	}

	var mu, rmu sync.Mutex
	var lastErr error
	systray.Run(func() {
		systray.SetTitle("▸ gcal")
		systray.SetTooltip("gcal")
		hdr := systray.AddMenuItem("", "")
		hdr.Disable()
		rows := make([]*systray.MenuItem, barMax)
		links := make([]string, barMax)
		for i := range rows {
			rows[i] = systray.AddMenuItem("", "")
			rows[i].Hide()
			go func(i int) {
				for range rows[i].ClickedCh {
					mu.Lock()
					l := links[i]
					mu.Unlock()
					if l != "" {
						openURL(l)
					}
				}
			}(i)
		}
		systray.AddSeparator()
		mRefresh := systray.AddMenuItem("Refresh", "Download the calendars again")
		mLogin := systray.AddMenuItemCheckbox("Start at login", "", loginEnabled())
		mQuit := systray.AddMenuItem("Quit gcal", "")

		draw := func() {
			mu.Lock()
			defer mu.Unlock()
			now := time.Now()
			items := dayItems(evs, now)
			if evs == nil {
				systray.SetTitle("▸ gcal · loading…")
			} else {
				systray.SetTitle(barTitle(items, now))
			}
			h := now.Format("Mon 02 Jan")
			if lastErr != nil {
				h += "  · refresh failed"
			}
			hdr.SetTitle(h)
			rs := barRows(items, now)
			if len(rs) == 0 && evs != nil {
				rs = []barRow{{label: "no meetings today", done: true}}
			}
			if len(rs) > barMax {
				more := len(rs) - barMax + 1
				rs = append(rs[:barMax-1], barRow{label: fmt.Sprintf("… %d more", more), done: true})
			}
			for i, m := range rows {
				if i >= len(rs) {
					m.Hide()
					links[i] = ""
					continue
				}
				r := rs[i]
				label := r.label
				if r.link != "" && !r.done {
					label += "   ↗"
				}
				m.SetTitle(label)
				links[i] = r.link
				if r.done || r.link == "" {
					m.Disable()
				} else {
					m.Enable()
				}
				m.Show()
			}
		}
		doRefresh := func() {
			rmu.Lock()
			defer rmu.Unlock()
			e, err := refresh()
			mu.Lock()
			if e != nil {
				evs = e
			}
			lastErr = err
			mu.Unlock()
			draw()
		}
		draw()
		go func() { // ponytail: re-downloads on the CLI's CAL_TTL; Google rebuilds the feed per request, so don't go lower
			if !fresh {
				doRefresh()
			}
			for range time.Tick(ttl) {
				doRefresh()
			}
		}()
		go func() {
			for range time.Tick(20 * time.Second) {
				draw()
			}
		}()
		go func() {
			for {
				select {
				case <-mRefresh.ClickedCh:
					go doRefresh()
				case <-mLogin.ClickedCh:
					if mLogin.Checked() {
						if os.Remove(loginPlist()) == nil {
							mLogin.Uncheck()
						}
					} else if setLogin() == nil {
						mLogin.Check()
					}
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}

func loginPlist() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "com.github.yashkumarverma.gcal.plist")
}

func loginEnabled() bool { _, err := os.Stat(loginPlist()); return err == nil }

// setLogin writes a LaunchAgent that starts `gcal bar` at login. It prefers gcal on PATH (brew's stable symlink)
// over the resolved binary, whose Caskroom path changes on every upgrade.
func setLogin() error {
	exe, err := exec.LookPath("gcal")
	if err != nil {
		if exe, err = os.Executable(); err != nil {
			return err
		}
	}
	exe, _ = filepath.Abs(exe)
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.github.yashkumarverma.gcal</string>
  <key>ProgramArguments</key><array><string>` + exe + `</string><string>bar</string><string>--fg</string></array>
  <key>RunAtLoad</key><true/>
</dict></plist>
`
	if err := os.MkdirAll(filepath.Dir(loginPlist()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(loginPlist(), []byte(plist), 0o644)
}
