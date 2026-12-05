(function () {
  "use strict";

  const hop = window.hop;
  const h = hop.escapeHTML;
  const portal = document.getElementById("app-portal");
  if (!portal) return;
  const appName = portal.getAttribute("data-app") || "";
  const state = { live: true, timer: null, loading: false, data: null, revealed: {}, logKind: "" };
  const commandUI = { dialog: null, title: null, command: null, output: null, status: null, stop: null, controller: null };

  function el(id) { return document.getElementById(id); }

  function safeHref(value) { return hop.safeHref(value) || ""; }

  function iconHTML(icon, className) {
    if (!icon) return "";
    const cls = className || "ap-icon";
    if (/^(?:https?:)?\/\//i.test(icon) || /^\/(?!\/)/.test(icon) || /^data:image\//i.test(icon)) {
      return '<img class="' + cls + '" src="' + h(icon) + '" alt="" loading="lazy">';
    }
    return '<span class="' + cls + '" aria-hidden="true">' + h(icon) + '</span>';
  }

  function tone(verdict) {
    if (verdict === "critical") return "err";
    if (verdict === "warning") return "warn";
    if (verdict === "info" || verdict === "ok" || verdict === "healthy") return "ok";
    return "muted";
  }

  function verdictLabel(value) {
    if (value === "critical") return "Down";
    if (value === "warning") return "Degraded";
    if (!value || value === "info" || value === "ok" || value === "healthy") return "Healthy";
    return String(value).replace(/_/g, " ");
  }

  function duration(ns) {
    const value = Number(ns || 0) / 1e6;
    if (value >= 1000) return (value / 1000).toFixed(2) + "s";
    return Math.round(value) + "ms";
  }

  function count(value) { return Number(value || 0).toLocaleString("en-US"); }

  function badge(label, cls) {
    return '<span class="badge ' + h(cls || "") + '">' + h(label) + '</span>';
  }

  function stat(label, value, sub, cls) {
    return '<article class="ap-stat ' + h(cls || "") + '">' +
      '<span class="ap-stat-label">' + h(label) + '</span>' +
      '<strong class="ap-stat-value">' + h(value) + '</strong>' +
      (sub ? '<span class="ap-stat-sub">' + h(sub) + '</span>' : "") +
      '</article>';
  }

  function section(title, kicker, body, actions) {
    return '<section class="ap-section">' +
      '<header class="ap-section-head"><div><span class="section-kicker">' + h(kicker || "") + '</span><h2>' + h(title) + '</h2></div>' +
      (actions ? '<div class="ap-section-actions">' + actions + '</div>' : "") + '</header>' +
      body + '</section>';
  }

  function empty(text) { return '<p class="ap-empty">' + h(text) + '</p>'; }

  function header(data) {
    const app = data.app || {};
    const report = data.report || {};
    const verdict = report.verdict || "unknown";
    const title = app.title || app.name || appName;
    const host = app.host ? app.host + (app.port ? ":" + app.port : "") : "";
    const tags = (app.tags || []).map(function (tag) { return badge(tag); }).join("");
    const actions = [];
    if (data.version) actions.push('<span class="ap-version">v' + h(data.version) + '</span>');
    if (app.health_url) actions.push('<a class="button ghost" href="' + h(safeHref(app.health_url)) + '" target="_blank" rel="noopener">Health</a>');
    if (app.metrics_url) actions.push('<a class="button ghost" href="' + h(safeHref(app.metrics_url)) + '" target="_blank" rel="noopener">Metrics</a>');
    actions.push('<button class="ghost config-action" type="button" data-page-config="apps" data-page-config-name="' + h(app.name || appName) + '" data-page-config-title="Applications">Configure</button>');
    actions.push('<button class="ghost" id="app-refresh" type="button">Refresh</button>');
    actions.push('<button class="ghost live-btn ' + (state.live ? "on" : "") + '" id="app-live" type="button" aria-pressed="' + (state.live ? "true" : "false") + '"><span class="live-dot" aria-hidden="true"></span>Live</button>');
    return '<section class="ap-hero">' +
      '<div class="ap-hero-main">' +
        '<span class="eyebrow">application portal</span>' +
        '<h1>' + iconHTML(app.icon, "ap-hero-icon") + h(title) + '<span class="ap-hero-status status-' + h(tone(verdict)) + '"><span class="ap-hero-dot" aria-hidden="true"></span>' + h(verdictLabel(verdict)) + '</span></h1>' +
        (app.description ? '<p class="lede">' + h(app.description) + '</p>' : "") +
        '<div class="pod-badges">' +
          (app.env ? badge(app.env, "env env-" + String(app.env).toLowerCase()) : "") +
          (host ? badge(host, "mono") : "") +
          (report.summary ? '<span class="ap-summary">' + h(report.summary) + '</span>' : "") +
          tags +
        '</div>' +
      '</div>' +
      '<div class="ap-hero-actions"><div class="dash-actions">' + actions.join("") + '</div></div>' +
      '</section>';
  }

  function stats(data) {
    const stats = data.stats || {};
    const report = data.report || {};
    const serverTone = stats.servers_down ? "err" : (stats.servers_warn ? "warn" : "ok");
    const podTone = (stats.failed || stats.not_ready) ? "warn" : "ok";
    const probeTone = stats.probes && stats.probes_ok < stats.probes ? "warn" : "ok";
    const findingsTone = report.findings && report.findings.length ? tone(report.verdict) : "ok";
    return '<section class="ap-stats">' +
      stat("pods", count(stats.pods), stats.ready + " ready · " + stats.restarts + " restarts", podTone) +
      stat("contexts", count(stats.contexts), stats.namespaces + " namespaces", "") +
      stat("vms", count(stats.servers), stats.servers_down + " down · " + stats.servers_warn + " warn", serverTone) +
      stat("probes", count(stats.probes_ok) + "/" + count(stats.probes), "live checks", probeTone) +
      stat("findings", count(stats.findings), report.verdict || "no verdict", findingsTone) +
      '</section>';
  }

  function credentialControl(link, linkIndex, cred, credIndex) {
    const key = linkIndex + ":" + credIndex;
    const revealed = state.revealed[key];
    const value = revealed && revealed.value ? revealed.value : "";
    const secret = Boolean(cred.secret);
    const label = cred.name || cred.kind || "credential";
    return '<div class="ap-cred" data-cred-key="' + h(key) + '">' +
      '<button class="ap-cred-btn" type="button" data-credential data-link="' + linkIndex + '" data-cred="' + credIndex + '" data-secret="' + (secret ? "1" : "0") + '">' +
        '<span class="ap-cred-dot" aria-hidden="true"></span>' + h(label) +
        (cred.kind && cred.kind !== label ? '<small>' + h(cred.kind) + '</small>' : "") +
      '</button>' +
      '<code class="ap-cred-value" ' + (value ? "" : "hidden") + '>' + h(value ? (secret && !revealed.shown ? "••••••••••••" : value) : "") + '</code>' +
      (value ? '<button class="ap-cred-copy" type="button" data-copy-cred="' + h(key) + '">Copy</button>' : "") +
      (value && secret ? '<button class="ap-cred-show" type="button" data-show-cred="' + h(key) + '">' + (revealed.shown ? "Hide" : "Show") + '</button>' : "") +
      '</div>';
  }

  function linkCard(link, index) {
    const label = link.name || link.kind || "link";
    const href = safeHref(link.url);
    const creds = (link.credentials || []).map(function (cred, credIndex) {
      return credentialControl(link, index, cred, credIndex);
    }).join("");
    return '<article class="ap-link-card">' +
      '<div class="ap-link-head">' +
        iconHTML(link.icon, "ap-link-icon") +
        '<div><h3>' + h(label) + '</h3><span class="muted small">' + h(link.kind || "link") + '</span></div>' +
        (href ? '<a class="ap-link-open" href="' + h(href) + '" target="_blank" rel="noopener">Open ↗</a>' : '<span class="pill muted">no url</span>') +
      '</div>' +
      (creds ? '<div class="ap-creds">' + creds + '</div>' : '<p class="ap-link-note">No credentials attached.</p>') +
      '</article>';
  }

  function links(data) {
    const app = data.app || {};
    const items = app.links || [];
    if (!items.length) return section("Links", "entry points", empty("No links configured. Add links in the app config."));
    return section("Links", "entry points", '<div class="ap-links">' + items.map(linkCard).join("") + '</div>', '<span class="muted small">credentials resolve on click</span>');
  }

  function commandCard(item, index) {
    return '<article class="ap-command-card">' +
      '<div class="ap-command-copy"><h3>' + h(item.name || "Command") + '</h3>' +
        (item.description ? '<p>' + h(item.description) + '</p>' : "") +
        '<code>' + h(item.command || "") + '</code>' +
        '<span class="muted small">' + (item.server ? "on " + h(item.server) + " over SSH" : "locally") + '</span>' +
      '</div>' +
      '<div class="ap-command-actions">' +
        (item.confirm ? '<span class="pill warn">confirm</span>' : "") +
        '<button class="button small" type="button" data-run-command data-command-index="' + index + '">Run</button>' +
      '</div>' +
      '</article>';
  }

  function commands(data) {
    const items = (data.app && data.app.commands) || [];
    if (!items.length) return "";
    return section("Commands", "actions", '<div class="ap-commands">' + items.map(commandCard).join("") + '</div>', '<span class="muted small">runs locally or on a configured connection over SSH</span>');
  }

  function ensureCommandDialog() {
    if (commandUI.dialog) return commandUI.dialog;
    const dialog = document.createElement("dialog");
    dialog.className = "ap-command-dialog";
    dialog.innerHTML = '<div class="ap-command-head">' +
      '<div><span class="section-kicker">custom command</span><h2 id="app-command-title">Command</h2></div>' +
      '<button class="ghost small" type="button" data-command-close aria-label="Close command output">Close</button>' +
      '</div>' +
      '<div class="ap-command-meta"><code></code><span class="ap-command-status">starting</span></div>' +
      '<pre class="ap-command-output" tabindex="0"></pre>' +
      '<div class="ap-command-foot">' +
        '<span class="muted small">Output is streamed live. Stop terminates the process group.</span>' +
        '<div class="ap-command-buttons"><button class="ghost" type="button" data-command-stop>Stop</button>' +
        '<button class="button" type="button" data-command-close>Close</button></div>' +
      '</div>';
    document.body.appendChild(dialog);
    commandUI.dialog = dialog;
    commandUI.title = dialog.querySelector("#app-command-title");
    commandUI.command = dialog.querySelector(".ap-command-meta code");
    commandUI.status = dialog.querySelector(".ap-command-status");
    commandUI.output = dialog.querySelector(".ap-command-output");
    commandUI.stop = dialog.querySelector("[data-command-stop]");
    dialog.querySelectorAll("[data-command-close]").forEach(function (button) {
      button.addEventListener("click", closeCommandDialog);
    });
    commandUI.stop.addEventListener("click", function () {
      if (commandUI.controller) commandUI.controller.abort();
      setCommandStatus("stopped", "warn");
    });
    dialog.addEventListener("cancel", function (event) {
      event.preventDefault();
      closeCommandDialog();
    });
    dialog.addEventListener("click", function (event) {
      if (event.target === dialog) closeCommandDialog();
    });
    return dialog;
  }

  function openCommandDialog(item) {
    const dialog = ensureCommandDialog();
    commandUI.title.textContent = item.name || "Command";
    commandUI.command.textContent = item.command || "";
    commandUI.output.textContent = "";
    commandUI.stop.disabled = false;
    setCommandStatus("starting", "");
    if (!dialog.open) dialog.showModal();
  }

  function closeCommandDialog() {
    if (commandUI.controller) commandUI.controller.abort();
    if (commandUI.dialog && commandUI.dialog.open) commandUI.dialog.close();
  }

  function setCommandStatus(text, toneClass) {
    if (!commandUI.status) return;
    commandUI.status.textContent = text || "";
    commandUI.status.className = "ap-command-status" + (toneClass ? " " + toneClass : "");
  }

  function appendCommandOutput(text) {
    if (!commandUI.output || !text) return;
    commandUI.output.appendChild(document.createTextNode(text));
    commandUI.output.scrollTop = commandUI.output.scrollHeight;
  }

  function handleCommandEvent(line) {
    line = line.trim();
    if (!line) return;
    let event;
    try { event = JSON.parse(line); } catch (error) { appendCommandOutput(line + "\n"); return; }
    if (event.type === "output") {
      appendCommandOutput(event.data || "");
      return;
    }
    if (event.type === "start") {
      setCommandStatus("running" + (event.timeout ? " · " + event.timeout : ""), "");
      return;
    }
    if (event.type === "exit") {
      const code = Number(event.code || 0);
      if (event.error) appendCommandOutput("\n[" + event.error + "]\n");
      if (!commandUI.output.textContent) appendCommandOutput("(no output)\n");
      setCommandStatus(code === 0 ? "done · exit 0" : "exit " + code, code === 0 ? "ok" : "err");
      commandUI.stop.disabled = true;
    }
  }

  async function runCommand(button) {
    const index = Number(button.getAttribute("data-command-index"));
    const items = (state.data && state.data.app && state.data.app.commands) || [];
    const item = items[index];
    if (!item) return;
    if (item.confirm && !window.confirm('Run "' + (item.name || "command") + '"?\n\n' + (item.command || ""))) return;
    if (commandUI.controller) commandUI.controller.abort();
    openCommandDialog(item);
    const controller = new AbortController();
    commandUI.controller = controller;
    button.disabled = true;
    const handleLine = function (line) {
      if (commandUI.controller === controller) handleCommandEvent(line);
    };
    try {
      const response = await fetch("/api/app/command", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/x-ndjson" },
        body: JSON.stringify({ app: appName, index: index }),
        signal: controller.signal
      });
      if (!response.ok) {
        const payload = await response.json().catch(function () { return {}; });
        throw new Error(payload.error || "command request failed (" + response.status + ")");
      }
      if (!response.body) throw new Error("streaming output is not supported by this browser");
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      while (true) {
        const chunk = await reader.read();
        if (chunk.done) break;
        buffer += decoder.decode(chunk.value, { stream: true });
        const lines = buffer.split("\n");
        buffer = lines.pop() || "";
        lines.forEach(handleLine);
      }
      buffer += decoder.decode();
      if (buffer.trim()) handleLine(buffer);
    } catch (error) {
      if (commandUI.controller === controller) {
        if (error.name === "AbortError") {
          setCommandStatus("stopped", "warn");
        } else {
          setCommandStatus(error.message || "failed", "err");
          appendCommandOutput("\n[error] " + (error.message || "failed") + "\n");
        }
      }
    } finally {
      button.disabled = false;
      if (commandUI.controller === controller) {
        commandUI.controller = null;
        if (commandUI.stop) commandUI.stop.disabled = true;
      }
    }
  }

  function podRows(pods) {
    return pods.map(function (pod) {
      const toneClass = pod.phase === "Failed" || !pod.ready ? "warn" : "ok";
      return '<div class="ap-pod-row status-' + h(toneClass) + '">' +
        '<a class="ap-pod-name" href="' + h(pod.url) + '">' + h(pod.name) + '</a>' +
        '<span class="ap-pod-app">' + h(pod.app || "—") + '</span>' +
        (pod.component ? badge(pod.component, "muted") : "") +
        badge(pod.phase || "unknown", pod.phase === "Running" && pod.ready ? "ok" : toneClass) +
        '<span class="ap-pod-sub">' + (pod.ready ? "ready" : "not ready") + ' · ' + count(pod.restarts) + ' restarts</span>' +
        '<span class="ap-pod-sub">' + h(pod.node || "—") + '</span>' +
        '<time class="ap-pod-sub">' + h(pod.age || "—") + '</time>' +
        '</div>';
    }).join("");
  }

  function componentCard(component) {
    const host = component.host ? component.host + (component.port ? ":" + component.port : "") : "";
    const logs = (component.log_paths || []).map(function (path, index) {
      return '<a class="diag-link" href="/api/diagnostics/app/logs?app=' + encodeURIComponent(appName) + '&component=' + component.index + '&path=' + index + '" target="_blank" rel="noopener">logs ' + (index + 1) + '</a>';
    }).join("");
    const vms = (component.servers || []).map(function (name) {
      return '<a class="diag-link" href="/server?name=' + encodeURIComponent(name) + '">' + h(name) + '</a>';
    }).join("");
    const kube = (component.kubernetes || []).map(function (target) {
      return '<span class="pill muted">' + h((target.context || "ctx") + " / " + (target.namespace || "all")) + '</span>';
    }).join("");
    const actions = [];
    if (component.health_url) actions.push('<a class="diag-link" href="' + h(safeHref(component.health_url)) + '" target="_blank" rel="noopener">health</a>');
    if (component.metrics_url) actions.push('<a class="diag-link" href="' + h(safeHref(component.metrics_url)) + '" target="_blank" rel="noopener">metrics</a>');
    return '<article class="ap-link-card">' +
      '<div class="ap-link-head"><div><h3>' + h(component.title || component.name) + '</h3>' +
        '<span class="muted small">' + h(component.name + (host ? " · " + host : "")) + '</span></div>' +
        (component.version ? '<span class="pill ok">v' + h(component.version) + '</span>' : "") +
      '</div>' +
      (actions.length ? '<div class="ap-inline-links">' + actions.join("") + '</div>' : "") +
      (logs ? '<div class="ap-subblock"><h4>Logs</h4><div class="ap-inline-links">' + logs + '</div></div>' : "") +
      (vms ? '<div class="ap-subblock"><h4>VMs</h4><div class="ap-inline-links">' + vms + '</div></div>' : "") +
      (kube ? '<div class="ap-subblock"><h4>Kubernetes</h4><div class="ap-inline-links">' + kube + '</div></div>' : "") +
      '</article>';
  }

  function components(data) {
    const items = (data.app && data.app.components) || [];
    if (!items.length) return "";
    return section("Components", "runtime", '<div class="ap-links">' + items.map(componentCard).join("") + '</div>');
  }

  function pods(data) {
    const app = data.app || {};
    const items = data.pods || [];
    const targets = app.kubernetes || [];
    let body;
    if (!items.length) {
      body = empty(targets.length ? "No pods matched the configured Kubernetes targets." : "No Kubernetes targets configured for this app.");
    } else {
      const groups = {};
      items.forEach(function (pod) {
        const key = pod.context + "\u0000" + pod.namespace;
        if (!groups[key]) groups[key] = [];
        groups[key].push(pod);
      });
      body = '<div class="ap-pod-groups">' + Object.keys(groups).map(function (key) {
        const parts = key.split("\u0000");
        const pods = groups[key];
        return '<div class="ap-pod-group">' +
          '<div class="ap-pod-group-head"><span class="ap-ctx">' + h(parts[0] || "ctx") + '</span><span class="sep">/</span><b>' + h(parts[1] || "default") + '</b><span class="muted small">' + pods.length + ' pod' + (pods.length === 1 ? "" : "s") + '</span></div>' +
          '<div class="ap-pod-table">' + podRows(pods) + '</div>' +
          '</div>';
      }).join("") + '</div>';
    }
    const actions = targets.map(function (target) {
      const query = [];
      if (target.context) query.push("context:" + target.context);
      if (target.namespace) query.push("namespace:" + target.namespace);
      query.push(target.query || app.name || "");
      return '<a class="diag-link" href="/kubernetes?q=' + encodeURIComponent(query.join(" ")) + '">' + h((target.context || "ctx") + " / " + (target.namespace || "all")) + '</a>';
    }).join("");
    return section("Pods", "runtime", body, actions);
  }

  function pct(value) {
    if (!value) return "—";
    return Math.max(0, Math.min(100, Math.round(value))) + "%";
  }

  function serverCard(server) {
    const status = server.status || "unknown";
    const toneClass = status === "down" ? "err" : (status === "warn" ? "warn" : (status === "ok" ? "ok" : "muted"));
    const memory = server.memory_total ? Math.round((server.memory_used / server.memory_total) * 100) : 0;
    const disk = server.disk_percent || (server.disk_total ? Math.round((server.disk_used / server.disk_total) * 100) : 0);
    return '<article class="ap-server status-' + h(toneClass) + '">' +
      '<div class="ap-server-head"><div><h3><a href="' + h(server.url) + '">' + h(server.name) + '</a></h3>' +
        '<span class="muted small">' + h([server.env, server.host, server.user].filter(Boolean).join(" · ") || "inventory") + '</span></div>' +
        '<span class="pill ' + toneClass + '">' + h(status) + '</span></div>' +
      '<div class="ap-server-metrics">' +
        '<div><span>load</span><b>' + h(server.load || "—") + '</b><small>' + h(server.cpus ? server.cpus + " CPUs" : "") + '</small></div>' +
        '<div><span>memory</span><b>' + pct(memory) + '</b><small>' + h(server.uptime || "") + '</small></div>' +
        '<div><span>disk</span><b>' + pct(disk) + '</b><small>' + h(server.failed_units ? server.failed_units + " failed units" : "") + '</small></div>' +
      '</div>' +
      (server.error ? '<p class="ap-server-error">' + h(server.error) + '</p>' : "") +
      '<div class="ap-server-actions">' +
        (server.ssh_command ? '<button class="ghost small" type="button" data-copy="' + h(server.ssh_command) + '">Copy SSH</button>' : "") +
        (server.health_url ? '<a class="ghost small" href="' + h(safeHref(server.health_url)) + '" target="_blank" rel="noopener">Health</a>' : "") +
        '<a class="ghost small" href="' + h(server.url) + '">Open VM</a>' +
      '</div>' +
      '</article>';
  }

  function servers(data) {
    const app = data.app || {};
    const items = data.servers || [];
    if (!items.length) return section("VMs", "infrastructure", empty(app.servers && app.servers.length ? "Configured VMs were not found in inventory." : "No VMs configured for this app."));
    return section("VMs", "infrastructure", '<div class="ap-servers">' + items.map(serverCard).join("") + '</div>');
  }

  function probeRow(probe) {
    const cls = probe.ok ? "ok" : tone(probe.severity);
    const label = probe.ok ? "ok" : (probe.severity || "failed");
    return '<li class="diag-probe ' + h(cls) + '">' +
      '<span class="diag-probe-dot" aria-hidden="true"></span>' +
      '<span class="diag-probe-name"><b>' + h(probe.title || probe.id || "probe") + '</b><small>' + h(probe.type || "") + '</small></span>' +
      '<span class="diag-probe-state">' + h(label) + '</span>' +
      '<span class="diag-probe-detail">' + h(probe.error || probe.summary || "") + '</span>' +
      '<time>' + h(duration(probe.duration_ns)) + '</time>' +
      '</li>';
  }

  function findingBlock(finding) {
    const evidence = (finding.evidence || []).map(function (item) { return '<li>' + h(item) + '</li>'; }).join("");
    return '<article class="diag-finding sev-' + h(finding.severity) + '">' +
      '<div class="diag-finding-head"><span class="diag-sev">' + h(finding.severity) + '</span><h3>' + h(finding.title) + '</h3></div>' +
      (finding.detail ? '<p>' + h(finding.detail) + '</p>' : "") +
      (evidence ? '<ul class="diag-evidence">' + evidence + '</ul>' : "") +
      (finding.remedy ? '<p class="diag-remedy"><b>Next:</b> ' + h(finding.remedy) + '</p>' : "") +
      '</article>';
  }

  function logIndex(targets) {
    let kind = state.logKind;
    if (!kind) {
      try { kind = window.localStorage.getItem("hop-app-log-backend") || ""; } catch (error) { kind = ""; }
    }
    const index = targets.findIndex(function (target) { return target.kind === kind; });
    if (index >= 0) return index;
    const loki = targets.findIndex(function (target) { return target.kind === "loki"; });
    return loki >= 0 ? loki : 0;
  }

  function syncLogControls() {
    const targets = (state.data && state.data.app && state.data.app.log_targets) || [];
    const select = portal.querySelector("[data-log-provider]");
    if (!targets.length || !select) return;
    const target = targets[Number(select.value)] || targets[0];
    const open = portal.querySelector("[data-log-open]");
    const query = portal.querySelector("[data-log-query]");
    const copy = portal.querySelector("[data-log-copy]");
    const href = safeHref(target.url);
    if (open) {
      open.hidden = !href;
      if (href) open.href = href;
    }
    if (query) {
      query.hidden = !target.query;
      query.textContent = target.query || "";
    }
    if (copy) copy.hidden = !target.query;
  }

  function logs(data) {
    const app = data.app || {};
    const targets = app.log_targets || [];
    const paths = app.log_paths || [];
    if (!targets.length && !paths.length) return "";
    let backends = "";
    if (targets.length) {
      const selected = logIndex(targets);
      const target = targets[selected];
      const href = safeHref(target.url);
      backends = '<div class="ap-log-controls">' +
        '<label class="ap-log-provider"><span>Backend</span><select data-log-provider>' +
          targets.map(function (item, index) {
            return '<option value="' + index + '"' + (index === selected ? " selected" : "") + '>' + h(item.name || item.kind || "logs") + '</option>';
          }).join("") +
        '</select></label>' +
        '<a class="button small" data-log-open href="' + h(href) + '" target="_blank" rel="noopener"' + (href ? "" : " hidden") + '>Open</a>' +
        '<button class="ghost small" type="button" data-log-copy' + (target.query ? "" : " hidden") + '>Copy query</button>' +
        '</div>' +
        '<code class="ap-log-query" data-log-query' + (target.query ? "" : " hidden") + '>' + h(target.query || "") + '</code>' +
        (target.context || target.namespace ? '<p class="ap-log-scope muted small">' + h([target.context, target.namespace].filter(Boolean).join(" / ")) + '</p>' : "");
    }
    const files = paths.map(function (path, index) {
      return '<a class="diag-link" href="/api/diagnostics/app/logs?app=' + encodeURIComponent(appName) + '&path=' + index + '" target="_blank" rel="noopener">logs ' + (index + 1) + '</a>';
    }).join("");
    const fileBlock = files ? '<div class="ap-subblock"><h4>Local files</h4><div class="ap-inline-links">' + files + '</div></div>' : "";
    return section("Logs", "observability", backends + fileBlock);
  }

  function monitoring(data) {
    const report = data.report || {};
    const probes = (report.probes || []).map(probeRow).join("");
    const findings = (report.findings || []).map(findingBlock).join("");
    const deps = (data.app && data.app.dependencies) || [];
    const depLinks = deps.map(function (dep) {
      return '<a class="diag-link" href="/api/diagnostics/app/dependency?app=' + encodeURIComponent(appName) + '&index=' + dep.index + '" target="_blank" rel="noopener">' + h((dep.name || dep.type || "dependency") + (dep.type && dep.type !== dep.name ? " · " + dep.type : "")) + '</a>';
    }).join("");
    let body = '<div class="ap-monitor-grid">' +
      '<div><h3>Probes</h3>' + (probes ? '<ul class="diag-probes">' + probes + '</ul>' : empty("No probes reported.")) + '</div>' +
      '<div><h3>Context</h3>' +
        '<dl class="kv kv-3 ap-kv">' +
          '<div><dt>verdict</dt><dd><span class="pill ' + tone(report.verdict) + '">' + h(verdictLabel(report.verdict)) + '</span></dd></div>' +
          '<div><dt>duration</dt><dd>' + h(duration(report.duration_ns)) + '</dd></div>' +
          '<div><dt>summary</dt><dd>' + h(report.summary || "—") + '</dd></div>' +
        '</dl>' +
        (depLinks ? '<div class="ap-subblock"><h4>Dependencies</h4><div class="ap-inline-links">' + depLinks + '</div></div>' : "") +
      '</div>' +
      '</div>' +
      (findings ? '<div class="ap-subblock"><h4>Findings</h4><div class="diag-list">' + findings + '</div></div>' : '<p class="muted small">No finding on this app.</p>');
    if ((data.errors || []).length) {
      body += '<div class="ap-errors"><h3>Collection issues</h3><ul>' + data.errors.map(function (item) { return '<li>' + h(item) + '</li>'; }).join("") + '</ul></div>';
    }
    return section("Monitoring", "health", body);
  }

  function render(data) {
    state.data = data;
    portal.innerHTML = header(data) + stats(data) + '<div class="ap-grid">' +
      '<div class="ap-col-main">' + commands(data) + components(data) + pods(data) + servers(data) + '</div>' +
      '<div class="ap-col-side">' + links(data) + logs(data) + monitoring(data) + '</div>' +
      '</div>';
    syncLogControls();
    bind();
  }

  function bind() {
    const refresh = el("app-refresh");
    if (refresh) refresh.addEventListener("click", run);
    const live = el("app-live");
    if (live) live.addEventListener("click", function () { setLive(!state.live); });
  }

  function showError(error) {
    const target = el("app-portal-errors");
    if (!target) return;
    target.hidden = false;
    target.innerHTML = "<details open><summary>Portal request failed</summary><ul><li>" + h(error.message || "unknown error") + "</li></ul></details>";
  }

  async function run() {
    if (state.loading) return;
    state.loading = true;
    const button = el("app-refresh");
    if (button) button.disabled = true;
    try {
      const response = await fetch("/api/app?name=" + encodeURIComponent(appName), { headers: { Accept: "application/json" } });
      if (!response.ok) throw new Error("app request failed (" + response.status + ")");
      render(await response.json());
      const errors = el("app-portal-errors");
      if (errors) { errors.hidden = true; errors.innerHTML = ""; }
    } catch (error) {
      showError(error);
    } finally {
      state.loading = false;
      const current = el("app-refresh");
      if (current) current.disabled = false;
    }
  }

  async function resolveCredential(button) {
    const link = Number(button.getAttribute("data-link"));
    const cred = Number(button.getAttribute("data-cred"));
    const secret = button.getAttribute("data-secret") === "1";
    const key = link + ":" + cred;
    const wrapper = button.closest("[data-cred-key]");
    if (!wrapper) return;
    button.disabled = true;
    button.classList.add("loading");
    try {
      const response = await fetch("/api/app/credential?app=" + encodeURIComponent(appName) + "&link=" + link + "&credential=" + cred, { headers: { Accept: "application/json" } });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || "credential request failed");
      state.revealed[key] = { value: payload.value || "", shown: false };
      const value = wrapper.querySelector(".ap-cred-value");
      if (value) {
        value.hidden = false;
        value.textContent = secret ? "••••••••••••" : state.revealed[key].value;
      }
      let copy = wrapper.querySelector("[data-copy-cred]");
      if (!copy) {
        copy = document.createElement("button");
        copy.type = "button";
        copy.className = "ap-cred-copy";
        copy.setAttribute("data-copy-cred", key);
        copy.textContent = "Copy";
        wrapper.appendChild(copy);
      }
      let show = wrapper.querySelector("[data-show-cred]");
      if (secret && !show) {
        show = document.createElement("button");
        show.type = "button";
        show.className = "ap-cred-show";
        show.setAttribute("data-show-cred", key);
        show.textContent = "Show";
        wrapper.appendChild(show);
      }
      hop.toast("Credential ready: " + (payload.credential || "resolved"), false);
    } catch (error) {
      hop.toast(error.message || "credential failed", true);
    } finally {
      button.disabled = false;
      button.classList.remove("loading");
    }
  }

  portal.addEventListener("change", function (event) {
    if (!event.target.matches("[data-log-provider]")) return;
    const targets = (state.data && state.data.app && state.data.app.log_targets) || [];
    const target = targets[Number(event.target.value)];
    if (!target) return;
    state.logKind = target.kind || "";
    try { window.localStorage.setItem("hop-app-log-backend", state.logKind); } catch (error) {}
    syncLogControls();
  });

  portal.addEventListener("click", function (event) {
    const runButton = event.target.closest("[data-run-command]");
    if (runButton) {
      runCommand(runButton);
      return;
    }
    const credential = event.target.closest("[data-credential]");
    if (credential) {
      resolveCredential(credential);
      return;
    }
    const logCopy = event.target.closest("[data-log-copy]");
    if (logCopy) {
      const select = portal.querySelector("[data-log-provider]");
      const targets = (state.data && state.data.app && state.data.app.log_targets) || [];
      const target = select ? targets[Number(select.value)] : null;
      if (target && target.query) hop.copyText(target.query).then(function (ok) { hop.toast(ok ? "Query copied" : "Copy failed", !ok); });
      return;
    }
    const copy = event.target.closest("[data-copy-cred]");
    if (copy) {
      const key = copy.getAttribute("data-copy-cred");
      const value = state.revealed[key] && state.revealed[key].value;
      if (!value) return;
      hop.copyText(value).then(function (ok) { hop.toast(ok ? "Credential copied" : "Copy failed", !ok); });
      return;
    }
    const show = event.target.closest("[data-show-cred]");
    if (show) {
      const key = show.getAttribute("data-show-cred");
      const item = state.revealed[key];
      const wrapper = show.closest("[data-cred-key]");
      if (!item || !wrapper) return;
      item.shown = !item.shown;
      show.textContent = item.shown ? "Hide" : "Show";
      const value = wrapper.querySelector(".ap-cred-value");
      if (value) value.textContent = item.shown ? item.value : "••••••••••••";
      return;
    }
    const copyButton = event.target.closest("[data-copy]");
    if (copyButton) {
      const value = copyButton.getAttribute("data-copy");
      hop.copyText(value).then(function (ok) { hop.toast(ok ? "Copied" : "Copy failed", !ok); });
    }
  });

  function setLive(value) {
    state.live = value;
    const button = el("app-live");
    if (button) {
      button.classList.toggle("on", value);
      button.setAttribute("aria-pressed", value ? "true" : "false");
    }
    if (state.timer) {
      clearInterval(state.timer);
      state.timer = null;
    }
    if (value) state.timer = setInterval(run, 30000);
  }

  document.addEventListener("hop:config-changed", run);
  setLive(true);
  run();
})();
