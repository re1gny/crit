---
name: install-build
description: Install this checkout as the `crit` command and the crit Claude Code plugin. Use after changing crit's code, after merging upstream changes into a fork, or when setting up a machine.
---

# Install a build of this checkout

The build replaces any packaged crit: the `crit` command runs it, and Claude Code loads the crit plugin (skills, `crit plan-hook`) from this repository's `origin`.

## First time on a machine

1. `mise install` (Go and Node from `mise.toml`).
2. Keep this build the only `crit` on PATH: uninstall a packaged one (`brew uninstall crit`), then check `which -a crit` after the first install.
3. Point Claude Code's crit marketplace at `origin`: `claude plugin marketplace remove crit` if one exists, then `claude plugin marketplace add "$(git remote get-url origin)"` and `claude plugin install crit@crit`.
4. Set `"no_update_check": true` in the global config (`crit check` prints its path): upstream releases are not updates of this build.

## Install

1. To take upstream changes into a fork: `git fetch upstream && git merge upstream/main`.
2. `make build VERSION=$(git describe --tags | sed 's/^v//')`, then `install -m 755 crit ~/.local/bin/crit` (or another PATH directory that comes before any other crit), then `crit stop --all`: a running daemon keeps serving the build that started it.
3. If `integrations/claude-code/` changed, bump `version` in its `.claude-plugin/plugin.json` and run `go generate ./...`: Claude Code keeps an installed plugin until its version changes.
4. `git push origin main`, then `claude plugin update crit@crit`: the plugin is read from the pushed branch.
