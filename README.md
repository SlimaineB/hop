<div align="center">

# hop

**Find the right pod, VM, repository, package, or ticket. Open it without leaving the terminal.**

A modular cockpit over Kubernetes clusters, SSH inventory, local/SSH files, S3
buckets, local Git repositories, container registries, Docker/Podman containers,
browser shortcuts, and Jira/GitLab-style tickets.
Unified TUI and local web UI, live watch, time ranges, pod topology, node info,
Grafana / Loki / Mimir links, VM checks, SSH access, and opt-in command plugins.

`Go` · `client-go` · `Bubble Tea` · `Cobra`

</div>

---

`hop` is a single binary that keeps you from juggling Kubernetes contexts.
It lists pods across all your clusters in parallel, ranks them by relevance, and
lets you immediately open logs, metrics, k9s, the pod page, or node details.
Add the `vm` selector to search local SSH/config hosts, explicit `servers`
entries and live cloud VMs instead, run HTTP/SSH checks, or open a shell.
`hop issue OPS-123` opens a ticket, and `hop issue new` creates one without
choosing an implementation flag.

No daemon, no fzf, no copy-pasting pod names, SSH hosts, or ticket keys.

## What `hop` does

| Feature | Detail |
|---|---|
| Multi-cluster search | Scopes to the active hop context (optional env filter), then queries contexts in parallel |
| Fuzzy search | Free-form terms, tag filters, relevance score |
| Time range | `12h 14h`, `-2h`, `from:… to:…` for logs and metrics |
| TUI | List, pod preview, node info, keyboard actions |
| Kubernetes dashboard | Fleet KPIs, env/app/cluster/namespace health, nodes, triage |
| Server dashboard | Inventory, HTTP/SSH/ping/TCP checks, memory, disk, failed units |
| Local web UI | Cockpit orbit, global palette, pod page, node, events, YAML |
| Actions | k9s, logs, describe, node, browser, clipboard |
| Observability | Grafana, Loki, and Mimir templates per workspace |
| VM inventory | Discovers `~/.ssh/config` hosts, `servers` entries and live cloud VMs (EC2) |
| VM checks | HTTP metrics/health, ping, TCP ports, uptime, load, memory, disk, failed units |
| Diagnostics | Deterministic pod, VM and app findings with parallel custom probes |
| Attention queue | Unified triage across unhealthy pods, apps and servers with severity, age and direct actions |
| Doctor | `hop doctor` validates config, kubeconfigs, SSH, Git, containers, files, S3, providers and app probes; `--online` tests live connectivity and permissions |
| SSH | Copy the SSH command or open an interactive session |
| Pod topology | Ingress, Service, EndpointSlice, Pod, owner chain, PVC, Node |
| Browser shortcuts | `hop link jira` opens configured links by keyword |
| Aliases | `hop alias restart-api` runs a configured command or opens a link; icons, copy and direct execution in the TUI/web palette |
| Issue providers | Open/search/create Jira, GitLab, GitHub and Bitbucket tickets, extensible providers |
| Local containers | Search Docker/Podman containers, logs, shell, inspect, stats |
| Local files | List local and SSH sources in parallel, copy files, serve directories over HTTP |
| S3 buckets | List buckets and objects via the AWS SDK (no CLI needed), copy objects, browse buckets over HTTP |
| Demo mode | Full synthetic cockpit without Kubernetes, Jira, GitLab, Docker or SSH |
| Feature toggles | Disable pods, servers, files, S3, containers, repos, images, packages, tickets or shortcuts |
| Cockpit search | Global palette plus dedicated pod, VM, files/S3, container, repo, package and ticket pages |
| Git repositories | Discovers repos, branches, commits, dirty state, ahead/behind |
| Remote repos | Search GitLab, GitHub and Bitbucket projects/groups in `hop git` and `/git`, show `cloned`/`not cloned` plus the local or planned clone path, clone from the UI or TUI |
| Code stats | Count code, comment and blank lines by language for each local checkout |
| Git links | GitHub / GitLab / Bitbucket repo, branch, commit, PR/MR and new-PR/MR links |
| Images | GHCR, GitLab and Docker registry images with live tags |
| Packages | Python, npm, Maven and Gradle dependencies in local projects |
| Live watch | Polls local snapshots while the TUI is open |
| Plugins | External command sources with a JSON contract, toggleable per source |
| Cache | In-memory and on-disk snapshots for repeated searches |

## Preview

```text
$ hop pod poddy ns:poddy-system 12h 14h --table

logs/metrics range: 12:00 → 14:00
SCORE  POD                          NAMESPACE      CONTEXT  ENV  STATUS   AGE  NODE
99%    poddy-postgres-0             poddy-system   default   -    Running  1d   slim
99%    poddy-netmon-b4csk           poddy-system   default   -    Running  15h  slim
99%    poddy-headscale-8659df7bc9   poddy-system   default   -    Running  3h   slim
```

With no arguments in a terminal, `hop` opens the cockpit shell (pods, VMs, apps,
links, files, S3, logins and more). Without a terminal it serves the web UI.
With arguments, it opens the TUI when stdin and stdout are terminals;
otherwise it prints a table.

## Installation

Requirements:

- Go 1.25 or newer;
- `kubectl` for `describe`, `logs`, and `node` actions;
- `k9s` is optional;
- Grafana / Loki / Mimir are optional, but required for links.

From source:

```bash
go build -trimpath -o hop ./cmd/hop
install -m 0755 hop ~/.local/bin/hop
```

Or directly:

```bash
go install ./cmd/hop
```

Verify:

```bash
hop version
hop contexts
```

## Quick start

```bash
# Unified cockpit TUI (live watch on)
hop all

# Focus one source with a selector
hop all git hop
hop all pkg nginx
hop all vm myapp

# Full demo: synthetic data, no external dependencies
hop demo

# Cockpit shell in a terminal, otherwise the web cockpit
hop
hop web

# Pod TUI
hop pod poddy

# Name + namespace + time range
hop pod poddy ns:poddy-system 12h 14h

# Free-form tag: prod matches env, context, name, etc.
hop pod api prod -2h

# VMs only
hop vm myapp uat

# Diagnostics
hop diag pod payments-api
hop diag vm prod-api-01
hop diag apps
hop diag app checkout-api
hop app checkout-api
hop app --json
hop diag pod payments-api --json
hop doctor             # offline config and integration checks
hop doctor --online    # also test clusters, SSH, containers, S3, providers and apps

# Non-interactive output
hop pod api ns:apps 12h 14h --plain
hop search api ns:apps 12h 14h --plain
hop vm myapp uat --table

# Repositories, images and packages
hop git hop
hop git --links
hop pkg nginx
hop deps react

# Local Docker/Podman containers
hop ctr
hop ctr --running
hop ctr logs hop-lab-jira-1 -n 50

# Files: local, SSH and S3
hop files
hop files serve ./site --open

# S3 buckets: all AWS profiles by default
hop s3
hop s3 profiles
hop s3 ls prod:artifacts
hop s3 serve prod:artifacts --open

# Features: inspect and toggle without deleting config
hop features
hop features disable tickets pods
hop features enable git
hop features --json

# Browser shortcuts by keyword
hop link grafana
hop link ticket

# Tickets: open by key, search, or create
hop issue                     # ticket manager TUI
hop issue OPS-123
hop issue "checkout timeout"
hop issue new "Pod api crashloop" --from-pod api-123
```

Term order does not matter:

```bash
hop 12h api ns:apps 14h
hop ns:apps api 14h 12h
```

## Demo mode

`hop demo` launches the web UI with synthetic data and no external dependencies.
It is useful for screenshots, onboarding, and sales demos:

```bash
hop demo
hop demo --no-open --port 8088
hop demo --contexts 1            # classic single-context demo
hop demo --tui                   # unified cockpit TUI with the same data
hop demo --tui=vm                # VM TUI; localhost shows online
hop demo --tui --hop-context beta
```

By default the demo exposes two hop contexts, `acme` and `beta`, so the context
selector and the per-context Kubernetes context picker can be tried locally.
`beta` is staging-only and starts with `demo-prod` excluded, so switching hop
contexts visibly changes the pods, servers and shortcuts. Saving the Kubernetes
context selection from `/kubernetes` → **Configure** rebuilds that demo context
on the next request.

The demo includes 12 pods across prod/staging, dashboard metrics, pod details,
logs, stats, 7 VMs (including a reachable `localhost` entry), 13 sample
applications with links, icons, VMs, Kubernetes targets, credentials and
dependencies, 5 containers, 5 repositories, 5 images, 8 package dependencies,
5 tickets and 5 shortcuts. It never connects to Kubernetes, Jira, GitLab, Docker,
Podman or SSH; loopback machine checks only run local shell commands.

`--tui` opens the unified cockpit TUI instead of the web UI, and `--tui=vm`
opens the VM TUI directly. Both use the same synthetic inventory, so the
`localhost` VM shows an online status and real local machine details (CPU,
memory, disk) because loopback machine checks run locally; press `d` in the VM
TUI to open the full details view.

## Search

Free-form terms are fuzzy-matched against pod names, namespaces, contexts,
clusters, environments, owners, nodes, containers, images, and labels.

Filters are exact and combine with free-form terms.

| Filter | Aliases | Example |
|---|---|---|
| `pod:` | `name:` | `pod:api` |
| `namespace:` | `ns:` | `ns:apps` |
| `context:` | `ctx:` | `ctx:prod-*` |
| `cluster:` | | `cluster:eu-west-1` |
| `env:` | `environment:` | `env:prod` |
| `owner:` | `workload:`, `deploy:` | `owner:api` |
| `node:` | | `node:ip-10-0-1-2` |
| `label:` | `labels:`, `lbl:` | `label:app=api` |
| `container:` | | `container:sidecar` |
| `image:` | | `image:nginx` |
| `phase:` | `status:` | `phase:Running` |
| `server:` | `servers:`, `srv:` | `server:sup-uat` |
| `tag:` | `tags:` | `tag:prod` |
| `host:` | `hostname:` | `host:10.0.0.12` |
| `user:` | | `user:deploy` |
| `ssh:` | | `ssh:sup-uat-01` |

Filters support globs (`*`, `?`, `[...]`) and negation with `!` inside the
value:

```bash
hop api 'ns:prod-*' 'phase:!Running'
hop 'label:app=api' 'env:!dev'
```

Multiple `label:`, `container:`, `image:`, and `tag:` filters are combined with
**AND**. For other filter types, multiple values are combined with **OR**.

Pod search covers every context in the active hop context by default. The
environment is an optional filter: use `--env prod`, `env:prod`, or a standalone
term matching a configured environment (`hop api prod`). The list defaults to
`dev`, `uat`, `prod` and is configurable with `kube.environments`. Use
`--env all` to explicitly clear the filter.

In VM mode, `name:` is treated as `server:`. Free-form VM terms must all match
at least one field. The `vm`/`vms` selector is removed before matching. Search
fields are the server name, SSH alias, host, user, environment, and tags.

## VMs and SSH

`hop vm [terms...]` searches the VM inventory (SSH/config hosts, explicit
`servers` and live cloud providers) and skips Kubernetes entirely. The legacy
form `hop myapp uat vm` also works: the `vm` term is a selector, not a filter.

```bash
hop vm myapp uat      # TUI in a terminal, table otherwise
hop vm myapp uat --table
hop vm myapp uat --check
hop vm myapp uat --json
hop myapp uat vm      # legacy selector form
hop server sup-uat-01       # one server, with details
hop server sup-uat-01 --check --json
hop ssh sup-uat-01          # interactive SSH
hop ssh sup-uat-01 uptime   # run a remote command
```

In the VM TUI: visible rows are checked automatically so the list shows a
colored up/warn/down marker and the preview shows the status, timestamp and
probe details. `c` re-runs the selected check, `d` opens a full-width,
scrollable details view (machine CPU/load/memory/disk/uptime, network ports,
HTTP probes, SSH), `s` opens SSH, `t` opens live diagnostics, `enter` opens the
server in the cockpit web view, `a` adds a VM, `e` edits the selected VM, `D`
deletes it after confirmation, `y` copies the SSH command, `/` edits the search,
`?` shows help.
Like the pod TUI, editing the query filters results live; `r` reloads the
inventory and clears cached statuses. `hop settings` (also reachable from the
main menu) edits every config option in one TUI. The web UI exposes the same
schema through `/config` for general settings and through each inventory page's
**Configure** panel for page-specific entries.

To try the status markers and machine details locally, add a loopback host:

```yaml
servers:
  - name: localhost
    host: 127.0.0.1
    network_checks: true
    ssh_checks: true
```

In the diagnostics TUI, `1`-`9` opens local log files and streams remote app
logs over SSH when the app or component has a `server:` set. For loopback hosts
(`localhost`, `127.0.0.0/8`, `::1`) machine checks run
locally with `sh` instead of SSH, so `hop vm localhost` shows real CPU, load,
memory, disk and uptime without an SSH server. The `hop demo` inventory already
includes this entry.

## Diagnostics

`hop diag` runs deterministic checks over the data hop already collects. It does
not call an external AI service.

```bash
hop diag pod payments-api
hop diag pod payments-api ns:payments --json
hop diag vm prod-api-01
hop diag server prod-api-01 --json
hop diag apps             # TUI in a terminal, table when piped
hop diag apps --table     # force the severity-ordered table
hop diag apps --tui       # force the live TUI
hop diag app checkout-api
hop diag app checkout-api --tui
hop diag apps --json
```

Pod diagnostics cover phase and readiness, container reasons, restart counts,
conditions, warning events, QoS, node readiness, live memory versus limits, and
related resources from the topology (Service, EndpointSlice, Ingress, PVC). VM
diagnostics cover SSH/machine reachability, load per CPU, memory, disk, failed
systemd units, health/metrics HTTP endpoints, ICMP/TCP reachability and closed
ports.

Each report has a verdict (`critical`, `warning`, `info`), a summary and sorted
findings with evidence and a suggested next step. By default `hop diag pod`
requires a unique match; use `--first` to diagnose the top result. The web UI
shows the same reports in the pod **Diagnosis** tab, as a card on the server
page, and on `/diagnostics` for applications. `/attention` merges those reports
with unhealthy pods and server checks into one triage queue.

`hop doctor` is the onboarding and support check. Without flags it stays
offline: it validates the config path, kubeconfigs and contexts, SSH inventory,
git roots, container binaries, file sources, S3 profiles, issue providers,
diagnostic definitions and app probes. `--online` additionally lists one pod per
Kubernetes context, checks SSH reachability and failed units, queries
Docker/Podman, lists S3 buckets, searches each ticket provider and runs app
probes. Each check prints `OK`, `WARN`, `ERR` or `SKIP`, a hint, and the command
exits non-zero only when a check reports an error.

### Application probes

Applications are onboarded in the config with a port, health URL and/or log
path. hop derives the common probes, then adds your explicit ones. All apps and
all probes run in parallel goroutines; the summary is sorted by severity.

`icon` is optional and free-form: an emoji, short text, or an image URL. It is
shown by `hop app`, the app TUI, the web diagnostics page and the cockpit orbit.

```yaml
apps:
  - name: checkout-api
    icon: "🛒"
    env: prod
    host: 127.0.0.1
    port: 8080
    server: prod-api                     # connection name; empty = local hop host
    health_url: "http://127.0.0.1:8080/healthz"
    health_type: http                    # http (default) or tcp
    health_status: [200, 204]            # accepted HTTP codes, defaults to 200-399
    metrics_url: "http://127.0.0.1:8080/metrics"
    log_path: /var/log/checkout/app.log    # file or glob such as /tmp/checkout-*.log
    log_pattern: '(?i)\b(error|exception|fatal|panic)\b'
    log_since: 15m
    components:                          # optional runtime parts, each with its own port/logs
      - name: worker
        title: Checkout worker
        host: 127.0.0.1
        port: 9090
        server: prod-worker              # inherit app server or override per component
        health_type: tcp                 # only check that the port accepts TCP
        log_path: /var/log/checkout/worker-*.log
        servers: [prod-worker-01]
        kubernetes:
          - context: prod-eu
            namespace: payments
            query: checkout-worker
    version_url: "http://127.0.0.1:8080/version"  # JSON {version} or plain text
    version_command: "checkout-api --version"
    servers: [prod-api-01, prod-api-02]  # VMs shown in the app portal
    kubernetes:                          # pods shown in the app portal
      - context: prod-eu
        namespace: payments
        query: checkout-api              # optional, defaults to the app name
    commands:                            # runnable buttons in the web app portal
      - name: Restart worker
        description: Restart the background worker
        command: "systemctl restart checkout-worker"
        server: prod-worker              # run over SSH; empty = local
        confirm: true                    # require confirmation before running
        timeout: 30s
    links:
      - name: ui
        url: "http://{host}:{port}"
        credentials:                     # resolved on click, never preloaded
          - name: admin
            value: env:CHECKOUT_ADMIN_PASSWORD
            secret: true
          - name: api token
            value: "$(aws secretsmanager get-secret-value --secret-id checkout --query SecretString --output text)"
            field: api_token              # JSON key or nested data.token
            secret: true
      - name: swagger
        kind: swagger
        url: "http://{host}:{port}/swagger"
      - name: repo
        kind: repo
        url: "https://gitlab.example.com/acme/checkout-api"
    probes:
      - id: queue
        title: Worker queue
        type: command
        command: "systemctl is-active checkout-worker"
        server: prod-worker              # HTTP/TCP/log/command probes accept server
        severity: critical
        timeout: 3s
        expect:
          exit_code: 0
        remedy: "Restart checkout-worker and check its logs."
```

Probe types: `http`, `tcp`, `log`, `command`. Derived probes use the ids
`health`, `metrics`, `port` and `logs`; an explicit probe with the same id
overrides the derived one. Component probes are prefixed with the component
name, for example `worker-port` or `worker-logs`. With an empty `server`, probes
run on the hop host. Set `server` to a server or connection name to run HTTP,
TCP, log and command probes from that VM over SSH; the remote target keeps
`127.0.0.1` meaningful for services bound to loopback. Command probes run
through the remote shell, or `sh -c` locally.

HTTP health checks accept `200-399` by default. Set `health_status` to a code
or list of codes (`health_status: 401` or `health_status: [200, 204, 401]`) to
accept non-standard responses. Set `health_type: tcp` to check only that the
health port is open. Explicit HTTP probes can use `expect.status_codes` for the
same behavior.

Log paths accept glob patterns such as `/tmp/checkout-*.log`. Matching files
are sorted by modification time, newest first, capped at 20 per pattern. The
web log link opens the newest match, while diagnostics scan all matches.
Components let one application expose several binaries, ports, log files, VMs
and Kubernetes targets. Each component can use its own cluster and namespace.

The web app portal at `/app?name=<app>` aggregates live state, probes,
findings, pods, VMs, logs, dependencies, links, credentials and custom commands.
When Grafana, Loki or Mimir URLs are configured, the app portal shows Loki logs
and Mimir metrics in separate sections, each with its own query, Open action and
optional Open in Grafana link. Credentials are resolved on click; `value` can be
a literal, `env:NAME`, or a
`$(command)`. Values are never embedded in the page. `servers` and `kubernetes`
can be set explicitly or inferred from `kind: server` and `kind: kubernetes`
links. Custom commands run locally through `sh -c`; output is streamed into a
dialog that can be stopped, and `confirm: true` asks before execution.

`hop app [NAME]` is the application view: it runs the probes, then shows the
verdict, the configured links and the version exposed by `version_url` or
`version_command`. In a terminal it opens the live probe TUI, for every app or
for NAME; `--table` forces the table and `--json` returns the same data for
scripts. `--link swagger` prints one URL, and
`--link ui --open` opens it in the browser. Link URLs expand `{name}`, `{title}`,
`{env}`, `{host}` and `{port}`, so the same config works across environments.

In a terminal, `hop diag apps` opens a live TUI ordered by severity (critical
first), with `r` to re-run all probes, `l` to toggle live refresh every 15 s and
`pgup/pgdown` to scroll findings. Use `--table` when piping output. `hop diag app
NAME` prints the detailed report, or opens the TUI with `--tui`. The web page
`/diagnostics` polls `/api/diagnostics/apps`, displays the same verdict order and
can auto-refresh. Each row carries a plain-language health cue — `Healthy`,
`Degraded` or `Down` — plus a matching colour strip, while the app portal repeats
it next to the app name.

The pod and VM TUIs also have a troubleshoot mode: press `t` on the selected row
to open live diagnostics (`r` refresh, `l` live, `↑↓` switch target, `t`/`esc`
back).

### Custom checks

`diagnostics.checks` extends the built-in pod/VM/app rules. Checks can be
declarative conditions over facts, or SSH commands for VMs.

```yaml
diagnostics:
  disabled: [pod-events]
  checks:
    - id: restart-budget
      title: Restart budget exceeded
      kinds: [pod]
      severity: critical
      when:
        field: pod.restarts
        op: gt
        value: 3
      facts: [pod.restarts]
      remedy: "Inspect the crash loop and recent container logs."

    - id: postgres-service
      title: PostgreSQL service is not running
      kinds: [vm]
      severity: critical
      command: "systemctl is-active --quiet postgresql"
      timeout: 5s
      expect:
        exit_code: 0
      facts: [vm.name, vm.failed_unit_count]
      remedy: "Start postgresql and check its journal."

    - id: probe-inventory
      title: Application has probes
      kinds: [app]
      severity: info
      when:
        field: app.failed_probe_count
        op: eq
        value: 0
      facts: [app.probe_count, app.failed_probe_count]
```

Condition leaves use `field`, `op` and `value` (or `values`). Combine them with
`all`, `any` and `not`. Operators: `eq`, `ne`, `in`, `not_in`, `contains`,
`not_contains`, `matches`, `exists`, `not_exists`, `gt`, `gte`, `lt`, `lte`,
`starts_with`, `ends_with`, `empty`, `not_empty`.

Useful facts include:

- pod: `pod.phase`, `pod.ready`, `pod.restarts`, `pod.conditions`, `pod.labels`,
  `pod.containers`, `pod.warning_event_count`, `stats.memory_limit_percent`,
  `pod.pvc_statuses`;
- vm: `vm.machine`, `vm.failed_unit_count`, `vm.load_per_cpu`,
  `vm.memory_percent`, `vm.disk_percent`, `vm.health`, `vm.metrics`,
  `vm.network.open_ports`;
- app: `app.env`, `app.port`, `app.log_path`, `app.probes`,
  `app.components`, `app.component_count`, `app.failed_probes`,
  `app.failed_probe_count`, `app.critical_probe_count`.

Check ids are prefixed with `custom-` in reports. Add either the raw check id
(`restart-budget`) or the finding id (`custom-restart-budget`) to
`diagnostics.disabled`.

Inventory sources:

1. every concrete alias in `~/.ssh/config` (wildcards are not listed);
2. `servers` entries in the hop config;
3. live providers under `cloud.providers` (for example EC2 instances).

For SSH/config and `servers` entries, SSH options (`HostName`, `User`, `Port`,
`ProxyJump`) are read from `~/.ssh/config`. Set `ssh_config` to use another file. `Include` files are
followed. Each `servers` entry can also override the SSH config and private key
path with `ssh_config` and `identity_file`, without changing the global
defaults. The global `identity_file` is used when a server has no override, and
the inline config drawer shows it as the placeholder for each VM's **SSH key
path**. Per-VM overrides are editable from `/servers` → **Configure**; the
global `ssh_config` and `identity_file` live in `vm.yaml` / the legacy YAML.
Tags are explicit `servers[].tags` plus tokens derived from the name and SSH
alias (`sup-uat-vm-01` → `sup`, `uat`, `vm`, `01`).

### Configure VMs

```bash
hop config server add sup-uat-01 deploy@10.0.0.12 myapp uat vm
hop config server add db01 --ssh db01 --tags db,prod --health-url http://db01:8080/healthz
hop config server list
hop config server remove db01
```

The second positional argument is treated as `user@host` only when it contains
`@`; otherwise it is a tag. Use flags for explicit values:

```bash
hop config server add web01 \
  --host 10.0.0.20 --user ubuntu --port 2222 \
  --env prod --tags web,prod --no-ssh-checks \
  --check-port 443 --check-port 9100
```

VMs without a metrics endpoint can set `disable_metrics: true` (or
`hop config server add ... --no-metrics`) so the `/metrics` probe is skipped
instead of reporting an error. The inline config drawer on `/servers` exposes
the same **Disable /metrics** checkbox.

Reusable connections avoid repeating the same host, user, key or proxy jump
across several VMs and app targets. Manage them from the dedicated
**Connections** tab (`/connections`); apps, components, probes and commands use
the same names in their **Server / connection** dropdown (empty means local):

```yaml
connections:
  - name: prod-ssh
    host: 10.0.0.10
    user: deploy
    port: 22
    identity_file: "~/.ssh/id_ed25519_prod"
    proxy_jump: bastion
    # Password auth uses sshpass and resolves from a literal, env or command.
    # Secret commands may return JSON/YAML with several keys; extract one.
    password_command: "aws secretsmanager get-secret-value --secret-id prod/ssh --query SecretString --output text"
    password_field: password
    # token: "$(vault kv get -field=token secret/prod)"
servers:
  - name: prod-api-01
    connection: prod-ssh        # inherits host/user/port/key/proxy_jump
    tags: [api, prod]
  - name: prod-worker-01
    connection: prod-ssh
    tags: [worker, prod]
apps:
  - name: checkout-api
    server: prod-api-01         # reference a server or a connection directly
```

Connection names are accepted anywhere a server name is accepted (`server:`,
`hop vm`, file sources). Secret fields support literals, `env:NAME` style
environment lookups, or a command such as `op read` / `vault kv get`. When a
secret manager returns a multi-field object, set `password_field`,
`token_field` or a credential `field` (`data.password`, `1`, etc.) to extract
the scalar value from JSON, YAML or `KEY=VALUE` output.

Equivalent YAML for servers:

```yaml
ssh_config: ""              # default: ~/.ssh/config
identity_file: ""           # global key; per-VM identity_file overrides it
servers:
  - name: sup-uat-01
    ssh: sup-uat-01
    tags: [myapp, uat, vm]
    metrics_url: "http://sup-uat-01:9100/metrics"
    # VMs without node_exporter: skip the /metrics probe entirely.
    disable_metrics: false
    health_url: "http://sup-uat-01:8080/healthz"
    # Per-VM overrides for the SSH config file and private key.
    ssh_config: "~/.ssh/config-sup"
    identity_file: "~/.ssh/id_ed25519_sup"
  - name: db01
    host: 10.0.0.12
    user: deploy
    port: 22
    env: prod
    tags: [db, prod]
    ssh_checks: false
    check_ports: [5432, 9100]
```

If `metrics_url` is omitted, `hop` checks
`http://<host>:9100/metrics`. `health_url` is optional. Machine checks use a
read-only SSH script (`uptime`, load, CPU, `free`, `df`, `systemctl --failed`)
with `BatchMode=yes`. Disable them per server with `ssh_checks: false`.

Network checks run ICMP ping and TCP probes. The SSH port is always probed;
`check_ports` adds explicit ports (for example databases or app ports). Ports
are reported as open, closed or filtered. If ICMP is blocked but TCP works, the
server is still considered reachable. Disable network probes per server with
`network_checks: false`.

The unified web UI also lists VMs when the query contains `vm`, but the
dedicated `/servers` page is the primary server view. Server detail pages at
`/server?name=…` show resource gauges, the machine snapshot, ping/TCP checks,
check latency and SSH access; APIs are `/api/servers` and `/api/server` (add
`check=1` to run checks).

## Cockpit search

`hop all [terms...]` queries every enabled source in parallel and groups the
results. In a terminal it opens the cockpit TUI with live watch; otherwise it
prints grouped results. `--json` and `--plain` are available for scripting.

```bash
hop all api prod
hop all git hop
hop all pkg nginx
hop all deps react
hop all ticket "checkout timeout"
hop all --json api | jq '.sections[].id'
hop all --plain "vm myapp"
```

| Source | ID | Selectors | Notes |
|---|---|---|---|
| Pods | `pods` | none | Kubernetes contexts |
| VMs / SSH | `servers` | `vm`, `vms` | `~/.ssh/config`, `servers` and live cloud providers |
| Git repositories | `repos` | `git`, `repos` | Local discovery, GitHub/GitLab/Bitbucket links |
| Images | `packages` | `pkg`, `packages` | GHCR, GitLab, Docker registry v2 and custom types |
| Packages | `deps` | `dep`, `deps`, `dependency`, `dependencies`, `pip`, `python`, `npm`, `node`, `maven`, `gradle`, `java` | Python, npm, Maven and Gradle manifests under `git.roots` / `git.repos` |
| Containers | `containers` | `container`, `ctr`, `docker`, `podman` | Local Docker and Podman engines |
| Tickets | `tickets` | `ticket`, `issue` | Network calls only when requested |
| Shortcuts | `shortcuts` | `link`, `links` | Configured browser links |

A selector focuses the search on one source. Without a selector, every enabled
source in this table is queried. Tickets are local/no-op unless the query
contains a ticket selector or the web UI requests network search explicitly.
Files and S3 have their own dedicated pages and commands instead of cockpit
search results.

### Sources and plugins

Features are enabled by default. Disable one without deleting its configuration:

```bash
hop features                  # interactive toggle manager in a terminal
hop features --table          # print the table instead of the TUI
hop features disable tickets
hop features disable pods shortcuts
hop features enable pods
hop features --json
```

In the feature manager, `space` or `enter` toggles the selected source, `/`
filters, `r` reloads, `?` shows help and `q` quits. `hop config sources`,
`hop config enable` and `hop config disable` remain available as aliases, but
`hop features` is the discoverable entry point.
Disabling a feature hides it from the cockpit and blocks its dedicated commands
instead of failing later on a missing Kubernetes, Jira or Docker dependency.

This writes only `sources.disabled` in the YAML config, preserving comments:

```yaml
sources:
  disabled: [packages, deps, tickets]
```

External command plugins are configured under `plugins` and implement the same
contract as built-ins. `hop` sends the JSON query on stdin and expects
`{"items": [...], "errors": [...], "meta": ...}` on stdout:

```yaml
plugins:
  - id: my-tools
    title: Team tools
    kind: tools
    selectors: [tool, tools]
    command: /home/me/bin/hop-tools
    args: [search]
    timeout: 5s
    env:
      TEAM: platform
```

```bash
echo '{"raw":"deploy","parsed":{"raw":"deploy","terms":["deploy"]},"limit":20}' \
  | /home/me/bin/hop-tools search
```

Plugin items are generic: `id`, `title`, `subtitle`, `description`, `badge`,
`url`, `copy`, `score`, `percent`, and `meta`. Toggle an external plugin with
`hop features disable my-tools`.

## Git

`hop git [terms...]` discovers Git repositories under `git.roots` (defaults:
`~/dev`, `~/src`, `~/code`, `~/projects`) or explicit `git.repos`, with an
optional `git.exclude` list. It reads the current branch, last commit, author,
dirty files, ahead/behind state, and origin remote.

In a terminal the command opens the Git manager, even when nothing is
configured yet. Press `a` to add a Git repo path, `A` to add a scan root,
`d` to remove the selected entry, `y` to copy the path, `enter` to open the
web page or expand a remote group, `c` to clone a remote project, `R` to
search remote providers again with the current filter, `P` to add a provider,
`/` to filter, `r` to reload and `q` to quit. `--table` prints tables,
`--json` returns JSON and `--links` prints links.

```bash
hop git                       # Git manager TUI
hop git hop                   # TUI pre-filtered on "hop"
hop git --table hop
hop git --links hop
hop git --refresh --json
hop git branch:feature repo:web
```

GitHub, GitLab and Bitbucket remotes get repository, branch, commit,
pull/merge-request and new-PR/MR links. Override detection for self-hosted
hosts:

```yaml
git:
  roots: [~/dev, ~/src]
  repos: []
  clone_root: ~/dev          # where remote projects are cloned
  exclude: [vendor, archive]
  max_depth: 3
  cache_ttl: 30s
  providers:
    git.example.com: gitlab
```

### Remote GitLab, GitHub and Bitbucket search and clone

When a GitLab, GitHub or Bitbucket provider is configured, `hop git` searches
remote projects and groups automatically and shows them in the same list as
local repositories. It reuses the matching `providers.<id>` block for the base
URL and token; when `groups` is set, the search is scoped to those groups
(GitLab groups, GitHub organizations or Bitbucket workspaces). Add a provider
from the TUI with `P`, or from `/tickets` → **Configure** with the **GitLab
provider**, **GitHub provider** or **Bitbucket provider** preset.

```bash
hop git checkout
hop git --json api           # {"repos": [...], "remote_repos": [...], "remote_groups": [...]}
hop git --table              # local, group and remote project tables
```

Results show the project path, status (`cloned` or `not cloned`) and the
checkout path. For a project that is not cloned yet, the path is the planned
destination derived from `git.clone_root` (falling back to the first
`git.roots` entry, then `~/dev`). `hop` keeps a repo-to-path cache under its
cache directory, so clones outside `git.roots` are still detected. Press `c`
on a remote project to clone it: hop pre-fills the destination and registers
the checkout in `git.repos`. The `/git` page exposes the same remote search,
status, path and clone action in the browser.

Local checkouts also report the dominant language and code-line count. The TUI
preview shows the same stats, and `--json` exposes the full per-language
breakdown under `repo.code_stats`.

## Image search

`hop pkg [terms...]` searches container image references. The web page is
`/images`. Images referenced by
pods are discovered automatically; add more under `packages.images`.
GHCR and GitLab container registries are configured by default.

In a terminal the command opens the image manager with a two-column layout: the
image list on the left and registry, type, tags and pull command on the right.
Press `a` to add an image to `packages.images`, `d` to remove a configured image,
`y` to copy the pull command, `enter` to open the image page, `/` to filter,
`r` to search registries and `q` to quit. `--table` and `--json` keep the
scriptable output.

```bash
hop pkg                       # image manager TUI
hop pkg nginx                 # TUI pre-filtered on "nginx"
hop pkg --table nginx
hop pkg --json api
```

```yaml
packages:
  images:
    - ghcr.io/SlimaineB/hop:main
    - registry.gitlab.com/group/project:latest
  cache_ttl: 5m
  timeout: 8s
  tag_limit: 50
```

### Container registries

Registry endpoints in `container_registries` are managed from the Config UI or
directly in the YAML config. The **Images** page only searches images and tags.
The `type` field accepts `ghcr`, `gitlab`, `docker` or any Docker Registry v2
provider.

```yaml
container_registries:
  - name: ghcr
    host: ghcr.io
    type: ghcr
  - name: gitlab
    host: registry.gitlab.com
    type: gitlab
    username_env: GITLAB_USER
    token_env: GITLAB_TOKEN
```

`username_env` / `token_env` enable bearer-token auth for private registries.
Tag fetching caches results; `search` never writes credentials to disk.

Registry copy (`Images` → **Copy**) copies an image or multi-platform index from
one configured registry to another. The destination registry comes from
`container_registries`; its credentials need push access.

## Package search

`hop deps [terms...]` searches dependencies declared in local projects under
`git.roots` and `git.repos`. Supported manifests are `requirements*.txt`,
`pyproject.toml` (PEP 621 and Poetry), `package.json`, `pom.xml`,
`build.gradle` and `build.gradle.kts`. The web page is `/packages`.

```bash
hop deps                      # list every discovered package
hop deps react                # filter by package name
hop deps python --json
hop deps --refresh            # rescan manifests before searching
```

The **Packages** page is separate from **Images**: it shows package name,
version, ecosystem, scope, project and manifest path, and copies the native
install reference (`name==version`, `name@version` or `group:artifact:version`).
Vendored and generated folders (`node_modules`, `vendor`, `.venv`, `target`,
`build`, `dist`) are skipped.

## Containers

`hop containers [terms...]` searches local Docker and Podman containers. The
same command is available as `hop container`, `hop ctr`, `hop docker`, and
`hop podman`; the last two restrict the engine automatically.

In a terminal the command opens the container manager. Press `enter` for logs,
`L` to follow logs, `s` for a shell, `I` to inspect, `S` for stats, `y` to copy
the name, `/` to filter, `r` to reload and `q` to quit. If the engine is not
reachable the manager still opens and shows the error, so you can fix it and
press `r` instead of re-running the command. `--table` and `--json` keep the
scriptable output.

```bash
hop ctr                       # container manager TUI
hop ctr --running
hop ctr 'image:nginx' 'status:exited'
hop docker --json             # Docker only
hop ctr logs deploy-api-1 -f -n 100
hop ctr shell deploy-api-1
hop ctr inspect deploy-api-1
hop ctr stats deploy-api-1
```

Filters include `name:`, `image:`, `status:`, `label:`, `owner:` (Compose
project), and `env:` (engine). When a name exists in both engines, pass
`--engine docker` or `--engine podman` to actions. Containers are also a cockpit
source and have a dedicated `/containers` page in the web UI.

```yaml
containers:
  timeout: 10s
  cache_ttl: 15s
  engines: []        # empty = auto-detect docker and podman
#  engines:
#    - name: docker
#      type: docker
#    - name: podman
#      type: podman
#      command: podman
```

## Files: local, SSH and S3

`hop files` (alias `hop file`) lists every configured local, SSH and S3 source
in one namespace, then drills down with `SOURCE:PATH`. Buckets are simply
directories at the root of an S3 source, so the same browser and copy workflow
works for files and objects.

```yaml
files:
  timeout: 8s
  sources:
    - name: local
      type: local
      root: "~"
    - name: logs
      type: scp
      server: prod-api-01                    # reuses servers entries
      root: /var/log
```

```bash
hop files                       # interactive browser in a terminal
hop files --json                # every local, SSH and S3 source as JSON
hop files ls logs:nginx         # one remote directory
hop files ls lab:artifacts      # one bucket
hop files cat logs:nginx/error.log
hop files cp local:build.tgz logs:build.tgz
hop files cp lab:artifacts/a.tgz vm:a.tgz
hop files serve ./site --open
hop files serve logs:nginx --port 8080
```

In a terminal, `hop files [TARGET]` opens a browser at the target: `enter` drills into a
directory or streams a file, `backspace` goes up, `/` filters, `r` refreshes.
Press `c` to mark a file or folder, navigate to the destination, then `p` to
copy it there; `esc` clears the mark. `y` copies the `SOURCE:PATH` reference to
the clipboard. With several sources, the root shows one entry per source, so
you can cross between local, SSH and S3 before pasting. Use `ls`, `cat`,
`--json` or a pipe when you want plain output.

A bare path uses the local source; a bare source lists its root. SCP uses SSH,
including `server:` entries from `servers`, and streams through `ssh`, so
nothing needs to be mounted. `hop files serve` adds directory indexes, parent
links and streamed downloads.

The web UI exposes the same sources at `/files`: a single browser pane with
backend tabs (Local, SCP, S3), a source picker, breadcrumbs,
file-type tabs (All, Folders, Images, Documents, Archives, Audio, Video, Other)
and a search box, plus a side inspector for the selected entry. Large S3
inventories are filtered as you type instead of being dumped into a dropdown.
Search accepts several space-separated terms (all must match); press **Enter** or
**Search** to apply them. At the S3 root the search covers buckets from every S3
profile; inside a bucket it searches objects.
Double-click or press `Enter` to open a folder; `Backspace` goes up and `↑`/`↓`
move the selection. Click **Copy** to reveal the source and target panes, then
select an entry and use **Copy here** or drag it onto the other pane to transfer
between local, SSH and S3 backends. The inspector also exposes download, copy
and delete actions; deletes always ask for confirmation. Copies ask for
confirmation by default; uncheck **Confirm copies** in the header (or **Don't
ask again** in the dialog) to disable it. Disable the feature with
`hop features disable files`.

## S3 buckets

`hop s3` is the S3-focused view: bucket discovery, bucket administration and
`profiles`. For a unified browser over local, SSH and S3, use `hop files`;
buckets appear there as directories. Each S3 source talks to the S3 API
directly through the AWS SDK for Go (no `aws` CLI binary needed) and can pin a
profile, region, endpoint, a single bucket, or a static bucket list. Credentials
come from the standard AWS chain: `~/.aws/credentials`, `~/.aws/config`,
environment variables, SSO or instance roles.

With no `s3.sources`, hop reads `~/.aws/config` and `~/.aws/credentials`,
discovers every profile, and queries all of them concurrently. `hop s3 profiles`
shows what was found and the environment inferred from each profile name. If no
profile exists, it falls back to the default credentials chain.

```bash
hop s3                          # interactive browser in a terminal
hop s3 --json                   # every profile, every bucket as JSON
hop s3 profiles                 # profiles discovered in ~/.aws
hop s3 ls prod:artifacts        # one bucket
hop s3 ls prod:artifacts/2026   # one prefix
hop s3 cat prod:artifacts/build.tgz
hop s3 cp prod:artifacts/a.tgz backup:a.tgz
hop s3 cp ./build.tgz prod:artifacts/build.tgz
hop s3 cp prod:artifacts/build.tgz ./build.tgz
hop s3 cp -r prod:artifacts/2026 ./backup-2026
hop s3 serve prod:artifacts --open
```

In a terminal, `hop s3 [TARGET]` opens the same browser as `hop files`, restricted
to S3 sources: `enter` drills into a bucket or prefix (and streams an object),
`backspace` goes up, `/` filters, and `c` then `p` copies the marked object or
prefix into the current bucket/prefix. Use `hop files` when the destination is
a VM or local directory. `y` copies the `SOURCE:BUCKET/KEY` reference to the
clipboard. Use `ls`, `cat`, `--json` or a pipe for plain output.

To choose accounts explicitly, declare one source per profile. Explicit sources
are merged with the profiles discovered in `~/.aws`, so custom S3-compatible
sources no longer hide your AWS profiles. A source whose `profile` (or `name`)
matches a discovered profile replaces that profile entry instead of duplicating
it:

```yaml
s3:
  timeout: 8s
  sources:
    - name: prod
      profile: prod
      env: prod                             # optional: override inferred env
      region: eu-west-3
      # endpoint: "https://minio.example.com"  # S3-compatible storage
      # path_style: true                      # force path-style addressing
      # buckets: [artifacts, backups, logs]   # optional: static bucket list
      # bucket: artifacts                     # optional: pin one bucket
    - name: backup
      profile: backup
      bucket: backups
```

Use `buckets:` when a source should expose several buckets at once. The list is
static: hop does not call `ListBuckets` for that source, so it works with
credentials that lack `s3:ListAllMyBuckets`. Use `bucket:` only when the source
should open directly inside a single bucket. If both are set, `bucket` is merged
into `buckets`.

Environment detection treats `/` as a separator, so `acme/team/prod` infers
`prod`. Set `env:` explicitly when the profile name is ambiguous or uses a
non-standard suffix. The same env is shown on S3 source chips in the file
browser and in `hop s3 profiles`.

With a bucket pinned, `hop s3` lists that bucket. `hop s3 cp` copies between
S3 sources, local files and SSH hosts. It uses the AWS SDK v2 transfer manager:
multipart uploads and downloads with concurrent parts, plus concurrent objects
with `--recursive`. When both sides use the same S3 endpoint, hop issues a
server-side copy so object bytes never pass through the client; objects above
5 GB use concurrent `UploadPartCopy`. Cross-endpoint copies are downloaded and
uploaded with the same parallel engine.

```bash
hop s3 cp ./build.tgz prod:artifacts/build.tgz --part-size 32 --part-concurrency 16
hop s3 cp prod:artifacts/build.tgz ./build.tgz --part-concurrency 16
hop s3 cp -r prod:artifacts/2026 backup:archive/2026 --concurrency 32
hop s3 cp prod:artifacts/build.tgz logs:build.tgz
hop s3 cp logs:build.tgz prod:artifacts/build.tgz
```

`--part-size` is in MiB (minimum 5, default 16), `--part-concurrency` controls
parts per object (default 8) and `--concurrency` controls objects copied in
parallel for `--recursive` (default 16). Disable the feature with
`hop features disable s3`.

## Logins

`hop login` opens an interactive provider menu in a terminal, even when no
custom provider is configured. Builtins cover the common tools and work without
configuration:

```bash
hop login                 # interactive TUI (run, add, edit, delete)
hop login --list          # print the provider table instead
hop login aws             # aws sso login
hop login gh              # gh auth login
hop login aws --print -- --profile prod   # show the command instead of running it
```

TUI keys: `enter` runs the selected login command, `a` adds a custom provider,
`e` edits, `d` deletes a custom provider (the builtin comes back), `/` filters,
`r` reloads the config. Add your own providers from the CLI, the config file,
or the web UI (`/config`):

```bash
hop config login add gitlab "glab auth login --hostname gitlab.example.com" --title GitLab
hop config login list
hop config login remove gitlab
```

```yaml
login:
  services:
    - name: aws
      title: AWS prod
      command: aws sso login --profile prod
    - name: gitlab
      command: glab auth login --hostname gitlab.example.com
```

A configured service overrides the builtin with the same name. `hop login
SERVICE args...` appends the extra arguments to the command.

## Time ranges

Time tokens restrict Grafana / Loki / Mimir links and log commands. They can
appear anywhere in the query.

| Syntax | Meaning |
|---|---|
| `12h 14h` | Today, from 12:00 to 14:00 |
| `12h30 14h15` | Today, with minutes |
| `12:30 14:30` | Same, using `:` |
| `22h 2h` | From 22:00 to 02:00 the next day |
| `14h 12h` | From 12:00 to 14:00: the shortest window wins |
| `-2h` | Last two hours |
| `last:30m` | Last 30 minutes |
| `-1d`, `-1w` | Last day, last week |
| `from:2026-11-25T12:00 to:2026-11-25T14:00` | Explicit bounds |
| `since:12h until:14h` | Aliases for `from:` / `to:` |
| `today`, `yesterday`, `now` | Relative dates |
| `25/11`, `25/11/2026` | Date only |

Useful rules:

- A bare `2h` means **02:00**, not “two hours ago”.
  Use `-2h` or `last:2h` for a relative range.
- A single absolute token runs from that time until now.
  If the time is in the future, the window is one hour.
- Two times without a date choose the shortest window.
- Without a time token, links use the last hour.
- `kubectl logs` receives `--since-time` for the start of the range.
  kubectl has no `--until` equivalent, so the log stream is not cut off
  automatically at the end of the range.

The `-2h` form is accepted directly on the CLI even though Cobra would normally
treat it as a flag: `hop` normalizes it to `last:2h` before parsing.

## TUI

| Key | Action |
|---|---|
| `↑` `↓`, `ctrl+k` / `j` | Move |
| `g` / `G` | First / last result |
| `/` or `i` | Edit the query |
| `Enter` or `o` | Open the pod in the cockpit web view |
| `s` / `e` | Open a shell in the first container (`kubectl exec -it`) |
| `k` / `K` | Open k9s on the pod |
| `l` | Open the in-app logs pane (tail, timestamps, error highlighting) |
| `L` | Follow logs full-screen (`kubectl logs -f`) |
| `m` | Open the live metrics view (CPU, RAM, network, disk) |
| `t` | Open live diagnostics for the selected pod (troubleshoot) |
| `d` | Paged `kubectl describe pod` |
| `y` | Copy the `kubectl get` command |
| `r` | Refresh all clusters |
| `?` | Help |
| `q` | Quit |

The preview panel shows health signals, pod limits/requests, live CPU/RAM bars,
pod network rates, ephemeral disk, then node details: IP, OS, kernel, runtime,
kubelet, node usage, conditions, and taints. Problem states (CrashLoopBackOff,
ImagePullBackOff, OOMKilled, Failed/Pending, high restarts, NotReady nodes) use
colored icons and an explicit alert banner.

The logs and metrics panes stay inside the TUI. The interactive shell is
launched full-screen because it needs the real terminal (same as `kubectl exec
-it`); `esc`/`q` after leaving the shell returns to the pod list.

Metrics are best effort:
- CPU/RAM come from metrics-server;
- network/disk and per-container usage come from the kubelet summary API
  (`nodes/proxy`), which may be blocked by RBAC;
- if a source is unavailable, the UI shows it explicitly instead of inventing
  data.

### Cockpit shell

Running `hop` with no arguments in a terminal opens the cockpit shell instead of
the web UI. Commands are grouped into sections (Search, Kubernetes, Servers, Apps,
Code, Work, Ops, Files, Cloud, Web, System). The main screens (all sources, pods,
servers, Git, images, tickets, containers, diagnostics, files/S3, links, logins,
settings, features, contexts) open as embedded views inside the shell; `q` returns
to the shell and `ctrl+c` quits hop. Web, alias and demo commands still launch
their own process. Use `:` for the command bar (`:pod`, `:vm api`, `:git`,
`:issue`), `/` to filter, and `Tab`/`←`/`→` to cycle sections. Every command stays
numbered; `1`-`9` jump directly to the first nine.

| Key | Action |
|---|---|
| `↑` `↓`, `j` / `k` | Move |
| `Tab` / `←` `→` | Cycle sections |
| `:` or `ctrl+k` | Command bar (`:pod`, `:vm api`, `:git`…) |
| `/` | Filter commands |
| `ctrl+b` | Leave the current view |
| `1`-`9` | Quick jump to a command |
| `Enter` or `o` | Run the selected command |
| `g` / `G` | First / last |
| `?` | Help |
| `q` | Return to the shell from a view, quit from the shell |

Without a terminal, `hop` keeps serving the web UI.

## Web UI

```bash
hop web
hop web --bind 127.0.0.1 --port 8080
hop web --no-open 'api 12h 14h'
```

The UI listens on `127.0.0.1` by default. `--port 0` picks a free port.

When several hop contexts are configured, interactive `hop` launches ask which
one to use, and the web UI keeps a context selector in the header. Switching
context reloads the current page (or cockpit view) with that context's own
config, caches and services; the choice is remembered for the next launch.

The UI is split by domain instead of forcing every object type into one search:

- `/` (and `/cockpit`) is the main integrated cockpit: the orbit bubbles are
  the configured applications plus the workspace menus, split into **develop**
  on the left (repositories, images, tickets, config) and **operate** on the
  right (monitoring, servers, files, Kubernetes, containers, diagnostics).
  Unconfigured workloads stay out of the orbit and remain available in the
  Kubernetes views. The cockpit rails mirror that split and the embedded views open
  in the center. Nodes carry a `Healthy`/`Degraded`/`Down` ring and status dot,
  the legend counts each state, clicking a node shows the same health badge in
  the inspector, and apps that are down keep their red label visible. The live
  pill keeps the orbit current; `r` refreshes the current view;
- `/dashboard` is the Kubernetes dashboard: pod readiness, restarts, CPU and
  memory from metrics-server, grouping by
  environment/application/cluster/namespace, per-group health, node capacity,
  and a triage list;
- `/attention` is the unified triage queue across pods, application probes and
  server checks, ordered by severity with filters, age, source and direct links;
- `/doctor` runs the same checks as `hop doctor`, with an offline summary and a
  **Test online** action for live cluster, SSH, container, S3, provider and app
  probes;
- `/config` is the general config studio: inspect/edit the hop YAML config
  directory (one file per domain), see a section inventory, validate before
  writing, reject stale saves, and create a missing config safely. Its Visual
  tab only keeps settings that do not belong to one inventory (shortcuts, aliases,
  login providers, plugins); servers, apps, Git, images, tickets,
  Kubernetes, files, S3 and cloud providers are edited from their own page.
  **Import config** opens a checklist for SSH hosts and AWS profiles so each hop
  context only exposes the entries you choose;
- `/kubernetes` is the pod inventory with its own filter, stats and context
  pills;
- `/servers` is the server dashboard: inventory (including live EC2 providers),
  HTTP/SSH checks, ping/TCP network probes, CPU load, memory, disk, failed
  units, and a local filter;
- `/files` is the multi-source file browser: local, SSH and S3 sources in a
  single pane with file-type tabs and search; **Copy** opens the source and
  target panes for drag-and-drop or **Copy here** transfers;
- `/diagnostics` runs configured application probes in parallel and shows a
  severity-ordered summary with HTTP, TCP, log and command probes;
- `/images` lists container images and tags; registry endpoints in
  `container_registries` are edited from Config. Git, images and tickets show
  provider tabs (for example GitHub/GitLab/Bitbucket, GHCR/GitLab/Artifactory,
  Jira/GitLab) that filter the current results; the tabs combine configured
  providers with providers discovered in the response. Repositories, images and
  tickets render as a paginated list by
  default (25 per page); the List/Cards toggle in the results header switches to
  the card grid and remembers the choice in `localStorage`;
- `/aliases` lists configured command and link aliases, with inline run/open
  actions and the same CRUD available from Config; up to eight aliases are
  docked in the footer (fewer on narrow screens) with `Alt+1`..`Alt+8`
  shortcuts, and double-clicking or right-clicking a footer alias opens its
  inline editor;
- `/search` remains the cross-domain result page, but the primary global entry
  point is the command palette.

Navigation lives in the cockpit's left and right rails (`Cmd/Ctrl+K` opens the
global search palette). Embedded domain pages use a compact header with a
back-to-cockpit link. The theme toggle switches between dark and light mode and
remembers the choice in `localStorage` (first visit follows the OS preference).

The main APIs are:

- `/api/dashboard` for the Kubernetes overview (`?refresh=1` bypasses caches);
- `/api/dashboard/servers` for asynchronous server checks;
- `/api/attention` for the unified triage queue;
- `/api/doctor` (`?online=1`) for configuration and integration checks;
- `/api/diagnostics/apps` for application probe reports;
- `/api/config` (`GET`/`POST`) for reading and safely saving the local config YAML;
- `/api/config/visual` for the per-page and general visual config sections;
- `/api/config/imports` for the SSH/AWS import filters;
- `/api/aliases` and `/api/alias/command` for the alias list and streamed
  command execution;
- `/api/kube-contexts` for the Kubernetes context picker;
- `/api/servers` and `/api/server` (`?check=1`) for VM inventory and checks.

The UI also exposes:

- `/healthz` for health checks;
- `/api/unified` for grouped cockpit sections and live polling;
- `/api/search` for pod results;
- `/api/pod` for the full pod page;
- `/api/pod/diag` for the pod diagnostic report;
- `/api/pod/stats` for live pod/node CPU, memory, network and disk usage;
- `/api/pod/logs` for a 500-line log tail across containers;
- `/api/files/sources`, `/api/files/list`, `/api/files/stat`,
  `/api/files/copy`, `/api/files/delete`, and `/api/files/download` for the
  files page;
- `/api/contexts` and `/api/stats`.

The pod page is split into Overview, Diagnosis, Topology, Runtime, Logs, and
Manifest tabs, with observability links, kubectl commands, volumes, owner chain,
and selectors in the side rail. Overview includes static CPU/memory request and limit
chips plus a live usage card (CPU, memory, network, disk, containers, node pressure)
refreshed every 10 seconds. The Logs tab loads
a tail on demand and supports manual reload. The topology tab expands to full
width and shows the graph (Ingress → Service → EndpointSlice → Pod, owner chain,
PVC, Node); click any node for facts and a copyable `kubectl` command.

## Commands

| Command | Purpose |
|---|---|
| `hop demo` | Full synthetic local demo (2 hop contexts by default); `--tui` / `--tui=vm` opens the TUI, alias `showcase` |
| `hop features` | List optional features, aliases `feature`, `sources` |
| `hop features enable FEATURE...` | Enable one or more features |
| `hop features disable FEATURE...` | Disable one or more features |
| `hop settings` | Edit every config option in a TUI; aliases `options`, `config-tui` |
| `hop all [terms...]` | Unified cockpit TUI, aliases `cockpit`, `everything` |
| `hop git [terms...]` | Git manager TUI with local + remote entries (GitLab/GitHub/Bitbucket); `--table`, `--json`; aliases `repos`, `repo`, `repository`, `repositories` |
| `hop pkg [terms...]` | Image manager TUI for container images and tags; `--table`, `--json`; aliases `packages`, `package` |
| `hop deps [terms...]` | Search Python, npm, Maven and Gradle dependencies in local projects; `--json`; aliases `dependencies`, `dependency` |
| `hop containers [terms...]` | Container manager TUI; `--table`, `--json`; aliases `container`, `ctr`, `docker`, `podman` |
| `hop files [SOURCE[:PATH]]` | Browse local, SSH and S3 sources (TUI in a terminal); aliases `file`, `fs`; `--json` |
| `hop files ls [TARGET]` | List local, SSH and S3 sources or directories |
| `hop files cat TARGET` | Stream a local, SSH or S3 file to stdout |
| `hop files cp SRC DST` | Copy between local, SSH and S3 sources |
| `hop files serve [TARGET]` | Serve a local, SSH or S3 directory over HTTP |
| `hop s3 [SOURCE[:BUCKET[/PREFIX]]]` | S3-focused browser and bucket administration; alias `buckets`, `--json` |
| `hop s3 profiles` | Show discovered AWS profiles and inferred environments |
| `hop s3 ls [TARGET]` | List S3 buckets or objects |
| `hop s3 cat TARGET` | Stream an S3 object to stdout |
| `hop s3 cp [-r] SRC DST` | Copy between S3, local and SSH sources, with multipart concurrency |
| `hop s3 serve [TARGET]` | Browse S3 buckets over HTTP |
| `hop login [SERVICE] [args...]` | Interactive login menu; `--list` prints providers (aws, gh, gcloud, az, docker, vault, custom) |
| `hop config login add/list/remove` | Manage custom login providers |
| `hop ctr logs NAME` | Show logs, `-f` follow, `-n` lines |
| `hop ctr shell NAME [cmd...]` | Open a shell or exec a command |
| `hop ctr inspect NAME` | Raw inspect JSON |
| `hop ctr stats NAME` | Live resource usage |
| `hop pod [terms...]` | Search pods, alias `pods`; TUI in a terminal |
| `hop vm [tags...]` | Search VMs, TUI in a terminal; aliases `servers`, `vms` |
| `hop diag pod [terms...]` | Diagnose a pod and related resources |
| `hop diag vm NAME` | Diagnose a VM/server, alias `diag server` |
| `hop diag apps` | Live app-probe TUI in a terminal, table with `--table`, aliases `diag applications` |
| `hop diag app NAME` | Diagnose one app; `--tui` opens the live TUI |
| `hop doctor` | Check config, kubeconfigs, SSH, Git, containers, files, S3, providers and app probes; `--online` also tests live connectivity |
| `hop app [NAME]` | App status and live probe TUI; `--table`, `--json`, `--link NAME [--open]`, alias `apps` |
| `hop link [keywords...]` | Open a browser shortcut; TUI with no terms, alias `links` |
| `hop alias [terms...]` | Run or open the best configured alias; `--list`, `--print`, `--json` |
| `hop issue [key\|terms...]` | Ticket manager TUI, or open/search; aliases `ticket`, `tickets`, `issues`; `--table` |
| `hop issue new [title...]` | Create a ticket, optional `--from-pod` / `--from-vm` |
| `hop issue providers` | List configured issue providers |
| `hop <provider> ...` | Provider alias, e.g. `hop jira OPS-123` |
| `hop [terms...]` | Legacy root search: pods, or VMs with the `vm` selector |
| `hop` | Cockpit shell in a terminal, local web UI otherwise |
| `hop web [terms...]` | Web UI, aliases `ui`, `serve` |
| `hop search [terms...]` | Pod search TUI in a terminal, table otherwise; alias `find` |
| `hop server NAME` | Show one VM, add `--check` or `--json` |
| `hop ssh NAME [command...]` | Open SSH or run a remote command |
| `hop config context` | List hop contexts and show the default |
| `hop config context use NAME` | Select the default hop context |
| `hop config context init NAME` | Create a new hop context config directory |
| `hop config server add NAME ...` | Add or update a VM |
| `hop config server list` | List discovered VMs/servers |
| `hop config server remove NAME` | Remove a config VM entry |
| `hop config app add/list/remove` | Manage configured applications |
| `hop config shortcut add NAME URL ...` | Add or update a browser shortcut |
| `hop config shortcut list` | List browser shortcuts |
| `hop config shortcut remove NAME` | Remove a browser shortcut |
| `hop config alias add NAME --url URL\|--command CMD` | Add or update an alias, with `--icon`, `--keywords`, `--server`, `--confirm`, `--timeout` |
| `hop config alias list` | List aliases |
| `hop config alias remove NAME` | Remove an alias |
| `hop contexts` | Manage hop contexts (TUI in a terminal), aliases `ctx`, `context` |
| `hop config init` | Create an example configuration |
| `hop config git clone URL` | Clone a Git-backed config directory (alias `set`) |
| `hop config git sync [-m MSG]` | Commit YAML changes, pull with rebase and push |
| `hop config git pull` | Fetch and rebase the config from its remote |
| `hop config git push` | Push local config commits |
| `hop config git status` | Show remote, branch, dirty/ahead/behind state |
| `hop config path` | Print the effective config file or directory path |
| `hop config show` | Print the resolved config |
| `hop config check` | Validate config and kubeconfigs |
| `hop config sources` | List sources and enabled state, aliases `plugins`, `options` |
| `hop config enable SOURCE...` | Alias for `hop features enable` |
| `hop config disable SOURCE...` | Alias for `hop features disable` |
| `hop cache dir` | Print the cache directory |
| `hop cache clear` | Delete cached snapshots |
| `hop version` | Print the version |

Main flags:

| Flag | Effect |
|---|---|
| `--config` | Config file or directory path |
| `--hop-context` | Hop context to use, skipping the launch prompt |
| `--no-context-prompt` | Never ask which hop context to use |
| `--context` | Restrict to a context, repeatable, glob supported |
| `--namespace` | Restrict to a namespace, repeatable |
| `--env` | Optional environment filter (`dev`, `uat`, `prod`, configurable); `all` clears it |
| `--limit` | Maximum number of results |
| `--min-score` | Minimum relevance score 0-1 (overrides `search.min_score`) |
| `--concurrency` | Max clusters queried in parallel, `0` = all selected, `-1` = config |
| `--timeout` | Per-cluster request timeout |
| `--refresh` | Ignore the cache and refresh |
| `--bind` | Web server bind address |
| `--port` | Web server port, `0` = random |
| `--no-open` | Do not open the browser |
| `--json` | JSON output where the command supports it |
| `--plain` | One line per pod for `search`, or per result for `all` |
| `--live` | Live watch in `hop all` (default true) |
| `--tickets` | Force network ticket searches in `hop all` |
| `--links` | Print repo/branch/commit/MR links for `git` |

## Configuration

Resolution order:

1. `--config <path>`;
2. `$HOP_CONFIG`;
3. `$XDG_CONFIG_HOME/hop/`;
4. `~/.config/hop/`.

A path can be a config directory (split per domain) or a single legacy YAML
file. With no config at the default location, built-in defaults are enough; an
explicit `--config` / `$HOP_CONFIG` path must exist. On the first write inside
a config directory, top-level keys are redistributed into canonical files such
as `kubernetes.yaml`, `vm.yaml`, `shortcuts.yaml`, `aliases.yaml`,
`providers.yaml`, `files.yaml`, `cloud.yaml` and `s3.yaml`; reading keeps
working without rewriting.

### Hop contexts

A hop context is just a named config directory. It can represent an environment,
a team, a set of applications, or anything else you need to keep separate.

```text
~/.config/hop/kubernetes.yaml          # default context, split by domain
~/.config/hop/vm.yaml
~/.config/hop/cloud.yaml
~/.config/hop/imports.yaml
~/.config/hop/config.yaml              # UI/search defaults (or legacy YAML)
~/.config/hop/contexts/work/kubernetes.yaml
~/.config/hop/contexts/work/vm.yaml
~/.config/hop/contexts/lab/kubernetes.yaml
~/.config/hop/active-context           # last selected context
```

The base config directory is exposed as the `default` context. Additional
directories in `contexts/` become contexts named after the directory. Legacy
`contexts/<name>.yaml` files are still discovered and remain valid. Create a
context by adding a directory; no registry or index is required.

```bash
hop contexts                  # interactive hop context manager in a terminal
hop contexts --table          # print the hop context table
hop contexts --json           # JSON output
hop --hop-context work        # one-shot context for this command
hop config context            # list contexts, mark the default
hop config context init lab   # create contexts/lab/ with split files
hop config context use work   # remember work for future launches
HOP_CONTEXT=work hop web      # one-shot override for the web UI
```

`hop contexts` only manages hop contexts. In the manager, `enter` (or `u`) uses
the selected context, `a` adds one, `e` renames it, `E` edits its config in
`$EDITOR`, `d` deletes it, `/` filters, `r` reloads, `?` shows help and `q`
quits. The base config directory is the `default` context and cannot be renamed
or deleted. Kubernetes contexts are managed from the pod TUI (`c`) or
`/kubernetes` → **Configure**, not from `hop contexts`.

If several contexts exist, interactive launches ask which one to use. Scripts
and non-interactive commands use the persisted default (`active-context`), then
the `default` context, then the first context alphabetically. The web UI context
selector switches the live config and persists the selection.

The active hop context is always visible in the TUI header and in the web top
bar. In the TUI press `c` to open the context panel: choose another hop context
(the TUI relaunches on it) or toggle which Kubernetes contexts the current hop
context scans. Unchecked contexts are written to `kube.exclude_contexts` in that
hop context YAML. The same Kubernetes context picker is available on
`/kubernetes` via **Configure**.

### Git-backed config

Keep a hop config directory in a Git repository so the same inventory is
available on every machine. The repository must keep its YAML files at the root
of the worktree. Clone it into the current context (or the directory passed with
`--config`), then sync after local changes:

```bash
hop config git clone git@github.com:acme/hop-config.git
hop config git status
hop config git sync -m "update production inventory"
hop config git pull
```

`sync` commits changed top-level YAML files, rebases on the remote and pushes;
without changes it simply pulls and pushes. Untracked context directories and
hop runtime state are not committed. Use `pull` when the repository is read-only
or another machine owns the changes. If the config directory already contains
YAML files, clone refuses to overwrite them; move them aside first.

The `/config` page shows whether the active config is local or Git-backed, with
the repository path, remote, branch and dirty/ahead/behind state. It can clone a
repository and run pull, push or sync from the same card. The top bar also shows
a `config` badge (`local` or `git`) on every page.

At startup, `hop`, `hop web` and `hop all` automatically sync a clean Git-backed
config before loading it. Uncommitted YAML changes are left alone and skip the
automatic sync. Disable this behavior with `git.auto_sync: false` in the config:

```yaml
git:
  auto_sync: false
```

### Import SSH and AWS config

The general `/config` page has an **Import config** button. It discovers SSH host
aliases from `ssh_config` (default `~/.ssh/config`) and AWS profiles from
`~/.aws/config` and `~/.aws/credentials`, then opens a searchable checklist. Only
checked entries are imported into the current hop context. Saving an empty
selection disables that importer instead of falling back to importing
everything.

The selection is stored in the split `imports.yaml` file:

```yaml
imports:
  ssh:
    enabled: true
    include: [prod-api, prod-db, bastion]
  aws:
    enabled: true
    include_profiles: [prod, sandbox]
```

Patterns are globs and are matched case-insensitively. Add `exclude` or
`exclude_profiles` to remove entries later without dropping the whole importer.
Explicit `servers:` and `s3.sources:` entries are always kept.

### Live cloud VMs (EC2)

Add cloud providers under `cloud.providers` to merge live EC2 instances into
`/servers`, `hop vm`, `hop ssh` and the VM search. Each provider uses the
standard AWS profile/region resolution and is fetched on inventory refresh.

```yaml
cloud:
  timeout: 15s
  providers:
    - name: prod-ec2
      type: ec2
      profile: prod
      region: eu-west-3
      user: ubuntu
      address: private_ip        # or public_ip, private_dns, public_dns
      include_tags: ["env=prod"] # key or key=value; values accept globs
      exclude_names: ["*-old"]
      states: [running]
      tags: [aws, ec2]
```

`include_names` / `exclude_names` filter the instance `Name` tag. `include_tags`
/ `exclude_tags` filter AWS tags. The same provider can be edited directly from
`/servers` with **Configure** → **Live cloud VMs**; the provider config is
written to `cloud.yaml` in the current hop context.

### Inspect and validate config

```bash
hop config init
hop config show
hop config check
```

### Kubernetes discovery

Kubeconfigs:

1. `kube.kubeconfigs` in the config;
2. `$KUBECONFIG`;
3. `~/.kube/config`.

Multiple files are merged through the `client-go` loading rules.

Kubernetes requests use protobuf when the API supports it, with JSON as the
fallback. Pod discovery is one-shot: paginated `List` calls (500 per page), no
watch or shared informer, so hop does not hold long-lived watch connections.
Contexts are listed in parallel up to `kube.concurrency` (12 by default);
`concurrency: 0` explicitly queries every selected context at once. Set
`kube.context_env` to label contexts whose names do not contain `dev`, `uat`,
`prod` or another environment; it also overrides workspace-derived envs. The
same labels can be edited from **Kubernetes → Configure → Kubernetes contexts**
or with `e` in the TUI context panel.

For EKS contexts whose credential plugin runs `aws eks get-token`, hop caches
the resulting token per context in `os.UserCacheDir()/hop/aws-tokens/` (mode
0600) until it expires. Tokens are also shared in-process between contexts that
use the same cluster, role and AWS profile, so refreshes do not run STS for
every context each time.

### Minimal example

```yaml
kube:
  kubeconfigs: []
  include_contexts: ["prod-*", "staging-*"]
  exclude_contexts: ["*-readonly"]
  context_env:                   # explicit env when the context name is ambiguous
    prod-eu: prod
    staging-eu: staging
  environments: [dev, uat, prod] # values accepted by --env / env: filters
  concurrency: 12                 # default; 0 = all selected at once (risky)
  request_timeout: 10s
  cache_ttl: 20s
  all_namespaces: true
  namespaces: []
  exclude_namespaces: []   # e.g. ["kube-system"]
  resolve_owners: false
  max_pods: 10000            # global cap kept in memory / returned; 0 = unlimited
  max_pods_per_context: 1000 # per-cluster cap while listing; 0 = unlimited

ui:
  bind: 127.0.0.1
  port: 0
  open_browser: true

ssh_config: ""     # default: ~/.ssh/config
identity_file: ""  # global SSH key; per-VM identity_file overrides it
servers: []        # optional tags, metrics/health URLs, explicit SSH settings

shortcuts:
  - name: grafana
    keywords: [grafana, metrics, dashboards]
    url: "https://grafana.example.com"
  - name: jira
    keywords: [jira, ticket, bug]
    url: "https://jira.example.com"

aliases:
  - name: grafana
    icon: "📊"
    keywords: [grafana, metrics]
    url: "https://grafana.example.com"
  - name: restart-api
    icon: "🛠"
    keywords: [restart, api]
    command: "systemctl restart checkout-api"
    server: prod-api-01
    confirm: true
    timeout: 30s

issues:
  default_provider: jira
providers:
  jira:
    base_url: "https://company.atlassian.net"
    username: "me@example.com"   # omit for a Server/DC PAT
    token: "..."                 # or token_env: JIRA_TOKEN
    projects: [OPS, DEV]
  gitlab:
    base_url: "https://gitlab.example.com"
    token: "..."                 # or token_env: GITLAB_TOKEN
    projects: [group/app, group/api]
    groups: [platform]           # optional
  github:
    type: github
    base_url: "https://github.com"  # or your GitHub Enterprise URL
    token_env: GITHUB_TOKEN
    groups: [acme]               # optional: organizations
  bitbucket:
    type: bitbucket
    base_url: "https://bitbucket.org"
    username_env: BITBUCKET_USERNAME
    token_env: BITBUCKET_TOKEN
    groups: [acme]               # optional: workspaces

search:
  min_score: 0.5   # hide weak matches; override with --min-score
  limit: 50
  live_limit: 200

sources:
  disabled: []   # e.g. [tickets, packages, deps]

git:
  roots: [~/dev, ~/src]
  clone_root: ~/dev
  max_depth: 3
  cache_ttl: 30s
  providers:   # optional host -> provider label overrides
    bitbucket.example.com: bitbucket

packages:
  cache_ttl: 5m
  tag_limit: 50

container_registries:
  - {name: ghcr, host: ghcr.io, type: ghcr}
  - {name: gitlab, host: registry.gitlab.com, type: gitlab}

containers:
  timeout: 10s
  cache_ttl: 15s
  engines: []   # auto-detect docker and podman

plugins: []     # external command sources
```

`resolve_owners` makes extra calls to resolve ReplicaSet → Deployment. Leave it
at `false` if you have many clusters.

`max_pods` / `max_pods_per_context` cap how many pods are fetched and kept in
memory. With very large fleets (for example 50 EKS clusters / hundreds of
thousands of pods), keep these low; the web UI shows a warning and the estimated
total when the list is truncated. Set either to `0` to disable the cap.

### Workspaces

Workspaces are an advanced YAML-only mapping. They map a context pattern to an
environment, display name, org ID, and specific links. For a one-off environment
override, prefer `kube.context_env`.

```yaml
workspaces:
  - name: prod
    context: "*-prod-*"
    env: prod
    display: PRODUCTION
    org_id: "1"
    links:
      grafana:
        url: "https://grafana.prod.example.com"
      loki:
        url: "https://loki.prod.example.com"
```

The longest context pattern wins. Workspace links override global links field
by field. If `env` is not set, `hop` infers it from the context name (`prod`,
`staging`, `uat`, `dev`, `test`, `sandbox`, `local`).

### Links and placeholders

```yaml
links:
  grafana:
    url: "https://grafana.example.com"
    logs_url: "{grafana}/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-pod={pod}"
    app_logs_url: "{grafana}/d/app-logs/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
    app_metrics_url: "{grafana}/d/app-metrics/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
    pod_url: "{grafana}/d/k8s/pods?from={from_ms}&to={to_ms}&var-pod={pod}"
  loki:
    url: "https://loki.example.com"
    query: '{namespace="{namespace}", pod="{pod}"}'
    explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&left={namespace}&var-pod={pod}"
    app_query: '{namespace="{namespace}", app=~"{app}"}'
    app_explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
  mimir:
    url: "https://mimir.example.com"
    query: 'sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", pod="{pod}"}[5m]))'
    app_query: 'sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", app=~"{app}"}[5m]))'
    explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&left={namespace}&var-pod={pod}"
    app_explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
```

The `app_*` variants are used by the app portal. Without `app_query`, Loki
defaults to `{namespace="{namespace}", app=~"{app}"}`. The app portal derives
`{app}` from the first pod label when available, otherwise from the app name.

Placeholders available in URLs and queries:

| Placeholder | Value |
|---|---|
| `{context}` | Kubernetes context |
| `{cluster}` | Cluster name |
| `{env}` | Resolved environment |
| `{org_id}` | Workspace org ID |
| `{namespace}` | Pod namespace |
| `{pod}` | Pod name |
| `{container}` | First pod container |
| `{owner}` | Owner or workload |
| `{app}` | Application label or name (app portal) |
| `{from}` / `{to}` | RFC3339 bounds |
| `{from_unix}` / `{to_unix}` | Unix seconds |
| `{from_ms}` / `{to_ms}` | Unix milliseconds, useful for Grafana |
| `{from_ns}` / `{to_ns}` | Unix nanoseconds |
| `{grafana}` / `{loki}` / `{mimir}` | Base URLs |

`_q` variants exist for text fields and bounds: `{context_q}`, `{namespace_q}`,
`{pod_q}`, `{app_q}`, `{from_q}`, `{to_q}`, etc.

Without an explicit time range, `{from}` is now − 1 hour and `{to}` is now.

## Issues and providers

`hop issue` never asks for `--provider`. It detects ticket keys, uses the
configured default provider, or prompts a menu when several providers match.

With no arguments in a terminal, `hop issue` opens the ticket manager with a
two-column layout: the ticket list on the left and provider, status, dates, URL
and title on the right. It opens even when no ticket is loaded: `n` creates a
ticket, `/` searches every configured provider, `enter` opens the selected
ticket, `y` copies its key, `r` repeats the search, `?` shows help and `q`
quits. `--table` keeps the non-interactive help.

```bash
hop issue                      # ticket manager TUI
hop issue OPS-123              # open a ticket
hop issue "checkout timeout"   # search all configured providers
hop issue new "Pod api crashloop" --from-pod api-123
hop issue new "VM disk full" --from-vm sup-uat-01
hop issue providers
```

Provider aliases work directly and are handy when several providers exist:

```bash
hop jira OPS-123
hop jira search "checkout timeout"
hop jira new "Pod api crashloop"
hop jira                        # recent tickets

hop gitlab 42 --print           # GitLab issue #42
hop gitlab "checkout timeout"
hop gitlab new "Container logs missing"

hop github "checkout timeout"   # GitHub issues
hop github acme/hop#12 --print
hop github new "Container logs missing" --project acme/hop

hop bitbucket "checkout timeout"  # Bitbucket issues
hop bitbucket acme/hop#12 --print
hop bitbucket new "Container logs missing" --project acme/hop
```

Jira configuration (minimal, Jira Server/DC with a PAT):

```yaml
providers:
  jira:
    base_url: "https://jira.example.com"
    token: "..."
    projects: [OPS, DEV]
```

Jira Cloud API tokens need your account email as the basic-auth username:

```yaml
providers:
  jira:
    base_url: "https://company.atlassian.net"
    username: "me@example.com"
    token: "..."
    projects: [OPS, DEV]
```

`type`, `auth_scheme`, `keywords` and the default project are inferred. With
several projects, search covers all of them; create uses the single configured
project automatically, otherwise pass `--project`.

GitLab configuration (minimal):

```yaml
providers:
  gitlab:
    base_url: "https://gitlab.example.com"
    token: "..."
    projects: [group/app, group/api]
    # groups: [platform]   # optional: search every project in a group
```

GitHub configuration (minimal):

```yaml
providers:
  github:
    type: github
    base_url: "https://github.com"   # or your GitHub Enterprise URL
    token_env: GITHUB_TOKEN
    projects: [acme/hop, acme/api]
    # groups: [acme]   # optional: search every repository in an organization
```

Bitbucket configuration (minimal):

```yaml
providers:
  bitbucket:
    type: bitbucket
    base_url: "https://bitbucket.org"
    username_env: BITBUCKET_USERNAME
    token_env: BITBUCKET_TOKEN
    projects: [acme/hop, acme/api]
```

`type` and `auth_scheme` are inferred. A single project (or `defaults.project`)
is used for create; with several projects, pass `--project`. Search merges the
configured projects and groups. For GitHub, projects are `owner/repo` and groups
are organizations; for GitLab, groups are groups or subgroups; for Bitbucket,
projects are `workspace/repo` and issues require a project.

The token can be written directly in the local config, or read from the
environment with `token_env` (defaults: `JIRA_TOKEN`, `GITLAB_TOKEN`,
`GITHUB_TOKEN` or `GH_TOKEN`, `BITBUCKET_TOKEN`). Prefer environment variables
on shared machines and in CI. `hop config show` masks the token field.

GitLab keys accept `42`, `#42`, `group/project#42`, and issue URLs such as
`https://gitlab.example.com/group/project/-/issues/42`. GitHub keys accept
`acme/hop#12`, `#12` when a default project is configured, and URLs such as
`https://github.com/acme/hop/issues/12`. Bitbucket keys accept the same forms
and URLs such as `https://bitbucket.org/acme/hop/issues/12`. Use `--print` on a
provider alias to print the URL instead of opening the browser.

Jira uses the REST API v2 (`/rest/api/2`), GitLab uses REST API v4
(`/api/v4`), GitHub uses REST API v3 (`/api/v3`) and Bitbucket uses REST API
2.0 (`/2.0`). Opening a ticket only needs the base URL; search and create need
the API token. Adding another
provider means implementing `internal/providers.TicketProvider`, registering a
factory, and adding its config block. The CLI, TUI, and web UI stay unchanged.

## Browser shortcuts

`hop link` opens a configured URL by keyword. It is separate from the pod
observability links: shortcuts are global browser bookmarks. In a terminal,
running `hop link` without terms opens an interactive list; `hop link --tui
ticket` opens it pre-filtered.

```bash
hop link                 # interactive shortcut list
hop link --tui ticket    # interactive list filtered by "ticket"
hop link grafana         # open the best match directly
hop link --list
hop link --print jira
hop config shortcut add swagger https://api.example.com/swagger api openapi
hop config shortcut add jira https://jira.example.com --keywords jira,ticket,bug
hop config shortcut list
hop config shortcut remove jira
```

Links TUI keys: `↑↓`/`j k` move, `/` filter, `enter`/`o` open, `y` copy the
URL, `e` edit, `a` add, `d` delete (then `y` to confirm), `r` reload, `?`
help, `q` quit.

```yaml
shortcuts:
  - name: grafana
    keywords: [grafana, metrics, dashboards]
    description: "Grafana home"
    url: "https://grafana.example.com"
  - name: swagger
    keywords: [swagger, api, openapi]
    url: "https://api.example.com/swagger"
  - name: jira
    keywords: [jira, ticket, bug]
    url: "https://jira.example.com"
```

Matching uses the shortcut name, keywords, description, and URL. All arguments
must match. The best match is opened with `$BROWSER` when set, then the platform
default; use `--print`
for the URL, `--json` for machine output, `--list` to inspect candidates, or
`--tui` to force the interactive list. Shortcuts also appear in the unified web
UI for one-click access.

## Aliases

Aliases are quick actions that sit next to shortcuts but can also run commands.
Each alias defines exactly one of `url` or `command`, plus an optional `icon`
(emoji, short text or image URL). Link aliases open in the browser and command
aliases run locally, or over SSH when `server` names a configured VM/connection.
The web page and palette can copy the target or run/open it directly.
`confirm: true` asks before execution in the web UI, and `timeout` defaults to
`5m`.

```bash
hop alias                  # list configured aliases
hop alias restart-api      # run the best matching command alias
hop alias grafana          # open the best matching link alias
hop alias --list
hop alias --print grafana
hop alias --copy restart-api
hop config alias add grafana https://grafana.example.com --icon "📊" --keywords grafana,metrics
hop config alias add restart-api --command "systemctl restart checkout-api" --icon "🛠" --server prod-api-01 --confirm --timeout 30s
hop config alias list
hop config alias remove restart-api
```

Aliases appear at the top of the cockpit shell, in the web `/aliases` page,
in the global palette, and as footer shortcuts (up to `Alt+8`) across the web
UI. Double-click or right-click a footer alias to edit it in place. Matching
uses the alias name, keywords, description, URL/command and target server.

## Cache

- An in-memory snapshot avoids re-running a search during `cache_ttl`.
- An on-disk snapshot is kept in `os.UserCacheDir()/hop`
  (usually `~/.cache/hop`).
- `cache_ttl: 0` disables the cache.
- `hop cache dir` and `hop cache clear` manage the directory.
- A cluster error no longer discards the snapshot: pods from the last cache are
  merged for the failed context, and the partial snapshot is still cached.
- AWS EKS exec-token files live under `os.UserCacheDir()/hop/aws-tokens/` and
  are refreshed only after expiry.

## Architecture

```text
cmd/hop              entry point
internal/cli          Cobra, flags, commands
internal/config       YAML config, split files, contexts, imports, workspaces
internal/kube         kubeconfig, contexts, pods, nodes, client-go
internal/search       tag and time parsing, fuzzy engine
internal/app          snapshots, cache, ranking, orchestration
internal/dashboard    Kubernetes overview, metrics, grouping, server checks
internal/attention    unified triage across pods, apps and servers
internal/doctor       config and integration checks shared by CLI and web
internal/tui          Bubble Tea
internal/servers      SSH config, VM inventory, EC2 discovery, checks
internal/diag         shared diagnostic report, pod/VM/app rules and probes
internal/providers    ticket provider interfaces, registry, Jira/GitLab/GitHub/Bitbucket adapters
internal/containers   Docker/Podman inventory, ranking and actions
internal/files        local/SSH and S3 sources, copy and HTTP serving
internal/registry     container registry search and tag lookup
internal/repos        local Git discovery and remote clone metadata
internal/plugins      built-in cockpit sources and external plugin loading
internal/plugin       source contract, items and registry
internal/glob         glob matching shared by filters and import lists
internal/secret       token/env/command credential resolution
internal/web          HTTP server, templates, assets
internal/actions      kubectl, k9s, logs, browser, clipboard
internal/cache        on-disk cache
internal/demo         synthetic demo runtime and fixtures
internal/version      build metadata
```

Pods are read through `v1`; VM inventory merges SSH/config hosts, explicit
`servers` and read-only cloud discovery (EC2). No CRDs, no Kubernetes resource
mutations, no remote VM provisioning or cloud mutations.

## Development

```bash
gofmt -w .
go vet ./...
go test -race ./...
go build ./...
```

Targeted tests:

```bash
go test ./internal/search    # time and filter parsing
go test ./internal/kube      # nodes and pod detail
go test ./internal/web       # handlers and templates
go test ./internal/tui       # TUI rendering
go test ./internal/config    # config, split files, contexts and imports
go test ./internal/servers   # SSH inventory, cloud discovery and checks
go test ./internal/files     # local/SSH/S3 sources and transfers
go test ./internal/demo      # synthetic demo runtime
go test ./internal/containers
go test ./internal/providers/...
```

Build with version metadata:

```bash
go build -ldflags "-X github.com/SlimaineB/hop/internal/version.Version=v0.1.0" \
  -o hop ./cmd/hop
```

`Commit` and `Date` are also available via `-X` if you want to automate the
version in CI.

## Local lab

`lab/` starts a lightweight local stack for trying tickets, SSH, containers,
and S3 without external services:

- Jira mock on `127.0.0.1:8081`;
- GitLab mock on `127.0.0.1:8082`;
- OpenSSH server on `127.0.0.1:2222` (key-only user `hop`);
- LocalStack S3 on `127.0.0.1:4566`, seeded with `artifacts`, `backups`, and
  `empty`, plus 60 `lab-{dev,staging,prod}-{service}-{kind}` buckets for testing
  S3 search in the UI, including a 64 MiB `large.bin` and a `bulk/` prefix for
  multipart and recursive transfer tests;
- generated `files.sources` with `local` (the lab directory) and `vm` (the
  OpenSSH container), so bucket-to-VM copies work out of the box.

```bash
./lab/up.sh
source lab/env.sh

hop issue LAB-1 --print
hop issue new "Lab issue" --print
hop gitlab "checkout"
hop gitlab 1 --print
hop ssh lab-ssh uptime
hop server lab-ssh --check
hop ctr --running

hop s3
hop s3 ls lab:                    # 63 buckets
hop s3 ls lab:artifacts
hop s3 ls lab:artifacts/2026
hop s3 cat lab:artifacts/README.txt
hop s3 cp lab:artifacts/README.txt backup:README.txt
hop s3 cp lab:artifacts/README.txt vm:README.txt
hop s3 cp vm:README.txt lab:artifacts/from-vm.txt
hop s3 cp lab:artifacts/large.bin ./large.bin --part-concurrency 16
hop s3 cp ./large.bin lab:artifacts/large-copy.bin --part-size 8 --part-concurrency 16
hop s3 cp -r lab:artifacts/bulk ./bulk --concurrency 16
hop s3 serve lab:artifacts
hop web                          # /files: browse and drag between lab, vm and local

./lab/down.sh
```

`up.sh` builds the images, generates `lab/keys/id_ed25519` and creates
`lab/ssh_config`, `lab/hop.yaml`, and `lab/env.sh`. Generated files and keys are
ignored by Git. Mock and S3 state is in memory and resets when the containers
restart. The lab tokens are fake (`JIRA_TOKEN` and `GITLAB_TOKEN` are set to
`lab-token`); S3 uses the LocalStack defaults (`test` / `test`) and the
`lab`/`backup` sources from `hop.yaml`, plus `local` and `vm` file sources for
cross-backend copies and the `/files` page. `lab` is the S3 source that lists
every bucket; `backup` is a separate S3 source pinned to the `backups` bucket.

## Limitations

- Pod search covers Kubernetes pods only. VM search covers SSH/config hosts,
  explicit `servers` and live cloud providers; it does not provision machines.
- `kubectl logs` has no end bound: `--since-time` applies the start, but the
  stream stays open.
- Node details depend on `get node` RBAC permissions.
- `k9s` must be installed separately; `ssh` must be installed for VM actions.
- The web server is intended for local use.
- Bundled ticket providers are Jira (REST v2), GitLab (REST v4), GitHub
  (REST v3) and Bitbucket (REST 2.0); search and create need network access
  plus a token. Additional providers require implementing the Go interface.
- Cloud discovery is read-only: EC2 instances are listed and filtered, never
  started, stopped or modified.
- The example links and browser shortcuts point to `example.com`: adapt them to
  your Grafana / Loki / Mimir / Jira setup.
- `k8s.io/client-go` is pinned to `v0.35.10` to stay compatible with Go 1.25.

## Security

By default, the web UI listens only on `127.0.0.1`. Do not expose it on a public
interface without authentication or a reverse proxy.

`hop` does not copy your Kubernetes credentials, SSH keys or AWS credentials: it
uses your kubeconfigs, SSH agent/config and the standard AWS credential chain
directly. The config created by `config init` is `0600`. The cache contains pod
metadata, not Kubernetes secrets. Machine checks only run read-only inspection
commands. Alias commands run only after an explicit user action and are bounded
by their configured timeout. Browser shortcuts only accept `http` and `https` URLs and open them
with the default browser. Issue tokens can be configured inline or read from
`*_env` variables. Prefer environment variables: inline tokens are stored in
the config and visible in the YAML editor (`hop config show` masks them).
