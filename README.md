# gcal

Your Google Calendar in the terminal: today's meetings at a glance, any day or month a keypress away, and Enter to join the call. Built on each calendar's private iCal link, so no OAuth, no Google Cloud project, no admin approval.

![gcal day view: two calendars, done meetings grey, current green, next yellow, red now line](docs/screenshot.svg)

## Features

- [**Today at a glance**](#day-view): done meetings greyed out, the current one with time left, the next one with time until it starts, and a red line at now.
- [**Join calls with Enter**](#join-a-call): Google Meet, Zoom and Teams links.
- [**Move between days**](#move-between-days) with `←` `→`.
- [**Month view**](#month-view) with busy days coloured, to jump to any date.
- [**Multiple calendars**](#multiple-calendars): work and personal side by side, colour-coded, with shared meetings shown once.
- [**Guided setup**](#setup): the first run asks for the link and saves it.
- [**Fast**](#status-bars-and-scripts): opens instantly from cache and refreshes in the background. Safe to call from a status bar.
- Handles recurring meetings, moved and cancelled instances, time zones, and hides meetings you declined.

## Install

```
brew install YashKumarVerma/tap/gcal
```

or `go install github.com/YashKumarVerma/gcal@latest`.

## Setup

Run `gcal`. The first run asks for your calendar's private iCal link and saves it to `~/.config/gcal/.env`, readable only by you.

![First run: gcal asks for the secret iCal address and saves it](docs/setup.svg)

Find the link in Google Calendar → Settings → your calendar → Integrate calendar → **Secret address in iCal format**.

Each link is a secret: anyone holding it can read that calendar. Reset it on the same settings page if it leaks.

## Multiple calendars

`gcal add` asks for another link and a name.

![gcal add: paste a second link and name it personal](docs/add.svg)

Each calendar gets a coloured bar in the day view, with a legend next to the date. A meeting that's on two of your calendars (say, invited on both) shows once.

## Day view

`gcal` opens on today:

| Looks like | Means |
|---|---|
| grey | already over |
| green `●` | happening now, with time left |
| red `── now ──` | the current time |
| yellow `→` | next meeting, with time until it starts |
| cyan time | later today |
| purple `all day` | all-day event |
| blue badge | you're looking at today |

### Join a call

`↑` `↓` select a meeting (it starts on the current or next one). `enter` opens its call link in the browser. The footer says `enter join` when the selected meeting has a link and `no link` when it doesn't.

![Enter on the current meeting opens its Google Meet link](docs/join.svg)

gcal uses the Google Meet link from the event's conference data. Failing that, it takes the first Meet, Zoom or Teams link in the location or description.

### Move between days

`→` and `←` step through days. The header says how far you are from today, and `t` jumps back.

![Next day: tomorrow's meetings](docs/tomorrow.svg)

## Month view

`m` opens the month. Days are coloured by how busy they are, and the selected day's meetings are previewed below the grid. Use the arrows to move by day and week, `[` `]` to change month, and `enter` to open the day.

![Month view: busy days in yellow and red, selected day previewed below](docs/month.svg)

| Colour | Meetings |
|---|---|
| grey | none, or in the past |
| normal | 1–3 |
| yellow | 4–6 |
| red | 7+ |
| green, underlined | today |

## Keys

| View | Keys |
|---|---|
| Day | `↑` `↓` select · `enter` join call · `←` `→` previous/next day · `t` today · `m` month · `q` quit |
| Month | arrows move by day/week · `[` `]` previous/next month · `enter` open day · `t` today · `esc` back · `q` quit |

`h` `j` `k` `l` work in place of the arrows. On quit, the day you were looking at stays printed in the terminal.

## Status bars and scripts

When its output isn't a terminal (piped, a status bar, cron), gcal prints today's meetings and exits:

```
gcal | head -3
```

Google rebuilds the feed on every request, which takes about 4 seconds for a busy calendar, so gcal caches each calendar. If the cache is younger than `CAL_TTL` (default 5 minutes), it never touches the network. In a terminal it opens instantly on the cached copy and refreshes behind a spinner.

## Config

Settings are read from `~/.config/gcal/.env`, a `.env` next to the binary, a `.env` in the current directory (later files win), or the environment.

| Env | Default | |
|---|---|---|
| `PRIVATE_CAL_LINK` | asked on first run | Comma-separated private iCal links, each optionally named: `work=https://…,personal=https://…`. `/basic.ics` is appended if missing. `gcal add` edits this for you. |
| `CAL_TTL` | `5m` | Skip the network if the cache is younger. `CAL_TTL=0s gcal` forces a refresh. |

## How it works

- **Fetch.** Every calendar's ICS feed downloads in parallel. Each is cached under `~/Library/Caches/gcal-*.ics` (or the OS equivalent). A calendar that fails to refresh keeps its cached copy, and the error names it.
- **Parse.** A small stdlib-only iCalendar parser handles line folding, `TZID` time zones, all-day events and escaped text.
- **Recurrence.** The feed sends a recurring meeting once, with its `RRULE`, not one entry per day. gcal works out whether a given day is an instance: `DAILY`/`WEEKLY`/`MONTHLY`/`YEARLY` with `INTERVAL`, `BYDAY` (including `-1FR`-style), `BYMONTHDAY`, `UNTIL`, `COUNT`. `EXDATE` removals and `RECURRENCE-ID` moved instances are honoured.
- **Filter.** Cancelled meetings and meetings you declined are dropped. Your email is read from the link.
- **Terminal.** The interactive view uses `stty` raw mode and the terminal's alternate screen. No dependencies beyond the Go standard library.

## Limits

- Read-only: the iCal link can't cancel, edit or RSVP. Use the Calendar API (e.g. `gcalcli`) for that.
- Google's feed can lag live edits by a few minutes.
