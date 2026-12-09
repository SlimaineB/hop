(function () {
  "use strict";

  const tagInput = document.getElementById("tag-input");
  if (!tagInput) return;

  const helpers = window.hop;
  const h = helpers.escapeHTML;
  const tagsEl = document.getElementById("tags");
  const input = document.getElementById("search-input");
  const searchBtn = document.getElementById("search-btn");
  const refreshBtn = document.getElementById("refresh-btn");
  const liveBtn = document.getElementById("live-btn");
  const resultsBody = document.getElementById("results-body");
  const resultCount = document.getElementById("result-count");
  const metaBar = document.getElementById("meta-bar");
  const contextPills = document.getElementById("context-pills");
  const statsEl = document.getElementById("stats");
  const source = (tagInput.getAttribute("data-sources") || "").trim();
  const emptyHint = (resultsBody && resultsBody.getAttribute("data-empty-hint")) || "";
  const packageCopy = {
    modal: document.getElementById("package-copy-modal"),
    form: document.getElementById("package-copy-form"),
    source: document.getElementById("package-copy-source"),
    sourceTag: document.getElementById("package-copy-source-tag"),
    sourceTags: document.getElementById("package-copy-source-tags"),
    registry: document.getElementById("package-copy-registry"),
    repository: document.getElementById("package-copy-repository"),
    targetTag: document.getElementById("package-copy-target-tag"),
    preview: document.getElementById("package-copy-preview"),
    error: document.getElementById("package-copy-error"),
    confirm: document.getElementById("package-copy-confirm"),
    cancel: document.getElementById("package-copy-cancel"),
    close: document.getElementById("package-copy-close"),
    sourceBase: "",
    sourceRegistry: "",
    registries: [],
    loaded: false,
    loading: null,
    busy: false,
    targetTagTouched: false,
    controller: null,
    returnFocus: null
  };
  const providerData = document.getElementById("provider-data");
  const providerTabs = document.getElementById("provider-tabs");
  const configuredProviders = [];
  if (providerData) {
    try {
      const parsed = JSON.parse(providerData.textContent || "[]");
      if (Array.isArray(parsed)) {
        parsed.forEach(function (value) {
          if (typeof value === "string" && value.trim() !== "") {
            configuredProviders.push(value.trim().toLowerCase());
          }
        });
      }
    } catch (_) {
      // ignore malformed provider data
    }
  }
  const PAGE_SIZE = 25;
  const VIEW_KEY = "hop-results-view";

  function loadView() {
    try { return localStorage.getItem(VIEW_KEY) === "cards" ? "cards" : "list"; } catch (_) { return "list"; }
  }

  const FILTER_PREFIXES = new Set([
    "pod", "name", "ns", "namespace", "ctx", "context", "cluster", "env", "environment",
    "owner", "workload", "deploy", "node", "label", "labels", "lbl", "container",
    "image", "phase", "status", "server", "servers", "srv", "tag", "tags", "host",
    "hostname", "user", "ssh", "repo", "repos", "repository", "branch", "branches"
  ]);
  const TIME_CLOCK = /^\d{1,2}(?::\d{2}|h\d{0,2})$/;
  const TIME_RELATIVE = /^-\d+(?:\.\d+)?[smhdw]$/;
  const TIME_ISO = /^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?$/;
  const TIME_DAY_MONTH = /^\d{1,2}\/\d{1,2}(?:\/\d{2,4})?$/;
  const ENV_COLORS = {
    prod: "#fb7185",
    preprod: "#fbbf24",
    staging: "#fbbf24",
    dev: "#34d399",
    test: "#34d399",
    sandbox: "#a78bfa",
    local: "#67e8f9"
  };

  const state = {
    tags: [],
    lastResult: null,
    lastQuery: "",
    controller: null,
    searching: false,
    live: false,
    liveTimer: null,
    view: loadView(),
    pages: {},
    provider: ""
  };

  function isFilter(tag) {
    const index = tag.indexOf(":");
    if (index <= 0) return false;
    return FILTER_PREFIXES.has(tag.slice(0, index).toLowerCase());
  }

  function isTimeTag(tag) {
    const value = String(tag || "").toLowerCase();
    if (/^(from|to|since|until|after|before):/.test(value)) return true;
    return value === "now" || value === "today" || value === "yesterday" ||
      value.indexOf("last:") === 0 ||
      TIME_CLOCK.test(value) || TIME_RELATIVE.test(value) ||
      TIME_ISO.test(value) || TIME_DAY_MONTH.test(value);
  }

  function addTag(raw) {
    const text = String(raw || "").trim();
    if (!text) return;
    text.split(/\s+/).filter(Boolean).forEach(function (part) {
      const exists = state.tags.some(function (tag) {
        return tag.toLowerCase() === part.toLowerCase();
      });
      if (!exists) state.tags.push(part);
    });
    renderTags();
  }

  function removeTag(index) {
    state.tags.splice(index, 1);
    renderTags();
  }

  function renderTags() {
    tagsEl.innerHTML = "";
    state.tags.forEach(function (tag, index) {
      const element = document.createElement("span");
      const timeTag = isTimeTag(tag);
      element.className = "tag" + (isFilter(tag) ? " tag-filter" : "") + (timeTag ? " tag-time" : "");
      if (isFilter(tag)) {
        const colon = tag.indexOf(":");
        const key = tag.slice(0, colon);
        const value = tag.slice(colon + 1);
        element.innerHTML = "<b>" + h(key) + "</b>:" + h(value);
      } else {
        element.textContent = tag;
      }
      if (timeTag) element.title = "Logs and metrics range";
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "tag-remove";
      remove.setAttribute("aria-label", "Remove " + tag);
      remove.textContent = "×";
      remove.addEventListener("click", function (event) {
        event.stopPropagation();
        removeTag(index);
        runSearch();
      });
      element.appendChild(remove);
      tagsEl.appendChild(element);
    });
  }

  function commitInput() {
    if (input.value.trim() !== "") {
      addTag(input.value);
      input.value = "";
    }
  }

  function queryString() {
    return state.tags.join(" ");
  }

  function focusInput() {
    input.focus();
  }

  input.addEventListener("keydown", function (event) {
    if (event.key === " " || event.key === "Tab") {
      if (input.value.trim() !== "") {
        event.preventDefault();
        commitInput();
      } else if (event.key === "Tab") {
        event.preventDefault();
        focusInput();
      }
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      commitInput();
      runSearch();
      return;
    }
    if (event.key === "Backspace" && input.value === "" && state.tags.length > 0) {
      event.preventDefault();
      removeTag(state.tags.length - 1);
      return;
    }
    if (event.key === "Escape") input.value = "";
  });

  input.addEventListener("paste", function (event) {
    const text = (event.clipboardData || window.clipboardData).getData("text");
    if (text && /\s/.test(text.trim())) {
      event.preventDefault();
      addTag(text);
    }
  });

  tagInput.addEventListener("click", function (event) {
    if (event.target === tagInput || event.target === tagsEl) focusInput();
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "/" && document.activeElement !== input) {
      const tag = document.activeElement && document.activeElement.tagName;
      if (tag !== "INPUT" && tag !== "TEXTAREA") {
        event.preventDefault();
        focusInput();
      }
    }
  });

  searchBtn.addEventListener("click", function () {
    runSearch();
  });
  refreshBtn.addEventListener("click", function () {
    runSearch({ refresh: true });
  });
  liveBtn.addEventListener("click", function () {
    toggleLive();
  });

  function setBusy(busy) {
    state.searching = busy;
    searchBtn.disabled = busy;
    const label = searchBtn.querySelector("span");
    if (label) label.textContent = busy ? "Searching…" : "Search";
  }

  function showSkeleton() {
    resultCount.textContent = "Searching…";
    metaBar.hidden = true;
    let rows = "";
    for (let i = 0; i < 8; i++) rows += '<div class="skeleton-row"></div>';
    resultsBody.innerHTML = '<div class="skeleton">' + rows + "</div>";
  }

  function showError(error) {
    resultCount.textContent = "Error";
    resultsBody.innerHTML =
      '<div class="error-panel"><strong>Search failed</strong>' +
      "<p>" + h(error.message || String(error)) + "</p>" +
      '<p class="muted">Check your hop config, kubeconfigs, SSH config, and Git roots.</p></div>';
  }

  function toggleLive() {
    state.live = !state.live;
    liveBtn.setAttribute("aria-pressed", state.live ? "true" : "false");
    liveBtn.classList.toggle("on", state.live);
    if (state.live) {
      helpers.toast("Live mode on · refresh every 5s");
      tickLive();
    } else {
      stopLive();
      helpers.toast("Live mode off");
    }
  }

  function stopLive() {
    if (state.liveTimer) {
      clearTimeout(state.liveTimer);
      state.liveTimer = null;
    }
  }

  function tickLive() {
    if (!state.live) return;
    runSearch({ live: true, quiet: true, silent: true }).finally(function () {
      if (!state.live) return;
      stopLive();
      state.liveTimer = setTimeout(tickLive, 5000);
    });
  }

  async function runSearch(options) {
    const opts = options || {};
    if (source === "registries") return runRegistrySearch(opts);
    if (!opts.silent) commitInput();
    const query = queryString();
    if (state.controller) state.controller.abort();
    const controller = new AbortController();
    state.controller = controller;
    if (!opts.quiet) {
      setBusy(true);
      showSkeleton();
    }

    if (!opts.quiet) state.pages = {};
    state.lastQuery = query;

    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (source) params.set("sources", source);
    params.set("limit", source ? "200" : "100");
    if (opts.live) {
      params.set("live", "1");
    } else {
      params.set("tickets", "1");
    }
    if (opts.refresh) params.set("refresh", "true");

    try {
      const response = await fetch("/api/unified?" + params.toString(), {
        signal: controller.signal,
        headers: { Accept: "application/json" }
      });
      const data = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
      state.lastResult = data;
      renderResponse(data, query);
      updateURL(query);
    } catch (error) {
      if (error.name === "AbortError") return;
      if (opts.quiet) {
        helpers.toast("Live refresh failed: " + (error.message || "error"), true);
      } else {
        showError(error);
      }
    } finally {
      if (state.controller === controller && !opts.quiet) setBusy(false);
    }
  }

  async function runRegistrySearch(opts) {
    if (!opts.silent) commitInput();
    const query = queryString();
    if (state.controller) state.controller.abort();
    const controller = new AbortController();
    state.controller = controller;
    if (!opts.quiet) {
      setBusy(true);
      showSkeleton();
      state.pages = {};
    }
    state.lastQuery = query;
    const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
    try {
      const response = await fetch("/api/registries", {
        signal: controller.signal,
        headers: { Accept: "application/json" }
      });
      const data = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
      const items = (Array.isArray(data.registries) ? data.registries : []).map(function (entry) {
        return {
          title: entry.name || entry.host,
          subtitle: entry.host,
          badge: entry.type || "registry",
          meta: { host: entry.host, type: entry.type || "registry" },
          copy: entry.host,
          payload: { registry: entry }
        };
      }).filter(function (item) {
        if (!terms.length) return true;
        const haystack = (item.title + " " + item.subtitle + " " + (item.badge || "")).toLowerCase();
        return terms.every(function (term) { return haystack.indexOf(term) >= 0; });
      });
      const result = {
        sections: [{
          id: "registries",
          kind: "registries",
          title: "Container registries",
          items: items,
          total: items.length
        }],
        total: items.length,
        duration: 0
      };
      state.lastResult = result;
      renderResponse(result, query);
      updateURL(query);
    } catch (error) {
      if (error.name === "AbortError") return;
      if (opts.quiet) {
        helpers.toast("Registry refresh failed: " + (error.message || "error"), true);
      } else {
        showError(error);
      }
    } finally {
      if (state.controller === controller && !opts.quiet) setBusy(false);
    }
  }

  function updateURL(query) {
    try {
      const url = new URL(window.location.href);
      if (query) url.searchParams.set("q", query);
      else url.searchParams.delete("q");
      window.history.replaceState(null, "", url);
      document.title = query ? query + " · hop" : "hop";
    } catch (_) {
      // ignore
    }
  }

  function sectionById(data, id) {
    const sections = (data && data.sections) || [];
    for (let i = 0; i < sections.length; i++) {
      if (sections[i].id === id) return sections[i];
    }
    return null;
  }

  function itemProvider(item, kind) {
    const payload = (item && item.payload) || {};
    let provider = "";
    switch (kind) {
      case "repos":
        provider = payload.repo && payload.repo.provider;
        break;
      case "packages":
        provider = payload.image && payload.image.provider;
        break;
      case "deps":
        provider = payload.dependency && payload.dependency.ecosystem;
        break;
      case "tickets":
        provider = payload.provider;
        break;
      default:
        provider = item && item.badge;
    }
    return String(provider || "").trim().toLowerCase();
  }

  function collectProviders(sections) {
    const seen = new Set();
    configuredProviders.forEach(function (provider) {
      seen.add(provider);
    });
    (sections || []).forEach(function (section) {
      (section.items || []).forEach(function (item) {
        const provider = itemProvider(item, section.kind);
        if (provider) seen.add(provider);
      });
    });
    return Array.from(seen).sort();
  }

  function filteredItems(section) {
    const items = (section && section.items) || [];
    if (!state.provider) return items;
    return items.filter(function (item) {
      return itemProvider(item, section.kind) === state.provider;
    });
  }

  function totalItems(sections) {
    let total = 0;
    (sections || []).forEach(function (section) {
      total += (section.items || []).length;
    });
    return total;
  }

  function providerCount(sections, provider) {
    let total = 0;
    (sections || []).forEach(function (section) {
      total += (section.items || []).filter(function (item) {
        return itemProvider(item, section.kind) === provider;
      }).length;
    });
    return total;
  }

  function providerButton(value, label, count) {
    const active = state.provider === value;
    return '<button type="button" class="page-tab" role="tab" data-provider="' + h(value) +
      '" aria-selected="' + (active ? "true" : "false") + '">' +
      h(label) + ' <span class="muted">' + helpers.fmtNum(count) + "</span></button>";
  }

  function renderProviderTabs(providers) {
    if (!providerTabs) return;
    if (state.provider && providers.indexOf(state.provider) < 0) {
      state.provider = "";
    }
    if (providers.length < 2) {
      state.provider = "";
      providerTabs.hidden = true;
      providerTabs.innerHTML = "";
      return;
    }
    const sections = (state.lastResult && state.lastResult.sections) || [];
    let html = providerButton("", "All", totalItems(sections));
    providers.forEach(function (provider) {
      html += providerButton(provider, provider, providerCount(sections, provider));
    });
    providerTabs.innerHTML = html;
    providerTabs.hidden = false;
  }

  function bindProviderTabs() {
    if (!providerTabs) return;
    providerTabs.addEventListener("click", function (event) {
      const button = event.target && event.target.closest ? event.target.closest("[data-provider]") : null;
      if (!button) return;
      const provider = button.getAttribute("data-provider") || "";
      if (provider === state.provider) return;
      state.provider = provider;
      state.pages = {};
      if (state.lastResult) {
        renderProviderTabs(collectProviders(state.lastResult.sections || []));
        renderSections(state.lastResult, state.lastQuery || "");
        updateResultCount(state.lastResult);
      }
    });
  }

  function updateResultCount(data) {
    const sections = (data && data.sections) || [];
    const total = state.provider ? providerCount(sections, state.provider) : Number((data && data.total) || 0);
    const count = sections.filter(function (section) {
      return filteredItems(section).length || (section.errors || []).length;
    }).length;
    resultCount.textContent = helpers.fmtNum(total) + " result" + (total === 1 ? "" : "s") +
      " · " + helpers.fmtNum(count) + " section" + (count === 1 ? "" : "s");
  }

  function renderResponse(data, query) {
    const pods = sectionById(data, "pods");
    const podMeta = (pods && pods.meta) || {};
    const stats = podMeta.stats || {};
    const meta = podMeta.meta || {};
    if (statsEl) statsEl.hidden = !pods;
    renderStats(stats);
    renderContexts(meta.contexts || []);
    renderMeta(data, podMeta, meta);
    renderProviderTabs(collectProviders(data.sections || []));
    renderSections(data, query);
    updateResultCount(data);
  }

  function renderStats(stats) {
    document.querySelectorAll("[data-stat]").forEach(function (element) {
      const key = element.getAttribute("data-stat");
      element.textContent = helpers.fmtNum(stats[key] || 0);
    });
  }

  function renderMeta(data, podMeta, meta) {
    const parts = [];
    if (podMeta.total) {
      parts.push("<span><b>" + helpers.fmtNum(podMeta.total) + "</b> pods</span>");
    }
    if (meta.fetched_at) {
      parts.push("<span>pods <b>" + helpers.fmtAge(meta.fetched_at) + "</b></span>");
    }
    if (meta.from_cache) {
      parts.push("<span>cache <b>" + helpers.fmtDuration((meta.cache_age || 0) / 1e6) + "</b></span>");
    }
    parts.push("<span>search <b>" + helpers.fmtDuration((data.duration || 0) / 1e6) + "</b></span>");
    const timeRange = data.query && data.query.time_range;
    if (timeRange) {
      parts.push('<span class="range-meta">◷ <b>' + h(formatRange(timeRange)) + "</b></span>");
    }
    const contextErrors = meta.errors || [];
    if (contextErrors.length > 0) {
      let items = "";
      contextErrors.forEach(function (item) {
        items += "<li><b>" + h(item.context) + "</b> · " + h(item.error) + "</li>";
      });
      parts.push(
        '<details class="meta-errors"><summary>' + contextErrors.length +
        " context error" + (contextErrors.length > 1 ? "s" : "") + "</summary><ul>" + items + "</ul></details>"
      );
    }
    const errors = data.errors || [];
    if (errors.length > 0) {
      let items = "";
      errors.forEach(function (item) {
        items += "<li>" + h(item) + "</li>";
      });
      parts.push(
        '<details class="meta-errors"><summary>' + errors.length +
        " source error" + (errors.length > 1 ? "s" : "") + "</summary><ul>" + items + "</ul></details>"
      );
    }
    metaBar.innerHTML = parts.join("");
    metaBar.hidden = false;
  }

  function formatRange(timeRange) {
    const from = new Date(timeRange.from);
    const to = new Date(timeRange.to);
    if (isNaN(from.getTime()) || isNaN(to.getTime())) return "";
    const options = { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" };
    return from.toLocaleString(undefined, options) + " → " + to.toLocaleString(undefined, options);
  }

  function globMatch(pattern, value) {
    const escaped = String(pattern)
      .replace(/[.+^${}()|[\]\\]/g, "\\$&")
      .replace(/\*/g, ".*")
      .replace(/\?/g, ".");
    try {
      return new RegExp("^" + escaped + "$", "i").test(value);
    } catch (_) {
      return false;
    }
  }

  function activeContextPatterns() {
    const patterns = [];
    state.tags.forEach(function (tag) {
      const match = /^(?:ctx|context):(.+)$/i.exec(tag);
      if (match) patterns.push(match[1]);
    });
    return patterns;
  }

  function renderContexts(contexts) {
    if (!contexts.length) {
      contextPills.hidden = true;
      contextPills.innerHTML = "";
      return;
    }
    const active = activeContextPatterns();
    let html = "";
    contexts.forEach(function (context) {
      const isActive = active.some(function (pattern) {
        return globMatch(pattern, context.name);
      });
      const env = (context.env || "").toLowerCase();
      const color = ENV_COLORS[env] || "#64748b";
      html +=
        '<button type="button" class="context-pill' + (isActive ? " active" : "") +
        '" data-context="' + h(context.name) + '" title="' + h(context.name) +
        (context.cluster ? " · " + h(context.cluster) : "") + '">' +
        '<span class="env-dot" style="background:' + color + '"></span>' +
        "<span>" + h(context.display || context.name) + "</span>" +
        (context.env ? '<span class="muted">' + h(context.env) + "</span>" : "") +
        "</button>";
    });
    contextPills.innerHTML = html;
    contextPills.hidden = false;
    contextPills.querySelectorAll("[data-context]").forEach(function (button) {
      button.addEventListener("click", function () {
        const name = button.getAttribute("data-context");
        const existing = state.tags.findIndex(function (tag) {
          return /^(?:ctx|context):/i.test(tag) && globMatch(tag.replace(/^(?:ctx|context):/i, ""), name);
        });
        if (existing >= 0) {
          state.tags.splice(existing, 1);
          renderTags();
          runSearch();
          return;
        }
        state.tags.push("ctx:" + name);
        renderTags();
        runSearch();
      });
    });
  }

  function renderSections(data, query) {
    const sections = data.sections || [];
    if (!sections.length) {
      renderEmpty(query);
      return;
    }
    let html = "";
    sections.forEach(function (section) {
      const items = filteredItems(section);
      if (!items.length && !(section.errors || []).length) return;
      const view = Object.assign({}, section, { items: items, total: items.length });
      const body = renderSection(view, query);
      if (!body) return;
      html += '<section class="result-section" data-kind="' + h(view.kind) + '" data-section-key="' + h(view.id || view.kind) + '">' +
        '<div class="section-head">' +
        '<div class="section-title"><span class="section-kicker">' + h(view.kind) + "</span>" +
        "<h2>" + h(view.title) + "</h2></div>" +
        '<span class="section-count">' + helpers.fmtNum(items.length) + "</span></div>" +
        renderSectionErrors(view) + body +
        "</section>";
    });
    if (!html) {
      renderEmpty(query);
      return;
    }
    resultsBody.innerHTML = html;
  }

  function renderSectionErrors(section) {
    const errors = section.errors || [];
    if (!errors.length) return "";
    let items = "";
    errors.forEach(function (item) {
      items += "<li>" + h(item) + "</li>";
    });
    return '<details class="section-errors"><summary>' + errors.length +
      " error" + (errors.length > 1 ? "s" : "") + "</summary><ul>" + items + "</ul></details>";
  }

  function renderSection(section, query) {
    const key = section.id || section.kind;
    const items = section.items || [];
    const pages = Math.max(1, Math.ceil(items.length / PAGE_SIZE));
    let page = state.pages[key] || 1;
    if (page > pages) page = pages;
    if (page < 1) page = 1;
    state.pages[key] = page;
    const start = (page - 1) * PAGE_SIZE;
    const slice = items.slice(start, start + PAGE_SIZE);
    let body = "";
    switch (section.kind) {
      case "pods":
        body = state.view === "cards" ? podGrid(slice, query) : podTable(slice, query);
        break;
      case "servers":
        body = state.view === "cards" ? serverGrid(slice, query) : serverTable(slice, query);
        break;
      case "containers":
        body = state.view === "cards" ? containerGrid(slice) : containerTable(slice);
        break;
      case "repos":
        body = state.view === "cards" ? repoGrid(slice) : repoList(slice);
        break;
      case "packages":
        body = state.view === "cards" ? packageGrid(slice) : packageList(slice);
        break;
      case "deps":
        body = state.view === "cards" ? dependencyGrid(slice) : dependencyList(slice);
        break;
      case "registries":
        body = state.view === "cards" ? genericGrid(slice) : genericTable(slice);
        break;
      case "tickets":
        body = state.view === "cards" ? ticketGrid(slice) : ticketList(slice);
        break;
      case "shortcuts":
        body = state.view === "cards" ? shortcutGrid(slice) : genericTable(slice);
        break;
      default:
        body = state.view === "cards" ? genericGrid(slice) : genericTable(slice);
    }
    return body + pager(section, key, page, pages, items.length);
  }

  function pager(section, key, page, pages, total) {
    if (pages <= 1) return "";
    const label = section.title || section.kind;
    return '<div class="pager" data-key="' + h(key) + '">' +
      '<button type="button" class="ghost" data-page="prev"' + (page <= 1 ? " disabled" : "") + '>Previous</button>' +
      '<span class="pager-info">Page ' + page + " of " + pages + " · " +
      helpers.fmtNum(total) + " " + h(String(label).toLowerCase()) + "</span>" +
      '<button type="button" class="ghost" data-page="next"' + (page >= pages ? " disabled" : "") + '>Next</button>' +
      "</div>";
  }

  function repoList(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Git</th><th>Branch</th><th class=\"hide-sm\">Language</th><th class=\"hide-sm\">LOC</th><th class=\"hide-sm\">Changes</th>" +
      "<th class=\"hide-sm\">Commit</th><th class=\"hide-sm\">Updated</th><th></th>" +
      "</tr></thead><tbody>";
    items.forEach(function (item) {
      const repo = (item.payload && item.payload.repo) || {};
      const code = repo.code_stats || {};
      const topLanguage = (code.languages && code.languages[0] && code.languages[0].name) || "—";
      const links = repo.links || {};
      const web = helpers.safeHref(links.repo || repo.web_url);
      const name = web
        ? '<a class="action-link" href="' + h(web) + '" target="_blank" rel="noopener">' + h(repo.name) + "</a>"
        : h(repo.name);
      const changes = [];
      if (repo.dirty) changes.push('<span class="badge warn">' + helpers.fmtNum(repo.changed) + " changed</span>");
      if (repo.ahead) changes.push('<span class="badge">↑' + helpers.fmtNum(repo.ahead) + "</span>");
      if (repo.behind) changes.push('<span class="badge">↓' + helpers.fmtNum(repo.behind) + "</span>");
      const commit = [repo.commit_short, repo.subject].filter(Boolean).map(h).join(" · ");
      html += "<tr><td>" + name +
        (repo.provider ? ' <span class="badge">' + h(repo.provider) + "</span>" : "") + "</td>" +
        "<td>" + (repo.branch ? '<span class="badge mono">' + h(repo.branch) + "</span>" : "—") + "</td>" +
        '<td class="hide-sm">' + (topLanguage !== "—" ? '<span class="badge">' + h(topLanguage) + "</span>" : "—") + "</td>" +
        '<td class="hide-sm mono">' + (code.code ? helpers.fmtNum(code.code) : "—") + "</td>" +
        '<td class="hide-sm">' + (changes.join(" ") || "—") + "</td>" +
        '<td class="hide-sm">' + (commit || "—") + "</td>" +
        '<td class="hide-sm">' + (repo.committed_at ? helpers.fmtAge(repo.committed_at) + " ago" : "—") + "</td>" +
        '<td><div class="row-actions">' +
        actionLink(links.branch, "Branch") + actionLink(links.commit, "Commit") +
        actionLink(links.merge_requests, "MRs") + copyButton(repo.path, "Copy Git path") +
        "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function packageList(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Image</th><th class=\"hide-sm\">Registry</th><th class=\"hide-sm\">Provider</th>" +
      "<th>Tags</th><th></th></tr></thead><tbody>";
    items.forEach(function (item) {
      const image = (item.payload && item.payload.image) || {};
      const web = helpers.safeHref(image.web_url);
      const name = web
        ? '<a class="action-link" href="' + h(web) + '" target="_blank" rel="noopener">' + h(imageName(image.repository)) + "</a>"
        : h(imageName(image.repository));
      const tags = (image.tags || []).slice(0, 8).map(function (tag) {
        return '<span class="badge mono">' + h(tag) + "</span>";
      }).join(" ");
      html += "<tr><td>" + name + "</td>" +
        '<td class="hide-sm mono">' + h(image.registry || "—") + "</td>" +
        '<td class="hide-sm">' + (image.provider ? '<span class="badge">' + h(image.provider) + "</span>" : "—") + "</td>" +
        "<td>" + (tags || "—") + "</td>" +
        '<td><div class="row-actions">' + packageCopyButton(image) + copyButton(image.pull, "Copy docker pull") + "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function dependencyList(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Package</th><th>Version</th><th>Ecosystem</th><th class=\"hide-sm\">Scope</th>" +
      "<th class=\"hide-sm\">Manifest</th><th></th></tr></thead><tbody>";
    items.forEach(function (item) {
      const hit = item.payload || {};
      const dependency = hit.dependency || {};
      const manifest = dependency.manifest || "";
      html += "<tr><td class=\"cell-pod\"><span class=\"pod-name\">" + h(dependency.name || item.title) + "</span>" +
        (dependency.language ? '<div class="pod-owner">' + h(dependency.language) + "</div>" : "") + "</td>" +
        "<td>" + (dependency.version ? '<span class="badge mono">' + h(dependency.version) + "</span>" : '<span class="muted">—</span>') + "</td>" +
        "<td>" + (dependency.ecosystem ? '<span class="badge">' + h(dependency.ecosystem) + "</span>" : '<span class="muted">—</span>') + "</td>" +
        '<td class="hide-sm">' + (dependency.scope ? h(dependency.scope) : '<span class="muted">—</span>') + "</td>" +
        '<td class="hide-sm"><span class="badge mono">' + h(dependency.project || "—") + "</span>" +
        '<div class="pod-owner mono">' + h(manifest) + "</div></td>" +
        '<td><div class="row-actions">' + copyButton(item.copy, "Copy package") + "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function dependencyGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const hit = item.payload || {};
      const dependency = hit.dependency || {};
      html += '<article class="card">' +
        '<div class="card-head"><span class="card-title">' + h(dependency.name || item.title) + "</span>" +
        (dependency.ecosystem ? '<span class="badge">' + h(dependency.ecosystem) + "</span>" : "") + "</div>" +
        '<div class="card-sub">' +
        (dependency.version ? '<span class="badge mono">' + h(dependency.version) + "</span>" : "") +
        (dependency.scope ? '<span class="badge">' + h(dependency.scope) + "</span>" : "") +
        (dependency.language ? '<span class="badge">' + h(dependency.language) + "</span>" : "") + "</div>" +
        '<p class="card-desc mono">' + h(dependency.manifest || "") + "</p>" +
        '<div class="card-meta"><span>' + h(dependency.project || "—") + "</span></div>" +
        '<div class="card-actions">' + copyButton(item.copy, "Copy package") + "</div>" +
        "</article>";
    });
    return html + "</div>";
  }

  function ticketList(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Key</th><th>Title</th><th class=\"hide-sm\">Provider</th>" +
      "<th>Status</th><th class=\"hide-sm\">Updated</th><th></th></tr></thead><tbody>";
    items.forEach(function (item) {
      const ticket = item.payload || {};
      const web = helpers.safeHref(ticket.url);
      const title = web
        ? '<a class="action-link" href="' + h(web) + '" target="_blank" rel="noopener">' + h(ticket.title || ticket.key) + "</a>"
        : h(ticket.title || ticket.key);
      const description = ticketSnippet(ticket.description);
      html += "<tr><td>" + ticketKeyLink(ticket, web) + "</td>" +
        "<td>" + title + (description ? '<div class="muted">' + h(description) + "</div>" : "") + "</td>" +
        '<td class="hide-sm">' + (ticket.provider ? '<span class="badge">' + h(ticket.provider) + "</span>" : "—") + "</td>" +
        "<td>" + (ticket.status ? '<span class="badge">' + h(ticket.status) + "</span>" : "—") + "</td>" +
        '<td class="hide-sm">' + h(ticket.updated || "—") + "</td>" +
        '<td><div class="row-actions">' + copyButton(ticket.key, "Copy ticket key") + "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function ticketKeyLink(ticket, web) {
    const key = h(ticket.key || "—");
    if (!web) return '<span class="badge mono">' + key + "</span>";
    return '<a class="badge mono ticket-key-link" href="' + h(web) + '" target="_blank" rel="noopener" title="Open ' + h(ticket.key) + '">' + key + "</a>";
  }

  function ticketSnippet(value) {
    const text = String(value || "").replace(/\s+/g, " ").trim();
    if (!text) return "";
    return text.length > 240 ? text.slice(0, 237) + "…" : text;
  }

  function actionLink(url, label) {
    const href = helpers.safeHref(url);
    if (!href) return "";
    return '<a class="action-link" href="' + h(href) + '" target="_blank" rel="noopener">' +
      h(label) + "</a>";
  }

  function copyButton(text, label) {
    if (!text) return "";
    return '<button class="icon-btn" type="button" data-copy="' + h(text) +
      '" title="' + h(label || "Copy") + '" aria-label="' + h(label || "Copy") + '">' +
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2">' +
      '<rect x="9" y="9" width="11" height="11" rx="2"></rect>' +
      '<path d="M5 15V5a2 2 0 0 1 2-2h10"></path></svg></button>';
  }

  function packageCopyButton(image) {
    if (!packageCopy.modal) return "";
    const tags = (image.tags || []).join(" ");
    return '<button class="ghost small" type="button" data-package-copy' +
      ' title="Copy image to another registry"' +
      ' data-registry="' + h(image.registry || "") + '"' +
      ' data-repository="' + h(image.repository || "") + '"' +
      ' data-tags="' + h(tags) + '"' +
      ' data-reference="' + h(image.reference || "") + '">Copy</button>';
  }

  function podStatusClass(pod) {
    if (pod.phase === "Running" && pod.ready) return "ok";
    if (pod.phase === "Failed") return "err";
    if (pod.phase === "Succeeded") return "muted";
    return "warn";
  }

  function kubectlCommand(pod) {
    return "kubectl --context " + helpers.shellQuote(pod.context) +
      " -n " + helpers.shellQuote(pod.namespace) +
      " get pod " + helpers.shellQuote(pod.name) + " -o yaml";
  }

  function podResources(pod) {
    const cpuReq = Number(pod.cpu_request_millicores || 0);
    const cpuLim = Number(pod.cpu_limit_millicores || 0);
    const memReq = Number(pod.memory_request_bytes || 0);
    const memLim = Number(pod.memory_limit_bytes || 0);
    if (!cpuReq && !cpuLim && !memReq && !memLim) return "";
    return helpers.fmtCPU(cpuReq) + "/" + helpers.fmtCPU(cpuLim) + "c · " +
      helpers.fmtBytes(memReq) + "/" + helpers.fmtBytes(memLim);
  }

  function podDetailURL(pod, query) {
    return "/pod?context=" + encodeURIComponent(pod.context) +
      "&namespace=" + encodeURIComponent(pod.namespace) +
      "&name=" + encodeURIComponent(pod.name) +
      "&q=" + encodeURIComponent(query || "");
  }

  function podTable(items, query) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Score</th><th>Pod</th><th>Context</th>" +
      '<th class="hide-sm">Namespace</th><th>Status</th>' +
      '<th class="hide-sm">Node</th><th class="hide-sm">Resources</th><th class="hide-sm">Restarts</th><th class="hide-sm">Age</th><th></th>' +
      "</tr></thead><tbody>";
    items.forEach(function (item) {
      const payload = item.payload || {};
      const pod = payload.pod || {};
      const percent = Math.max(0, Math.min(100, item.percent || Math.round((payload.score || 0) * 100)));
      const reasons = (payload.reasons || []).slice(0, 2).join(" · ");
      const owner = pod.owner_name ? (pod.owner_kind ? pod.owner_kind + "/" : "") + pod.owner_name : (pod.workload || "");
      const env = (pod.env || "").toLowerCase();
      const statusClass = podStatusClass(pod);
      const statusText = pod.reason || pod.phase || "Unknown";
      const restarts = pod.restarts > 0
        ? '<span class="pill warn">' + pod.restarts + "</span>"
        : '<span class="muted">0</span>';
      const links = payload.links || {};
      const actions = '<div class="row-actions">' +
        actionLink(links.grafana_pod, "Grafana") +
        actionLink(links.loki_explore, "Loki") +
        actionLink(links.mimir_explore, "Mimir") +
        copyButton(kubectlCommand(pod), "Copy kubectl command") +
        "</div>";
      html += "<tr>" +
        '<td><div class="score' + (percent < 50 ? " suggestion" : "") + '">' +
        '<span class="score-num">' + percent + "%</span>" +
        '<span class="score-bar"><i style="width:' + percent + '%"></i></span></div></td>' +
        '<td class="cell-pod">' +
        '<a class="pod-name" href="' + h(podDetailURL(pod, query)) + '">' + h(pod.name) + "</a>" +
        (owner ? '<div class="pod-owner">' + h(owner) + "</div>" : "") +
        (reasons ? '<div class="pod-match">' + h(reasons) + "</div>" : "") +
        "</td>" +
        '<td><span class="badge env env-' + h(env) + '">' + h(pod.env || "env?") + "</span>" +
        '<div class="pod-owner">' + h(pod.display || pod.context) + "</div></td>" +
        '<td class="hide-sm"><span class="badge mono">' + h(pod.namespace) + "</span></td>" +
        '<td><span class="status status-' + statusClass + '"><span class="dot"></span>' +
        h(statusText) + "</span></td>" +
        '<td class="hide-sm">' + (pod.node ? '<span class="badge mono">' + h(pod.node) + "</span>" : '<span class="muted">—</span>') + "</td>" +
        '<td class="hide-sm muted" title="CPU/memory request / limit">' + (podResources(pod) ? '<span class="mono">' + h(podResources(pod)) + "</span>" : "—") + "</td>" +
        '<td class="hide-sm">' + restarts + "</td>" +
        '<td class="hide-sm muted">' + helpers.fmtAge(pod.start_time) + "</td>" +
        "<td>" + actions + "</td></tr>";
    });
    html += "</tbody></table></div>";
    return html;
  }

  function podGrid(items, query) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const payload = item.payload || {};
      const pod = payload.pod || {};
      const percent = Math.max(0, Math.min(100, item.percent || Math.round((payload.score || 0) * 100)));
      const reasons = (payload.reasons || []).slice(0, 2).join(" · ");
      const owner = pod.owner_name ? (pod.owner_kind ? pod.owner_kind + "/" : "") + pod.owner_name : (pod.workload || "");
      const env = (pod.env || "").toLowerCase();
      const statusClass = podStatusClass(pod);
      const statusText = pod.reason || pod.phase || "Unknown";
      const links = payload.links || {};
      const title = '<a class="card-title" href="' + h(podDetailURL(pod, query)) + '">' + h(pod.name) + "</a>";
      const actions = '<div class="card-actions">' +
        actionLink(links.grafana_pod, "Grafana") +
        actionLink(links.loki_explore, "Loki") +
        actionLink(links.mimir_explore, "Mimir") +
        copyButton(kubectlCommand(pod), "Copy kubectl command") +
        "</div>";
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        (pod.env ? '<span class="badge env env-' + h(env) + '">' + h(pod.env) + "</span>" : "") + "</div>" +
        '<div class="card-sub">' +
        '<span class="status status-' + statusClass + '"><span class="dot"></span>' + h(statusText) + "</span>" +
        '<span class="badge mono">' + h(pod.namespace) + "</span>" +
        '<span class="badge">' + helpers.fmtNum(percent) + "%</span></div>" +
        (owner ? '<p class="card-desc">' + h(owner) + "</p>" : "") +
        (reasons ? '<p class="card-desc">' + h(reasons) + "</p>" : "") +
        '<div class="card-meta">' +
        "<span>" + h(pod.display || pod.context) + "</span>" +
        (pod.node ? '<span class="mono">' + h(pod.node) + "</span>" : "") +
        (podResources(pod) ? '<span class="mono" title="CPU/memory request / limit">' + h(podResources(pod)) + "</span>" : "") +
        (pod.restarts ? "<span>" + helpers.fmtNum(pod.restarts) + " restarts</span>" : "") +
        (pod.start_time ? "<span>" + helpers.fmtAge(pod.start_time) + " ago</span>" : "") +
        "</div>" + actions + "</article>";
    });
    return html + "</div>";
  }

  function sshCommand(server) {
    let command = "ssh";
    if (server.proxy_jump) command += " -J " + helpers.shellQuote(server.proxy_jump);
    if (server.ssh) return command + " " + helpers.shellQuote(server.ssh);
    if (server.port && server.port !== 22) command += " -p " + server.port;
    const target = (server.user ? server.user + "@" : "") + (server.host || server.name);
    return command + " " + helpers.shellQuote(target);
  }

  function serverDetailURL(server, query) {
    return "/server?name=" + encodeURIComponent(server.name) +
      "&q=" + encodeURIComponent(query || "");
  }

  function serverTable(items, query) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Score</th><th>Server</th><th>Env</th><th>Host</th>" +
      '<th class="hide-sm">Tags</th><th class="hide-sm">Source</th><th></th>' +
      "</tr></thead><tbody>";
    items.forEach(function (item) {
      const payload = item.payload || {};
      const server = payload.server || {};
      const ssh = item.copy || payload.ssh_command || sshCommand(server);
      const percent = Math.max(0, Math.min(100, item.percent || payload.percent || Math.round((payload.score || 0) * 100)));
      const reasons = (payload.reasons || []).slice(0, 2).join(" · ");
      const tags = (server.tags || []).map(function (tag) {
        return '<span class="badge">' + h(tag) + "</span>";
      }).join(" ");
      const env = (server.env || "").toLowerCase();
      const detail = serverDetailURL(server, query);
      html += "<tr>" +
        '<td><div class="score' + (percent < 50 ? " suggestion" : "") + '">' +
        '<span class="score-num">' + percent + "%</span>" +
        '<span class="score-bar"><i style="width:' + percent + '%"></i></span></div></td>' +
        '<td class="cell-pod">' +
        '<a class="pod-name" href="' + h(detail) + '">' + h(server.name) + "</a>" +
        '<div class="pod-owner">' + h(server.ssh || server.name) + "</div>" +
        (reasons ? '<div class="pod-match">' + h(reasons) + "</div>" : "") +
        "</td>" +
        "<td>" + (server.env
          ? '<span class="badge env env-' + h(env) + '">' + h(server.env) + "</span>"
          : '<span class="muted">—</span>') + "</td>" +
        "<td><span class=\"badge mono\">" + h(server.host || "—") + "</span>" +
        (server.user ? '<div class="pod-owner">' + h(server.user) + ":" + h(String(server.port || 22)) + "</div>" : "") +
        "</td>" +
        '<td class="hide-sm">' + (tags || '<span class="muted">—</span>') + "</td>" +
        '<td class="hide-sm"><span class="badge mono">' + h(server.source || "—") + "</span></td>" +
        '<td><div class="row-actions">' +
        '<a class="action-link" href="' + h(detail) + '">Open</a>' +
        copyButton(ssh, "Copy SSH command") +
        "</div></td></tr>";
    });
    html += "</tbody></table></div>";
    return html;
  }

  function serverGrid(items, query) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const payload = item.payload || {};
      const server = payload.server || {};
      const ssh = item.copy || payload.ssh_command || sshCommand(server);
      const percent = Math.max(0, Math.min(100, item.percent || payload.percent || Math.round((payload.score || 0) * 100)));
      const reasons = (payload.reasons || []).slice(0, 2).join(" · ");
      const tags = (server.tags || []).map(function (tag) {
        return '<span class="badge">' + h(tag) + "</span>";
      }).join(" ");
      const env = (server.env || "").toLowerCase();
      const detail = serverDetailURL(server, query);
      const title = '<a class="card-title" href="' + h(detail) + '">' + h(server.name) + "</a>";
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        (server.env ? '<span class="badge env env-' + h(env) + '">' + h(server.env) + "</span>" : "") + "</div>" +
        '<div class="card-sub">' +
        '<span class="badge mono">' + h(server.host || "—") + "</span>" +
        (server.user ? '<span class="muted">' + h(server.user) + ":" + h(String(server.port || 22)) + "</span>" : "") +
        '<span class="badge">' + helpers.fmtNum(percent) + "%</span></div>" +
        (server.ssh ? '<p class="card-desc mono">' + h(server.ssh) + "</p>" : "") +
        (reasons ? '<p class="card-desc">' + h(reasons) + "</p>" : "") +
        (tags ? '<div class="tag-list">' + tags + "</div>" : "") +
        '<div class="card-meta">' +
        (server.source ? '<span class="badge mono">' + h(server.source) + "</span>" : "") +
        (server.env ? "<span>" + h(server.env) + "</span>" : "") +
        "</div>" +
        '<div class="card-actions">' +
        '<a class="action-link" href="' + h(detail) + '">Open</a>' +
        copyButton(ssh, "Copy SSH command") +
        "</div></article>";
    });
    return html + "</div>";
  }

  function containerTable(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Engine</th><th>Container</th><th>Image</th><th>State</th>" +
      '<th class="hide-sm">Ports</th><th class="hide-sm">Project</th><th></th>' +
      "</tr></thead><tbody>";
    items.forEach(function (item) {
      const container = (item.payload && item.payload.container) || {};
      const state = (container.state || "").toLowerCase();
      const stateClass = state === "running" ? "ok" : (state === "exited" ? "err" : "warn");
      const project = [container.project, container.service].filter(Boolean).join(" / ");
      html += "<tr>" +
        '<td><span class="badge mono">' + h(container.engine || "—") + "</span></td>" +
        '<td class="cell-pod"><span class="pod-name">' + h(container.name || item.title) + "</span>" +
        '<div class="pod-owner mono">' + h(container.id ? container.id.slice(0, 12) : "") + "</div></td>" +
        '<td class="mono">' + h(container.image || "—") + "</td>" +
        '<td><span class="status status-' + stateClass + '"><span class="dot"></span>' +
        h(container.state || "unknown") + "</span>" +
        (container.status ? '<div class="pod-owner">' + h(container.status) + "</div>" : "") + "</td>" +
        '<td class="hide-sm mono">' + h(container.ports || "—") + "</td>" +
        '<td class="hide-sm">' + (project ? h(project) : '<span class="muted">—</span>') + "</td>" +
        '<td><div class="row-actions">' + copyButton(item.copy, "Copy container command") + "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function containerGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const container = (item.payload && item.payload.container) || {};
      const state = (container.state || "").toLowerCase();
      const stateClass = state === "running" ? "ok" : (state === "exited" ? "err" : "warn");
      const project = [container.project, container.service].filter(Boolean).join(" / ");
      const ports = container.ports ? '<span class="badge mono">' + h(container.ports) + "</span>" : "";
      html += '<article class="card">' +
        '<div class="card-head">' +
        '<span class="card-title">' + h(container.name || item.title) + "</span>" +
        '<span class="badge mono">' + h(container.engine || "container") + "</span></div>" +
        '<div class="card-sub">' +
        '<span class="status status-' + stateClass + '"><span class="dot"></span>' +
        h(container.state || "unknown") + "</span>" +
        (project ? "<span>" + h(project) + "</span>" : "") + "</div>" +
        (container.image ? '<p class="card-desc mono">' + h(container.image) + "</p>" : "") +
        (container.status ? '<div class="card-meta"><span>' + h(container.status) + "</span></div>" : "") +
        (ports ? '<div class="tag-list">' + ports + "</div>" : "") +
        '<div class="card-actions">' + copyButton(item.copy, "Copy container command") + "</div></article>";
    });
    return html + "</div>";
  }

  function repoGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const payload = item.payload || {};
      const repo = payload.repo || {};
      const code = repo.code_stats || {};
      const topLanguage = (code.languages && code.languages[0] && code.languages[0].name) || "—";
      const links = repo.links || {};
      const web = helpers.safeHref(links.repo || repo.web_url);
      const title = web
        ? '<a class="card-title" href="' + h(web) + '" target="_blank" rel="noopener">' + h(repo.name) + "</a>"
        : '<span class="card-title">' + h(repo.name) + "</span>";
      const changes = [];
      if (repo.dirty) changes.push('<span class="badge warn">' + helpers.fmtNum(repo.changed) + " changed</span>");
      if (repo.ahead) changes.push('<span class="badge">↑' + helpers.fmtNum(repo.ahead) + "</span>");
      if (repo.behind) changes.push('<span class="badge">↓' + helpers.fmtNum(repo.behind) + "</span>");
      const actions = '<div class="card-actions">' +
        actionLink(links.branch, "Branch") +
        actionLink(links.commit, "Commit") +
        actionLink(links.merge_requests, "MRs") +
        actionLink(links.new_merge_request, "New MR") +
        copyButton(repo.path, "Copy Git path") +
        "</div>";
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        (repo.provider ? '<span class="badge">' + h(repo.provider) + "</span>" : "") + "</div>" +
        '<div class="card-sub">' +
        (repo.branch ? '<span class="badge mono">' + h(repo.branch) + "</span>" : "") +
        (topLanguage !== "—" ? '<span class="badge">' + h(topLanguage) + "</span>" : "") +
        (code.code ? '<span class="badge mono">' + helpers.fmtNum(code.code) + " LOC</span>" : "") +
        changes.join(" ") + "</div>" +
        (repo.subject ? '<p class="card-desc">' + h(repo.subject) + "</p>" : "") +
        '<div class="card-meta">' +
        (repo.author ? "<span>" + h(repo.author) + "</span>" : "") +
        (repo.committed_at ? "<span>" + helpers.fmtAge(repo.committed_at) + " ago</span>" : "") +
        '<span class="mono">' + h(repo.commit_short || "") + "</span></div>" +
        actions + "</article>";
    });
    return html + "</div>";
  }

  function packageGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const payload = item.payload || {};
      const image = payload.image || {};
      const web = helpers.safeHref(image.web_url);
      const tags = (image.tags || []).slice(0, 8).map(function (tag) {
        return '<span class="badge mono">' + h(tag) + "</span>";
      }).join(" ");
      const title = web
        ? '<a class="card-title" href="' + h(web) + '" target="_blank" rel="noopener">' + h(imageName(image.repository)) + "</a>"
        : '<span class="card-title">' + h(imageName(image.repository)) + "</span>";
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        (image.provider ? '<span class="badge">' + h(image.provider) + "</span>" : "") + "</div>" +
        '<div class="card-sub"><span class="mono">' + h(image.registry + "/" + image.repository) + "</span></div>" +
        (tags ? '<div class="tag-list">' + tags + "</div>" : "") +
        '<div class="card-actions">' + packageCopyButton(image) + copyButton(image.pull, "Copy docker pull") + "</div>" +
        "</article>";
    });
    return html + "</div>";
  }

  function ticketGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const ticket = item.payload || {};
      const web = helpers.safeHref(ticket.url);
      const title = web
        ? '<a class="card-title" href="' + h(web) + '" target="_blank" rel="noopener">' + h(ticket.title || ticket.key) + "</a>"
        : '<span class="card-title">' + h(ticket.title || ticket.key) + "</span>";
      const description = ticketSnippet(ticket.description);
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        ticketKeyLink(ticket, web) + "</div>" +
        (description ? '<p class="card-desc">' + h(description) + "</p>" : "") +
        '<div class="card-sub">' +
        (ticket.provider ? '<span class="badge">' + h(ticket.provider) + "</span>" : "") +
        (ticket.status ? '<span class="badge">' + h(ticket.status) + "</span>" : "") +
        (ticket.updated ? '<span class="muted">' + h(ticket.updated) + "</span>" : "") + "</div>" +
        '<div class="card-actions">' + copyButton(ticket.key, "Copy ticket key") + "</div>" +
        "</article>";
    });
    return html + "</div>";
  }

  function shortcutGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const hit = item.payload || {};
      const shortcut = hit.shortcut || {};
      const web = helpers.safeHref(shortcut.url);
      const title = web
        ? '<a class="card-title" href="' + h(web) + '" target="_blank" rel="noopener">' + h(shortcut.name) + "</a>"
        : '<span class="card-title">' + h(shortcut.name) + "</span>";
      const keywords = (shortcut.keywords || []).map(function (keyword) {
        return '<span class="badge">' + h(keyword) + "</span>";
      }).join(" ");
      html += '<article class="card">' +
        '<div class="card-head">' + title + '<span class="badge">link</span></div>' +
        (shortcut.description ? '<p class="card-desc">' + h(shortcut.description) + "</p>" : "") +
        (keywords ? '<div class="tag-list">' + keywords + "</div>" : "") +
        '<div class="card-meta"><span class="mono">' + h(shortcut.url) + "</span></div>" +
        "</article>";
    });
    return html + "</div>";
  }

  function genericGrid(items) {
    let html = '<div class="card-grid">';
    items.forEach(function (item) {
      const web = helpers.safeHref(item.url);
      const title = web
        ? '<a class="card-title" href="' + h(web) + '" target="_blank" rel="noopener">' + h(item.title) + "</a>"
        : '<span class="card-title">' + h(item.title) + "</span>";
      let meta = "";
      if (item.meta) {
        Object.keys(item.meta).sort().forEach(function (key) {
          if (!item.meta[key]) return;
          meta += '<span><b>' + h(key) + "</b> " + h(item.meta[key]) + "</span>";
        });
      }
      html += '<article class="card">' +
        '<div class="card-head">' + title +
        (item.badge ? '<span class="badge">' + h(item.badge) + "</span>" : "") + "</div>" +
        (item.subtitle ? '<div class="card-sub">' + h(item.subtitle) + "</div>" : "") +
        (item.description ? '<p class="card-desc">' + h(item.description) + "</p>" : "") +
        (meta ? '<div class="card-meta">' + meta + "</div>" : "") +
        '<div class="card-actions">' + copyButton(item.copy, "Copy") + "</div>" +
        "</article>";
    });
    return html + "</div>";
  }

  function genericTable(items) {
    if (!items.length) return "";
    let html = '<div class="table-wrap"><table class="table"><thead><tr>' +
      "<th>Title</th><th>Details</th><th>Badge</th><th>Meta</th><th></th>" +
      "</tr></thead><tbody>";
    items.forEach(function (item) {
      const web = helpers.safeHref(item.url);
      const title = web
        ? '<a class="pod-name" href="' + h(web) + '" target="_blank" rel="noopener">' + h(item.title) + "</a>"
        : '<span class="pod-name">' + h(item.title) + "</span>";
      let meta = "";
      if (item.meta) {
        Object.keys(item.meta).sort().forEach(function (key) {
          if (!item.meta[key]) return;
          meta += '<span class="badge">' + h(key) + ": " + h(item.meta[key]) + "</span> ";
        });
      }
      html += "<tr>" +
        '<td class="cell-pod">' + title + "</td>" +
        "<td>" + (item.subtitle ? h(item.subtitle) : "") +
        (item.description ? '<div class="pod-owner">' + h(item.description) + "</div>" : "") + "</td>" +
        "<td>" + (item.badge ? '<span class="badge">' + h(item.badge) + "</span>" : '<span class="muted">—</span>') + "</td>" +
        "<td>" + (meta || '<span class="muted">—</span>') + "</td>" +
        '<td><div class="row-actions">' + copyButton(item.copy, "Copy") + "</div></td></tr>";
    });
    return html + "</tbody></table></div>";
  }

  function imageName(repository) {
    const value = String(repository || "");
    const slash = value.lastIndexOf("/");
    return slash >= 0 ? value.slice(slash + 1) : value;
  }

  function packageCopyBase(registry, repository) {
    const host = String(registry || "").trim().replace(/\/+$/, "");
    const repo = String(repository || "").trim().replace(/^\/+/, "");
    if (!host || !repo) return "";
    return host + "/" + repo;
  }

  function packageCopyGuessTag(reference, tags) {
    if (tags.length) return tags.indexOf("latest") >= 0 ? "latest" : tags[0];
    const value = String(reference || "").trim();
    if (!value || value.indexOf("@") >= 0) return "latest";
    const slash = value.lastIndexOf("/");
    const colon = value.lastIndexOf(":");
    if (colon > slash) return value.slice(colon + 1) || "latest";
    return "latest";
  }

  function setPackageCopyError(message) {
    if (!packageCopy.error) return;
    packageCopy.error.textContent = message || "";
    packageCopy.error.hidden = !message;
  }

  function refreshPackageCopy() {
    if (!packageCopy.modal) return;
    const sourceTag = String(packageCopy.sourceTag.value || "").trim();
    packageCopy.source.value = packageCopy.sourceBase
      ? packageCopy.sourceBase + (sourceTag ? ":" + sourceTag : "")
      : "";
    const host = String(packageCopy.registry.value || "").trim().replace(/\/+$/, "");
    const repository = String(packageCopy.repository.value || "").trim().replace(/^\/+/, "");
    const targetTag = String(packageCopy.targetTag.value || "").trim();
    packageCopy.preview.textContent = host && repository && targetTag
      ? host + "/" + repository + ":" + targetTag
      : "Choose a registry, repository and tag";
  }

  function fillPackageCopyRegistries(preferredHost) {
    if (!packageCopy.registry) return;
    packageCopy.registry.innerHTML = "";
    if (!packageCopy.registries.length) {
      const option = document.createElement("option");
      option.value = "";
      option.textContent = "No registries configured";
      packageCopy.registry.appendChild(option);
      packageCopy.registry.disabled = true;
      refreshPackageCopy();
      return;
    }
    packageCopy.registry.disabled = false;
    packageCopy.registries.forEach(function (entry) {
      const option = document.createElement("option");
      option.value = entry.host;
      option.textContent = entry.name && entry.name !== entry.host
        ? entry.name + " · " + entry.host
        : entry.host;
      packageCopy.registry.appendChild(option);
    });
    const preferred = packageCopy.registries.find(function (entry) {
      return entry.host !== preferredHost;
    }) || packageCopy.registries[0];
    packageCopy.registry.value = preferred.host;
    refreshPackageCopy();
  }

  function loadPackageCopyRegistries(preferredHost) {
    if (!packageCopy.modal) return Promise.resolve();
    if (packageCopy.loaded) {
      fillPackageCopyRegistries(preferredHost);
      return Promise.resolve();
    }
    if (packageCopy.loading) {
      return packageCopy.loading.then(function () {
        fillPackageCopyRegistries(preferredHost);
      });
    }
    packageCopy.registry.disabled = true;
    packageCopy.registry.innerHTML = '<option value="">Loading registries…</option>';
    packageCopy.loading = fetch("/api/registries", {
      headers: { Accept: "application/json" }
    }).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
        return data;
      });
    }).then(function (data) {
      packageCopy.registries = Array.isArray(data.registries) ? data.registries : [];
      packageCopy.loaded = true;
      fillPackageCopyRegistries(preferredHost);
    }).then(function () {
      packageCopy.loading = null;
    }, function (error) {
      packageCopy.loading = null;
      throw error;
    });
    return packageCopy.loading;
  }

  function setPackageCopyBusy(busy) {
    packageCopy.busy = busy;
    if (packageCopy.confirm) {
      packageCopy.confirm.disabled = busy;
      packageCopy.confirm.textContent = busy ? "Copying…" : "Copy image";
    }
  }

  function openPackageCopy(button) {
    if (!packageCopy.modal) return;
    const registry = String(button.getAttribute("data-registry") || "").trim();
    const repository = String(button.getAttribute("data-repository") || "").trim();
    const reference = String(button.getAttribute("data-reference") || "").trim();
    const tags = String(button.getAttribute("data-tags") || "").split(/\s+/).filter(Boolean);
    const tag = packageCopyGuessTag(reference, tags);
    packageCopy.sourceBase = packageCopyBase(registry, repository);
    packageCopy.sourceRegistry = registry;
    packageCopy.targetTagTouched = false;
    packageCopy.sourceTag.value = tag;
    packageCopy.sourceTags.innerHTML = tags.map(function (value) {
      return '<option value="' + h(value) + '"></option>';
    }).join("");
    packageCopy.repository.value = repository;
    packageCopy.targetTag.value = tag;
    packageCopy.returnFocus = document.activeElement;
    setPackageCopyError("");
    fillPackageCopyRegistries(registry);
    refreshPackageCopy();
    packageCopy.modal.hidden = false;
    document.body.classList.add("pkg-copy-open");
    loadPackageCopyRegistries(registry).catch(function (error) {
      setPackageCopyError("Cannot load registries: " + (error.message || String(error)));
    });
    setTimeout(function () { packageCopy.sourceTag.focus(); }, 20);
  }

  function closePackageCopy() {
    if (!packageCopy.modal || packageCopy.modal.hidden) return;
    if (packageCopy.controller) {
      packageCopy.controller.abort();
      packageCopy.controller = null;
    }
    setPackageCopyBusy(false);
    packageCopy.modal.hidden = true;
    document.body.classList.remove("pkg-copy-open");
    if (packageCopy.returnFocus && typeof packageCopy.returnFocus.focus === "function") {
      packageCopy.returnFocus.focus();
    }
    packageCopy.returnFocus = null;
    setPackageCopyError("");
  }

  function submitPackageCopy(event) {
    event.preventDefault();
    if (!packageCopy.modal || packageCopy.busy) return;
    const sourceRef = String(packageCopy.source.value || "").trim();
    const host = String(packageCopy.registry.value || "").trim().replace(/\/+$/, "");
    const repository = String(packageCopy.repository.value || "").trim().replace(/^\/+/, "");
    const tag = String(packageCopy.targetTag.value || "").trim();
    if (!sourceRef || !host || !repository || !tag) {
      setPackageCopyError("Choose a target registry, repository and tag.");
      return;
    }
    if (!/^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/.test(tag)) {
      setPackageCopyError("Target tag is invalid.");
      return;
    }
    if (/\s/.test(repository)) {
      setPackageCopyError("Target repository cannot contain spaces.");
      return;
    }
    const destination = host + "/" + repository + ":" + tag;
    if (sourceRef === destination) {
      setPackageCopyError("Source and destination are the same image.");
      return;
    }
    setPackageCopyError("");
    setPackageCopyBusy(true);
    packageCopy.controller = new AbortController();
    fetch("/api/packages/copy", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ source: sourceRef, destination: destination }),
      signal: packageCopy.controller.signal
    }).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
        return data;
      });
    }).then(function (data) {
      packageCopy.controller = null;
      setPackageCopyBusy(false);
      closePackageCopy();
      helpers.toast("Copied to " + (data.destination || destination));
    }).catch(function (error) {
      packageCopy.controller = null;
      setPackageCopyBusy(false);
      if (error.name === "AbortError") return;
      setPackageCopyError(error.message || String(error));
    });
  }

  function bindPackageCopy() {
    if (!packageCopy.modal) return;
    resultsBody.addEventListener("click", function (event) {
      const button = event.target && event.target.closest ? event.target.closest("[data-package-copy]") : null;
      if (!button) return;
      openPackageCopy(button);
    });
    packageCopy.form.addEventListener("submit", submitPackageCopy);
    packageCopy.cancel.addEventListener("click", closePackageCopy);
    packageCopy.close.addEventListener("click", closePackageCopy);
    packageCopy.modal.querySelector("[data-package-copy-cancel]").addEventListener("click", closePackageCopy);
    packageCopy.sourceTag.addEventListener("input", function () {
      if (!packageCopy.targetTagTouched) packageCopy.targetTag.value = String(packageCopy.sourceTag.value || "").trim();
      refreshPackageCopy();
    });
    packageCopy.targetTag.addEventListener("input", function () {
      packageCopy.targetTagTouched = true;
      refreshPackageCopy();
    });
    packageCopy.registry.addEventListener("change", refreshPackageCopy);
    packageCopy.repository.addEventListener("input", refreshPackageCopy);
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !packageCopy.modal.hidden) {
        event.preventDefault();
        closePackageCopy();
      }
    });
    loadPackageCopyRegistries("").catch(function () {});
  }

  function renderEmpty(query) {
    const message = emptyHint || (query
      ? "No source matches these tags. Try fewer constraints or a partial name."
      : "No sources returned data. Check your kubeconfigs, SSH config, Git roots, and registries.");
    const tips = query
      ? '<span class="badge mono">remove a filter</span><span class="badge mono">git api</span>' +
        '<span class="badge mono">vm myapp</span><span class="badge mono">pkg ghcr</span>' +
        '<span class="badge mono">deps react</span>'
      : '<span class="badge mono">check your config</span><span class="badge mono">hop config git add</span>';
    resultsBody.innerHTML =
      '<div class="empty"><div class="empty-mark">?</div>' +
      "<h3>Nothing found</h3>" +
      "<p>" + h(message) + "</p>" +
      '<div class="tips">' + tips + "</div></div>";
  }

  function bindViewToggle() {
    const buttons = document.querySelectorAll(".view-btn");
    function paint() {
      buttons.forEach(function (button) {
        const active = button.getAttribute("data-view") === state.view;
        button.setAttribute("aria-pressed", active ? "true" : "false");
        button.classList.toggle("active", active);
      });
    }
    buttons.forEach(function (button) {
      button.addEventListener("click", function () {
        state.view = button.getAttribute("data-view") === "cards" ? "cards" : "list";
        try { localStorage.setItem(VIEW_KEY, state.view); } catch (_) {}
        paint();
        state.pages = {};
        if (state.lastResult) renderSections(state.lastResult, state.lastQuery || "");
      });
    });
    paint();
  }

  function bindPager() {
    if (!resultsBody) return;
    resultsBody.addEventListener("click", function (event) {
      const button = event.target && event.target.closest ? event.target.closest("[data-page]") : null;
      if (!button) return;
      const pagerEl = button.closest(".pager");
      if (!pagerEl) return;
      const key = pagerEl.getAttribute("data-key");
      const current = state.pages[key] || 1;
      state.pages[key] = button.getAttribute("data-page") === "next" ? current + 1 : Math.max(1, current - 1);
      renderSections(state.lastResult || { sections: [] }, state.lastQuery || "");
      const target = Array.prototype.find.call(
        resultsBody.querySelectorAll(".result-section"),
        function (element) { return element.getAttribute("data-section-key") === key; }
      );
      if (target) target.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  }

  function boot() {
    const initial = input.value.trim();
    input.value = "";
    if (initial) {
      addTag(initial);
    } else {
      renderTags();
    }
    bindViewToggle();
    bindPager();
    bindProviderTabs();
    bindPackageCopy();
    runSearch();
    setTimeout(focusInput, 80);
  }

  document.addEventListener("hop:config-changed", function (event) {
    if (event.detail && event.detail.section === "shortcuts") {
      window.location.reload();
      return;
    }
    runSearch({ refresh: true, quiet: true, silent: true });
  });

  boot();
})();
