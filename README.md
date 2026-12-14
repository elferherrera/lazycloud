# lazycloud

A terminal UI (TUI) for browsing Google Cloud Platform resources — think lazygit/lazydocker, but for GCP. It fetches resources on demand via the GCP APIs, caches them in a local SQLite database, and renders them in browsable tables.

Requires Go 1.27+ and an authenticated `gcloud` CLI. The workloads view additionally requires `kubectl` on your PATH, and its `c` shortcut requires the `SHELL` environment variable to be set to open its interactive shell.

## Installation

### Homebrew (recommended)

On macOS or Linux with [Homebrew](https://brew.sh):

```sh
brew tap elferherrera/tap https://github.com/elferherrera/homebrew-tap
brew install elferherrera/tap/lazycloud
```

The formula covers macOS (Apple Silicon and Intel) and Linux x86_64, pulls the same release binaries as `go install`, and `brew upgrade` picks up new versions: a `v*` tag push builds and tests all platforms, publishes the tarballs with `.sha256` sidecars as a GitHub release, and regenerates the formula in the tap from those sidecars.

### mise

```sh
mise use -g go:github.com/elferherrera/lazycloud
```

### Go

```sh
go install github.com/elferherrera/lazycloud@latest
```

This puts the binary in `$(go env GOPATH)/bin`, so make sure that directory is on your `PATH`.

### Prebuilt binaries

Each release ships `lazycloud-darwin-arm64.tar.gz`, `lazycloud-darwin-x86_64.tar.gz` and `lazycloud-linux-x86_64.tar.gz` with `.sha256` sidecars on the [releases page](https://github.com/elferherrera/lazycloud/releases); unpack and put `lazycloud` on your `PATH`.

## Development

Install [mise](https://mise.jdx.dev/installing-mise.html), then:

```sh
git clone https://github.com/elferherrera/lazycloud.git
cd lazycloud
mise run
```

mise reads the required Go version from `go.mod`, so no manual toolchain setup is needed. Available tasks:

| Command | Description |
|---|---|
| `mise run` | Run the TUI locally (`go run ./cmd/lazycloud`) |
| `mise run build` | Build the binary to `./lazycloud` (`go build ./cmd/lazycloud`) |
| `mise run install` | Install the binary to `GOBIN` (on `PATH`) |
| `mise run test` | Run the tests (`go test ./...`) |
| `mise run vet` | Run `go vet ./...` |
| `mise run check` | Run `vet` and `test` |

Run `mise tasks` to list all tasks.

The canonical entrypoint is `cmd/lazycloud/main.go`, a thin adapter over `pkg/cli.RunEntry`; the module root keeps an identical shim so `go build .` and `go install github.com/elferherrera/lazycloud@latest` keep working. Both `go install github.com/elferherrera/lazycloud@latest` and `go install github.com/elferherrera/lazycloud/cmd/lazycloud@latest` work. New code belongs in `pkg/`, never in either main.

## Configuration files

All lazycloud files live under `~/.config/lazycloud/` (created on first run):

| File | Purpose |
|---|---|
| `cache.db` | SQLite cache of all fetched GCP resources |
| `cache-nebius.db` | SQLite cache for the Nebius cloud, kept separate so switching clouds never mixes data |
| `shortcuts.json` | Numeric shortcut (`1`–`0`) to view mapping; created with defaults on first run |
| `config.yaml` | TUI configuration. `themeName` selects one of the named packs under `themes:`; missing or unknown names fall back to `lazycloud_dark`. `followTerminal: true` hides the theme and color rows and paints the UI with the terminal's own colors (tcell palette names and `default`, so the user's terminal palette governs every color; lazygit and htop defer the same way). Lazycloud ships bundled packs: `lazycloud_dark`, `lazycloud_light`, `monokai`, `dracula`, `nord`, `gruvbox`, `solarized`, `tokyo-night` and `one-dark` (seeded once per bundle generation into `themes:`, hand edits win, deleting one keeps it deleted; drop `bundledThemeSet:` to re-seed). Each pack is a single palette with the 18 color keys: `background`, `labels`, `text`, `borders`, `title`, `shortcutLabels` (falls back to `labels`), `shortcutText` (falls back to `text`), `focus` (falls back to `shortcutLabels`), `statusLabels`, `statusText` (falls back to `text`), `summaryLabels` (falls back to `labels`), `summaryText` (falls back to `text`), `detailLabels`, `detailText` (falls back to `text`), `settingsLabels`, `settingsText` (falls back to `text`), `activeRowText`, `activeRowBackground` (falls back to `text`); status errors/successes and summary errors stay red/green. `default` as a value defers that slot to the terminal's own color. The top-level `theme:` section mirrors the selected pack for hand edits; files older than the pack format migrate on load: two-section packs collapse to the palette their `mode` used (`mode: light` keeps the light section, anything else keeps dark), `theme.mode: system` becomes `followTerminal: true`, and the old `default` pack folds into `lazycloud_dark`. Any tcell color name (e.g. `aqua`, `orange`) or `#rrggbb` hex. Also `shortcuts`, `autoupdate` and `infobar` sections for the numeric shortcuts, stale-cache refresh and the shortcut bar, and a top-level `cloud:` key that persists the active cloud for the TUI (`cloud use` and `:cloud <name>` write it) |
| `last_project.json` | Last selected project, restored on startup |
| `lazycloud.log` | Usage / fetch error log |

## Shortcuts

Press `?` inside the TUI for the always up-to-date help overlay.

### Global

| Key | Action |
|---|---|
| `q` / `Ctrl-C` | Quit |
| `:` | Command mode (e.g. `:vms`, `:sort asc name`, or type an IP address to jump to it) |
| `/` | Filter the current list (see [Filtering](#filtering)) |
| `Ctrl-/` / `:search` | Search side panel across every view and project (see [Search](#search)) |
| `u` | Refresh view (re-fetch from the GCP API and update the cache) |
| `U` | Refresh every view of the current project, one after another (the status bar shows the view being fetched) |
| `C` | Switch cloud: opens the cloud picker overlay, one row per registered cloud with the active marker, its source and cache file. Enter switches through the same path as `:cloud <name>` (cache swap, view reset, persistence), Enter on the active row just closes, Esc cancels |
| `y` | Copy focused row (JSON) to clipboard |
| `v` | Show focused row details |
| `G` | Relations graph for the focused row (depth-1 neighbors, from cache; `:graph` also works) |
| `f` | Full relations graph for the focused row (depth walk to the node budget; `:graph full` also works) |
| `g` | Open focused resource in the active cloud console (GCP deep link, otherwise the provider console home) |
| `a` | Toggle all-projects view |
| `space` | Projects view with the filter ready to type |
| `b` | Back to the previous view (any view you navigated from) |
| `F1` | Open the settings panel: follow terminal (hides every theme and color row and paints with the terminal's own palette), theme selection (cycles the named packs, `Save theme as` copies the pack under a typed name, the delete button drops custom packs), shortcut bar, auto update, the config file path, and the 18 colors of the active palette as live swatches. Up/down arrows cycle the color list, hex and tcell names type directly, changes preview live and save on close. The focused row carries a `▸` marker and the accent `focus` color, and the terminal caret turns into a steady accent block while the panel is open |
| `?` | Toggle help overlay |
| `Esc` | Dismiss overlay / leave filter or command mode |

### View switching (numeric, remappable via `shortcuts.json`)

| Key | View |
|---|---|
| `1` | Projects |
| `2` | VMs |
| `3` | Storage buckets |
| `4` | Service accounts |
| `5` | IP addresses |
| `6` | VPCs and subnets |
| `7` | Load balancers |
| `8` | Kubernetes clusters |
| `9` | Routes |
| `0` | Firewall rules |

### View switching (command mode)

| Command | View |
|---|---|
| `:projects` | Projects |
| `:vms` | VMs |
| `:buckets` | Storage buckets |
| `:accounts` / `:sa` | Service accounts |
| `:ips` | IP addresses (a raw IP like `:10.0.0.5` jumps here too) |
| `:networks` / `:vpcs` | VPCs and subnets |
| `:lbs` / `:loadbalancers` | Load balancers |
| `:clusters` / `:gke` | Kubernetes clusters |
| `:routes` | Routes |
| `:firewalls` | Firewall rules |
| `:dns` / `:zones` | DNS zones |
| `:routers` / `:cloud-routers` | Cloud routers |
| `:vpns` / `:vpn` | VPN gateways |
| `:igs` / `:instance-groups` | Instance groups |

### Commands (command mode)

Anything with arguments or not matching a view name is treated as a command; unknown commands report an error in the status bar.

| Command | Effect |
|---|---|
| `:sort asc <column>` / `:sort desc <column>` | Sort the currently visible rows by a column (the active filter, if any, stays active). The column name matches the view headers case-insensitively, spaces allowed (e.g. `:sort asc name`, `:sort desc machine type`) |
| `:write <file>` | Write the currently visible rows to a file in the current folder: `*.csv` writes the table (headers + visible columns), `*.json` / `*.yaml` write the full resource details of every visible element |
| `:graph [full]` | Relations graph for the selected row: neighbors by default, `full` walks the graph up to the node budget (kinds never fetched are named in a footer) |
| `:cloud` | Open the cloud picker overlay (same as `C`): one row per registered cloud, the active one marked with where it resolved from (`flag`, `env`, `config`, `default`, or `session` after a switch) and the cache file each cloud uses, with the resolution order in the footer |
| `:cloud <name>` | Switch the active cloud: opens the cloud's cache, rebinds the views, resets state to the projects view. Views only GCP fetchers back (firewalls, peerings, load balancers, DNS, and friends) refuse to open on other clouds with a yellow notice instead of showing foreign data; `:cloud gcp` switches back |

### Context-sensitive

| Key | Action | Available in |
|---|---|---|
| `Enter` | Open details overlay for the focused row | everywhere |
| `w` | Show workloads for the focused cluster | clusters views |
| `n` | Show node pools for the focused cluster | clusters views |
| `m` | Show VMs for the focused node pool | node pools view |
| `m` | Show VMs for the focused instance group | instance groups views |
| `c` | Fetch cluster credentials (`gcloud container clusters get-credentials`) | clusters views |
| `c` | Show next-hop chart (rendered mermaid) for focused route; an IP next hop is matched against cached VMs and load balancers, and load balancers continue into their backend services and groups | routes views |
| `c` | Find the kubeconfig context whose name matches the focused row's cluster (via `kubectl config get-contexts`; gcloud names contexts `gke_<project>_<location>_<cluster>`) and set its namespace (`kubectl config set-context <context> --namespace <namespace>`), then open an interactive shell; exiting the shell returns to lazycloud — requires the `SHELL` environment variable to be set | workloads view |
| `d` | Show DNS records for the focused zone | DNS zones views |
| `b` | Back to the previous view | workloads / DNS records / node pools views |
| `e` | Open workload events in GCP Console | workloads view |
| `l` | Open logs in Logs Explorer | VM / clusters / node pools / workloads views |
| `s` | SSH to VM via IAP | VM views |
| `r` | Restore last deleted project | projects view |
| `x` | Delete project from cache | projects view |

### Shortcut bar

A one-line bar above the status bar shows the keys available in the current view: panel-specific keys first, then the global ones (`u U C y v g ? q : / a space b F1`), fitted to the terminal width. When the terminal is too narrow to show everything it ends with `+N more in ?`, and the full list always lives in the `?` help overlay.

Two ways to tune it: `F1` in the settings panel toggles it (`Shortcut bar`), or set `infobar.show_shortcuts: false` in `config.yaml`. `infobar.sort_order` picks the order: `current` (panel keys first, then globals, the default) or `alphabetical` (every key by name).

## Search

Press `Ctrl-/` or run `:search` to open a search side panel that searches every indexed view across every project. `/` stays the per-view filter.

The index is built over the local cache in the background, most-used views first (VMs, IPs, VPCs, buckets, ...), so results appear progressively while the rest indexes. Views with nothing cached are pulled from the GCP API in the background while the search is open, and results keep updating as the data arrives.

Results group by resource kind, and each group lists its projects as indented subrows with per-project match counts. Moving the selector previews in the main view: a kind header switches the main panel to that resource with the query as the live filter, and a project subrow also adds the project to the filter.

| Key | Action |
|---|---|
| type | Live results, rows capped at 100 per kind (the header shows `Kind (N)` with the total) |
| `Tab` | Toggle focus between the panel and the main view (the panel border highlights while focused) |
| `Enter` | Land the previewed view and filter, keeping the panel open as the sidebar |
| `Esc` | Close the search (the query is kept for the next open) |

Terms work like the filter: space-separated substrings, all of which must match, `-x` excludes. Matching is case-insensitive across the whole row.

## Filtering

Press `/` to filter the current list. Matching is case-insensitive and the list repaints on every keystroke.

| Term | Matches |
|---|---|
| `web` | any row with a cell containing `web` (substring across all columns) |
| `web - staging - canary` | `web`, excluding rows matching `staging` or `canary` |
| `Labels env=prod` | rows whose labels contain the `env=prod` pair |
| `Labels.env prod` | rows whose `env` label contains `prod` |
| `ServiceAccounts.*.Email vm-sa` | rows with any service account whose email contains `vm-sa` |
| `DataDisks.*.SizeGB 100` | rows with any data disk whose size contains `100` |
| `web + running` | rows matching both `web` and `running` |
| `europe - Labels env=prod` | `europe`, excluding rows labeled `env=prod` |

A term is a **detail filter** when its first token (before the first space) is a field path of the view's resource: it matches only that field, not the visible cells. Paths are `.`-separated, descend lists with `*` (any element), and reach map values via their key (`Labels.env`). Field names are case-insensitive with a singular/plural alias (`ServiceAccount` ≡ `ServiceAccounts`), and if the first token is not a valid field path the whole term falls back to a plain substring match.

A `+ ` followed by a space starts an **include term**: a row is only shown when it matches every include term, so `web + running` requires both (`Labels env=prod + running` combines detail and plain includes too). Terms can be combined with `- ` exclusions (`europe + running - other`). A `+` without a following space is matched literally, like a substring.

`Tab` completes and cycles detail paths: a partial path completes to the full one (`Servi` → `ServiceAccounts`), further presses rotate through every available path of the view, and text that matches no path gets the first path prepended. `Backtab` cycles backwards. `Enter` applies the filter and returns focus to the table (press `/` again to narrow further within the visible rows); `Esc` clears the filter.

## Command line

Running `lazycloud` with no arguments still opens the TUI. Passing a subcommand runs the same views as an agent-friendly CLI instead: it reads the same cache, refreshes with the same fetchers, and prints snake_case JSON by default.

```
lazycloud list <resource> [--cloud <name>] [--project <id>] [--json|--yaml|--table|--ndjson] [--refresh]
lazycloud get <resource> <selector...> [--json|--yaml|--table|--ndjson]
lazycloud projects            # shortcut: lazycloud list projects
lazycloud resources           # the valid resource names
lazycloud cloud [list]        # the registered clouds, the active one marked, its cache path, and the source it resolved from (flag, env, config, default)
lazycloud cloud use <name>    # persist the active cloud to config.yaml; the TUI and flagless CLI invocations pick it up on the next run
lazycloud --help              # the full CLI surface: subcommands, flags, resources, selectors
lazycloud skill install [--path <dir>]
```

Resources: `projects`, `vms`, `disks`, `clusters`, `networks`, `buckets`, `serviceaccounts` (`sa`), `iam`. Singular aliases work (`lazycloud get vm ...`).

Selectors: `project` for projects, `project/name` or `project/zone/name` for VMs and disks (the short form fits clouds without zones), `project/name` for clusters, buckets, and VPCs, `project/region/name` for subnets, `project/email` for service accounts, `project/member/role` for IAM bindings (the role keeps its slashes).

Examples:

```
$ lazycloud list vms --project my-prod --refresh
[{"project_id":"my-prod","name":"api-01","zone":"europe-west1-b",...}]

$ lazycloud get vm my-prod/europe-west1-b/api-01
{"project_id":"my-prod","name":"api-01","zone":"europe-west1-b",...}

$ lazycloud list clusters --project my-prod --table
Name        Location      Status    Version  Node Pools   Created             Updated
cluster-01  europe-west1  RUNNING   1.31     pool-1 (+1)  2026-01-01 00:00    2026-01-02 10:00
```

Behavior:

- Output formats: `--json` (default, compact array), `--ndjson` (one object per line), `--yaml`, `--table` (the same columns as the TUI view).
- Keys are snake_case; map keys like VM labels pass through untouched.
- `--project <id>` scopes one project; without it (and without `LAZYCLOUD_PROJECT`) the list covers every project in the cache. `--refresh` re-fetches from the selected cloud first, like the TUI's `u` key, and records the view update so the TUI's staleness display stays accurate. The global `projects` resource rejects a project scope (`--project` or `LAZYCLOUD_PROJECT`) with a usage error instead of ignoring it. A repeated `--project` keeps the last value.
- When a refresh covers several projects and some fail, the refreshed projects still print on stdout, each failure is reported on stderr, and the exit code is `3`.
- `--cloud <name>` selects the provider from the registry in `pkg/cloud` (today: `gcp`, `nebius`); `gcp` is the default and `LAZYCLOUD_CLOUD` fills the flag when absent. The bare `lazycloud` TUI honours the same chain: `--cloud` flag, then `LAZYCLOUD_CLOUD`, then the `cloud:` key `lazycloud cloud use` wrote, then `gcp`; inside the TUI, `C` or `:cloud` opens the cloud picker and `:cloud <name>` switches directly. Each cloud uses its own cache file (`cache.db` for GCP, `cache-nebius.db` for Nebius), so switching clouds never mixes data. The Nebius provider talks gRPC through the `nebius` Go SDK; the token comes from `NEBIUS_IAM_TOKEN` or the `nebius` CLI (`nebius iam get-access-token`). Design notes: [docs/nebius-support-proposal.md](docs/nebius-support-proposal.md).
- `skill install` writes the lazycloud agent skill (a compressed SKILL.md teaching an agent the CLI grammar, selectors, exit codes, and investigation recipes, including the Nebius setup) to `<dir>/lazycloud/SKILL.md`. `<dir>` resolves from `--path` first, then `LAZYCLOUD_SKILLS_DIR`, then `~/.agents/skills`. An explicit `--path` never consults the environment. Re-running overwrites, so an update is the same command; the installed path prints on stdout. Directories are created as needed; write failures exit `3` with the reason on stderr.
- Unscoped `--table` output prints the TUI's all-projects columns, including the trailing Project column; a scoped `--table` prints the per-project view's columns.
- stdout is data only; warnings and diagnostics go to stderr.
- Exit codes: `0` ok (empty result is `[]`), `1` usage, `2` not found, `3` infrastructure (cache, auth, quota, API).

`skill install` behaves the same as the other subcommands for diagnostics: the path is data on stdout, errors and usage messages go to stderr, and the same exit codes apply. `lazycloud skill` alone or with an unknown subcommand is a usage error.

Design rationale: [docs/agent-cli-proposal.md](docs/agent-cli-proposal.md).
