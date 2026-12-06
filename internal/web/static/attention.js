(function () {
  "use strict";

  const h = window.hop.escapeHTML;
  const helpers = window.hop;
  const state = {
    view: null,
    filter: "all",
    live: true,
    timer: null,
    loading: false
  };
  const el = function (id) { return document.getElementById(id); };
  const LIVE_MS = 30000;

  function itemMatches(item) {
    if (state.filter === "all") return true;
    if (state.filter === "critical" || state.filter === "warning") return item.severity === state.filter;
    return item.kind === state.filter;
  }

  function kindLabel(kind) {
    return { pod: "Pod", app: "App", server: "Server" }[kind] || kind;
  }

  function renderSummary(summary) {
    const values = summary || {};
    document.querySelectorAll("[data-attention-kpi]").forEach(function (node) {
      node.textContent = helpers.fmtNum(values[node.getAttribute("data-attention-kpi")] || 0);
    });
    document.querySelectorAll("[data-filter-count]").forEach(function (node) {
      const key = node.getAttribute("data-filter-count");
      node.textContent = helpers.fmtNum(values[key] || 0);
    });
  }

  function renderErrors(errors) {
    const box = el("attention-errors");
    if (!box) return;
    if (!errors.length) {
      box.hidden = true;
      box.innerHTML = "";
      return;
    }
    box.hidden = false;
    box.innerHTML = "<details><summary>" + errors.length + " source warning" +
      (errors.length > 1 ? "s" : "") + "</summary><ul>" + errors.map(function (item) {
        return "<li>" + h(item) + "</li>";
      }).join("") + "</ul></details>";
  }

  function renderItems() {
    const list = el("attention-list");
    const view = state.view || {};
    const items = (view.items || []).filter(itemMatches);
    el("attention-count").textContent = helpers.fmtNum(items.length) +
      (view.truncated ? " · top results" : "");
    if (!items.length) {
      list.innerHTML = '<div class="dash-empty">Nothing needs attention. Nice.</div>';
      return;
    }
    list.innerHTML = items.map(function (item) {
      const severity = item.severity === "critical" ? "err" : "warn";
      const subtitle = [item.subtitle, item.detail].filter(Boolean).join(" · ");
      return '<a class="issue" href="' + h(item.url || "/attention") + '">' +
        '<span class="issue-dot ' + severity + '"></span>' +
        '<div class="issue-main"><span class="issue-name">' + h(item.title || item.id) + "</span>" +
        '<span class="issue-sub">' + h(subtitle || "needs attention") + "</span>" +
        (item.hint ? '<span class="issue-sub">' + h(item.hint) + "</span>" : "") + "</div>" +
        '<div class="issue-meta">' +
        '<span class="badge mono">' + h(kindLabel(item.kind)) + "</span>" +
        (item.env ? '<span class="badge">' + h(item.env) + "</span>" : "") +
        (item.source ? '<span class="badge mono">' + h(item.source) + "</span>" : "") +
        (item.age ? '<span class="muted">' + h(item.age) + "</span>" : "") +
        '<span class="badge ' + (item.severity === "critical" ? "err" : "warn") + '">' + h(item.severity) + "</span>" +
        "</div></a>";
    }).join("") + (view.truncated
      ? '<div class="panel-note">Pod triage is capped; open Kubernetes for the full list.</div>'
      : "");
  }

  function updatedLabel(view) {
    const when = new Date(view.generated_at || Date.now());
    const seconds = Math.max(0, Math.round((Date.now() - when.getTime()) / 1000));
    return "updated " + (seconds < 60 ? seconds + "s" : Math.round(seconds / 60) + "m") + " ago";
  }

  function apply(view) {
    state.view = view;
    renderSummary(view.summary);
    renderErrors(view.errors || []);
    renderItems();
    el("attention-updated").textContent = updatedLabel(view);
  }

  async function load(force) {
    if (state.loading) return;
    state.loading = true;
    const button = el("attention-refresh");
    if (button) button.disabled = true;
    try {
      const response = await fetch("/api/attention", {
        headers: { Accept: "application/json" },
        cache: force ? "no-store" : "default"
      });
      if (!response.ok) throw new Error("HTTP " + response.status);
      apply(await response.json());
    } catch (error) {
      helpers.toast("Attention refresh failed: " + (error.message || "error"), true);
    } finally {
      state.loading = false;
      if (button) button.disabled = false;
    }
  }

  function schedule() {
    if (state.timer) clearInterval(state.timer);
    state.timer = null;
    if (state.live) state.timer = setInterval(function () { load(false); }, LIVE_MS);
  }

  const refresh = el("attention-refresh");
  if (refresh) refresh.addEventListener("click", function () { load(true); });

  const live = el("attention-live");
  if (live) {
    live.addEventListener("click", function () {
      state.live = !state.live;
      live.classList.toggle("on", state.live);
      live.setAttribute("aria-pressed", String(state.live));
      schedule();
      if (state.live) load(false);
    });
  }

  document.querySelectorAll("#attention-filters [data-filter]").forEach(function (button) {
    button.addEventListener("click", function () {
      state.filter = button.getAttribute("data-filter") || "all";
      document.querySelectorAll("#attention-filters [data-filter]").forEach(function (node) {
        node.classList.toggle("active", node === button);
      });
      renderItems();
    });
  });

  schedule();
  load(true);
})();
