# Security policy

## Supported versions

This fork follows upstream cutie's releases: a security fix reaches it when that release is merged in and cutie is rebuilt, as **Updating** in the [README](README.md#updating) describes. Upstream's `go install` and release binaries install upstream cutie, not this fork.

## Reporting a vulnerability

Please **don't open a public issue**. Report it privately through GitHub instead. A problem in upstream cutie's code goes to upstream: [Security → Report a vulnerability](https://github.com/rohansharmasitoula/cutie/security/advisories/new). One in this fork's own changes goes to this repository's owner privately: **Security → Report a vulnerability**, when they have turned it on.

Include what you found, how to reproduce it and what an attacker could do with it. You'll get a reply within a week; once a fix is released, the advisory is published with credit to you unless you'd rather stay anonymous.

## Scope

cutie runs `gh`, herdr and omp on your machine with your own credentials, and sends prompts to coding agents that can commit and, in review autopilot, post to GitHub. Issues worth reporting include anything that lets PR content (titles, comments, branch names) run commands, change what a prompt tells an agent to do, or make an agent post or push when its mode says it shouldn't.
