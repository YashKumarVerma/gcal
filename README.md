# gcal

Today's Google Calendar meetings in your terminal, from the calendar's private iCal link. No OAuth, no Google Cloud project, no API keys.

![gcal output: done meetings grey, current green, next yellow](docs/screenshot.svg)

## Why

Opening a browser tab to answer "what's next and when" is slow. Workspace admins often block personal OAuth apps, which rules out most calendar CLIs. The private iCal link needs neither: it's a read-only feed of your whole calendar.

## Setup

1. Google Calendar → Settings → your calendar → **Secret address in iCal format**. Copy it.
2. Install:
   ```
   brew install YashKumarVerma/tap/gcal
   ```
   or `go install github.com/YashKumarVerma/gcal@latest`.
3. Save the link and run:
   ```
   mkdir -p ~/.config/gcal && chmod 700 ~/.config/gcal
   echo "PRIVATE_CAL_LINK='<your link>'" > ~/.config/gcal/.env
   gcal
   ```
   A `.env` next to the binary or in the current directory also works, as does exporting `PRIVATE_CAL_LINK`.

The link is a secret. Anyone holding it can read your calendar. Reset it on the same settings page if it leaks.

## How it works

- **Fetch.** Downloads the ICS feed. Google rebuilds it on every request (about 4s for a busy calendar, no ETag), so the response is cached at `~/Library/Caches/cal.ics` (or the OS equivalent).
- **Cache first.** If the cache is younger than `CAL_TTL` (default `5m`), it renders from the cache and exits without touching the network. Otherwise it renders the cached copy right away, refreshes behind a spinner, and redraws in place. Safe to call from a status bar.
- **Parse.** A small stdlib-only iCalendar parser handles line folding, `TZID` time zones, all-day events, and escaped text.
- **Recurrence.** The feed sends a recurring meeting once, with its `RRULE`, not one entry per day. gcal checks whether today is an instance: `DAILY`/`WEEKLY`/`MONTHLY`/`YEARLY` with `INTERVAL`, `BYDAY` (including `-1FR`-style), `BYMONTHDAY`, `UNTIL`, `COUNT`. `EXDATE` removals and `RECURRENCE-ID` moved instances are honoured.
- **Filter.** Drops cancelled events and events you declined (your email is read from the link).
- **Render.** Done meetings are grey, in-progress green with time left, next one yellow with time until start.

## Config

| Env | Default | |
|---|---|---|
| `PRIVATE_CAL_LINK` | required | Private iCal URL. `/basic.ics` is appended if missing. |
| `CAL_TTL` | `5m` | Skip the network if the cache is younger. `CAL_TTL=0s gcal` forces a refresh. |

## Limits

Read-only: the iCal link can't cancel, edit or RSVP. Use the Calendar API (e.g. `gcalcli`) for that.
