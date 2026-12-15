# cutie

[![CI](https://github.com/rohansharmasitoula/cutie/actions/workflows/ci.yml/badge.svg)](https://github.com/rohansharmasitoula/cutie/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/rohansharmasitoula/cutie.svg)](https://pkg.go.dev/github.com/rohansharmasitoula/cutie)
[![Go version](https://img.shields.io/github/go-mod/go-version/rohansharmasitoula/cutie)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![GitHub stars](https://img.shields.io/github/stars/rohansharmasitoula/cutie)](https://github.com/rohansharmasitoula/cutie/stargazers)
[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-support-orange?logo=buy-me-a-coffee)](https://buymeacoffee.com/sitoularohansharma)

**A terminal dashboard for your pull requests and the AI coding agents working on them.**

cutie lists your open PRs and the PRs waiting for your review, tells you which ones need you, and with one key starts a coding agent on a PR in its own [herdr](https://herdr.dev) pane. It then shows what each agent is doing and what it has cost, and can watch PRs to wake the agent when reviewers reply or authors ask for another review.

![cutie demo](docs/demo.gif)

## Features

| | |
|---|---|
| 📋 **One inbox for PRs, issues and tasks** | Your open PRs, the ones waiting for your review and the issues assigned to you, in tabs grouped by repo, plus your ClickUp and Linear tasks if you turn them on. Stacked PRs nest under the PR they build on. |
| 🎯 **Only what needs you** | A PR is flagged when a reviewer is waiting on your reply or commented after your last push. Threads you've already answered stay quiet. |
| ⚡ **An agent in one keystroke** | Press `enter` on a PR, an issue or a ClickUp or Linear task: cutie opens the repo in herdr, starts a coding agent in its own tab and hands it the work. Press it again to jump there. |
| 👀 **See every agent at work** | Each agent's status, cost and latest output, right beside the PR's checks, reviewers and open threads. Click one in the Agents panel to jump to its pane. |
| 🔔 **Watchers** | Watch a PR and its agent wakes up by itself when reviewers reply to yours; when the author re-requests your review on one you're reviewing, it joins the review queue. |
| ✈️ **Copilot or autopilot reviews** | Per PR you review: the agent drafts the review and waits for your OK, or posts it with a verdict and opens follow-up issues by itself. `m` switches, even mid-review. |
| 💸 **Claude usage, always visible** | Your 5 hour and 7 day limits with reset timers, 24h spend, tokens per hour and model split. Watchers and the review queue pause before you run out. |
| 🖥️ **Your machine's load** | CPU and memory use in the top bar, updated every 3 seconds, so you see when your agents are straining the laptop. |
| 🪶 **Light on GitHub** | One tiny query a minute; full details only for PRs that changed, so your API budget lasts. |
| 🖱️ **Mouse or keyboard** | Click rows, click an agent to jump to it, drag borders to resize panels, filter, sort and fold repos. |

## Requirements

| Tool | Why | Required |
|---|---|---|
| [`gh`](https://cli.github.com), logged in | Reads your PRs | ✅ |
| [herdr](https://herdr.dev), server running | Workspaces, panes and agents | ✅ |
| A coding agent herdr supports (`omp`, `claude`, `codex`, …) | Works on the PRs | ✅ |
| [`omp`](https://github.com/can1357/oh-my-pi) | Claude usage panel and agent costs | Optional |

macOS and Linux. Go 1.26+ to build or `go install`; the release binaries need no Go.

## Install

```sh
go install github.com/rohansharmasitoula/cutie@latest
```

Or from a clone:

```sh
git clone https://github.com/rohansharmasitoula/cutie
cd cutie
go build -o ~/.local/bin/cutie .
```

Or download a binary for macOS or Linux (Intel or ARM) from [Releases](https://github.com/rohansharmasitoula/cutie/releases), unpack it and put `cutie` on your `PATH`.

### Updating

cutie checks for a newer release when it starts and every 12 hours. When there is one, the top bar shows `⬆ vX.Y.Z available`, and the Activity panel and `?` help show the command that updates your copy: `go install github.com/rohansharmasitoula/cutie@latest`, or the release page if you downloaded a binary. `cutie --version` shows what you have.

To hear about new versions, open the repo on GitHub and choose **Watch → Custom → Releases**. Each release lists its changes, and [CHANGELOG.md](CHANGELOG.md) keeps the full history, including what's merged but not released yet.

## Quick start

1. Keep your clones in one folder, each named after its repo, either directly (`~/Development/api`) or one folder down (`~/Development/acme/api`). Point cutie at it with `CUTIE_ROOT` if it isn't `~/Development`.
2. Start herdr in one terminal and `cutie` in another, or run cutie inside a herdr pane.
3. Press `enter` on a PR marked `needs work` or `to review`, or on an issue in the Issues tab. For ClickUp and Linear tasks, see [ClickUp and Linear](#clickup-and-linear).

Try it without GitHub or herdr, on made-up data:

```sh
CUTIE_DEMO=1 cutie
```

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `CUTIE_ROOT` | `~/Development` | Folder holding your clones, directly or one folder down, named after the repo |
| `CUTIE_AGENT` | `omp` | herdr agent kind to start: `omp`, `claude`, `codex`, … |
| `CUTIE_INTERVAL` | `60` | Seconds between GitHub refreshes (minimum 10) |
| `CUTIE_WATCH_MINUTES` | `30` | Minutes between watcher checks |
| `CUTIE_GUARD` | `85` | Pause watchers and the review queue when the Claude 5 hour window passes this percentage (with several Claude accounts in omp, the one with the most room counts) |
| `CUTIE_DEMO` | unset | `1` shows made-up data (with ClickUp and Linear tabs) and calls nothing. `herdr` keeps the made-up data but opens real herdr panes with scripted agents (no AI); run it in a throwaway session, `herdr --session cutie-demo` |
| `CUTIE_TRACKERS` | `github` | Task tabs to show, comma-separated: `github` (Issues), `clickup`, `linear`. See below |
| `CLICKUP_API_TOKEN` | unset | A ClickUp personal token (Settings → Apps), needed for `clickup` |
| `LINEAR_API_KEY` | unset | A Linear personal API key (Settings → Account → Security & access), needed for `linear` |
| `CUTIE_REPO_MAP` | unset | Which repo a task's agent works in: `place=repo` pairs, e.g. `ENG=api,Billing=web` |

### ClickUp and Linear

With `CUTIE_TRACKERS=github,clickup,linear` and the two keys set, cutie adds a ClickUp tab and a Linear tab after Issues. Each lists the open tasks assigned to you (ClickUp across all your workspaces), grouped by ClickUp list or Linear team, with status, priority, due date and labels, and refreshes every `CUTIE_INTERVAL`. cutie only reads: it never changes a task.

Subtasks (Linear sub-issues) nest under their parent with `└`, in the tracker's own order, while the sort orders the top level. A parent's row counts its subtasks (`7 sub`) and its detail lists them; a subtask's detail names its parent. A subtask whose parent isn't assigned to you, or is hidden by the filter, stands on its own, marked `↳`.

A task has no repo, so `enter` needs to know where its agent works:

1. **`CUTIE_REPO_MAP`.** cutie matches the task's places against it, most specific first: the Linear project, team key and team name; the ClickUp list, folder and space (by name or ID). Names match without case, and the repo is a folder in `CUTIE_ROOT` as for PRs. With `CUTIE_REPO_MAP=ENG=api`, every Linear task of team ENG starts in `api` at once.
2. **Otherwise cutie asks.** A picker in the footer lists your clones: type to narrow, `↑` `↓` to choose, `enter` to start, `esc` to cancel. It offers the repo you picked last for the same list or team first.

The agent gets the `task-start` prompt and a file with the task as written in the tracker (title, link, status, priority, labels, description), so it needs no ClickUp or Linear access of its own. The prompt asks for a branch with the task's ID in its name (`CU-86abc12`, `ENG-123`), which both trackers use to link the work to the task.

### Prompts

cutie sends an agent one of six messages. The built-in ones work with any agent: they ask it to read the PR or issue with `gh` (or the task's file), then fix, review or build it. Fix, issue and task agents commit locally and **never push or post to GitHub**; review agents post only as the review mode allows (see below).

To use your own, put a file with the same name in `~/Library/Application Support/cutie/prompts/` (macOS) or `~/.config/cutie/prompts/` (Linux):

| File | Sent when |
|---|---|
| `fix-start.md` | Starting an agent on your PR |
| `fix-followup.md` | A watcher sees new review feedback on your PR |
| `review-start.md` | Starting an agent on someone else's PR |
| `review-followup.md` | Re-reviewing: a watcher sees a re-request, or the queue reaches a re-requested PR whose agent is still open |
| `issue-start.md` | Starting an agent on an issue assigned to you |
| `task-start.md` | Starting an agent on a ClickUp or Linear task |

PR prompts are Go templates with `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Branch}}`, `{{.Base}}`, `{{.Author}}`, `{{.HeadShort}}` and `{{.Posting}}`; the issue prompt has `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Title}}` and `{{.Author}}`; the task prompt has `{{.Source}}` (ClickUp or Linear), `{{.Ref}}`, `{{.URL}}`, `{{.Title}}` and `{{.File}}`, the task's file. The review prompts must contain `{{.Posting}}`, the review mode's rule on posting, and cutie refuses to start without it. For example, to hand the work to your own subagent:

```text
Spawn an `orchestrator` task agent to address the review feedback on {{.URL}} (branch {{.Branch}}). Commit locally; do not push.
```

The defaults are in [`internal/agents/prompts`](internal/agents/prompts).

### Review mode

Each PR you review has its own mode. `m` on its row switches it, whether the PR is queued, idle or mid-review. The row shows `✋ co` or `✈ auto`, and the top bar counts the PRs on autopilot.

| Mode | What the review agent does |
|---|---|
| ✋ copilot (default) | Drafts the review, the reviewer's verdict (approve, request changes or comment) and the follow-up issues it calls for, then waits; it posts and opens issues only after you approve in its pane |
| ✈ autopilot | Posts the review with the reviewer's verdict and opens the follow-up issues it calls for, in the repos it names, without asking; then reports what it did |

What to post and where follow-up issues go is the reviewer's call; the mode only decides whether it waits for you.

The mode goes out with each review prompt (`enter`, the queue, watchers). Switching a PR whose review agent is running sends that agent the new rule at once, even mid-review; an agent waiting on a question of its own has to be answered first. Modes are kept in `modes.json` and forgotten when the PR is merged or closed.

## Keys

| Key | Action |
|---|---|
| `↑` `↓` / `j` `k` / wheel / click | Move (`pgup` `pgdn` `home` `end` too) |
| `enter` / click the selected row | Jump to the row's agent, or start one (on a task without a `CUTIE_REPO_MAP` entry, pick the repo first). On a group row: fold it |
| click an agent in the Agents panel | Jump to its pane |
| `p` | Send a prompt to the row's agent |
| `x` `x` | Close the row's agent pane (the first `x` asks) |
| `w` | Watch or unwatch the PR |
| `a` | Add the PR you review to the review queue, or take it out |
| `m` | Switch the PR's review mode: copilot ↔ autopilot (also mid-review) |
| `o` | Open the PR, issue or task in the browser |
| `tab` / `1`–`5` | Mine / Review, then Issues / ClickUp / Linear as `CUTIE_TRACKERS` turns them on |
| `/` | Filter (`esc` clears) |
| `s` | Sort: urgent → updated → waiting |
| `g` | Group by repo on or off |
| `space` | Fold or unfold the repo |
| `b` / `d` | Hide or show bot PRs / drafts |
| `r` / `R` | Refresh / refresh and run the watchers now |
| drag a border / `=` | Resize panels / reset sizes |
| `?` | Help |
| `q` | Quit |

## How it works

### PR status

| Tab | Status | Meaning |
|---|---|---|
| Mine | `needs work` | A review thread waits on your reply, or a reviewer wrote after your last push. Re-requesting a reviewer hands their threads and feedback back to them |
| Mine | `in review` / `approved` / `draft` | As on GitHub |
| Review | `to review` | You are requested as a reviewer and haven't reviewed it |
| Review | `re-review` | You reviewed it and the author requested your review again |
| Review | `new commits` | The author pushed after your last review but hasn't re-requested you; nothing to do yet |
| Review | `reviewed` | You reviewed the current head |

`enter`, `a` and the review queue only act on `to review` and `re-review`: a PR you review needs you only while GitHub lists you (or your team) as a requested reviewer.

A PR is drawn as stacked when the same author's PR branch is its base. Shared branches (`main`, `staging`, `development`, …) never count.

### Agents

For `owner/repo#N`, cutie uses the herdr workspace labelled `repo` (created in the repo's clone if missing), a tab labelled `fix #N`, `review #N` or `issue #N`, and an agent named `fix-repo-N`, `rev-repo-N` or `iss-repo-N`. The name ties the agent to the PR or issue, so cutie can show its state and jump back to it. A ClickUp or Linear task gets a tab labelled with its ID in the workspace of its repo, and an agent named `cu-86abc12` or `lin-eng-123`. The Issues tab lists open issues assigned to you; they come with the same cheap poll as the PR list. An issue's row shows its linked PRs (`→ #N`: open, draft dim, merged green), the ones in GitHub's Development section or with "Closes #N"; the detail panel lists them with cutie's status for PRs in your lists.

### Watchers

`w` remembers the PR's current state. Every `CUTIE_WATCH_MINUTES`, a watched PR with newer activity is acted on. On your PR, newer activity is review feedback: its agent is woken with the follow-up prompt, or a new agent started, and the watcher waits while that agent is working or waiting for you. On a PR you review, it is a re-request (pushes alone don't count): the PR joins the end of the review queue, unless it is already in it, so watched reviews also run one at a time. All watchers pause above `CUTIE_GUARD`. Watches end when the PR is merged or closed, and only run while cutie is open. The Activity panel logs every check.

herdr notifications fire when an agent starts waiting for you and when a watched PR of yours gets new feedback.

### Review queue

`a` on a PR in the Review tab puts it at the end of the review queue instead of starting an agent now; a watcher does the same when a watched review PR is re-requested. The queue starts one review at a time: the next PR gets its agent only when no review agent is starting, working or waiting for you. A PR that was merged, closed or no longer needs your review leaves the queue when its turn comes. The queue holds above `CUTIE_GUARD`, like the watchers, survives restarts, and only runs while cutie is open. The top of the Agents panel lists the queue in order and says what it is waiting for.

### Files

cutie keeps `watches.json`, `queue.json`, `modes.json`, `sizes.json`, `prompts/` and `tasks/` (the files task agents read) in `~/Library/Application Support/cutie/` (macOS) or `~/.config/cutie/` (Linux).

## Project layout

```text
main.go                  entry point: config, prompts, state → ui.Run
internal/
  config/                CUTIE_* settings
  github/                PR queries through gh, status rules, rate limit
  tracker/               ClickUp and Linear tasks assigned to you
  herdr/                 workspaces, panes, agents, notifications
  omp/                   Claude plan windows, 24h stats, per-session cost
  system/                the machine's CPU and memory use
  agents/                agent names, watch triggers, prompt templates
  state/                 watches, review queue, review modes and panel sizes on disk
  ui/                    Bubble Tea model, views, demo data
  utils/                 running CLIs, formatting, text layout
docs/demo.tape           recording script for docs/demo.gif (herdr settings: docs/herdr-demo.toml)
```

## Contributing

Bug reports, ideas and pull requests are welcome: [CONTRIBUTING.md](CONTRIBUTING.md) covers setup, the checks CI runs and how releases work. Please follow the [Code of Conduct](CODE_OF_CONDUCT.md), and report security problems privately as [SECURITY.md](SECURITY.md) describes.

## ☕ Support

If cutie saves you time, you can support its development:

[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-support%20development-orange?style=for-the-badge&logo=buy-me-a-coffee)](https://buymeacoffee.com/sitoularohansharma)

## License

[MIT](LICENSE)
