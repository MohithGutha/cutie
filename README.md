# cutie

[![CI](https://github.com/rohansharmasitoula/cutie/actions/workflows/ci.yml/badge.svg)](https://github.com/rohansharmasitoula/cutie/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/rohansharmasitoula/cutie.svg)](https://pkg.go.dev/github.com/rohansharmasitoula/cutie)
[![Go version](https://img.shields.io/github/go-mod/go-version/rohansharmasitoula/cutie)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![GitHub stars](https://img.shields.io/github/stars/rohansharmasitoula/cutie)](https://github.com/rohansharmasitoula/cutie/stargazers)
[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-support-orange?logo=buy-me-a-coffee)](https://buymeacoffee.com/sitoularohansharma)

**A terminal dashboard for your pull requests and the AI coding agents working on them.**

cutie lists your open PRs and the PRs waiting for your review, tells you which ones need you, and with one key starts a coding agent on a PR in its own [herdr](https://herdr.dev) pane. It then shows what each agent is doing and what it has cost, and can watch PRs to wake the agent when reviewers reply or authors push.

![cutie demo](docs/demo.gif)

## Features

| | |
|---|---|
| 📋 **One inbox for PRs and issues** | Your open PRs, the ones waiting for your review and the issues assigned to you, in three tabs grouped by repo. Stacked PRs nest under the PR they build on. |
| 🎯 **Only what needs you** | A PR is flagged when a reviewer is waiting on your reply or commented after your last push. Threads you've already answered stay quiet. |
| ⚡ **An agent in one keystroke** | Press `enter` on a PR or an issue: cutie opens the repo in herdr, starts a coding agent in its own tab and hands it the work. Press it again to jump there. |
| 👀 **See every agent at work** | Each agent's status, cost and latest output, right beside the PR's checks, reviewers and open threads. |
| 🔔 **Watchers** | Watch a PR and its agent wakes up by itself when reviewers reply to yours, or when the author pushes to one you're reviewing. |
| 💸 **Claude usage, always visible** | Your 5 hour and 7 day limits with reset timers, and the last 24 hours by hour, model and folder: dollars from omp, or tokens from Claude Code's own logs. Watchers pause before you run out. |
| 🪶 **Light on GitHub** | One tiny query a minute; full details only for PRs that changed, so your API budget lasts. |
| 🖱️ **Mouse or keyboard** | Click rows, drag borders to resize panels, filter, sort and fold repos. |

## Requirements

| Tool | Why | Required |
|---|---|---|
| [`gh`](https://cli.github.com), logged in | Reads your PRs | ✅ |
| [herdr](https://herdr.dev), server running | Workspaces, panes and agents | ✅ |
| A coding agent herdr supports (`omp`, `claude`, `codex`, …) | Works on the PRs | ✅ |
| [`omp`](https://github.com/can1357/oh-my-pi) | Claude plan limits; usage and agent costs for omp sessions | Optional |

macOS and Linux. Go 1.24+ to build.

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

## Quick start

1. Keep your clones in a folder, directly (`~/Development/api`) or one folder down (`~/Development/acme/api`). `~/Development` works as is; for anything else, list your folders under `[[folders]]` in the [config file](#config-file), or set `CUTIE_ROOT` for a single one.
2. Start herdr in one terminal and `cutie` in another, or run cutie inside a herdr pane.
3. Press `enter` on a PR marked `needs work` or `to review`, or on an issue in the Issues tab.

Try it without GitHub or herdr, on made-up data:

```sh
CUTIE_DEMO=1 cutie
```

## Configuration

Settings come from three places, each overriding the one before: built-in defaults, the config file, then `CUTIE_*` environment variables.

### Config file

cutie reads `config.toml` from its folder (`~/Library/Application Support/cutie/` on macOS, `~/.config/cutie/` on Linux), or the file named by `CUTIE_CONFIG`. Every setting is optional; copy [`config.example.toml`](config.example.toml) to start. An unknown key or an invalid value stops cutie with the file and setting named, so a typo never passes silently.

| Setting | Default | Meaning |
|---|---|---|
| `agent.kind` | `omp` | herdr agent kind to start: `omp`, `claude`, `codex`, … |
| `agent.args` | none | Extra arguments on the agent's command line, e.g. `["--model", "sonnet"]`; a leading `~/` is your home |
| `github.interval_seconds` | `60` | Seconds between GitHub refreshes (minimum 10) |
| `github.include_owners` | all | Only PRs and issues in repos of these users or orgs, e.g. `["my-org", "me"]` |
| `github.exclude_owners` | none | Never these users or orgs |
| `github.exclude_repos` | none | Never these repos, written `owner/name` |
| `watch.interval_minutes` | `30` | Minutes between watcher checks (minimum 1) |
| `watch.guard_percent` | `85` | Pause watchers when the Claude 5 hour window passes this percentage |
| `prompts.dir` | cutie's folder `/prompts` | Folder of prompt overrides; `~` is your home, a relative path is taken from the config file's folder |
| `[[folders]]` | `~/Development` | Folders holding your clones, searched in order; see below |
| `usage.limits` | `"omp"` | Where the 5 hour and 7 day bars come from: `"omp"` or `"none"` |
| `usage.spend` | `"omp"` | Where the 24h panel and each agent's usage come from: `"omp"` (dollars, for omp sessions), `"claude-code"` (tokens, read from Claude Code's logs in `~/.claude/projects` or `$CLAUDE_CONFIG_DIR/projects`) or `"none"` |
| `agents.max_running` | `4` | Watchers start no new agent while this many of cutie's agents are running; `0` means no cap. Agents you opened yourself don't count |

#### Folders

Each `[[folders]]` entry is one folder of clones, with its own rules:

| Key | Default | Meaning |
|---|---|---|
| `path` | required | The folder. cutie looks at the folder itself, its folders, and one level below those |
| `start_in` | `"clone"` | `"clone"` opens the agent's tab in the repo's clone; `"folder"` opens it at `path`, for a workspace whose own settings live at its top |
| `agent` | the top-level `[agent]` | `{ kind = "…", args = […] }` for this folder's repos; `args = []` means no arguments |

A clone is found by its git remotes first (any remote, so a fork's clone serves the upstream repo too), and only then by a clone named after the repo that has no remotes at all. A plain folder that is not a git clone, or a same-named clone of someone else's repo, is never opened. List a folder inside another first: the first folder that holds the clone decides its rules.

### Environment

| Variable | Default | Meaning |
|---|---|---|
| `CUTIE_ROOT` | `~/Development` | One folder holding your clones; replaces `[[folders]]` |
| `CUTIE_AGENT` | `omp` | herdr agent kind to start: `omp`, `claude`, `codex`, … |
| `CUTIE_INTERVAL` | `60` | Seconds between GitHub refreshes (minimum 10) |
| `CUTIE_WATCH_MINUTES` | `30` | Minutes between watcher checks |
| `CUTIE_GUARD` | `85` | Pause watchers when the Claude 5 hour window passes this percentage |
| `CUTIE_DEMO` | unset | `1` shows made-up data and calls nothing |
| `CUTIE_CONFIG` | unset | Config file to read instead of `config.toml` in cutie's folder; it must exist |

### Prompts

cutie sends an agent one of four messages. The built-in ones work with any agent: they ask it to read the PR with `gh`, fix or review it, commit locally, and **never push or post to GitHub**.

To use your own, put a file with the same name in `~/Library/Application Support/cutie/prompts/` (macOS) or `~/.config/cutie/prompts/` (Linux), or in the folder set by `prompts.dir`:

| File | Sent when |
|---|---|
| `fix-start.md` | Starting an agent on your PR |
| `fix-followup.md` | A watcher sees new review feedback on your PR |
| `review-start.md` | Starting an agent on someone else's PR |
| `review-followup.md` | A watcher sees new commits on a PR you review |
| `issue-start.md` | Starting an agent on an issue assigned to you |

PR prompts are Go templates with `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Branch}}`, `{{.Base}}`, `{{.Author}}`, `{{.HeadShort}}` and `{{.Dir}}` (the clone's path); the issue prompt has `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Title}}`, `{{.Author}}` and `{{.Dir}}`. For example, to hand the work to your own subagent:

```text
Spawn an `orchestrator` task agent to address the review feedback on {{.URL}} (branch {{.Branch}}). Commit locally; do not push.
```

The defaults are in [`internal/agents/prompts`](internal/agents/prompts).

## Keys

| Key | Action |
|---|---|
| `↑` `↓` / `j` `k` / wheel / click | Move (`pgup` `pgdn` `home` `end` too) |
| `enter` / click the selected row | Jump to the row's agent, or start one. On a repo row: fold it |
| `p` | Send a prompt to the row's agent |
| `x` `x` | Close the row's agent pane (the first `x` asks) |
| `w` | Watch or unwatch the PR |
| `o` | Open the PR or issue in the browser |
| `tab` / `1` / `2` / `3` | Mine / Review / Issues |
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
| Mine | `needs work` | A review thread waits on your reply, or a reviewer wrote after your last push |
| Mine | `in review` / `approved` / `draft` | As on GitHub |
| Review | `to review` | You haven't reviewed it |
| Review | `new commits` | The author pushed after your last review |
| Review | `reviewed` | You reviewed the current head |

A PR is drawn as stacked when the same author's PR branch is its base. Shared branches (`main`, `staging`, `development`, …) never count.

### Agents

For `owner/repo#N`, cutie uses the herdr workspace labelled `owner/repo` (created in the repo's clone if missing, or at its folder with `start_in = "folder"`), a tab labelled `fix #N`, `review #N` or `issue #N`, and an agent named `fix-owner-repo-N`, `rev-owner-repo-N` or `iss-owner-repo-N`. The name ties the agent to the PR or issue, so cutie can show its state and jump back to it. The Issues tab lists open issues assigned to you; they come with the same cheap poll as the PR list. Names longer than herdr's 32 characters keep their start and a short hash of the repo. The list groups PRs and issues by repo, and names a group `owner/name` only when two groups share a name, so a personal `docs` and a work `docs` stay apart.

### Watchers

`w` remembers the PR's current state. Every `CUTIE_WATCH_MINUTES`, a watched PR with newer activity gets its agent woken with the follow-up prompt, or a new agent started. A watcher waits while its agent is working or waiting for you, and all watchers pause above `CUTIE_GUARD`. Watches end when the PR is merged or closed, and only run while cutie is open. The Activity panel logs every check. When `agents.max_running` of cutie's agents are already running, a watcher that would start one more waits for the next check instead, so a burst of review feedback can't open a session per PR.

herdr notifications fire when an agent starts waiting for you and when a watched PR of yours gets new feedback.

### Files

cutie keeps `config.toml`, `watches.json`, `sizes.json` and `prompts/` in `~/Library/Application Support/cutie/` (macOS) or `~/.config/cutie/` (Linux).

## Project layout

```text
main.go                  entry point: config, prompts, state → ui.Run
internal/
  config/                CUTIE_* settings
  github/                PR queries through gh, status rules, rate limit
  herdr/                 workspaces, panes, agents, notifications
  omp/                   Claude plan windows, 24h stats, per-session cost
  agents/                agent names, watch triggers, prompt templates
  state/                 watches and panel sizes on disk
  ui/                    Bubble Tea model, views, demo data
  utils/                 running CLIs, formatting, text layout
docs/demo.tape           recording script for docs/demo.gif
```

## ☕ Support

If cutie saves you time, you can support its development:

[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-support%20development-orange?style=for-the-badge&logo=buy-me-a-coffee)](https://buymeacoffee.com/sitoularohansharma)

## License

[MIT](LICENSE)
