package main

import "time"

// barTitle is the menu-bar text: the meeting on now, else the next one today.
func barTitle(items []item, now time.Time) string {
	for _, it := range items {
		if !it.allDay && !it.start.After(now) && it.end.After(now) {
			return "● " + short(it.title) + " · " + mins(it.end.Sub(now)) + " left"
		}
	}
	for _, it := range items {
		if !it.allDay && it.start.After(now) {
			return "▸ " + short(it.title) + " · in " + mins(it.start.Sub(now))
		}
	}
	return "▸ no more meetings"
}

func short(s string) string {
	r := []rune(s)
	if len(r) > 24 {
		return string(r[:23]) + "…"
	}
	return s
}

type barRow struct {
	label, link string
	done        bool
}

// barRows is the dropdown: one row per meeting, marked like the terminal view.
func barRows(items []item, now time.Time) []barRow {
	var rows []barRow
	next := false
	for _, it := range items {
		r := barRow{link: it.link}
		switch {
		case it.allDay:
			r.label = "all day        " + it.title
		case !it.end.After(now):
			r.label, r.done = "✓ "+it.start.Format("15:04")+"–"+it.end.Format("15:04")+"  "+it.title, true
		case !it.start.After(now):
			r.label = "● " + it.start.Format("15:04") + "–" + it.end.Format("15:04") + "  " + it.title + "  (" + mins(it.end.Sub(now)) + " left)"
		case !next:
			next = true
			r.label = "→ " + it.start.Format("15:04") + "–" + it.end.Format("15:04") + "  " + it.title + "  (in " + mins(it.start.Sub(now)) + ")"
		default:
			r.label = "   " + it.start.Format("15:04") + "–" + it.end.Format("15:04") + "  " + it.title
		}
		rows = append(rows, r)
	}
	return rows
}
