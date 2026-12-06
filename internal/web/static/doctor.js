(function () {
  "use strict";

  const h = window.hop.escapeHTML;
  const helpers = window.hop;
  const state = { report: null, loading: false };
  const el = function (id) { return document.getElementById(id); };

  function statusClass(status) {
    switch (status) {
      case "ok": return "ok";
      case "warning": return "warn";
      case "error": return "err";
      default: return "muted";
    }
  }

  function statusLabel(status) {
    return { ok: "OK", warning: "warning", error: "error", skip: "skipped" }[status] || status;
  }

  function renderSummary(report) {
    document.querySelectorAll("[data-doctor-kpi]").forEach(function (node) {
      node.textContent = helpers.fmtNum(report[node.getAttribute("data-doctor-kpi")] || 0);
    });
    el("doctor-mode").textContent = report.online ? "online" : "offline";
  }

  function renderChecks(report) {
    const list = el("doctor-list");
    const checks = report.checks || [];
    if (!checks.length) {
      list.innerHTML = '<div class="dash-empty">No checks ran.</div>';
      return;
    }
    list.innerHTML = checks.map(function (check) {
      const cls = statusClass(check.status);
      const duration = check.duration ? (check.duration / 1000000).toFixed(0) + "ms" : "";
      return '<div class="issue">' +
        '<span class="issue-dot ' + cls + '"></span>' +
        '<div class="issue-main"><span class="issue-name">' + h(check.title || check.id) + "</span>" +
        (check.detail ? '<span class="issue-sub">' + h(check.detail) + "</span>" : "") +
        (check.hint ? '<span class="issue-sub">' + h(check.hint) + "</span>" : "") + "</div>" +
        '<div class="issue-meta">' + (duration ? '<span class="muted">' + h(duration) + "</span>" : "") +
        '<span class="badge ' + (cls === "ok" ? "" : cls) + '">' + h(statusLabel(check.status)) + "</span>" +
        "</div></div>";
    }).join("");
  }

  function renderErrors(message) {
    const box = el("doctor-errors");
    if (!message) {
      box.hidden = true;
      box.innerHTML = "";
      return;
    }
    box.hidden = false;
    box.innerHTML = "<details open><summary>doctor failed</summary><ul><li>" + h(message) + "</li></ul></details>";
  }

  async function run(online) {
    if (state.loading) return;
    state.loading = true;
    document.querySelectorAll("#doctor-offline, #doctor-online").forEach(function (button) { button.disabled = true; });
    el("doctor-list").innerHTML = '<div class="dash-loading">' +
      (online ? "Testing live connections; this can take a few seconds…" : "Checking your setup…") + "</div>";
    try {
      const response = await fetch("/api/doctor" + (online ? "?online=1" : ""), {
        headers: { Accept: "application/json" },
        cache: "no-store"
      });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || ("HTTP " + response.status));
      state.report = payload;
      renderErrors("");
      renderSummary(payload);
      renderChecks(payload);
    } catch (error) {
      renderErrors(error.message || "unknown error");
      el("doctor-list").innerHTML = '<div class="dash-empty">Could not run doctor.</div>';
      helpers.toast("Doctor failed: " + (error.message || "error"), true);
    } finally {
      state.loading = false;
      document.querySelectorAll("#doctor-offline, #doctor-online").forEach(function (button) { button.disabled = false; });
    }
  }

  el("doctor-offline").addEventListener("click", function () { run(false); });
  el("doctor-online").addEventListener("click", function () { run(true); });
  run(false);
})();
