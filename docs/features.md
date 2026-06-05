# Features

A detailed look at what Azure PR Viewer does. For a quick overview, see the
[README](../README.md).

- **Azure CLI authentication** — uses your existing `az login` session; tokens
  are cached and refreshed automatically, so long-running sessions never expire
  mid-use.
- **Three focused lists** — created-by-me, reviews *required* of you, and reviews
  where you're *optional* — split by your reviewer role and deduplicated so your
  own PRs never appear under reviews.
- **Comment insight** — a `resolved/started` comment-thread ratio per PR (each
  discussion thread counts once, regardless of how many replies it holds),
  colored **green** when every thread is resolved and **red** while threads
  remain (`—` when there are none, `?` when the lookup failed). Fetched
  concurrently and tolerant of partial failures, so one PR's failed thread load
  never breaks the dashboard.
- **Merge-readiness at a glance** — for your own PRs the Status column reports
  what's actually blocking completion rather than a bare "active": **unresolved**
  (open comment threads), **needs approval** (required reviewers haven't all
  approved), **checks failing** (a blocking build/status policy was rejected),
  or **ready to merge** (approved, comments resolved, checks pass). It never
  claims "ready to merge" off a signal it couldn't fetch.
- **Approvals tally** — your own PRs also show an `approved/required` count of
  required reviewers, green once everyone's approved and amber while approvals
  are still outstanding (`—` when the PR has no required reviewers).
- **Review-oriented ordering** — *Created by me* is newest-first; the review
  lists are grouped by repository so you can clear one repo at a time, with
  already **approved** PRs dimmed since they no longer need you.
- **Actionable shortcuts** — open a PR in the browser or copy its URL without
  leaving the terminal.
- **Live refresh with a countdown** — auto-refreshes on an interval (default
  60s) with an animated bar counting down to the next sync and a spinner while
  it's running; `r` forces an immediate refresh.
- **At-a-glance summary** — a header line tells you how many reviews await you
  and how many of your PRs have unresolved threads (or "all caught up").
- **Desktop notifications** — cross-platform alerts (macOS / Linux / Windows)
  when a new PR is assigned to you for review or a new unresolved comment lands
  on one of your PRs. Delta-based, so you're only told about *changes* — never
  the whole list on startup. Disable with `--notify=false`.
- **Live tab title** — the terminal tab title updates with your counts
  (e.g. `PRs: 2 review · 1 attn`, or `Azure PR Viewer ✓` when clear).
- **Adaptive layout** — bordered panels that highlight the focused list, relative
  timestamps ("updated 6s ago"), and columns that gracefully drop on narrow
  terminals so nothing ever overflows.
- **Resilient UI** — a failed refresh keeps the last good data on screen and
  surfaces the error inline.
