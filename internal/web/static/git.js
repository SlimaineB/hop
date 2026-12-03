(function () {
  "use strict";

  const panel = document.getElementById("git-remote");
  if (!panel) return;

  const helpers = window.hop || {};
  const h = helpers.escapeHTML || function (value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  };
  const input = document.getElementById("search-input");
  const searchBtn = document.getElementById("search-btn");
  const refreshBtn = document.getElementById("git-remote-refresh");
  const globalRefresh = document.getElementById("refresh-btn");
  const body = document.getElementById("git-remote-body");
  const count = document.getElementById("git-remote-count");
  const status = document.getElementById("git-remote-status");

  let projects = [];
  let controller = null;
  let timer = null;
  let loading = false;

  function query() {
    return input ? String(input.value || "").trim() : "";
  }

  function setStatus(text, isError) {
    if (!status) return;
    status.textContent = text || "";
    status.classList.toggle("git-error", Boolean(isError));
  }

  function fmtLines(value) {
    if (helpers.fmtNum) return helpers.fmtNum(value);
    return Number(value || 0).toLocaleString();
  }

  function clonePathFor(project) {
    return project.clone_path || "";
  }

  function render() {
    if (!body) return;
    if (!projects.length) {
      body.innerHTML = '<div class="git-remote-empty">No remote project matches this search.</div>';
      if (count) count.textContent = "0";
      return;
    }
    if (count) count.textContent = String(projects.length);
    let html = '<table class="git-table"><thead><tr>' +
      "<th>Project</th><th>Provider</th><th>Status</th><th>Path</th><th></th>" +
      "</tr></thead><tbody>";
    projects.forEach(function (project) {
      const name = project.web_url
        ? '<a href="' + h(project.web_url) + '" target="_blank" rel="noopener">' + h(project.name) + "</a>"
        : h(project.name);
      const cloned = project.status === "cloned" && project.local_path;
      const path = cloned ? project.local_path : clonePathFor(project);
      const actions = cloned
        ? '<span class="badge mono">' + h(project.default_branch || "local") + "</span>"
        : '<button class="primary git-clone" type="button" data-url="' + h(project.clone_url) + '" data-project="' + h(project.path_with_namespace) + '" data-path="' + h(path) + '">Clone</button>';
      html += "<tr>" +
        '<td><div class="git-project-name"><b>' + name + "</b><span>" + h(project.path_with_namespace) + "</span></div></td>" +
        "<td>" + (project.provider ? '<span class="badge">' + h(project.provider) + "</span>" : "—") + "</td>" +
        '<td><span class="git-status ' + (cloned ? "cloned" : "remote") + '">' + h(cloned ? "cloned" : "not cloned") + "</span></td>" +
        '<td><span class="git-clone-path">' + h(path || "—") + "</span></td>" +
        '<td><div class="git-row-actions">' + actions + "</div></td>" +
        "</tr>";
    });
    body.innerHTML = html + "</tbody></table>";
    body.querySelectorAll(".git-clone").forEach(function (button) {
      button.addEventListener("click", function () { cloneProject(button); });
    });
  }

  async function cloneProject(button) {
    const url = button.getAttribute("data-url") || "";
    const project = button.getAttribute("data-project") || "";
    const path = button.getAttribute("data-path") || "";
    if (!url) {
      setStatus("This project has no clone URL.", true);
      return;
    }
    button.disabled = true;
    const label = button.textContent;
    button.textContent = "Cloning…";
    setStatus("Cloning " + project + " → " + path);
    try {
      const response = await fetch("/api/git/clone", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ url: url, path: path, project: project })
      });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || ("HTTP " + response.status));
      projects = projects.map(function (item) {
        if (item.path_with_namespace !== project) return item;
        item.status = "cloned";
        item.local_path = payload.path || path;
        return item;
      });
      setStatus("Cloned " + project + " to " + (payload.path || path));
      if (helpers.toast) helpers.toast("Cloned " + project);
      render();
    } catch (error) {
      setStatus("Clone failed: " + error.message, true);
      button.disabled = false;
      button.textContent = label;
    }
  }

  async function loadRemote() {
    if (loading) {
      if (controller) controller.abort();
    }
    loading = true;
    controller = new AbortController();
    setStatus("Searching remote projects…");
    try {
      const params = new URLSearchParams();
      const q = query();
      if (q) params.set("q", q);
      params.set("limit", "100");
      const response = await fetch("/api/git/remote?" + params.toString(), {
        headers: { Accept: "application/json" },
        signal: controller.signal
      });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || ("HTTP " + response.status));
      projects = Array.isArray(payload.projects) ? payload.projects : [];
      if (!payload.remote_enabled) {
        projects = [];
        body.innerHTML = '<div class="git-remote-empty">No remote Git provider configured. Add a GitLab, GitHub or Bitbucket provider to search and clone remote projects.</div>';
        if (count) count.textContent = "0";
        setStatus("No remote provider configured");
        return;
      }
      render();
      setStatus(projects.length + " remote project" + (projects.length === 1 ? "" : "s") + (q ? " · " + q : ""));
    } catch (error) {
      if (error.name === "AbortError") return;
      projects = [];
      body.innerHTML = '<div class="git-remote-empty git-error">' + h(error.message) + "</div>";
      setStatus("Remote search failed", true);
    } finally {
      loading = false;
    }
  }

  function schedule() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(loadRemote, 350);
  }

  if (input) {
    input.addEventListener("input", schedule);
    input.addEventListener("keydown", function (event) {
      if (event.key === "Enter") {
        if (timer) clearTimeout(timer);
        setTimeout(loadRemote, 0);
      }
    });
  }
  if (searchBtn) searchBtn.addEventListener("click", function () { setTimeout(loadRemote, 0); });
  if (refreshBtn) refreshBtn.addEventListener("click", loadRemote);
  if (globalRefresh) globalRefresh.addEventListener("click", function () { setTimeout(loadRemote, 0); });

  loadRemote();
})();
