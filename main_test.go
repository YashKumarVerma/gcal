package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

const ics = `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:standup
DTSTART;TZID=Asia/Kolkata:20260105T100000
DTEND;TZID=Asia/Kolkata:20260105T101500
RRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR
SUMMARY:Standup
END:VEVENT
BEGIN:VEVENT
UID:standup
RECURRENCE-ID;TZID=Asia/Kolkata:20261127T100000
DTSTART;TZID=Asia/Kolkata:20261127T110000
DTEND;TZID=Asia/Kolkata:20261127T111500
SUMMARY:Standup (moved)
END:VEVENT
BEGIN:VEVENT
UID:one
DTSTART:20261127T083000Z
DTEND:20261127T090000Z
SUMMARY:Design\, review
BEGIN:VALARM
SUMMARY:alarm
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:declined
DTSTART:20261127T100000Z
DTEND:20261127T103000Z
SUMMARY:Skip me
ATTENDEE;CN=me;PARTSTAT=DECLINED:mailto:me@x.in
END:VEVENT
BEGIN:VEVENT
UID:monthly
DTSTART;TZID=Asia/Kolkata:20260130T160000
DTEND;TZID=Asia/Kolkata:20260130T170000
RRULE:FREQ=MONTHLY;BYDAY=-1FR
SUMMARY:Last Friday
END:VEVENT
BEGIN:VEVENT
UID:ended
DTSTART;TZID=Asia/Kolkata:20260105T120000
DTEND;TZID=Asia/Kolkata:20260105T123000
RRULE:FREQ=DAILY;COUNT=3
SUMMARY:Ended
END:VEVENT
END:VCALENDAR`

func TestToday(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	time.Local = ist
	got := dayItems(parse(strings.NewReader(ics), "me@x.in"), time.Date(2026, 11, 27, 12, 0, 0, 0, ist))
	var titles []string
	for _, it := range got {
		titles = append(titles, it.start.Format("15:04")+" "+it.title)
	}
	want := "11:00 Standup (moved)|14:00 Design, review|16:00 Last Friday"
	if s := strings.Join(titles, "|"); s != want {
		t.Fatalf("got %q want %q", s, want)
	}
}

func TestKeys(t *testing.T) {
	d := func(m time.Month, day int) time.Time { return time.Date(2026, m, day, 0, 0, 0, 0, time.Local) }
	v := &view{day: d(11, 30)}
	for _, k := range []string{"\x1b[C", "\x1b[D", "\x1b[C"} {
		v.key(k)
	}
	if !v.day.Equal(d(12, 1)) {
		t.Fatalf("arrows: got %v", v.day)
	}
	for _, k := range []string{"m", "\x1b[B", "]", "\r"} { // month view: down a week, next month, open
		v.key(k)
	}
	if v.month || !v.day.Equal(d(1, 8).AddDate(1, 0, 0)) {
		t.Fatalf("month jump: got %v month=%v", v.day, v.month)
	}
	v.key("m")
	v.key("\x1b[C")
	v.key("\x1b") // esc cancels
	if v.month || !v.day.Equal(d(1, 8).AddDate(1, 0, 0)) {
		t.Fatalf("esc: got %v", v.day)
	}
	v.key("q")
	if !v.quit {
		t.Fatal("q should quit")
	}
}

func TestCalendars(t *testing.T) {
	cs := calendars("work=https://calendar.google.com/calendar/ical/a%40x.in/private-1, https://calendar.google.com/calendar/ical/b%40y.com/private-2/basic.ics,https://calendar.google.com/calendar/ical/zz%40group.calendar.google.com/private-3", "/c")
	if len(cs) != 3 || cs[0].name != "work" || cs[1].name != "b" || cs[2].name != "cal3" {
		t.Fatalf("names: %+v", cs)
	}
	if cs[0].me != "a@x.in" || !strings.HasSuffix(cs[0].url, "/private-1/basic.ics") || cs[0].cache == cs[1].cache {
		t.Fatalf("parsed: %+v", cs[0])
	}
}

func TestDedupeAcrossCalendars(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	time.Local = ist
	a := parse(strings.NewReader(ics), "")
	b := parse(strings.NewReader(ics), "")
	for i := range b {
		b[i].cal = 1
	}
	day := time.Date(2026, 11, 27, 12, 0, 0, 0, ist)
	if n, m := len(dayItems(a, day)), len(dayItems(append(a, b...), day)); n != m {
		t.Fatalf("one calendar %d items, same calendar twice %d", n, m)
	}
}

func TestSaveSpec(t *testing.T) {
	p := t.TempDir() + "/sub/.env"
	os.MkdirAll(t.TempDir(), 0o700)
	if err := saveSpec(p, "a=1"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("# keep\nexport PRIVATE_CAL_LINK='a=1'\nCAL_TTL=1m\n"), 0o600)
	saveSpec(p, "a=1,b=2")
	got, _ := os.ReadFile(p)
	if string(got) != "# keep\nPRIVATE_CAL_LINK='a=1,b=2'\nCAL_TTL=1m\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSaveSpecTightensMode(t *testing.T) {
	p := t.TempDir() + "/.env"
	os.WriteFile(p, []byte("X=1\n"), 0o644)
	saveSpec(p, "a=1")
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestCallLinks(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	time.Local = ist
	evs := parse(strings.NewReader(`BEGIN:VCALENDAR
BEGIN:VEVENT
UID:meet
DTSTART:20261127T050000Z
DTEND:20261127T053000Z
SUMMARY:Meet
DESCRIPTION:Join with Google Meet: https://meet.google.com/old-link-xyz\nmore
X-GOOGLE-CONFERENCE:https://meet.google.com/abc-defg-hij
END:VEVENT
BEGIN:VEVENT
UID:zoom
DTSTART:20261127T060000Z
DTEND:20261127T063000Z
SUMMARY:Zoom
DESCRIPTION:Hi\,\nJoin: https://us02web.zoom.us/j/123456?pwd=abc\nThanks
END:VEVENT
BEGIN:VEVENT
UID:none
DTSTART:20261127T070000Z
DTEND:20261127T073000Z
SUMMARY:Desk
LOCATION:Room 4
END:VEVENT
END:VCALENDAR`), "")
	var got []string
	for _, it := range dayItems(evs, time.Date(2026, 11, 27, 0, 0, 0, 0, ist)) {
		got = append(got, it.link)
	}
	want := "https://meet.google.com/abc-defg-hij|https://us02web.zoom.us/j/123456?pwd=abc|"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("got %q want %q", s, want)
	}
}

func TestSelectAndOpen(t *testing.T) {
	v := &view{day: time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local), sel: 1}
	v.key("\x1b[B")
	v.key("\x1b[A")
	v.key("\x1b[A")
	if v.sel != 0 {
		t.Fatalf("sel %d", v.sel)
	}
	v.key("\r")
	if !v.open || v.month {
		t.Fatal("enter in day view should request open")
	}
	v.key("\x1b[C")
	if v.sel != -1 {
		t.Fatal("changing day should reset selection")
	}
}

func TestBarTitle(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 3, h, m, 0, 0, time.Local) }
	items := []item{
		{title: "Release freeze", allDay: true},
		{start: at(9, 0), end: at(9, 15), title: "Daily standup"},
		{start: at(14, 0), end: at(14, 30), title: "Incident retro", link: "https://meet.google.com/x"},
		{start: at(15, 0), end: at(15, 30), title: "A very long meeting title that needs cutting"},
	}
	for _, c := range []struct {
		now  time.Time
		want string
	}{
		{at(13, 58), "▸ Incident retro · in 2m"},
		{at(14, 10), "● Incident retro · 20m left"},
		{at(14, 40), "▸ A very long meeting tit… · in 20m"},
		{at(16, 0), "▸ no more meetings"},
	} {
		if got := barTitle(items, c.now); got != c.want {
			t.Errorf("at %s: got %q want %q", c.now.Format("15:04"), got, c.want)
		}
	}
	rows := barRows(items, at(13, 58))
	if !rows[1].done || rows[2].label != "→ 14:00–14:30  Incident retro  (in 2m)" || rows[2].link == "" {
		t.Fatalf("rows: %+v", rows)
	}
}
