# Changelog

Notable changes to cutie. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.0] - 2026-12-17

### Added

- ClickUp and Linear tabs: the open tasks assigned to you, grouped by list or team, with status, priority, due date and labels. Turn them on with `CUTIE_TRACKERS=github,clickup,linear` and `CLICKUP_API_TOKEN` / `LINEAR_API_KEY`; GitHub issues stay on by default and can be turned off.
- `enter` on a task starts an agent on it, in the repo `CUTIE_REPO_MAP` gives its list, folder, space, project or team, or one you pick from your clones. The agent gets the new `task-start` prompt and a file with the task, so it needs no tracker access.
- Subtasks (and Linear sub-issues) nest under their parent task in the tracker's own order. A parent's row counts its subtasks and its detail lists them.

## [0.3.0] - 2026-12-15

### Added

- The top bar shows the machine's CPU and memory use, read every 3 seconds.
- Click an agent in the Agents panel to jump to its herdr pane, including agents you started yourself.

### Changed

- Building or `go install`ing cutie needs Go 1.26+ (was 1.24+), after the dependency update to bubbles v1.0.0.
- A look of its own: a jade green and pastel palette with shades for dark and light terminals, replacing the terminal's 16 basic colours.
- PR statuses are pills on a soft background, and red is kept for what needs you now (needs work, re-review, failed checks, open threads, a blocked agent). Autopilot is lavender; PRs untouched for days turn amber, not red.
- The selected row keeps its colours, on a tinted background with an accent bar.
- The footer shows only the keys that act on the selected row, on keycaps, with `?` for all of them.
- The top bar is two rows beside a bigger, two-row "cutie": you and your budgets on the first, what needs attention and CPU and memory on the second. Its meters are thinner and it has no dividers.
- The detail panel lists a PR's or issue's facts in a label column (status, pushed, checks, reviewers, mode, agent, …).
- Titles show their type and scope (`Feat | Auth | `, `feat(auth): `) in grey, so the rest stands out. The active tab is underlined, and group headers end in a faint rule.

### Fixed

- With `NO_COLOR`, the selected row was not marked at all; the accent bar now marks it.

## [0.2.0] - 2026-11-21

### Added

- Review mode per PR you review: copilot drafts the review and waits for your OK, autopilot posts it with a verdict and opens follow-up issues by itself. `m` switches it, even mid-review. Kept in `modes.json`.
- `{{.Posting}}` in the review prompts carries the mode's rule on posting. Custom `review-start.md` and `review-followup.md` must contain it, or cutie refuses to start.
- Review queue: `a` queues a PR you review, and the queue starts one review at a time. The Agents panel lists it.
- The Issues tab shows each issue's linked PRs.
- `cutie --version`, and a notice when a newer release is out: `⬆ vX.Y.Z available` in the top bar, with the update command in the Activity panel and `?` help.
- Release binaries for macOS and Linux on every tag.
- `CUTIE_DEMO=herdr`: the demo data with real herdr panes and scripted agents, used to record the demo GIF.

### Changed

- A watcher on a PR you review sends a re-request to the review queue instead of starting an agent straight away.
- `enter`, `a` and the queue only act on PRs that still request your review (`to review`, `re-review`).
- Re-requesting a reviewer hands their threads and feedback back to them, so your PR stops showing `needs work` for them.
- With several Claude accounts in omp, `CUTIE_GUARD` follows the account with the most room left, and a usage report older than its window's reset counts as unused.

## [0.1.3] - 2026-11-16

### Added

- Issues tab: open issues assigned to you; `enter` starts an agent on one.

## [0.1.2] - 2026-11-16

### Changed

- Clones are found directly in `CUTIE_ROOT` or one folder below it.

## [0.1.1] - 2026-11-16

### Fixed

- Agents that stop at a startup question are waited on instead of being sent the prompt too early.

## [0.1.0] - 2026-11-16

### Added

- First release: the PR dashboard with herdr agents, Claude usage from omp, watchers, configurable prompts and agent kind, demo mode and CI.

[Unreleased]: https://github.com/rohansharmasitoula/cutie/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/rohansharmasitoula/cutie/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/rohansharmasitoula/cutie/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/rohansharmasitoula/cutie/compare/v0.1.3...v0.2.0
[0.1.3]: https://github.com/rohansharmasitoula/cutie/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/rohansharmasitoula/cutie/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/rohansharmasitoula/cutie/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/rohansharmasitoula/cutie/releases/tag/v0.1.0
