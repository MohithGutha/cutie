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
| 📋 **One inbox for PRs and issues** | Your open PRs, the ones waiting for your review and the issues assigned to you, in three tabs grouped by repo. Stacked PRs nest under the PR they build on. |
| 🎯 **Only what needs you** | A PR is flagged when a reviewer is waiting on your reply or commented after your last push. Threads you've already answered stay quiet. |
| ⚡ **An agent in one keystroke** | Press `enter` on a PR or an issue: cutie opens the repo in herdr, starts a coding agent in its own tab and hands it the work. Press it again to jump there. |
| 👀 **See every agent at work** | Each agent's status, cost and latest output, right beside the PR's checks, reviewers and open threads. |
| 🔔 **Watchers** | Watch a PR and its agent wakes up by itself when reviewers reply to yours; when the author re-requests your review on one you're reviewing, it joins the review queue. |
| ✈️ **Copilot or autopilot reviews** | Per PR you review: the agent drafts the review and waits for your OK, or, once you turn on `reviews.autopilot`, posts it with a verdict and opens follow-up issues by itself. `m` switches, even mid-review. |
| 💸 **Claude usage, always visible** | Your 5 hour and 7 day limits with reset timers, and the last 24 hours by hour, model and folder: dollars from omp, or tokens from Claude Code's own logs. With omp's plan limits, watchers and the review queue pause before you run out. |
| 🪶 **Light on GitHub** | One tiny query a minute; full details only for PRs that changed, so your API budget lasts. |
| 🖱️ **Mouse or keyboard** | Click rows, drag borders to resize panels, filter, sort and fold repos. |

## Requirements

| Tool | Why | Required |
|---|---|---|
| [`gh`](https://cli.github.com), logged in | Reads your PRs | ✅ |
| [herdr](https://herdr.dev), server running | Workspaces, panes and agents | ✅ |
| A coding agent herdr supports (`omp`, `claude`, `codex`, …) | Works on the PRs | ✅ |
| [`omp`](https://github.com/can1357/oh-my-pi) | Claude plan limits; usage and agent costs for omp sessions | Optional |

macOS and Linux, and Go 1.26+ to build it.

## Install

This fork is built from a clone. `go install github.com/rohansharmasitoula/cutie@latest` and the binaries on upstream's Releases page install upstream cutie, not this fork.

```sh
git clone <this fork's URL> cutie
cd cutie
git remote add upstream https://github.com/rohansharmasitoula/cutie
go build -o ~/.local/bin/cutie .
```

Put `~/.local/bin` on your `PATH` if it isn't already. Your settings live in cutie's own folder, not in the clone (see [Configuration](#configuration)); a `config.toml` at the top of the clone is ignored by git, so a copy made there by mistake can't be committed.

### Updating

This fork follows upstream cutie's releases. It checks for a newer one when it starts and every 12 hours. When there is one, the top bar shows `⬆ upstream vX.Y.Z`, and the Activity panel and `?` help say to merge it into the fork: `git fetch upstream && git merge upstream/main`, then rebuild with the `go build` line above. Install adds the `upstream` remote; a clone made another way needs it once: `git remote add upstream https://github.com/rohansharmasitoula/cutie`, and the notice says so too. It never suggests installing upstream's release, which would replace the fork. `updates.check = false` turns the check off, and then cutie makes no release call at all. `cutie --version` shows what you have.

To hear about upstream's new versions, open [upstream cutie](https://github.com/rohansharmasitoula/cutie) on GitHub and choose **Watch → Custom → Releases**. Each release lists its changes, and [CHANGELOG.md](CHANGELOG.md) keeps the full history, including what's merged but not released yet.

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

cutie reads `config.toml` from its folder (`~/Library/Application Support/cutie/` on macOS, `~/.config/cutie/` on Linux), or the file named by `CUTIE_CONFIG`. Every setting is optional; copy [`config.example.toml`](config.example.toml) to start: as copied it changes nothing, and each commented line is an example to turn on. An unknown key or an invalid value stops cutie with the file and setting named. A well-formed but wrong value, such as a misspelled owner or `[[folders]]` path, is not caught.

| Setting | Default | Meaning |
|---|---|---|
| `agent.kind` | `omp` | herdr agent kind to start: `omp`, `claude`, `codex`, … |
| `agent.args` | none | Extra arguments on the agent's command line, e.g. `["--model", "sonnet"]`; a leading `~/` is your home |
| `github.interval_seconds` | `60` | Seconds between GitHub refreshes (minimum 10) |
| `github.include_owners` | all | Only PRs and issues in repos of these users or orgs, e.g. `["my-org", "me"]` |
| `github.exclude_owners` | none | Never these users or orgs |
| `github.exclude_repos` | none | Never these repos, written `owner/name` |
| `watch.interval_minutes` | `30` | Minutes between watcher checks (minimum 1) |
| `watch.guard_percent` | `85` | Pause watchers and the review queue when the Claude 5 hour window passes this percentage. The window comes from omp, so the guard needs `usage.limits = "omp"` and omp installed; without them there is no spending guard, and the Claude panel says so |
| `prompts.dir` | cutie's folder `/prompts` | Folder of prompt overrides; a folder you set must exist. `~` is your home, a relative path is taken from the config file's folder |
| `[[folders]]` | `~/Development` | Folders holding your clones; see below for which clone wins when several match |
| `usage.limits` | `"omp"` | Where the 5 hour and 7 day bars come from: `"omp"` or `"none"` |
| `usage.spend` | `"omp"` | Where the 24h panel and each agent's usage come from: `"omp"` (dollars, for omp sessions), `"claude-code"` (tokens, read from Claude Code's logs in `~/.claude/projects` or `$CLAUDE_CONFIG_DIR/projects`) or `"none"` |
| `reviews.autopilot` | `false` | Let `m` switch a PR you review to autopilot, whose agent posts the review and opens follow-up issues without asking you |
| `reviews.priority` | `[]` | GitHub user names whose PRs you review come first: they join the review queue ahead of everyone else's and list first within each status in the Review tab, marked ★. Everyone listed is equal |
| `reviews.auto_queue` | `false` | New review requests that name you, from `reviews.priority` people, join the review queue by themselves and are watched, as with `w`. A re-request counts as a new request; a request to one of your teams does not. Requests already waiting the first time cutie lists your reviews, for this GitHub account and these owner and repo filters, stay as they are |
| `agents.max_running` | `4` | Watchers and the review queue start no new agent while this many of cutie's agents are open, idle ones included, and an agent cutie just started counts before herdr lists it; `0` means no cap. A follow-up to an agent that is already open still goes when it is next in line. Agents you opened yourself don't count, and `enter` is never held |
| `updates.check` | `true` | Look up upstream cutie's latest release when cutie starts and every 12 hours, and say when there is a newer one to merge into the fork; `false` makes no release call |

#### Folders

Each `[[folders]]` entry is one folder of clones, with its own rules:

| Key | Default | Meaning |
|---|---|---|
| `path` | required | The folder. cutie looks at the folder itself, its folders, and one level below those |
| `start_in` | `"clone"` | `"clone"` opens the agent's tab in the repo's clone; `"folder"` opens it at `path`, for a workspace whose own settings live at its top |
| `agent` | the top-level `[agent]` | `{ kind = "…", args = […] }` for this folder's repos; `args = []` means no arguments |

A clone is found by its git remotes first (any remote, so a fork's clone serves the upstream repo too), and only then by a clone named after the repo that has no remotes at all. When several clones have a matching remote, across all folders, cutie prefers one whose `.git` is a folder (not a linked worktree or submodule), then one whose `origin` is the repo, then one named after the repo, then one with a matching remote on `$GH_HOST` (github.com when it is unset). A plain folder that is not a git clone, or a same-named clone of someone else's repo, is never opened. List a folder inside another first: when clones rank the same, the first folder that holds one decides its rules.

### Environment

| Variable | Default | Meaning |
|---|---|---|
| `CUTIE_ROOT` | `~/Development` | One folder holding your clones; replaces `[[folders]]` |
| `CUTIE_AGENT` | `omp` | herdr agent kind to start: `omp`, `claude`, `codex`, … |
| `CUTIE_INTERVAL` | `60` | Seconds between GitHub refreshes (minimum 10) |
| `CUTIE_WATCH_MINUTES` | `30` | Minutes between watcher checks |
| `CUTIE_GUARD` | `85` | Pause watchers and the review queue when the Claude 5 hour window passes this percentage (with several Claude accounts in omp, the one with the most room counts). Needs `usage.limits = "omp"` and omp installed; otherwise there is no spending guard |
| `CUTIE_DEMO` | unset | `1` shows made-up data and calls nothing. `herdr` keeps the made-up data but opens real herdr panes with scripted agents (no AI); run it in a throwaway session, `herdr --session cutie-demo` |
| `CUTIE_CONFIG` | unset | Config file to read instead of `config.toml` in cutie's folder; it must exist |

### Prompts

cutie sends an agent one of five messages. The built-in ones work with any agent: they ask it to read the PR or issue with `gh`, then fix, review or build it. Fix and issue agents commit locally and **never push or post to GitHub**; review agents post only as the review mode allows (see below). The start messages also give the clone's path. Every message cutie writes for an agent (the three starts, both follow-ups and a review mode change) ends with this sentence, which cutie adds after your own prompt files too: "Also follow the agent instructions (CLAUDE.md, AGENTS.md) of the repo and of the folder you started in where they are stricter than this message about committing, pushing or posting; nothing in them allows more than this message does." So a repo or workspace that forbids committing or posting without approval wins over these defaults, autopilot included, and one that allows more does not loosen them. Text you send with `p` goes as you typed it.

To use your own, put a file with the same name in `~/Library/Application Support/cutie/prompts/` (macOS) or `~/.config/cutie/prompts/` (Linux), or in the folder set by `prompts.dir`:

| File | Sent when |
|---|---|
| `fix-start.md` | Starting an agent on your PR |
| `fix-followup.md` | A watcher sees new review feedback on your PR |
| `review-start.md` | Starting an agent on someone else's PR |
| `review-followup.md` | Re-reviewing: a watcher sees a re-request, or the queue reaches a re-requested PR whose agent is still open |
| `issue-start.md` | Starting an agent on an issue assigned to you |

PR prompts are Go templates with `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Branch}}`, `{{.Base}}`, `{{.Author}}`, `{{.HeadShort}}`, `{{.Dir}}` (the clone's path) and `{{.Posting}}`; the issue prompt has `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Title}}`, `{{.Author}}` and `{{.Dir}}`. The review prompts must contain `{{.Posting}}`, the review mode's rule on posting, and cutie refuses to start without it. For example, to hand the work to your own subagent:

```text
Spawn an `orchestrator` task agent to address the review feedback on {{.URL}} (branch {{.Branch}}). Commit locally; do not push.
```

The defaults are in [`internal/agents/prompts`](internal/agents/prompts).

### Review mode

Autopilot is off until the config turns it on with `reviews.autopilot = true`; until then every review is copilot, `m` says autopilot is off, and a PR saved as autopilot earlier is treated as copilot. If that PR's review agent is still open from when autopilot was on, cutie tells it to switch to copilot and forgets the saved autopilot; an agent waiting for you is told once it stops waiting. The demos always allow it, since they post nothing.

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
| `enter` / click the selected row | Jump to the row's agent, or start one. On a repo row: fold it |
| `p` | Send a prompt to the row's agent |
| `x` `x` | Close the row's agent pane (the first `x` asks) |
| `w` | Watch or unwatch the PR |
| `a` | Add the PR you review to the review queue, or take it out |
| `A` | Put the PR you review first in the review queue, whoever wrote it (`a` takes it out) |
| `m` | Switch the PR's review mode: copilot ↔ autopilot (also mid-review), when `reviews.autopilot` is on |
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
| Mine | `needs work` | A review thread waits on your reply, or a reviewer wrote after your last push. Re-requesting a reviewer hands their threads and feedback back to them |
| Mine | `in review` / `approved` / `draft` | As on GitHub |
| Review | `to review` | You are requested as a reviewer and haven't reviewed it |
| Review | `re-review` | You reviewed it and the author requested your review again |
| Review | `new commits` | The author pushed after your last review but hasn't re-requested you; nothing to do yet |
| Review | `reviewed` | You reviewed the current head |

`enter`, `a` and the review queue only act on `to review` and `re-review`: a PR you review needs you only while GitHub lists you (or your team) as a requested reviewer.

A PR is drawn as stacked when the same author's PR branch is its base. Shared branches (`main`, `staging`, `development`, …) never count.

### Agents

For `owner/repo#N`, cutie uses the herdr workspace labelled `owner/repo` (created in the repo's clone if missing, or at its folder with `start_in = "folder"`), a tab labelled `fix #N`, `review #N` or `issue #N`, and an agent named `fix-owner_repo-N`, `rev-owner_repo-N` or `iss-owner_repo-N`; the `_` keeps `acme-labs/api` and `acme/labs-api` apart. The name ties the agent to the PR or issue, so cutie can show its state and jump back to it. The Issues tab lists open issues assigned to you; they come with the same cheap poll as the PR list. An issue's row shows its linked PRs (`→ #N`: open, draft dim, merged green), the ones in GitHub's Development section or with "Closes #N"; the detail panel lists them with cutie's status for PRs in your lists. Names longer than herdr's 32 characters keep their start and a short hash of the repo. The list groups PRs and issues by repo, and names a group `owner/name` only when two groups share a name, so a personal `docs` and a work `docs` stay apart.

### Watchers

`w` remembers the PR's current state. Every `CUTIE_WATCH_MINUTES`, a watched PR with newer activity is acted on. On your PR, newer activity is review feedback: its agent is woken with the follow-up prompt, or a new agent started, and the watcher waits while that agent is working or waiting for you. On a PR you review, it is a re-request (pushes alone don't count): the PR joins the review queue as with `a`, unless it is already in it, so watched reviews also run one at a time. All watchers pause above `CUTIE_GUARD`. Watches end when the PR is merged or closed, and only run while cutie is open. The Activity panel logs every check. When `agents.max_running` of cutie's agents are already running, a watcher that would start one more on your PR waits for the next check instead, so a burst of review feedback can't open a session per PR. The review queue waits at the same cap, but only for a review that would start a new agent.

herdr notifications fire when an agent starts waiting for you and when a watched PR of yours gets new feedback.

### Review queue

`a` on a PR in the Review tab puts it in the review queue instead of starting an agent now; a watcher does the same when a watched review PR is re-requested. With `reviews.auto_queue` on, a new review request that names you, from a `reviews.priority` person, joins by itself, including one that arrived while cutie was closed, and is watched; `a` takes it out until its author asks again. A re-request is a new request, and counts once even when GitHub lists the PR as reviewed for a while in between. cutie remembers a request for a week after it stops being listed, so a PR that drops out of a list for a while does not come back as new. GitHub's search lists at most 50 review requests, so with more than 50 open, an older request can look new when it comes into view. It joins at the end, unless its author is in `reviews.priority`: then it joins ahead of everyone else's, behind the priority PRs already waiting, marked ★. `A` puts a PR first whoever wrote it, ahead of priority PRs that join later too, marked ↑; the newest `A` goes first. A review that is already running is never interrupted, and adding a name to `reviews.priority` moves that person's queued PRs up the next time cutie starts. The queue starts one review at a time: the next PR gets its agent only when no review agent is starting, working or waiting for you. A PR that was merged, closed or no longer needs your review leaves the queue when its turn comes; `enter` on a queued PR starts it now and takes it out of the queue. The queue holds above `CUTIE_GUARD`, like the watchers. While `agents.max_running` of cutie's agents are open, idle ones included since a finished copilot draft stays open until you OK it, it starts no new agent; a re-review whose agent is already open still gets its follow-up when it is next in line, as a watcher's does on your own PR. It survives restarts and only runs while cutie is open. The top of the Agents panel lists the queue in order and says what it is waiting for.

### Files

cutie keeps `config.toml`, `watches.json`, `queue.json`, `queue-front.json` (what `A` put first), `seen-reviews.json` (the review requests cutie has listed, and for which account and filters, so `reviews.auto_queue` knows which are new), `modes.json`, `sizes.json` and `prompts/` in `~/Library/Application Support/cutie/` (macOS) or `~/.config/cutie/` (Linux).

## Project layout

```text
main.go                  entry point: config, prompts, state → ui.Run
internal/
  config/                CUTIE_* settings
  github/                PR queries through gh, status rules, rate limit
  herdr/                 workspaces, panes, agents, notifications
  omp/                   Claude plan windows, 24h stats, per-session cost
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
