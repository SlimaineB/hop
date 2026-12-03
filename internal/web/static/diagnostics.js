(function () {
  "use strict";

  const h = window.hop.escapeHTML;
  const state = {
    live: true,
    timer: null,
    loading: false,
    data: null,
    query: "",
    filter: "all",
    page: 1,
    pageSize: pageSizeForViewport()
  };

  function el(id) { return document.getElementById(id); }

  function pageSizeForViewport() {
    const height = window.innerHeight || 900;
    return Math.max(5, Math.min(12, Math.floor((height - 320) / 50)));
  }

  function healthFor(verdict) {
    if (verdict === "critical") return { tone: "err", key: "down", label: "Down", hint: "At least one critical probe failed" };
    if (verdict === "warning") return { tone: "warn", key: "degraded", label: "Degraded", hint: "Some probes are not passing" };
    return { tone: "ok", key: "healthy", label: "Healthy", hint: "All probes are passing" };
  }

  function healthBadge(verdict) {
    const health = healthFor(verdict);
    return '<span class="diag-health health-' + health.key + '" title="' + h(health.hint) + '">' +
      '<span class="diag-health-dot" aria-hidden="true"></span>' +
      '<span>' + h(health.label) + '</span>' +
      '</span>';
  }

  function duration(ns) {
    const value = Number(ns || 0) / 1e6;
    if (value >= 1000) return (value / 1000).toFixed(2) + "s";
    return Math.round(value) + "ms";
  }

  function formatTime(value) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  }

  function appIcon(icon, className) {
    if (!icon) return "";
    const cls = className || "diag-row-icon";
    if (/^(?:https?:)?\/\//i.test(icon) || /^\/(?!\/)/.test(icon) || /^data:image\//i.test(icon)) {
      return '<img class="' + cls + '" src="' + h(icon) + '" alt="" loading="lazy">';
    }
    return '<span class="' + cls + '" aria-hidden="true">' + h(icon) + '</span>';
  }

  function metaFor(report) {
    const meta = (state.data && state.data.apps_meta) || {};
    if (meta[report.target]) return meta[report.target];
    const key = String(report.target || "").toLowerCase();
    const match = Object.keys(meta).find(function (name) { return name.toLowerCase() === key; });
    return match ? meta[match] : {};
  }

  function searchText(report, meta) {
    const parts = [
      report.target, report.env, report.summary,
      meta.title, meta.description, meta.env
    ];
    (meta.tags || []).forEach(function (tag) { parts.push(tag); });
    (meta.servers || []).forEach(function (server) { parts.push(server); });
    (meta.kubernetes || []).forEach(function (target) {
      parts.push(target.context, target.namespace, target.query);
    });
    (meta.links || []).forEach(function (link) {
      parts.push(link.name, link.kind, link.url);
      (link.credentials || []).forEach(function (cred) { parts.push(cred.name, cred.kind); });
    });
    (meta.dependencies || []).forEach(function (dep) { parts.push(dep.name, dep.type); });
    (report.probes || []).forEach(function (probe) {
      parts.push(probe.title, probe.id, probe.type, probe.summary, probe.error);
    });
    (report.findings || []).forEach(function (finding) {
      parts.push(finding.title, finding.detail, finding.remedy);
    });
    return parts.filter(Boolean).join(" ").toLowerCase();
  }

  function matchesFilter(report) {
    if (state.filter === "all") return true;
    if (state.filter === "healthy") return report.verdict !== "critical" && report.verdict !== "warning";
    return report.verdict === state.filter;
  }

  function filteredApps() {
    const apps = (state.data && state.data.apps) || [];
    const tokens = state.query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return apps.filter(function (report) {
      if (!matchesFilter(report)) return false;
      if (!tokens.length) return true;
      const haystack = searchText(report, metaFor(report));
      return tokens.every(function (token) { return haystack.indexOf(token) >= 0; });
    });
  }

  function appRow(report, meta) {
    const probes = report.probes || [];
    const findings = report.findings || [];
    const probeOK = probes.filter(function (probe) { return probe.ok; }).length;
    const percent = probes.length ? Math.round(probeOK * 100 / probes.length) : 0;
    const verdict = report.verdict || "info";
    const health = healthFor(verdict);
    const signal = report.summary || meta.description || "—";
    const finding = findings[0];
    const links = (meta.links || []).length;
    const foot = [report.env || "app", links ? links + " link" + (links === 1 ? "" : "s") : ""].filter(Boolean).join(" · ");
    return '<a class="diag-row sev-' + h(verdict) + ' health-' + health.key + '" href="/app?name=' + encodeURIComponent(report.target) + '" title="Open ' + h(report.target) + ' portal">' +
      '<span class="diag-row-app">' +
        appIcon(meta.icon, "diag-row-icon") +
        '<span class="diag-row-name"><b>' + h(meta.title || report.target) + '</b><small>' + h(foot) + '</small></span>' +
      '</span>' +
      '<span class="diag-row-signal"><span>' + h(signal) + '</span>' + (finding ? '<small>' + h(finding.title) + '</small>' : '') + '</span>' +
      '<span class="diag-row-probes"><span class="diag-probe-meter"><i class="' + (probeOK === probes.length ? "ok" : "warn") + '" style="width:' + percent + '%"></i></span><small>' + probeOK + '/' + probes.length + '</small></span>' +
      '<span class="diag-row-count ' + (findings.length ? "has" : "") + '">' + findings.length + '</span>' +
      '<span class="diag-row-time">' + h(duration(report.duration_ns)) + '</span>' +
      '<span class="diag-row-health">' + healthBadge(verdict) + '</span>' +
      '<span class="diag-row-chevron" aria-hidden="true">→</span>' +
      '</a>';
  }

  function updateCounts(apps) {
    const critical = apps.filter(function (app) { return app.verdict === "critical"; }).length;
    const warning = apps.filter(function (app) { return app.verdict === "warning"; }).length;
    const healthy = apps.length - critical - warning;
    const values = { all: apps.length, critical: critical, warning: warning, healthy: healthy };
    Object.keys(values).forEach(function (key) {
      const target = el("diag-count-" + key);
      if (target) target.textContent = String(values[key]);
    });
  }

  function updateUpdated(apps) {
    const updated = el("diag-updated");
    if (!updated || !state.data) return;
    const critical = apps.filter(function (app) { return app.verdict === "critical"; }).length;
    const warning = apps.filter(function (app) { return app.verdict === "warning"; }).length;
    const healthy = apps.length - critical - warning;
    updated.textContent = healthy + " healthy · " + warning + " degraded · " + critical + " down · " + duration(state.data.duration) + " · " + formatTime(state.data.checked_at);
  }

  function pagerItems(current, total) {
    if (total <= 7) {
      return Array.from({ length: total }, function (_, index) { return index + 1; });
    }
    const pages = [1];
    const start = Math.max(2, current - 1);
    const end = Math.min(total - 1, current + 1);
    if (start > 2) pages.push("…");
    for (let page = start; page <= end; page++) pages.push(page);
    if (end < total - 1) pages.push("…");
    pages.push(total);
    return pages;
  }

  function pageButton(page, label, disabled, active, title) {
    return '<button type="button" class="diag-page-btn' + (active ? " active" : "") + '" data-page="' + page + '"' +
      (disabled ? " disabled" : "") + ' aria-label="' + h(title || ("Page " + page)) + '"' + (active ? ' aria-current="page"' : "") + '>' + h(String(label)) + '</button>';
  }

  function renderPagination(total, start, count) {
    const pager = el("diag-pagination");
    const info = el("diag-page-info");
    const buttons = el("diag-page-buttons");
    if (!pager || !info || !buttons) return;
    const totalPages = Math.max(1, Math.ceil(total / state.pageSize));
    if (total <= state.pageSize) {
      pager.hidden = true;
      buttons.innerHTML = "";
      return;
    }
    pager.hidden = false;
    info.textContent = (start + 1) + "–" + (start + count) + " of " + total;
    const items = pagerItems(state.page, totalPages);
    buttons.innerHTML =
      pageButton(state.page - 1, "‹", state.page <= 1, false, "Previous page") +
      items.map(function (item) {
        if (item === "…") return '<span class="diag-page-gap">…</span>';
        return pageButton(item, item, false, item === state.page);
      }).join("") +
      pageButton(state.page + 1, "›", state.page >= totalPages, false, "Next page");
  }

  function renderList() {
    const target = el("diag-apps");
    if (!target || !state.data) return;
    const apps = state.data.apps || [];
    const filtered = filteredApps();
    const totalPages = Math.max(1, Math.ceil(filtered.length / state.pageSize));
    state.page = Math.min(Math.max(1, state.page), totalPages);
    const start = (state.page - 1) * state.pageSize;
    const page = filtered.slice(start, start + state.pageSize);

    if (!apps.length) {
      target.innerHTML = '<div class="diag-list-empty"><b>No application report</b><span>Add an <code>apps:</code> section to your hop config.</span></div>';
      renderPagination(0, 0, 0);
      return;
    }
    if (!filtered.length) {
      target.innerHTML = '<div class="diag-list-empty"><b>No matching app</b><span>Try another name, environment, link, VM or namespace.</span></div>';
      renderPagination(0, 0, 0);
      return;
    }
    target.innerHTML = page.map(function (report) { return appRow(report, metaFor(report)); }).join("");
    renderPagination(filtered.length, start, page.length);
  }

  function render() {
    if (!state.data) return;
    const apps = state.data.apps || [];
    updateCounts(apps);
    updateUpdated(apps);
    renderList();
  }

  function setFilter(filter) {
    state.filter = filter;
    state.page = 1;
    document.querySelectorAll("#diag-filters [data-filter]").forEach(function (button) {
      button.classList.toggle("active", button.getAttribute("data-filter") === filter);
    });
    renderList();
  }

  function setQuery(value) {
    state.query = value;
    state.page = 1;
    const clear = el("diag-search-clear");
    if (clear) clear.hidden = value.trim() === "";
    renderList();
  }

  async function run() {
    if (state.loading) return;
    const target = el("diag-apps");
    if (!target) return;
    state.loading = true;
    const button = el("diag-refresh");
    if (button) button.disabled = true;
    try {
      const response = await fetch("/api/diagnostics/apps", { headers: { Accept: "application/json" } });
      if (!response.ok) throw new Error("diagnostics request failed (" + response.status + ")");
      state.data = await response.json();
      render();
    } catch (error) {
      const errors = el("diag-errors");
      if (errors) {
        errors.hidden = false;
        errors.innerHTML = "<details open><summary>Probe error</summary><ul><li>" + h(error.message || "unknown error") + "</li></ul></details>";
      }
    } finally {
      state.loading = false;
      if (button) button.disabled = false;
    }
  }

  function setLive(value) {
    state.live = value;
    const button = el("diag-live");
    if (button) {
      button.classList.toggle("on", value);
      button.setAttribute("aria-pressed", value ? "true" : "false");
    }
    if (state.timer) {
      clearInterval(state.timer);
      state.timer = null;
    }
    if (value) state.timer = setInterval(run, 15000);
  }

  const refresh = el("diag-refresh");
  if (refresh) refresh.addEventListener("click", run);
  const live = el("diag-live");
  if (live) live.addEventListener("click", function () { setLive(!state.live); });

  const search = el("diag-search");
  if (search) search.addEventListener("input", function () { setQuery(search.value); });
  const clear = el("diag-search-clear");
  if (clear) {
    clear.addEventListener("click", function () {
      if (search) search.value = "";
      setQuery("");
      if (search) search.focus();
    });
  }

  const filters = el("diag-filters");
  if (filters) {
    filters.addEventListener("click", function (event) {
      const button = event.target.closest("[data-filter]");
      if (button) setFilter(button.getAttribute("data-filter"));
    });
  }

  const pageButtons = el("diag-page-buttons");
  if (pageButtons) {
    pageButtons.addEventListener("click", function (event) {
      const button = event.target.closest("[data-page]");
      if (!button || button.disabled) return;
      state.page = Number(button.getAttribute("data-page"));
      renderList();
    });
  }

  let resizeTimer = null;
  window.addEventListener("resize", function () {
    if (resizeTimer) clearTimeout(resizeTimer);
    resizeTimer = setTimeout(function () {
      const next = pageSizeForViewport();
      if (next !== state.pageSize) {
        state.pageSize = next;
        renderList();
      }
    }, 120);
  });

  document.addEventListener("hop:config-changed", run);
  setLive(true);
  run();
})();
