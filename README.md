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
| 📋 **One place for PRs, issues and tasks** | Your open PRs, the ones waiting for your review and the issues assigned to you, in tabs grouped by repo or author, plus your ClickUp and Linear tasks if you turn them on. Stacked PRs nest under the PR they build on. Groups and PRs with an agent at work on them sit at the top; such a PR leaves its stack until the agent is done. |
| 🎯 **Only what needs you** | A PR is flagged, with the reason, when a reviewer is waiting on your reply or commented after your last push. Threads you've already answered stay quiet. |
| ⚡ **An agent in one keystroke** | Press `enter` on a PR, an issue or a ClickUp or Linear task: cutie opens the repo in herdr, starts a coding agent in its own tab and hands it the work. Press it again to jump there. For a missing review clone, confirm a clone agent first. |
| 👀 **See every agent at work** | Each agent's status, cost and latest output, below the list and beside the PR's checks, reviewers and open threads. Point at one in the Agents panel to jump to its pane or close it. |
| 🔎 **Focused PR readiness** | See reviewers and review requests, all available open and resolved threads with their comments, checks, and GitHub's conflict state. The bars count reviewer responses and finished checks, not overall review completion. |
| ✅ **Approve without an agent** | Press `V` on someone else's open, non-draft PR and confirm with `V` again. Cutie submits an approval for the displayed commit; `esc` cancels. |
| 🔔 **Watchers** | Watch a PR and its agent wakes up by itself when reviewers reply to yours; when the author re-requests your review on one you're reviewing, it joins the review queue. |
| ✈️ **Copilot or autopilot reviews** | Per PR you review: the agent drafts the review and waits for your OK, or, once you turn on `reviews.autopilot`, posts it with a verdict and opens follow-up issues by itself. `m` switches, even mid-review. |
| 💸 **Usage** | Claude and GPT plan limits with reset timers, and Claude's last 24 hours by hour, model and folder: dollars from omp, or tokens from Claude Code's own logs. Without a GPT account in omp, cutie asks the Codex CLI, which has its own login. `U` opens Usage. With omp's Claude plan limits, watchers and the review queue pause before you run out; GPT does not count. |
| 🖥️ **Your machine's load** | CPU and memory use in the top bar, updated every 3 seconds, so you see when your agents are straining the laptop. |
| 🪶 **Focused GitHub reads** | A cheap poll tracks changes; the selected PR gets additional paginated detail reads, including its reviewers, checks and threads. |
| 🖱️ **Mouse or keyboard** | Click rows, click an agent to jump to it, drag borders to resize panels, filter, sort and fold repos. |

## Requirements

| Tool | Why | Required |
|---|---|---|
| [`gh`](https://cli.github.com), logged in | Reads your PRs | ✅ |
| [herdr](https://herdr.dev), server running | Workspaces, panes and agents | ✅ |
| A coding agent herdr supports (`omp`, `claude`, `codex`, …) | Works on the PRs | ✅ |
| [`omp`](https://github.com/can1357/oh-my-pi) | Claude and GPT plan limits; usage and agent costs for omp sessions | Optional |
| [`codex`](https://github.com/openai/codex), signed in | GPT usage when omp has no GPT account | Optional |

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

This fork follows upstream cutie's releases. It checks for a newer one when it starts and every 12 hours. When there is one, the top bar shows `⬆ upstream vX.Y.Z`, and history (`H`) and help (`?`) say to merge it into the fork: `git fetch upstream && git merge upstream/main`, then rebuild with the `go build` line above. Install adds the `upstream` remote; a clone made another way needs it once: `git remote add upstream https://github.com/rohansharmasitoula/cutie`, and the notice says so too. It never suggests installing upstream's release, which would replace the fork. `updates.check = false` turns the check off, and then cutie makes no release call at all. `cutie --version` shows what you have.

To hear about upstream's new versions, open [upstream cutie](https://github.com/rohansharmasitoula/cutie) on GitHub and choose **Watch → Custom → Releases**. Each release lists its changes, and [CHANGELOG.md](CHANGELOG.md) keeps the full history, including what's merged but not released yet.

## Quick start

1. Keep your clones in a folder, directly (`~/Development/api`) or one folder down (`~/Development/acme/api`). `~/Development` works as is; for anything else, list your folders under `[[folders]]` in the [config file](#config-file), or set `CUTIE_ROOT` for a single one.
2. Start herdr in one terminal and `cutie` in another, or run cutie inside a herdr pane.
3. Press `enter` on a PR marked `needs work` or `to review`, or on an issue in the Issues tab. For ClickUp and Linear tasks, see [ClickUp and Linear](#clickup-and-linear). The list is on top; the selected item's detail, the agents and the usage are below it. On a small terminal (under 110 columns or 20 rows) only the list shows, and `D` opens the detail.

For a review whose repository is missing, press `enter` again to confirm a clone agent. It clones `owner/repo` into `owner/repo` in the first of your `[[folders]]` (or `CUTIE_ROOT`), with that folder's agent; cutie verifies the origin, checkout and clean work tree before starting the reviewer. A failed or blocked clone leaves its agent pane open. Queued reviews with no clone wait for you to confirm it rather than cloning automatically. That folder must already exist.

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
| `usage.limits` | `"omp"` | Where Claude's 5 hour and 7 day bars come from: `"omp"` or `"none"`. GPT's bars come from omp or the Codex CLI either way |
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
| `CUTIE_DEMO` | unset | `1` shows made-up data (with ClickUp and Linear tabs) and calls nothing. `herdr` keeps the made-up data but opens real herdr panes with scripted agents (no AI); run it in a throwaway session, `herdr --session cutie-demo` |
| `CUTIE_CONFIG` | unset | Config file to read instead of `config.toml` in cutie's folder; it must exist |
| `CUTIE_NO_ANIMATION` | unset | Set to `1` to keep the bold wordmark and flower static |
| `CUTIE_TRACKERS` | `github` | Task tabs to show, comma-separated: `github` (Issues), `clickup`, `linear`. See below |
| `CLICKUP_API_TOKEN` | unset | A ClickUp personal token (Settings → Apps), needed for `clickup` |
| `LINEAR_API_KEY` | unset | A Linear personal API key (Settings → Account → Security & access), needed for `linear` |
| `CUTIE_REPO_MAP` | unset | Which repo a task's agent works in: `place=repo` pairs, e.g. `ENG=api,Billing=web` |

### ClickUp and Linear

With `CUTIE_TRACKERS=github,clickup,linear` and the two keys set, cutie adds a ClickUp tab and a Linear tab after Issues. Each lists the open tasks assigned to you (ClickUp across all your workspaces), grouped by ClickUp list or Linear team, with status, priority, due date and labels, and refreshes every `CUTIE_INTERVAL`. cutie only reads: it never changes a task.

Subtasks (Linear sub-issues) nest under their parent with `└`, in the tracker's own order, while the sort orders the top level. A parent's row counts its subtasks (`7 sub`) and its detail lists them; a subtask's detail names its parent. A subtask whose parent isn't assigned to you, or is hidden by the filter, stands on its own, marked `↳`.

A task has no repo, so `enter` needs to know where its agent works:

1. **`CUTIE_REPO_MAP`.** cutie matches the task's places against it, most specific first: the Linear project, team key and team name; the ClickUp list, folder and space (by name or ID). Names match without case. The repo is `owner/name`, found as a PR's repo is, or the folder name of a clone in your `[[folders]]`, directly or one folder down (with several of that name, the first in the order PRs are searched). The agent works in that clone. Its herdr workspace is named after the first of the clone's remotes that leads back to that same clone: the one `gh repo set-default` marked, then `upstream`, `github`, `origin`, then the rest. So a task shares a workspace with its repo's PRs, unless the remote's URL spells the name in another case than GitHub does; a clone none of whose remotes lead back to it gets a workspace named after its folder. With `CUTIE_REPO_MAP=ENG=api`, every Linear task of team ENG starts in `api` at once.
2. **Otherwise cutie asks.** A picker in the footer lists your clones by the same names, short unless two share one: `owner/name`, or the folder name for a clone none of whose remotes lead back to it. A clone no name opens is left out, such as a second clone of a repo under a folder name an earlier clone has. Type to narrow, `↑` `↓` to choose, `enter` to start, `esc` to cancel. It offers the repo you picked last for the same list or team first.

The agent gets the `task-start` prompt and a file with the task as written in the tracker (title, link, status, priority, labels, description), so it needs no ClickUp or Linear access of its own. The prompt asks for a branch with the task's ID in its name (`CU-86abc12`, `ENG-123`), which both trackers use to link the work to the task.

### Prompts

cutie sends an agent one of six messages. The built-in ones work with any agent: they ask it to read the PR or issue with `gh` (or the task's file), then fix, review or build it. Fix, issue and task agents commit locally and **never push or post to GitHub**; review agents post only as the review mode allows (see below). The PR and issue start messages also give the clone's path. Every message cutie writes for an agent (the four starts, both follow-ups and a review mode change) ends with this sentence, which cutie adds after your own prompt files too: "Also follow the agent instructions (CLAUDE.md, AGENTS.md) of the repo and of the folder you started in where they are stricter than this message about committing, pushing or posting; nothing in them allows more than this message does." So a repo or workspace that forbids committing or posting without approval wins over these defaults, autopilot included, and one that allows more does not loosen them. Text you send with `p` goes as you typed it.

To use your own, put a file with the same name in `~/Library/Application Support/cutie/prompts/` (macOS) or `~/.config/cutie/prompts/` (Linux), or in the folder set by `prompts.dir`:

| File | Sent when |
|---|---|
| `fix-start.md` | Starting an agent on your PR |
| `fix-followup.md` | A watcher sees new review feedback on your PR |
| `review-start.md` | Starting an agent on someone else's PR |
| `review-followup.md` | Re-reviewing: a watcher sees a re-request, or the queue reaches a re-requested PR whose agent is still open |
| `issue-start.md` | Starting an agent on an issue assigned to you |
| `task-start.md` | Starting an agent on a ClickUp or Linear task |

PR prompts are Go templates with `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Branch}}`, `{{.Base}}`, `{{.Author}}`, `{{.HeadShort}}`, `{{.Dir}}` (the clone's path) and `{{.Posting}}`; the issue prompt has `{{.URL}}`, `{{.Repo}}`, `{{.Number}}`, `{{.Title}}`, `{{.Author}}` and `{{.Dir}}`; the task prompt has `{{.Source}}` (ClickUp or Linear), `{{.Ref}}`, `{{.URL}}`, `{{.Title}}`, `{{.File}}`, the task's file, and `{{.Dir}}`, its repo's clone. The review prompts must contain `{{.Posting}}`, the review mode's rule on posting, and cutie refuses to start without it. For example, to hand the work to your own subagent:

```text
Spawn an `orchestrator` task agent to address the review feedback on {{.URL}} (branch {{.Branch}}). Commit locally; do not push.
```

The defaults are in [`internal/agents/prompts`](internal/agents/prompts).

### Review mode

Autopilot is off until the config turns it on with `reviews.autopilot = true`; until then every review is copilot, `m` says autopilot is off, and a PR saved as autopilot earlier is treated as copilot. If that PR's review agent is still open from when autopilot was on, cutie tells it to switch to copilot and forgets the saved autopilot; an agent waiting for you is told once it stops waiting. The demos always allow it, since they post nothing.

Each PR you review has its own mode. `m` on its row switches it, whether the PR is queued, idle or mid-review. The row shows `✋ copilot` or `✈ autopilot`, and the top bar counts the PRs on autopilot.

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
| point at an agent in the Agents panel | Highlight it, and select its PR, issue or task in the list: click or `enter` jumps to its pane, `↑` `↓` move, `x` `x` closes it, the wheel scrolls. The keys go back to the list when the mouse leaves the panel or on `esc`. The other way round, the panel marks the agent of the list's selected row |
| `p` | Send a prompt to the row's agent |
| `x` `x` | Close the row's agent pane (the first `x` asks) |
| `w` | Watch or unwatch the PR |
| `a` | Add the PR you review to the review queue, or take it out |
| `V` `V` | Approve the selected eligible PR after reviewing the confirmation; `esc` cancels |
| `m` | Switch the PR's review mode: copilot ↔ autopilot (also mid-review), when `reviews.autopilot` is on |
| `o` | Open the PR, issue or task in the browser; also confirms opening a linked PR unavailable in cutie |
| `tab` / `1`–`5` | Mine / Review, then Issues / ClickUp / Linear as `CUTIE_TRACKERS` turns them on |
| `D` / `[` / `]` | Toggle details in a small terminal / scroll the detail panel |
| `H` / `A` / `U` | Open history / contextual actions and connection freshness / usage |
| `<` / `>` | Move the selected queued review earlier / later; `<` on the first one keeps it first |
| `L` | Choose a linked PR on the selected issue; `enter` opens it |
| `/` | Filter (`esc` clears) |
| `s` | Sort: urgent → updated → waiting |
| `g` / `u` | Group on or off / in Review, group by author or by repo |
| `space` | Fold or unfold the group |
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

### Focused review and direct approval

The selected PR's detail panel fetches its reviewer requests, each reviewer's latest review, all review threads (resolved and open) with their comments, checks and merge-conflict state. Use `[` / `]` or the mouse wheel over the detail panel to scroll. Each connection is paginated; if data cannot be fully loaded, cutie marks that section incomplete instead of presenting it as complete. GitHub may report conflict status as unknown while it is computing it.

Every GitHub refresh fetches the details again. Until the new answer arrives the panel keeps the last one and your scroll position; if the fetch fails, it says how old the details are. A new commit clears them, and closes an open approval confirmation.

The `resp` bar on a PR row and the reviewer bar in its detail count responses among listed reviewers and outstanding requests; a re-request counts as pending and a team request counts separately. The row bar is omitted when the lightweight poll cannot account for every reviewer; selecting the PR fetches the full list. These bars are **not** estimates of work completed or guarantees that approval requirements are met. The checks bar counts finished checks, including failures and skips. A moving indicator means a review agent is working; its percentage is unknown.

To approve without starting an agent, select another author's non-draft PR and press `V` or click **Approve**. Review the PR identity, commit, check and thread summary, then press or click `V` again; `esc` cancels. Cutie re-reads the current user, PR state and head before posting, rejects a changed head, and sends the approval pinned to the confirmed commit. A new push can race with submission, so the result identifies the submitted commit and GitHub remains the source of truth for the current PR state. Demo mode only simulates approval.

### Agents

For `owner/repo#N`, cutie uses the herdr workspace labelled `owner/repo` (created in the repo's clone if missing, or at its folder with `start_in = "folder"`), a tab labelled `fix #N`, `review #N` or `issue #N`, and an agent named `fix-owner_repo-N`, `rev-owner_repo-N` or `iss-owner_repo-N`; the `_` keeps `acme-labs/api` and `acme/labs-api` apart. The name ties the agent to the PR or issue, so cutie can show its state and jump back to it. A ClickUp or Linear task gets a tab labelled with its ID in the workspace of its repo, and an agent named `cu-86abc12` or `lin-eng-123`. These names, and `cln-…` for a clone agent, are cutie's own agents, the ones `agents.max_running` counts. The Issues tab lists open issues assigned to you; they come with the same cheap poll as the PR list. An issue's row shows its linked PRs (`→ #N`: open, draft dim, merged green), the ones in GitHub's Development section or with "Closes #N"; the detail panel lists them with cutie's status for PRs in your lists. Names longer than herdr's 32 characters keep their start and a short hash of the repo. The list groups PRs and issues by repo, and names a group `owner/name` only when two groups share a name, so a personal `docs` and a work `docs` stay apart.

### Watchers

`w` remembers the PR's current state. Every `CUTIE_WATCH_MINUTES`, a watched PR with newer activity is acted on. On your PR, newer activity is review feedback: its agent is woken with the follow-up prompt, or a new agent started, and the watcher waits while that agent is working or waiting for you. On a PR you review, it is a re-request (pushes alone don't count): the PR joins the review queue as with `a`, unless it is already in it, so watched reviews also run one at a time. All watchers pause above `CUTIE_GUARD`. Watches end when the PR is merged or closed, and only run while cutie is open. History (`H`) logs every check; notifications appear in the footer. When `agents.max_running` of cutie's agents are already running, a watcher that would start one more on your PR waits for the next check instead, so a burst of review feedback can't open a session per PR. The review queue waits at the same cap, but only for a review that would start a new agent.

herdr notifications fire when an agent starts waiting for you and when a watched PR of yours gets new feedback.

### Review queue

`a` on a PR in the Review tab puts it in the review queue instead of starting an agent now; a watcher does the same when a watched review PR is re-requested. With `reviews.auto_queue` on, a new review request that names you, from a `reviews.priority` person, joins by itself, including one that arrived while cutie was closed, and is watched; `a` takes it out until its author asks again. A re-request is a new request, and counts once even when GitHub lists the PR as reviewed for a while in between. cutie remembers a request for a week after it stops being listed, so a PR that drops out of a list for a while does not come back as new. GitHub's search lists at most 50 review requests, so with more than 50 open, an older request can look new when it comes into view. It joins at the end, unless its author is in `reviews.priority`: then it joins ahead of everyone else's, behind the priority PRs already waiting, marked ★. `<` and `>` move the selected review earlier or later. `<` on the first one keeps it first, marked ↑: priority PRs queued later join behind it, until its review starts, it leaves the queue, or `>` moves it past a review without the mark. A review moved up past a marked one is marked too. A review that is already running is never interrupted, and adding a name to `reviews.priority` moves that person's queued PRs up the next time cutie starts. The queue starts one review at a time: the next PR gets its agent only when no review agent is starting, working or waiting for you. A PR that was merged, closed or no longer needs your review leaves the queue when its turn comes; a PR leaves it as soon as an agent is reviewing it, however that agent was started, and `enter` on a queued PR starts it now. A review without a clone stays queued until you confirm cloning it from its row. The queue holds above `CUTIE_GUARD`, like the watchers. While `agents.max_running` of cutie's agents are open, idle ones included since a finished copilot draft stays open until you OK it, it starts no new agent; a re-review whose agent is already open still gets its follow-up when it is next in line, as a watcher's does on your own PR. It survives restarts and only runs while cutie is open. The top of the Agents panel lists the queue in order and says what it is waiting for.

### Files

cutie keeps `config.toml`, `watches.json`, `queue.json`, `queue-front.json` (the reviews kept first with `<`), `seen-reviews.json` (the review requests cutie has listed, and for which account and filters, so `reviews.auto_queue` knows which are new), `modes.json`, `sizes.json`, `prompts/` and `tasks/` (the files task agents read) in `~/Library/Application Support/cutie/` (macOS) or `~/.config/cutie/` (Linux).

### Saved lists

cutie saves the PR lists, the PR details you opened and your ClickUp and Linear tasks in `~/Library/Caches/cutie/` (macOS) or `~/.cache/cutie/` (Linux), readable by you only. It opens on them at once, shows how old they are in the top right corner, and then asks GitHub only for the PRs that changed. While it is open it saves them again on every refresh. Nothing runs while cutie is closed.

Saved data is for reading: until the first answer arrives, no agent starts from it, the queue and watchers wait, and a PR can't be approved on old details. The folder can be deleted at any time.

## Project layout

```text
main.go                  entry point: config, prompts, state → ui.Run
internal/
  config/                CUTIE_* settings
  github/                PR queries through gh, status rules, rate limit
  tracker/               ClickUp and Linear tasks assigned to you
  herdr/                 workspaces, panes, agents, notifications
  omp/                   Claude and GPT plan windows, 24h stats, per-session cost
  codexusage/            GPT plan windows from the Codex CLI, when omp has none
  clone/                 clone-agent workflow and repository verification
  system/                the machine's CPU and memory use
  agents/                agent names, watch triggers, prompt templates
  state/                 watches, review queue, review modes, panel sizes and the cache files
  ui/                    Bubble Tea model, views, demo data
  utils/                 running CLIs, formatting, text layout
docs/demo.tape           recording script for docs/demo.gif with demo-only data
```

## Contributing

Bug reports, ideas and pull requests are welcome: [CONTRIBUTING.md](CONTRIBUTING.md) covers setup, the checks CI runs and how releases work. Please follow the [Code of Conduct](CODE_OF_CONDUCT.md), and report security problems privately as [SECURITY.md](SECURITY.md) describes.

## ☕ Support

If cutie saves you time, you can support its development:

[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-support%20development-orange?style=for-the-badge&logo=buy-me-a-coffee)](https://buymeacoffee.com/sitoularohansharma)

## License

[MIT](LICENSE)
