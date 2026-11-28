# gcal

Your Google Calendar meetings in the terminal, from each calendar's private iCal link. Work and personal calendars side by side. No OAuth, no Google Cloud project, no API keys.

![gcal day view: two calendars, done meetings grey, current green, next yellow, red now line](docs/screenshot.svg)

![gcal month view: busy days coloured, selected day previewed below](docs/month.svg)

## Why

Opening a browser tab to answer "what's next and when" is slow. Workspace admins often block personal OAuth apps, which rules out most calendar CLIs. The private iCal link needs neither: it's a read-only feed of your whole calendar.

## Setup

1. Google Calendar → Settings → your calendar → **Secret address in iCal format**. Copy it.
2. Install:
   ```
   brew install YashKumarVerma/tap/gcal
   ```
   or `go install github.com/YashKumarVerma/gcal@latest`.
3. Run `gcal`. The first run asks for the link and saves it to `~/.config/gcal/.env` (readable only by you).
4. More calendars: `gcal add` asks for another link and a name (`personal`, `team`…).

A `.env` next to the binary or in the current directory also works, as does exporting `PRIVATE_CAL_LINK`.

Each link is a secret. Anyone holding it can read that calendar. Reset it on the same settings page if it leaks.

## Keys

In a terminal, gcal stays open. Piped or run from a status bar, it prints today and exits.

| View | Keys |
|---|---|
| Day | `↑` `↓` select a meeting · `enter` join its call · `←` `→` previous/next day · `t` today · `m` month view · `q` quit |
| Month | arrows move by day/week · `[` `]` previous/next month · `enter` open day · `t` today · `esc` back · `q` quit |

The month view colours days by how busy they are (grey free, yellow 4–6 meetings, red 7+) and previews the selected day below the grid. On quit, the day you were viewing stays in the terminal.

## How it works

- **Fetch.** Downloads every calendar's ICS feed in parallel. Google rebuilds a feed on every request (about 4s for a busy calendar, no ETag), so each is cached under `~/Library/Caches/gcal-*.ics` (or the OS equivalent). A calendar that fails to refresh keeps its cached copy.
- **Cache first.** If the cache is younger than `CAL_TTL` (default `5m`), it renders from the cache without touching the network. Otherwise the interactive view opens on the cached copy and refreshes behind a spinner; piped output waits for the refresh. Safe to call from a status bar.
- **Parse.** A small stdlib-only iCalendar parser handles line folding, `TZID` time zones, all-day events, and escaped text.
- **Recurrence.** The feed sends a recurring meeting once, with its `RRULE`, not one entry per day. gcal checks whether today is an instance: `DAILY`/`WEEKLY`/`MONTHLY`/`YEARLY` with `INTERVAL`, `BYDAY` (including `-1FR`-style), `BYMONTHDAY`, `UNTIL`, `COUNT`. `EXDATE` removals and `RECURRENCE-ID` moved instances are honoured.
- **Call links.** Google Meet links come from the event's conference field; otherwise the first Meet, Zoom or Teams URL in the location or description. `enter` opens it in your browser.
- **Filter.** Drops cancelled events and events you declined (your email is read from the link). A meeting that's on two of your calendars shows once.
- **Render.** Done meetings are grey, in-progress green with time left, next one yellow with time until start, a red line marks now. With several calendars, a coloured bar shows which one a meeting is from.

## Config

| Env | Default | |
|---|---|---|
| `PRIVATE_CAL_LINK` | required | Comma-separated private iCal links, each optionally named: `work=https://…,personal=https://…`. `/basic.ics` is appended if missing. `gcal add` edits this for you. |
| `CAL_TTL` | `5m` | Skip the network if the cache is younger. `CAL_TTL=0s gcal` forces a refresh. |

## Limits

Read-only: the iCal link can't cancel, edit or RSVP. Use the Calendar API (e.g. `gcalcli`) for that.
