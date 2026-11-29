# luz 💡

A small personal Telegram bot that tells my friends and family when the power
will be off.

It checks the [Lvivoblenergo](https://poweron.loe.lviv.ua) outage schedule
every 10 minutes and posts to our group chat (in Ukrainian) whenever the
schedule for our groups is published or changes:

- **Малиняки** — group 1.1
- **Муроване** — group 2.1

Written in Go, standard library only. Runs for free on GitHub Actions,
triggered every 10 minutes by [cron-job.org](https://cron-job.org) through the
GitHub API (`workflow_dispatch`). GitHub's built-in `schedule` trigger turned
out to be too unreliable for this: most scheduled runs were delayed or dropped.

## Vibe coded

This project was built mostly through vibe coding: I described what I wanted
and an AI assistant (Claude Code) wrote most of the code, tests and setup,
while I steered, reviewed and tested it. It's a personal project for my own
use, not a general-purpose tool.
