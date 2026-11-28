package main

import (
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
	got := today(parse(strings.NewReader(ics), "me@x.in"), time.Date(2026, 11, 27, 12, 0, 0, 0, ist))
	var titles []string
	for _, it := range got {
		titles = append(titles, it.start.Format("15:04")+" "+it.title)
	}
	want := "11:00 Standup (moved)|14:00 Design, review|16:00 Last Friday"
	if s := strings.Join(titles, "|"); s != want {
		t.Fatalf("got %q want %q", s, want)
	}
}
