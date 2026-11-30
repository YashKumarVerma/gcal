package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type event struct {
	uid, summary, rrule string
	start, end          time.Time
	allDay, cancelled   bool
	declined            bool
	recurID             time.Time
	exdates             []time.Time
	cal                 int
	conf, linkInText    string // X-GOOGLE-CONFERENCE; first call URL found in LOCATION/DESCRIPTION
}

func param(params, key string) string {
	for _, p := range strings.Split(params, ";") {
		if k, v, ok := strings.Cut(p, "="); ok && strings.EqualFold(k, key) {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

func parseTime(params, v string) (time.Time, bool) {
	if len(v) == 8 {
		t, _ := time.ParseInLocation("20060102", v, time.Local)
		return t, true
	}
	if strings.HasSuffix(v, "Z") {
		t, _ := time.Parse("20060102T150405Z", v)
		return t, false
	}
	loc := time.Local
	if l, err := time.LoadLocation(param(params, "TZID")); err == nil && param(params, "TZID") != "" {
		loc = l
	}
	t, _ := time.ParseInLocation("20060102T150405", v, loc)
	return t, false
}

func parse(r io.Reader, me string) []event {
	raw, _ := io.ReadAll(r)
	text := strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(string(raw))
	var evs []event
	var cur *event
	inAlarm := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		switch line {
		case "BEGIN:VEVENT":
			cur = &event{}
			continue
		case "END:VEVENT":
			if cur != nil {
				evs = append(evs, *cur)
			}
			cur = nil
			continue
		case "BEGIN:VALARM":
			inAlarm = true
		case "END:VALARM":
			inAlarm = false
		}
		if cur == nil || inAlarm {
			continue
		}
		head, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name, params, _ := strings.Cut(head, ";")
		switch name {
		case "UID":
			cur.uid = val
		case "SUMMARY":
			cur.summary = strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\\`, `\`).Replace(val)
		case "DTSTART":
			cur.start, cur.allDay = parseTime(params, val)
		case "DTEND":
			cur.end, _ = parseTime(params, val)
		case "RRULE":
			cur.rrule = val
		case "RECURRENCE-ID":
			cur.recurID, _ = parseTime(params, val)
		case "EXDATE":
			for _, v := range strings.Split(val, ",") {
				t, _ := parseTime(params, v)
				cur.exdates = append(cur.exdates, t)
			}
		case "STATUS":
			cur.cancelled = val == "CANCELLED"
		case "X-GOOGLE-CONFERENCE":
			cur.conf = val
		case "LOCATION", "DESCRIPTION":
			if cur.linkInText == "" {
				cur.linkInText = callURL.FindString(val)
			}
		case "ATTENDEE":
			if me != "" && strings.EqualFold(strings.TrimPrefix(val, "mailto:"), me) && param(params, "PARTSTAT") == "DECLINED" {
				cur.declined = true
			}
		}
	}
	for i := range evs {
		if evs[i].end.IsZero() {
			evs[i].end = evs[i].start
			if evs[i].allDay {
				evs[i].end = evs[i].start.AddDate(0, 0, 1)
			}
		}
	}
	return evs
}

func days(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return int(time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC).Sub(time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// callURL matches Meet/Zoom/Teams links; stops at whitespace and at iCal escapes (\\n, \\,).
var callURL = regexp.MustCompile(`https://(?:[\w-]+\.)?(?:meet\.google\.com|zoom\.us|teams\.microsoft\.com|teams\.live\.com)/[^\s<>"'\\)]+`)

var wdays = map[string]time.Weekday{"SU": 0, "MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6}

// matches reports whether c is an instance of the rule anchored at s, ignoring COUNT.
func matches(rule map[string]string, s, c time.Time) bool {
	if c.Before(s) {
		return false
	}
	if u := rule["UNTIL"]; u != "" {
		ut, dateOnly := parseTime("", u)
		if dateOnly {
			ut = ut.AddDate(0, 0, 1).Add(-time.Second)
		}
		if c.After(ut) {
			return false
		}
	}
	interval, _ := strconv.Atoi(rule["INTERVAL"])
	if interval < 1 {
		interval = 1
	}
	byday := strings.Split(rule["BYDAY"], ",")
	if rule["BYDAY"] == "" {
		byday = nil
	}
	inByday := func() bool {
		for _, d := range byday {
			if len(d) >= 2 && wdays[d[len(d)-2:]] == c.Weekday() {
				return true
			}
		}
		return false
	}
	_, sm, sd := s.Date()
	cy, cm, cd := c.Date()
	switch rule["FREQ"] {
	case "DAILY":
		return (byday == nil || inByday()) && days(s, c)%interval == 0
	case "WEEKLY":
		if byday == nil {
			byday = []string{strings.ToUpper(s.Weekday().String()[:2])}
		}
		weekStart := s.AddDate(0, 0, -((int(s.Weekday()) + 6) % 7))
		return inByday() && (days(weekStart, c)/7)%interval == 0
	case "MONTHLY":
		if ((cy-s.Year())*12+int(cm-sm))%interval != 0 {
			return false
		}
		if md := rule["BYMONTHDAY"]; md != "" {
			n, _ := strconv.Atoi(md)
			return cd == n
		}
		for _, d := range byday {
			n, _ := strconv.Atoi(d[:len(d)-2])
			if wdays[d[len(d)-2:]] != c.Weekday() {
				continue
			}
			last := time.Date(cy, cm+1, 0, 0, 0, 0, 0, time.UTC).Day()
			if n == 0 || (n > 0 && (cd-1)/7+1 == n) || (n < 0 && (last-cd)/7+1 == -n) {
				return true
			}
		}
		return byday == nil && cd == sd
	case "YEARLY":
		return (cy-s.Year())%interval == 0 && cm == sm && cd == sd
	}
	return false
}

// occurrences returns instance starts of e that overlap [d0, d1).
func occurrences(e event, d0, d1 time.Time, overridden map[string]bool) []time.Time {
	dur := e.end.Sub(e.start)
	overlaps := func(t time.Time) bool { return t.Before(d1) && (t.Add(dur).After(d0) || !t.Before(d0)) }
	if e.rrule == "" {
		if overlaps(e.start) {
			return []time.Time{e.start}
		}
		return nil
	}
	rule := map[string]string{}
	for _, kv := range strings.Split(e.rrule, ";") {
		k, v, _ := strings.Cut(kv, "=")
		rule[k] = v
	}
	loc := e.start.Location()
	h, m, sec := e.start.Clock()
	var out []time.Time
	for off := -1; off <= 1; off++ {
		y, mo, d := d0.AddDate(0, 0, off).In(loc).Date()
		c := time.Date(y, mo, d, h, m, sec, 0, loc)
		if !overlaps(c) || !matches(rule, e.start, c) || overridden[e.uid+"|"+strconv.FormatInt(c.Unix(), 10)] {
			continue
		}
		excluded := false
		for _, x := range e.exdates {
			excluded = excluded || x.Equal(c)
		}
		if excluded {
			continue
		}
		if cnt, err := strconv.Atoi(rule["COUNT"]); err == nil {
			n := 0
			// ponytail: O(days since DTSTART) walk, fine for a daily view
			for t := e.start; !t.After(c); t = t.AddDate(0, 0, 1) {
				if matches(rule, e.start, t) {
					n++
				}
			}
			if n > cnt {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

type item struct {
	start, end time.Time
	title      string
	allDay     bool
	cal        int
	link       string
}

func dayItems(evs []event, day time.Time) []item {
	y, m, d := day.Date()
	d0 := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	d1 := d0.AddDate(0, 0, 1)
	overridden := map[string]bool{}
	for _, e := range evs {
		if !e.recurID.IsZero() {
			overridden[e.uid+"|"+strconv.FormatInt(e.recurID.Unix(), 10)] = true
		}
	}
	var items []item
	seen := map[string]bool{} // the same meeting on two calendars shows once
	for _, e := range evs {
		if e.cancelled || e.declined {
			continue
		}
		for _, s := range occurrences(e, d0, d1, overridden) {
			if k := e.uid + "|" + strconv.FormatInt(s.Unix(), 10); e.uid != "" {
				if seen[k] {
					continue
				}
				seen[k] = true
			}
			link := e.conf
			if link == "" {
				link = e.linkInText
			}
			items = append(items, item{s.In(time.Local), s.Add(e.end.Sub(e.start)).In(time.Local), e.summary, e.allDay, e.cal, link})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].start.Equal(items[j].start) {
			return items[i].start.Before(items[j].start)
		}
		return items[i].end.Before(items[j].end)
	})
	return items
}

// loadEnv records which file set each key. It sets KEY=VALUE lines from ~/.config/gcal/.env, .env next to the binary, then ./.env (later wins, all override the shell).
func loadEnv() (src map[string]string) {
	src = map[string]string{}
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".config", "gcal", ".env"))
	}
	if exe, err := os.Executable(); err == nil {
		if exe, err = filepath.EvalSymlinks(exe); err == nil {
			paths = append(paths, filepath.Join(filepath.Dir(exe), ".env"))
		}
	}
	paths = append(paths, ".env")
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
			if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(k, "#") {
				os.Setenv(strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`))
				src[strings.TrimSpace(k)] = p
			}
		}
	}
	return src
}

func main() {
	src := loadEnv()
	spec := os.Getenv("PRIVATE_CAL_LINK")
	var args []string
	fg := false
	for _, a := range os.Args[1:] {
		if a == "--fg" {
			fg = true
		} else {
			args = append(args, a)
		}
	}
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		fmt.Print(usage)
		return
	}
	cmd := ""
	if len(args) > 0 && (args[0] == "add" || args[0] == "bar") {
		cmd, args = args[0], args[1:]
	}
	if cmd == "add" {
		addCalendar(spec, src["PRIVATE_CAL_LINK"])
		return
	}
	if len(args) > 0 {
		spec = strings.Join(args, ",")
	}
	if spec == "" {
		spec = setup()
	}
	cacheDir := os.TempDir()
	if d, err := os.UserCacheDir(); err == nil {
		cacheDir = d
	}
	os.MkdirAll(cacheDir, 0o700)
	cals = calendars(spec, cacheDir)
	ttl, err := time.ParseDuration(os.Getenv("CAL_TTL"))
	if err != nil {
		ttl = 5 * time.Minute
	}

	perCal := make([][]event, len(cals))
	tag := func(evs []event, i int) []event {
		for j := range evs {
			evs[j].cal = i
		}
		return evs
	}
	merge := func() (all []event) {
		for _, e := range perCal {
			all = append(all, e...)
		}
		return all
	}
	fresh, cached := true, false
	for i, c := range cals {
		b, err := os.ReadFile(c.cache)
		if err != nil {
			fresh = false
			continue
		}
		cached = true
		perCal[i] = tag(parse(bytes.NewReader(b), c.me), i)
		if fi, err := os.Stat(c.cache); err != nil || time.Since(fi.ModTime()) >= ttl {
			fresh = false
		}
	}
	// refresh fetches every calendar in parallel; a failed one keeps its cached events.
	refresh := func() ([]event, error) {
		errs := make([]error, len(cals))
		var wg sync.WaitGroup
		for i, c := range cals {
			wg.Add(1)
			go func() {
				defer wg.Done()
				b, err := fetch(c.url)
				if err != nil {
					errs[i] = fmt.Errorf("%s: %w", c.name, err)
					return
				}
				if os.WriteFile(c.cache+".tmp", b, 0o600) == nil {
					os.Rename(c.cache+".tmp", c.cache)
				}
				perCal[i] = tag(parse(bytes.NewReader(b), c.me), i)
			}()
		}
		wg.Wait()
		return merge(), errors.Join(errs...)
	}

	var evs []event
	if cached {
		evs = merge()
	}
	if cmd == "bar" {
		runBar(evs, fresh, refresh, ttl, fg)
		return
	}
	if restore, ok := rawMode(); ok {
		interactive(evs, fresh, refresh, restore)
		return
	}
	if !cached || !fresh {
		e, err := refresh()
		if err != nil {
			fmt.Fprintf(os.Stderr, "refresh failed (%v)\n", err)
		}
		evs = e
		if len(evs) == 0 && err != nil {
			os.Exit(1)
		}
	}
	now := time.Now()
	fmt.Print(render(dayItems(evs, now), now, now, -1))
}

func fetch(u string) ([]byte, error) {
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

const (
	grey    = "\033[90m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
	bold    = "\033[1m"
	reset   = "\033[0m"
	badge   = "\033[1;97;44m" // bold white on blue
)

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// render lists day's meetings; now/next markers only apply when day is today.
// sel >= 0 adds a selection gutter (interactive mode) and marks items[sel].
func render(items []item, day, now time.Time, sel int) string {
	var sb strings.Builder
	isToday := midnight(day).Equal(midnight(now))
	fmt.Fprintf(&sb, "%s%s%s  ", bold, day.Format("Mon 02 Jan"), reset)
	switch n := days(now, day); {
	case n == 0:
		fmt.Fprintf(&sb, "%s today %s", badge, reset)
	case n == 1:
		fmt.Fprintf(&sb, "%stomorrow%s", grey, reset)
	case n == -1:
		fmt.Fprintf(&sb, "%syesterday%s", grey, reset)
	case n > 0:
		fmt.Fprintf(&sb, "%sin %d days%s", grey, n, reset)
	default:
		fmt.Fprintf(&sb, "%s%d days ago%s", grey, -n, reset)
	}
	if len(cals) > 1 {
		sb.WriteString("  ")
		for _, c := range cals {
			fmt.Fprintf(&sb, " %s▌%s%s%s", c.color, reset+grey, c.name, reset)
		}
	}
	sb.WriteString("\n")
	if len(items) == 0 {
		fmt.Fprintf(&sb, "%sno meetings%s\n", grey, reset)
		return sb.String()
	}
	nextShown, nowShown := false, !isToday
	gutter := func(i int) string {
		switch {
		case sel < 0:
			return ""
		case i == sel:
			return cyan + bold + "▸ " + reset
		}
		return "  "
	}
	for i, it := range items {
		when := it.start.Format("15:04") + "–" + it.end.Format("15:04")
		bar := ""
		if len(cals) > 1 {
			bar = cals[it.cal].color + "▌" + reset + " "
		}
		if !nowShown && !it.allDay && it.start.After(now) {
			nowShown = true
			fmt.Fprintf(&sb, "%s%s  ──── now %s ────%s\n", gutter(-1), red, now.Format("15:04"), reset)
		}
		sb.WriteString(gutter(i))
		switch {
		case it.allDay:
			fmt.Fprintf(&sb, "  %sall day%s      %s%s\n", magenta, reset, bar, it.title)
		case !it.end.After(now):
			fmt.Fprintf(&sb, "%s  %s  %s%s%s%s\n", grey, when, bar, grey, it.title, reset)
		case isToday && !it.start.After(now):
			fmt.Fprintf(&sb, "%s%s● %s%s  %s%s%s%s  %s%s left%s\n", green, bold, when, reset, bar, bold, it.title, reset, green, mins(it.end.Sub(now)), reset)
		case isToday && !nextShown:
			nextShown = true
			fmt.Fprintf(&sb, "%s%s→ %s%s  %s%s%s%s  %sin %s%s\n", yellow, bold, when, reset, bar, bold, it.title, reset, yellow, mins(it.start.Sub(now)), reset)
		default:
			fmt.Fprintf(&sb, "  %s%s%s  %s%s\n", cyan, when, reset, bar, it.title)
		}
	}
	if !nowShown {
		fmt.Fprintf(&sb, "%s%s  ──── now %s ────%s\n", gutter(-1), red, now.Format("15:04"), reset)
	}
	if isToday && !nextShown {
		fmt.Fprintf(&sb, "%sno more meetings today%s\n", grey, reset)
	}
	return sb.String()
}

// autoSel picks the current or next meeting today, else the first timed one.
func autoSel(items []item, day, now time.Time) int {
	today := midnight(day).Equal(midnight(now))
	first := -1
	for i, it := range items {
		if it.allDay {
			continue
		}
		if first < 0 {
			first = i
		}
		if today && it.end.After(now) {
			return i
		}
	}
	if today && first >= 0 {
		return len(items) - 1
	}
	return max(first, 0)
}

func mins(d time.Duration) string {
	return strings.TrimSuffix(d.Round(time.Minute).String(), "0s")
}

const usage = `gcal: Google Calendar in the terminal and menu bar.

Usage:
  gcal               today's meetings (interactive in a terminal, plain text when piped)
  gcal bar           next meeting in the macOS menu bar (runs in the background)
  gcal add           add another calendar under a name
  gcal <link>...     use these iCal links instead of the saved ones
  gcal help          this help

Keys (day view):
  ↑/↓ select meeting   enter join call   ←/→ day   t today   m month   q quit
Keys (month view):
  arrows day/week   [ ] month   enter open day   t today   esc back   q quit

Config (~/.config/gcal/.env or environment):
  PRIVATE_CAL_LINK   comma-separated links, optionally named: work=https://…,personal=https://…
  CAL_TTL            cache lifetime before re-downloading (default 5m; CAL_TTL=0s forces refresh)
`
