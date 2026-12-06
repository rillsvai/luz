# luz 💡

A small personal Telegram bot that tells my friends and family when the power
will be off.

Every 10 minutes it checks the [Lvivoblenergo](https://poweron.loe.lviv.ua)
outage schedule and posts to our Telegram chats (in Ukrainian) whenever the
schedule for their groups is published or changes:

- **Малиняки** — group 1.1
- **Муроване** — group 2.1

Written in Go; tests use testify. Runs for free on GitHub Actions, triggered by
[cron-job.org](https://cron-job.org) through the GitHub API
(`workflow_dispatch`). `go run . -dry-run` prints what it would send.
