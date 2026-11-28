<h1 align="center">gcal</h1>

<p align="center">
  <b>Your Google Calendar in the terminal.</b><br>
  Today at a glance, any day a keypress away, <kbd>enter</kbd> to join the call.
</p>

<p align="center">
  <a href="https://github.com/YashKumarVerma/gcal/releases/latest"><img src="https://img.shields.io/github/v/release/YashKumarVerma/gcal?color=1f6feb&label=release" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/platform-macOS-lightgrey" alt="macOS">
  <img src="https://img.shields.io/badge/menu%20bar-gcal%20bar-1f6feb" alt="Menu bar: gcal bar">
</p>

<br>

<p align="center">
  <img src="docs/screenshot.svg" width="760" alt="gcal day view: done meetings grey, current meeting green, red now line, next meeting yellow">
</p>

<p align="center">
  <sub>Grey is done · green <code>●</code> is on now · the red line is the current time · yellow <code>→</code> is next</sub>
</p>

<br>

## Why

Checking what's next shouldn't need a browser tab. Most calendar CLIs need a Google login, and Workspace admins often block those. gcal reads your calendar's **private iCal link** instead, so there's no OAuth, no Cloud project and no admin approval.

<br>

## Get started

```sh
brew install YashKumarVerma/tap/gcal
gcal
```

The first run asks for your calendar's secret iCal address and saves it to `~/.config/gcal/.env`, readable only by you.

<br>

<p align="center">
  <img src="docs/setup.svg" width="760" alt="First run: gcal asks for the secret iCal address and saves it">
</p>

<br>

Find the address in **Google Calendar → Settings → your calendar → Integrate calendar → Secret address in iCal format**.

> [!IMPORTANT]
> Anyone with that link can read the calendar. Treat it like a password, and reset it on the same settings page if it leaks.

<br>

## Join a call

<kbd>↑</kbd> <kbd>↓</kbd> pick a meeting (it starts on the one happening now). <kbd>enter</kbd> opens its Google Meet, Zoom or Teams link.

<br>

<p align="center">
  <img src="docs/join.svg" width="760" alt="Enter on the current meeting opens its Google Meet link">
</p>

<br>

## Browse days

<kbd>←</kbd> <kbd>→</kbd> step through days, and <kbd>t</kbd> jumps back to today.

<br>

<p align="center">
  <img src="docs/tomorrow.svg" width="760" alt="Tomorrow's meetings">
</p>

<br>

## Month view

<kbd>m</kbd> opens the month. Busy days stand out: yellow for 4–6 meetings, red for 7+. Move with the arrows, <kbd>[</kbd> <kbd>]</kbd> change month, and <kbd>enter</kbd> opens the day.

<br>

<p align="center">
  <img src="docs/month.svg" width="760" alt="Month view with busy days coloured and the selected day previewed">
</p>

<br>

## Multiple calendars

`gcal add` adds another calendar under a name. Each one gets its own colour, and a meeting that's on two of your calendars shows once.

<br>

<p align="center">
  <img src="docs/add.svg" width="760" alt="gcal add: paste a second link and name it">
</p>

<br>

## Menu bar

```sh
gcal bar
```

Puts your next meeting in the macOS menu bar (`▸ Incident retro · in 2m`, or `● Standup · 12m left` while one is on) and gives the terminal back. The menu lists today's meetings, and clicking one opens its call link. **Start at login** keeps it there after a restart, and **Quit gcal** removes it. It reads the same cache as the terminal view and re-downloads on the same `CAL_TTL`.

<br>

## Keys

| | Day view | Month view |
|---|---|---|
| Move | <kbd>←</kbd> <kbd>→</kbd> day | arrows day / week · <kbd>[</kbd> <kbd>]</kbd> month |
| Select | <kbd>↑</kbd> <kbd>↓</kbd> meeting | |
| Open | <kbd>enter</kbd> join call | <kbd>enter</kbd> open day |
| Jump | <kbd>t</kbd> today · <kbd>m</kbd> month | <kbd>t</kbd> today · <kbd>esc</kbd> back |
| Quit | <kbd>q</kbd> | <kbd>q</kbd> |

<kbd>h</kbd> <kbd>j</kbd> <kbd>k</kbd> <kbd>l</kbd> work too. On quit, the day you were viewing stays in the terminal.

<br>

## Reference

<details>
<summary><b>Configuration</b></summary>

<br>

Settings come from `~/.config/gcal/.env`, then a `.env` next to the binary, then `./.env` (later wins), or the environment.

| Variable | Default | |
|---|---|---|
| `PRIVATE_CAL_LINK` | asked on first run | Comma-separated links, each optionally named: `work=https://…,personal=https://…`. `gcal add` edits this for you. |
| `CAL_TTL` | `5m` | Don't hit the network if the cache is newer than this. `CAL_TTL=0s gcal` forces a refresh. |

</details>

<details>
<summary><b>Status bars and scripts</b></summary>

<br>

When the output isn't a terminal, gcal prints today's meetings and exits:

```sh
gcal | head -3
```

Google rebuilds the feed on every request (about 4 seconds for a busy calendar), so gcal caches it. Within `CAL_TTL` it never touches the network, which makes it safe to poll from a status bar.

</details>

<details>
<summary><b>How it works</b></summary>

<br>

- **Fetch.** All calendars download in parallel and are cached under `~/Library/Caches/gcal-*.ics`. A calendar that fails to refresh keeps its cached copy. In a terminal, gcal opens on the cache and refreshes in the background.
- **Parse.** A small iCalendar parser handles line folding, time zones, all-day events and escaped text.
- **Recurrence.** Repeating meetings arrive once with their rule. gcal expands `DAILY`, `WEEKLY`, `MONTHLY` and `YEARLY` rules with `INTERVAL`, `BYDAY` (including `-1FR`), `BYMONTHDAY`, `UNTIL` and `COUNT`. It honours removed (`EXDATE`) and moved (`RECURRENCE-ID`) instances.
- **Filter.** Cancelled meetings and ones you declined are hidden.
- **Call links.** gcal uses the Meet link from the event's conference data. Failing that, it takes the first Meet, Zoom or Teams URL in the location or description.
- **Terminal.** Raw mode via `stty` and the alternate screen.
- **Menu bar.** `gcal bar` uses [fyne.io/systray](https://github.com/fyne-io/systray), the only dependency, on macOS only. It re-launches itself detached; a lock file keeps it to one instance.

</details>

<details>
<summary><b>Limits</b></summary>

<br>

- Read-only: the iCal link can't cancel, edit or RSVP. Use [gcalcli](https://github.com/insanum/gcalcli) for that.
- Google's feed can lag live edits by a few minutes.
- macOS builds only for now. `go install github.com/YashKumarVerma/gcal@latest` works elsewhere.

</details>
