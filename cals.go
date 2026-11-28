package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type calendar struct {
	name, url, me, cache, color string
}

// cals is the configured calendar list; render shows per-calendar bars when there's more than one.
var cals []calendar

var calColors = []string{"\033[34m", "\033[35m", "\033[33m", "\033[32m", "\033[31m", "\033[36m"}

// calendars parses PRIVATE_CAL_LINK: comma-separated entries, each "name=link" or a bare link.
func calendars(spec, cacheDir string) []calendar {
	var cs []calendar
	for _, e := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		name, u := "", e
		if i := strings.Index(e, "=http"); i > 0 {
			name, u = e[:i], e[i+1:]
		}
		if !strings.HasSuffix(u, ".ics") {
			u = strings.TrimSuffix(u, "/") + "/basic.ics"
		}
		c := calendar{name: name, url: u}
		if p, err := url.Parse(u); err == nil {
			if parts := strings.Split(p.Path, "/"); len(parts) > 3 {
				c.me = parts[3] // /calendar/ical/<email>/private-.../basic.ics
			}
		}
		if c.name == "" {
			c.name, _, _ = strings.Cut(c.me, "@")
			if c.name == "" || strings.HasSuffix(c.me, "calendar.google.com") {
				c.name = fmt.Sprintf("cal%d", len(cs)+1)
			}
		}
		sum := sha256.Sum256([]byte(u))
		c.cache = filepath.Join(cacheDir, fmt.Sprintf("gcal-%x.ics", sum[:6]))
		c.color = calColors[len(cs)%len(calColors)]
		cs = append(cs, c)
	}
	return cs
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func configEnv() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gcal", ".env")
}

func promptLink(in *bufio.Reader) string {
	for {
		fmt.Fprint(os.Stderr, "Paste the link: ")
		line, err := in.ReadString('\n')
		u := strings.Trim(strings.TrimSpace(line), `"'`)
		if strings.HasPrefix(u, "https://calendar.google.com/calendar/ical/") && strings.Contains(u, "/private-") {
			return u
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "\ngcal: no link configured. Set PRIVATE_CAL_LINK or run gcal in a terminal to set it up.")
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "That doesn't look like a private iCal link (https://calendar.google.com/calendar/ical/…/private-…).")
	}
}

// saveSpec writes PRIVATE_CAL_LINK into path, replacing an existing line or appending one.
func saveSpec(path, spec string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := os.ReadFile(path)
	line := "PRIVATE_CAL_LINK='" + spec + "'"
	var out []string
	replaced := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "="); ok && strings.TrimSpace(k) == "PRIVATE_CAL_LINK" {
			l, replaced = line, true
		}
		if l != "" || len(out) > 0 {
			out = append(out, l)
		}
	}
	if !replaced {
		out = append(out, line)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600) // WriteFile keeps an existing file's mode; the links are secrets
}

const linkHelp = "Get it from Google Calendar → Settings → the calendar →\n" +
	"Integrate calendar → \"Secret address in iCal format\".\n" +
	"Treat it like a password: anyone with it can read that calendar.\n\n"

// setup asks for the private iCal link on first run and saves it to ~/.config/gcal/.env.
func setup() string {
	if !isTTY(os.Stdin) {
		fmt.Fprintln(os.Stderr, "gcal: no link configured. Set PRIVATE_CAL_LINK or run gcal in a terminal to set it up.")
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, "No calendar link configured.\n\n"+linkHelp)
	u := promptLink(bufio.NewReader(os.Stdin))
	if err := saveSpec(configEnv(), u); err == nil {
		fmt.Fprintf(os.Stderr, "Saved to %s\n\n", configEnv())
	}
	return u
}

// addCalendar appends a named link to the .env that currently defines PRIVATE_CAL_LINK.
func addCalendar(spec, src string) {
	if !isTTY(os.Stdin) {
		fmt.Fprintln(os.Stderr, "gcal add: run it in a terminal.")
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, "Add a calendar.\n\n"+linkHelp)
	in := bufio.NewReader(os.Stdin)
	u := promptLink(in)
	for _, c := range calendars(spec, "") {
		if strings.TrimSuffix(c.url, "/basic.ics") == strings.TrimSuffix(strings.TrimSuffix(u, "/basic.ics"), "/") {
			fmt.Fprintf(os.Stderr, "Already added as %q.\n", c.name)
			return
		}
	}
	def := calendars(u, "")[0].name
	fmt.Fprintf(os.Stderr, "Name [%s]: ", def)
	line, _ := in.ReadString('\n')
	name := strings.Map(func(r rune) rune {
		if r == ',' || r == '=' || r == ' ' || r == '\'' || r == '"' {
			return '-'
		}
		return r
	}, strings.TrimSpace(line))
	if name == "" {
		name = def
	}
	entry := name + "=" + u
	if spec != "" {
		entry = spec + "," + entry
	}
	if src == "" {
		src = configEnv()
	}
	if err := saveSpec(src, entry); err != nil {
		fmt.Fprintln(os.Stderr, "gcal add:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Added %q to %s\n", name, src)
}
