(function () {
  "use strict";

  const el = function (id) { return document.getElementById(id); };
  const editor = el("config-yaml");
  const saveButton = el("config-save");
  const reloadButton = el("config-reload");
  const status = el("config-status");
  const message = el("config-message");
  const pathNode = el("config-path");
  const metaNode = el("config-meta");
  const warningNode = el("config-warning");
  const summaryNode = el("config-summary");
  const lineCount = el("config-line-count");
  const revisionNode = el("config-revision");
  const fileState = el("config-file-state");
  const importButton = el("config-import");
  const importModal = el("config-import-modal");
  const importGroups = el("config-import-groups");
  const importMessage = el("config-import-message");
  const importApply = el("config-import-apply");
  const importCancel = el("config-import-cancel");
  const contextsSection = el("config-contexts");
  const contextsList = el("config-contexts-list");
  const contextsNote = el("config-contexts-note");
  const contextsSave = el("config-contexts-save");
  const visualPane = el("config-visual-pane");
  const yamlPane = el("config-yaml-pane");
  const visualSections = el("config-visual-sections");
  const gitCard = el("config-git-card");
  const gitSource = el("config-git-source");
  const gitStatus = el("config-git-status");
  const gitWarning = el("config-git-warning");
  const gitClone = el("config-git-clone");
  const gitActions = el("config-git-actions");
  const gitURL = el("config-git-url");
  const gitBranch = el("config-git-branch");
  const gitMessage = el("config-git-message");
  const gitCloneButton = el("config-git-clone-button");
  const gitPull = el("config-git-pull");
  const gitPush = el("config-git-push");
  const gitSync = el("config-git-sync");
  const sourceBadge = el("config-source-badge");
  const tabButtons = Array.prototype.slice.call(document.querySelectorAll(".config-tab"));
  const VISUAL_PAGE_SIZE = 12;
  const CONTEXT_PAGE_SIZE = 24;
  const GENERAL_SECTIONS = ["shortcuts", "aliases", "login", "plugins"];
  const fields = [
    ["connections", "Connections"],
    ["apps", "Apps"],
    ["servers", "Servers"],
    ["shortcuts", "Shortcuts"],
    ["aliases", "Aliases"],
    ["providers", "Providers"],
    ["login", "Login providers"],
    ["kubeconfigs", "Kubeconfigs"],
    ["git_roots", "Git roots"],
    ["container_registries", "Container registries"],
    ["s3_sources", "S3 sources"],
    ["file_sources", "File sources"],
    ["plugins", "Plugins"]
  ];
  const state = {
    revision: "",
    original: "",
    readOnly: false,
    dirty: false,
    busy: false,
    loaded: false,
    kubeContexts: null,
    kubeDirty: false,
    kubeReadOnly: false,
    kubeQuery: "",
    kubePage: 1,
    kubeSelected: {},
    kubeEnv: {},
    kubeEnvironments: [],
    visualReadOnly: false,
    visual: null,
    visualQueries: {},
    visualPages: {},
    importView: null,
    importReadOnly: false,
    importSelected: {},
    importQueries: {},
    importPages: {},
    deepLinkApplied: false,
    git: null,
    gitBusy: false
  };

  function setStatus(text, tone) {
    status.textContent = text || "";
    status.className = "config-status" + (tone ? " " + tone : "");
  }

  function setMessage(text, tone) {
    message.textContent = text || "";
    message.className = "config-message" + (tone ? " " + tone : "");
  }

  function setBusy(value) {
    state.busy = value;
    reloadButton.disabled = value;
    saveButton.disabled = value || state.readOnly || !state.dirty;
    editor.readOnly = value || state.readOnly;
  }

  function updateDirty() {
    state.dirty = editor.value !== state.original;
    saveButton.disabled = state.busy || state.readOnly || !state.dirty;
    updateLineCount();
    if (!state.loaded) return;
    if (state.dirty) {
      setStatus("modified", "warn");
    } else {
      setStatus(state.readOnly ? "read only" : "synced", state.readOnly ? "warn" : "ok");
    }
  }

  function updateLineCount() {
    const count = editor.value ? editor.value.split("\n").length : 0;
    lineCount.textContent = count + (count === 1 ? " line" : " lines");
  }

  function fmtTime(value) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    return date.toLocaleString();
  }

  function renderSummary(summary) {
    summaryNode.textContent = "";
    fields.forEach(function (entry) {
      const item = document.createElement("span");
      item.className = "config-summary-item";
      const value = document.createElement("b");
      value.textContent = String(Number((summary || {})[entry[0]] || 0));
      const label = document.createElement("em");
      label.textContent = entry[1];
      item.appendChild(value);
      item.appendChild(label);
      summaryNode.appendChild(item);
    });
  }

  function renderKubeContexts(view) {
    if (!contextsSection || !contextsList) return;
    const contexts = (view && view.contexts) || [];
    const readOnly = Boolean(view && view.read_only);
    state.kubeContexts = view || null;
    state.kubeReadOnly = readOnly;
    state.kubeDirty = false;
    state.kubeSelected = {};
    state.kubeEnv = {};
    state.kubeEnvironments = ((view && view.environments) || []).slice();
    const envSeen = {};
    state.kubeEnvironments.forEach(function (value) { envSeen[value] = true; });
    contexts.forEach(function (context) {
      state.kubeSelected[context.name] = Boolean(context.included);
      if (context.env_override) state.kubeEnv[context.name] = context.env_override;
      [context.env, context.env_override].forEach(function (value) {
        if (!value || envSeen[value]) return;
        envSeen[value] = true;
        state.kubeEnvironments.push(value);
      });
    });
    ensureKubeContextTools();
    renderKubeContextItems();
    if (contextsNote) {
      if (readOnly) {
        contextsNote.textContent = "This instance has no editable config.";
      } else if (view && view.error) {
        contextsNote.textContent = view.error;
      } else {
        contextsNote.textContent = "Uncheck a context to exclude it, or set an environment when the context name is not enough.";
      }
    }
    contextsSection.hidden = false;
    updateContextDirty();
  }

  function ensureKubeContextTools() {
    let tools = document.getElementById("config-contexts-tools");
    if (!tools) {
      tools = document.createElement("div");
      tools.id = "config-contexts-tools";
      tools.className = "config-list-tools";
      const search = document.createElement("input");
      search.type = "search";
      search.className = "config-list-search";
      search.id = "config-contexts-search";
      search.placeholder = "Filter Kubernetes contexts…";
      search.setAttribute("aria-label", "Filter Kubernetes contexts");
      search.addEventListener("input", function () {
        state.kubeQuery = search.value;
        state.kubePage = 1;
        renderKubeContextItems();
      });
      const count = document.createElement("span");
      count.className = "config-list-count";
      count.id = "config-contexts-count";
      tools.appendChild(search);
      tools.appendChild(count);
      contextsSection.insertBefore(tools, contextsList);
      const pager = document.createElement("div");
      pager.id = "config-contexts-pager";
      pager.className = "config-list-pager-host";
      contextsList.insertAdjacentElement("afterend", pager);
    }
    tools.querySelector(".config-list-search").value = state.kubeQuery || "";
  }

  function renderKubeContextItems() {
    if (!contextsList) return;
    const view = state.kubeContexts || {};
    const contexts = view.contexts || [];
    const readOnly = state.kubeReadOnly;
    const terms = queryTerms(state.kubeQuery);
    const filtered = contexts.filter(function (context) {
      if (!terms.length) return true;
      const hay = [context.name, context.display, context.env, context.cluster, context.server].join(" ").toLowerCase();
      return terms.every(function (term) { return hay.indexOf(term) !== -1; });
    });
    const pages = Math.max(1, Math.ceil(filtered.length / CONTEXT_PAGE_SIZE));
    let page = state.kubePage || 1;
    if (page > pages) page = pages;
    if (page < 1) page = 1;
    state.kubePage = page;
    const start = (page - 1) * CONTEXT_PAGE_SIZE;
    const slice = filtered.slice(start, start + CONTEXT_PAGE_SIZE);

    const count = document.getElementById("config-contexts-count");
    if (count) {
      const suffix = state.kubeQuery ? " of " + contexts.length : "";
      count.textContent = filtered.length + suffix + (filtered.length === 1 ? " context" : " contexts");
    }
    contextsList.textContent = "";
    if (!filtered.length) {
      const empty = document.createElement("p");
      empty.className = "config-context-empty";
      if (!contexts.length) {
        empty.textContent = (view && view.error) || "No Kubernetes contexts found in the configured kubeconfigs.";
      } else {
        empty.textContent = "No Kubernetes contexts match this filter.";
      }
      contextsList.appendChild(empty);
    }
    slice.forEach(function (context) {
      const row = document.createElement("div");
      row.className = "config-context-item";
      row.dataset.context = context.name;
      const input = document.createElement("input");
      input.type = "checkbox";
      input.setAttribute("aria-label", "Include " + (context.display || context.name));
      input.checked = Boolean(state.kubeSelected[context.name]);
      input.disabled = readOnly;
      input.addEventListener("change", function () {
        state.kubeSelected[context.name] = input.checked;
        state.kubeDirty = true;
        updateContextDirty();
      });
      const name = document.createElement("span");
      name.className = "context-name";
      name.textContent = context.display || context.name;
      name.title = context.name;
      const meta = document.createElement("span");
      meta.className = "context-meta";
      meta.textContent = context.cluster || "";
      const env = document.createElement("select");
      env.className = "config-context-env";
      env.setAttribute("aria-label", "Environment for " + (context.display || context.name));
      env.disabled = readOnly;
      const auto = document.createElement("option");
      auto.value = "";
      auto.textContent = context.env ? "auto · " + context.env : "auto";
      env.appendChild(auto);
      const seen = {};
      state.kubeEnvironments.concat(context.env_override || "", context.env || "").forEach(function (value) {
        if (!value || seen[value]) return;
        seen[value] = true;
        const option = document.createElement("option");
        option.value = value;
        option.textContent = value;
        env.appendChild(option);
      });
      env.value = state.kubeEnv[context.name] || "";
      env.addEventListener("change", function () {
        if (env.value) state.kubeEnv[context.name] = env.value;
        else delete state.kubeEnv[context.name];
        state.kubeDirty = true;
        updateContextDirty();
      });
      row.appendChild(input);
      row.appendChild(name);
      row.appendChild(meta);
      row.appendChild(env);
      contextsList.appendChild(row);
    });
    const pager = document.getElementById("config-contexts-pager");
    if (pager) {
      pager.textContent = "";
      pager.appendChild(buildPager(page, pages, filtered.length + (filtered.length === 1 ? " context" : " contexts"), function (next) {
        state.kubePage = next;
        renderKubeContextItems();
      }));
    }
  }

  function updateContextDirty() {
    if (!contextsSave) return;
    contextsSave.disabled = state.kubeReadOnly || !state.kubeDirty;
    if (contextsSection) contextsSection.classList.toggle("dirty", state.kubeDirty);
    contextsSave.textContent = "Save contexts";
  }

  function loadKubeContexts() {
    if (!contextsSection) return;
    fetch("/api/kube-contexts", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "kube contexts request failed");
          return body;
        });
      })
      .then(renderKubeContexts)
      .catch(function (error) {
        contextsSection.hidden = false;
        contextsList.textContent = "";
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = error.message;
        contextsList.appendChild(empty);
      });
  }

  function saveKubeContexts() {
    if (!state.kubeContexts || state.kubeReadOnly || !state.kubeDirty) return;
    const excluded = [];
    ((state.kubeContexts && state.kubeContexts.contexts) || []).forEach(function (context) {
      if (!state.kubeSelected[context.name]) excluded.push(context.name);
    });
    contextsSave.disabled = true;
    fetch("/api/kube-contexts", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ exclude: excluded, env: state.kubeEnv })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "save failed");
          return body;
        });
      })
      .then(function (view) {
        renderKubeContexts(view);
        setMessage("Kubernetes contexts saved. Reload the page (multi-context) or restart hop web (single-context) to apply them.", "ok");
      })
      .catch(function (error) {
        contextsSave.disabled = false;
        setMessage(error.message, "err");
      });
  }

  function setTab(name) {
    tabButtons.forEach(function (button) {
      const active = button.dataset.tab === name;
      button.classList.toggle("active", active);
      button.setAttribute("aria-selected", active ? "true" : "false");
    });
    if (visualPane) visualPane.hidden = name !== "visual";
    if (yamlPane) yamlPane.hidden = name !== "yaml";
  }

  function itemSummary(section, item) {
    const parts = [];
    if (item.base_url) parts.push(item.base_url);
    if (item.host) parts.push(item.host + (item.port ? ":" + item.port : ""));
    if (item.bucket) parts.push(item.bucket);
    if (item.endpoint) parts.push(item.endpoint);
    if (item.root) parts.push(item.root);
    if (item.env) parts.push(item.env);
    if (item.context) parts.push(item.context);
    if (item.url) parts.push(item.url);
    if (item.command) parts.push(item.command);
    if (item.title && item.title !== item.name) parts.push(item.title);
    if (Array.isArray(item.components) && item.components.length) parts.push(item.components.length + " components");
    return parts.join(" · ");
  }

  function queryTerms(value) {
    return String(value || "").toLowerCase().split(/\s+/).filter(Boolean);
  }

  function itemSearchText(section, item) {
    const parts = [item.name || "", itemSummary(section, item)];
    section.fields.forEach(function (field) {
      parts.push(fieldValue(item, field));
    });
    return parts.join(" ").toLowerCase();
  }

  function buildPager(page, pages, label, go) {
    const pager = document.createElement("div");
    pager.className = "pager";
    if (pages <= 1) return pager;
    const prev = document.createElement("button");
    prev.type = "button";
    prev.className = "ghost";
    prev.textContent = "Previous";
    prev.disabled = page <= 1;
    prev.addEventListener("click", function () { go(page - 1); });
    const info = document.createElement("span");
    info.className = "pager-info";
    info.textContent = "Page " + page + " of " + pages + " · " + label;
    const next = document.createElement("button");
    next.type = "button";
    next.className = "ghost";
    next.textContent = "Next";
    next.disabled = page >= pages;
    next.addEventListener("click", function () { go(page + 1); });
    pager.appendChild(prev);
    pager.appendChild(info);
    pager.appendChild(next);
    return pager;
  }

  function fieldValue(item, field) {
    const value = item[field.key];
    if (value === undefined || value === null) return "";
    if (Array.isArray(value)) return value.join(", ");
    return String(value);
  }

  function collectItem(form, fields) {
    const item = {};
    fields.forEach(function (field) {
      const input = form.querySelector('[data-key="' + field.key + '"]');
      if (!input) return;
      if (field.type === "bool") {
        item[field.key] = input.checked;
        return;
      }
      const raw = input.value.trim();
      if (field.type === "number") {
        if (raw !== "") item[field.key] = Number(raw);
      } else if (field.type === "list") {
        item[field.key] = raw ? raw.split(",").map(function (part) { return part.trim(); }).filter(Boolean) : [];
      } else {
        item[field.key] = raw;
      }
    });
    return item;
  }

  function buildForm(section, item) {
    const form = document.createElement("form");
    form.className = "config-visual-form";
    section.fields.forEach(function (field) {
      const label = document.createElement("label");
      label.className = "config-visual-field";
      const caption = document.createElement("span");
      caption.textContent = field.label + (field.required ? " *" : "");
      const input = document.createElement("input");
      input.type = field.type === "number" ? "number" : field.type === "bool" ? "checkbox" : "text";
      input.dataset.key = field.key;
      if (field.type === "bool") {
        input.checked = Boolean(item && item[field.key] === true);
        label.classList.add("config-visual-checkbox");
      } else {
        input.placeholder = field.placeholder || "";
        input.value = fieldValue(item || {}, field);
      }
      if (field.required) input.required = true;
      label.appendChild(caption);
      label.appendChild(input);
      form.appendChild(label);
    });
    const actions = document.createElement("div");
    actions.className = "config-visual-form-actions";
    const save = document.createElement("button");
    save.type = "submit";
    save.className = "primary";
    save.textContent = item ? "Save" : "Add";
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "ghost";
    cancel.textContent = "Cancel";
    cancel.addEventListener("click", function () { form.remove(); });
    actions.appendChild(save);
    actions.appendChild(cancel);
    form.appendChild(actions);
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      saveVisualItem(section.id, collectItem(form, section.fields));
    });
    return form;
  }

  function renderVisualItems(section, block, list, count, pagerHost) {
    const items = section.items || [];
    const terms = queryTerms(state.visualQueries[section.id]);
    const filtered = items.filter(function (item) {
      if (!terms.length) return true;
      const hay = itemSearchText(section, item);
      return terms.every(function (term) { return hay.indexOf(term) !== -1; });
    });
    const pages = Math.max(1, Math.ceil(filtered.length / VISUAL_PAGE_SIZE));
    let page = state.visualPages[section.id] || 1;
    if (page > pages) page = pages;
    if (page < 1) page = 1;
    state.visualPages[section.id] = page;
    const start = (page - 1) * VISUAL_PAGE_SIZE;
    const slice = filtered.slice(start, start + VISUAL_PAGE_SIZE);
    count.textContent = (terms.length ? filtered.length + " of " + items.length : items.length) +
      (items.length === 1 ? " entry" : " entries");
    list.textContent = "";
    if (!filtered.length) {
      const empty = document.createElement("p");
      empty.className = "config-context-empty";
      empty.textContent = items.length ? "No entries match this filter." : "No entries yet.";
      list.appendChild(empty);
    }
    slice.forEach(function (item) {
      const card = document.createElement("div");
      card.className = "config-context-item config-visual-item";
      const name = document.createElement("span");
      name.className = "context-name";
      name.textContent = item.name || "(unnamed)";
      const meta = document.createElement("span");
      meta.className = "context-meta";
      meta.textContent = itemSummary(section, item);
      card.appendChild(name);
      card.appendChild(meta);
      if (!state.visualReadOnly) {
        if (!section.immutable) {
          const edit = document.createElement("button");
          edit.type = "button";
          edit.className = "config-visual-action";
          edit.textContent = "Edit";
          edit.addEventListener("click", function () {
            const existing = block.querySelector(".config-visual-form");
            if (existing) existing.remove();
            block.appendChild(buildForm(section, item));
          });
          card.appendChild(edit);
        }
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "config-visual-action config-visual-remove";
        remove.textContent = "Delete";
        remove.addEventListener("click", function () { deleteVisualItem(section.id, item.name); });
        card.appendChild(remove);
      }
      list.appendChild(card);
    });
    pagerHost.textContent = "";
    pagerHost.appendChild(buildPager(page, pages, filtered.length + (filtered.length === 1 ? " entry" : " entries"), function (next) {
      state.visualPages[section.id] = next;
      renderVisualItems(section, block, list, count, pagerHost);
    }));
  }

  function renderVisual(view) {
    if (!visualSections) return;
    state.visual = view || null;
    state.visualReadOnly = Boolean(view && view.read_only);
    visualSections.textContent = "";
    ((view && view.sections) || []).filter(function (section) {
      return GENERAL_SECTIONS.indexOf(section.id) !== -1;
    }).forEach(function (section) {
      const block = document.createElement("section");
      block.className = "config-contexts config-visual-section";
      block.dataset.section = section.id;
      const head = document.createElement("div");
      head.className = "config-contexts-head";
      const titles = document.createElement("div");
      const kicker = document.createElement("span");
      kicker.className = "config-kicker";
      kicker.textContent = section.title;
      const note = document.createElement("p");
      note.className = "config-contexts-note";
      note.textContent = section.description;
      titles.appendChild(kicker);
      titles.appendChild(note);
      head.appendChild(titles);
      if (!state.visualReadOnly) {
        (section.presets || []).forEach(function (preset) {
          const button = document.createElement("button");
          button.type = "button";
          button.className = "ghost";
          button.textContent = preset.label;
          if (preset.description) button.title = preset.description;
          button.addEventListener("click", function () {
            const existing = block.querySelector(".config-visual-form");
            if (existing) existing.remove();
            const form = buildForm(section, preset.values || null);
            const primary = form.querySelector("button.primary");
            if (primary) primary.textContent = "Add";
            block.appendChild(form);
          });
          head.appendChild(button);
        });
        const add = document.createElement("button");
        add.type = "button";
        add.className = "ghost";
        add.dataset.addSection = section.id;
        add.textContent = "Add";
        add.addEventListener("click", function () {
          const existing = block.querySelector(".config-visual-form");
          if (existing) existing.remove();
          block.appendChild(buildForm(section, null));
        });
        head.appendChild(add);
      }
      block.appendChild(head);

      const tools = document.createElement("div");
      tools.className = "config-list-tools";
      const search = document.createElement("input");
      search.type = "search";
      search.className = "config-list-search";
      search.placeholder = "Filter " + String(section.title || "entries").toLowerCase() + "…";
      search.setAttribute("aria-label", "Filter " + String(section.title || "entries"));
      search.value = state.visualQueries[section.id] || "";
      const count = document.createElement("span");
      count.className = "config-list-count";
      tools.appendChild(search);
      tools.appendChild(count);
      block.appendChild(tools);

      const list = document.createElement("div");
      list.className = "config-contexts-list";
      block.appendChild(list);

      const pagerHost = document.createElement("div");
      pagerHost.className = "config-list-pager-host";
      block.appendChild(pagerHost);

      const refresh = function () {
        renderVisualItems(section, block, list, count, pagerHost);
      };
      search.addEventListener("input", function () {
        state.visualQueries[section.id] = search.value;
        state.visualPages[section.id] = 1;
        refresh();
      });
      refresh();
      visualSections.appendChild(block);
    });
    openDeepLink();
  }

  function openDeepLink() {
    if (state.deepLinkApplied || !visualSections) return;
    const params = new URLSearchParams(window.location.search);
    const id = params.get("section");
    if (!id) {
      state.deepLinkApplied = true;
      return;
    }
    let target = null;
    visualSections.querySelectorAll("[data-section]").forEach(function (block) {
      if (block.dataset.section === id) target = block;
    });
    if (!target) return;
    state.deepLinkApplied = true;
    target.scrollIntoView({ behavior: "smooth", block: "start" });
    if (params.get("add") === "1") {
      const add = target.querySelector("[data-add-section]");
      if (add) {
        add.click();
        const form = target.querySelector(".config-visual-form");
        if (form) form.scrollIntoView({ behavior: "smooth", block: "center" });
      }
    }
  }

  function loadVisual() {
    if (!visualSections) return;
    fetch("/api/config/visual", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "visual config request failed");
          return body;
        });
      })
      .then(renderVisual)
      .catch(function (error) {
        visualSections.textContent = "";
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = error.message;
        visualSections.appendChild(empty);
      });
  }

  function setGitBusy(value) {
    state.gitBusy = value;
    [gitCloneButton, gitPull, gitPush, gitSync].forEach(function (button) {
      if (button) button.disabled = value;
    });
  }

  function showGitError(message) {
    if (!gitWarning) return;
    gitWarning.hidden = !message;
    gitWarning.textContent = message || "";
  }

  function updateSourceBadge(isGit, title) {
    if (!sourceBadge) return;
    sourceBadge.classList.toggle("git", isGit);
    const label = sourceBadge.querySelector("strong");
    if (label) label.textContent = isGit ? "git" : "local";
    sourceBadge.title = title;
  }

  function renderGit(view) {
    if (!gitCard) return;
    state.git = view || null;
    const isGit = Boolean(view && view.is_repo);
    gitCard.hidden = false;
    gitCard.classList.toggle("is-git", isGit);
    showGitError("");
    if (gitSource) gitSource.textContent = isGit ? "Git-backed config" : "Local config";
    if (!isGit) {
      const path = (view && view.path) || "";
      if (gitStatus) gitStatus.textContent = "path: " + path + "\nNo Git repository yet. Clone one to sync this config.";
      if (gitClone) gitClone.hidden = false;
      if (gitActions) gitActions.hidden = true;
      updateSourceBadge(false, "Config source: local\nPath: " + path);
      return;
    }
    const stateParts = [];
    stateParts.push(view.dirty ? view.changes + " changed YAML file" + (view.changes === 1 ? "" : "s") : "clean");
    if (view.ahead) stateParts.push(view.ahead + " ahead");
    if (view.behind) stateParts.push(view.behind + " behind");
    if (gitStatus) {
      gitStatus.textContent = "path: " + (view.path || "") +
        "\nremote: " + (view.remote || "none") +
        "\nbranch: " + (view.branch || "unknown") +
        "\nstate: " + stateParts.join(" · ");
    }
    if (gitMessage) gitMessage.placeholder = view.dirty ? "required to commit local changes" : "update hop config";
    if (gitClone) gitClone.hidden = true;
    if (gitActions) gitActions.hidden = false;
    updateSourceBadge(true, "Config source: Git\nPath: " + (view.path || "") +
      (view.remote ? "\nRemote: " + view.remote : "") +
      (view.branch ? "\nBranch: " + view.branch : ""));
  }

  function loadGit() {
    if (!gitCard) return;
    fetch("/api/config/git", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "config Git request failed");
          return body;
        });
      })
      .then(renderGit)
      .catch(function (error) {
        if (gitSource) gitSource.textContent = "Config source unavailable";
        if (gitStatus) gitStatus.textContent = "";
        showGitError(error.message);
      });
  }

  function runGitAction(action) {
    if (state.gitBusy) return;
    const payload = { action: action };
    if (action === "clone") {
      const url = gitURL ? gitURL.value.trim() : "";
      if (!url) {
        showGitError("Repository URL is required.");
        if (gitURL) gitURL.focus();
        return;
      }
      payload.url = url;
      payload.branch = gitBranch ? gitBranch.value.trim() : "";
    }
    if (action === "sync") {
      payload.message = gitMessage ? gitMessage.value.trim() : "";
    }
    showGitError("");
    setGitBusy(true);
    if (gitStatus) gitStatus.textContent = (action === "clone" ? "Cloning config…" : "Running " + action + "…");
    fetch("/api/config/git", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || action + " failed");
          return body;
        });
      })
      .then(function (view) {
        setGitBusy(false);
        renderGit(view);
        setMessage(action === "clone" ? "Config cloned from Git." : "Git " + action + " complete.", "ok");
        load();
      })
      .catch(function (error) {
        setGitBusy(false);
        showGitError(error.message);
        setMessage(error.message, "err");
      });
  }

  function importKey(group, name) {
    return group + ":" + name;
  }

  function setImportMessage(text, tone) {
    if (!importMessage) return;
    importMessage.textContent = text || "";
    importMessage.className = "config-message" + (tone ? " " + tone : "");
  }

  function openImports() {
    if (!importModal || !importGroups) return;
    importModal.hidden = false;
    importGroups.textContent = "";
    if (importApply) importApply.disabled = true;
    setImportMessage("Loading SSH hosts and AWS profiles…", "");
    fetch("/api/config/imports", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "imports request failed");
          return body;
        });
      })
      .then(function (view) {
        renderImports(view);
        setImportMessage(view.read_only ? "This instance is read-only." : "", view.read_only ? "err" : "");
      })
      .catch(function (error) {
        importGroups.textContent = "";
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = error.message;
        importGroups.appendChild(empty);
        setImportMessage(error.message, "err");
      });
  }

  function closeImports() {
    if (!importModal) return;
    importModal.hidden = true;
    setImportMessage("", "");
  }

  function renderImports(view) {
    if (!importGroups) return;
    state.importView = view || null;
    state.importReadOnly = Boolean(view && view.read_only);
    state.importSelected = {};
    ((view && view.ssh) || []).forEach(function (item) {
      state.importSelected[importKey("ssh", item.name)] = Boolean(item.selected);
    });
    ((view && view.aws) || []).forEach(function (item) {
      state.importSelected[importKey("aws", item.name)] = Boolean(item.selected);
    });
    importGroups.textContent = "";
    renderImportGroup("ssh", "SSH hosts", (view && view.ssh) || []);
    renderImportGroup("aws", "AWS profiles", (view && view.aws) || []);
    if (importApply) importApply.disabled = state.importReadOnly;
    if (importCancel) importCancel.textContent = "Cancel";
  }

  function renderImportGroup(group, title, items) {
    const section = document.createElement("section");
    section.className = "config-import-group";
    section.dataset.importGroup = group;
    const head = document.createElement("div");
    head.className = "config-contexts-head";
    const titles = document.createElement("div");
    const kicker = document.createElement("span");
    kicker.className = "config-kicker";
    kicker.textContent = title;
    const note = document.createElement("p");
    note.className = "config-contexts-note";
    note.textContent = items.length ? "Choose what this context should expose." : "Nothing discovered on this machine.";
    titles.appendChild(kicker);
    titles.appendChild(note);
    head.appendChild(titles);
    const actions = document.createElement("div");
    actions.className = "config-import-actions";
    const all = document.createElement("button");
    all.type = "button";
    all.className = "ghost";
    all.textContent = "All";
    all.disabled = state.importReadOnly || !items.length;
    const none = document.createElement("button");
    none.type = "button";
    none.className = "ghost";
    none.textContent = "None";
    none.disabled = state.importReadOnly || !items.length;
    actions.appendChild(all);
    actions.appendChild(none);
    head.appendChild(actions);
    section.appendChild(head);

    const tools = document.createElement("div");
    tools.className = "config-list-tools";
    const search = document.createElement("input");
    search.type = "search";
    search.className = "config-list-search";
    search.placeholder = "Filter " + title.toLowerCase() + "…";
    search.setAttribute("aria-label", "Filter " + title);
    search.value = state.importQueries[group] || "";
    const count = document.createElement("span");
    count.className = "config-list-count";
    tools.appendChild(search);
    tools.appendChild(count);
    section.appendChild(tools);

    const list = document.createElement("div");
    list.className = "config-contexts-list config-import-list";
    section.appendChild(list);
    const pagerHost = document.createElement("div");
    pagerHost.className = "config-list-pager-host";
    section.appendChild(pagerHost);

    const refresh = function () {
      const terms = queryTerms(state.importQueries[group]);
      const filtered = items.filter(function (item) {
        if (!terms.length) return true;
        const hay = [item.name, item.label, item.meta].join(" ").toLowerCase();
        return terms.every(function (term) { return hay.indexOf(term) !== -1; });
      });
      const pages = Math.max(1, Math.ceil(filtered.length / VISUAL_PAGE_SIZE));
      let page = state.importPages[group] || 1;
      if (page > pages) page = pages;
      if (page < 1) page = 1;
      state.importPages[group] = page;
      const start = (page - 1) * VISUAL_PAGE_SIZE;
      const slice = filtered.slice(start, start + VISUAL_PAGE_SIZE);
      count.textContent = (terms.length ? filtered.length + " of " + items.length : items.length) +
        (items.length === 1 ? " item" : " items");
      list.textContent = "";
      if (!filtered.length) {
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = items.length ? "No entries match this filter." : "Nothing discovered.";
        list.appendChild(empty);
      }
      slice.forEach(function (item) {
        const label = document.createElement("label");
        label.className = "config-context-item";
        const input = document.createElement("input");
        input.type = "checkbox";
        input.checked = Boolean(state.importSelected[importKey(group, item.name)]);
        input.disabled = state.importReadOnly;
        input.addEventListener("change", function () {
          state.importSelected[importKey(group, item.name)] = input.checked;
        });
        const name = document.createElement("span");
        name.className = "context-name";
        name.textContent = item.label || item.name;
        name.title = item.name;
        const meta = document.createElement("span");
        meta.className = "context-meta";
        meta.textContent = item.meta || "";
        label.appendChild(input);
        label.appendChild(name);
        label.appendChild(meta);
        list.appendChild(label);
      });
      pagerHost.textContent = "";
      pagerHost.appendChild(buildPager(page, pages, filtered.length + (filtered.length === 1 ? " item" : " items"), function (next) {
        state.importPages[group] = next;
        refresh();
      }));
    };
    all.addEventListener("click", function () {
      items.forEach(function (item) { state.importSelected[importKey(group, item.name)] = true; });
      refresh();
    });
    none.addEventListener("click", function () {
      items.forEach(function (item) { state.importSelected[importKey(group, item.name)] = false; });
      refresh();
    });
    search.addEventListener("input", function () {
      state.importQueries[group] = search.value;
      state.importPages[group] = 1;
      refresh();
    });
    refresh();
    importGroups.appendChild(section);
  }

  function saveImports() {
    if (state.importReadOnly || !state.importView) return;
    const ssh = [];
    const aws = [];
    (state.importView.ssh || []).forEach(function (item) {
      if (state.importSelected[importKey("ssh", item.name)]) ssh.push(item.name);
    });
    (state.importView.aws || []).forEach(function (item) {
      if (state.importSelected[importKey("aws", item.name)]) aws.push(item.name);
    });
    if (importApply) importApply.disabled = true;
    setImportMessage("Saving imports…", "");
    fetch("/api/config/imports", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ ssh: ssh, aws: aws })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "save imports failed");
          return body;
        });
      })
      .then(function (view) {
        renderImports(view);
        closeImports();
        setMessage("Imports saved. Restart hop or reload the page to refresh inventories.", "ok");
        load();
      })
      .catch(function (error) {
        setImportMessage(error.message, "err");
        if (importApply) importApply.disabled = false;
      });
  }

  function saveVisualItem(section, item) {
    if (state.visualReadOnly) return;
    fetch("/api/config/visual", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ section: section, item: item })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "save failed");
          return body;
        });
      })
      .then(function (view) {
        renderVisual(view);
        setMessage("Saved. Reloading config…", "ok");
        load();
      })
      .catch(function (error) { setMessage(error.message, "err"); });
  }

  function deleteVisualItem(section, name) {
    if (!window.confirm("Delete \"" + name + "\" from " + section + "?")) return;
    fetch("/api/config/visual?section=" + encodeURIComponent(section) + "&name=" + encodeURIComponent(name), {
      method: "DELETE",
      headers: { Accept: "application/json" }
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "delete failed");
          return body;
        });
      })
      .then(function (view) {
        renderVisual(view);
        setMessage("Deleted. Reloading config…", "ok");
        load();
      })
      .catch(function (error) { setMessage(error.message, "err"); });
  }

  function applyView(view) {
    state.revision = view.revision || "";
    state.original = view.yaml || "";
    state.readOnly = Boolean(view.read_only);
    state.loaded = true;
    editor.value = state.original;
    editor.disabled = false;
    pathNode.textContent = view.path || "demo / read-only";
    renderSummary(view.summary);
    revisionNode.textContent = state.revision ? "rev " + state.revision.slice(0, 10) : "";

    const parts = [];
    if (view.read_only) {
      parts.push("read only");
    } else if (view.exists) {
      parts.push("loaded from disk");
    } else {
      parts.push("new file · save to create");
    }
    if (view.updated_at) parts.push("updated " + fmtTime(view.updated_at));
    if (view.error) parts.push("parse warning");
    metaNode.textContent = parts.join(" · ");

    const warning = view.error || "";
    warningNode.hidden = !warning;
    warningNode.textContent = warning;

    fileState.textContent = view.path ? view.path.split("/").pop() : "Demo configuration";
    setStatus(view.error ? "parse warning" : view.read_only ? "read only" : "synced", view.error || view.read_only ? "warn" : "ok");
    setMessage(view.read_only ? "This instance has no editable config." : "Loaded. Edit YAML, then save.", view.read_only ? "err" : "");
    state.dirty = false;
    setBusy(false);
    updateDirty();
    loadKubeContexts();
    loadVisual();
    loadGit();
  }

  function load() {
    if (state.busy) return;
    setBusy(true);
    setStatus("loading", "");
    setMessage("Reading config…", "");
    fetch("/api/config", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "config request failed (" + response.status + ")");
          return body;
        });
      })
      .then(applyView)
      .catch(function (error) {
        state.loaded = true;
        editor.disabled = true;
        saveButton.disabled = true;
        setStatus("error", "err");
        setMessage(error.message, "err");
        warningNode.hidden = false;
        warningNode.textContent = error.message;
      })
      .finally(function () {
        setBusy(false);
      });
  }

  function save() {
    if (state.busy || state.readOnly || !state.dirty) return;
    setBusy(true);
    setStatus("validating", "");
    setMessage("Saving…", "");
    fetch("/api/config", {
      method: "POST",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json"
      },
      body: JSON.stringify({ revision: state.revision, yaml: editor.value })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) {
            const error = new Error(body.error || "save failed (" + response.status + ")");
            error.status = response.status;
            throw error;
          }
          return body;
        });
      })
      .then(function (view) {
        state.revision = view.revision || state.revision;
        editor.value = view.yaml || editor.value;
        state.original = editor.value;
        state.dirty = false;
        revisionNode.textContent = state.revision ? "rev " + state.revision.slice(0, 10) : "";
        metaNode.textContent = "saved " + fmtTime(view.updated_at || new Date().toISOString());
        renderSummary(view.summary);
        warningNode.hidden = true;
        setMessage("Config saved to disk. Restart hop to apply changes that are read at startup.", "ok");
        setBusy(false);
        updateDirty();
        setStatus("saved", "ok");
        loadKubeContexts();
        loadVisual();
        loadGit();
      })
      .catch(function (error) {
        setStatus(error.status === 409 ? "stale" : "error", "err");
        setMessage(error.message, "err");
        setBusy(false);
      });
  }

  function reload() {
    if (state.busy) return;
    if (state.dirty && !window.confirm("Discard unsaved changes and reload from disk?")) return;
    load();
  }

  editor.addEventListener("input", updateDirty);
  editor.addEventListener("keydown", function (event) {
    if (event.key === "Tab") {
      event.preventDefault();
      const start = editor.selectionStart;
      const end = editor.selectionEnd;
      editor.setRangeText("  ", start, end, "end");
      updateDirty();
    }
  });
  saveButton.addEventListener("click", save);
  reloadButton.addEventListener("click", reload);
  if (gitCloneButton) gitCloneButton.addEventListener("click", function () { runGitAction("clone"); });
  if (gitPull) gitPull.addEventListener("click", function () { runGitAction("pull"); });
  if (gitPush) gitPush.addEventListener("click", function () { runGitAction("push"); });
  if (gitSync) gitSync.addEventListener("click", function () { runGitAction("sync"); });
  if (contextsSave) contextsSave.addEventListener("click", saveKubeContexts);
  if (importButton) importButton.addEventListener("click", openImports);
  if (importApply) importApply.addEventListener("click", saveImports);
  if (importCancel) importCancel.addEventListener("click", closeImports);
  if (importModal) {
    importModal.querySelectorAll("[data-import-close]").forEach(function (button) {
      button.addEventListener("click", closeImports);
    });
  }
  tabButtons.forEach(function (button) {
    button.addEventListener("click", function () { setTab(button.dataset.tab); });
  });
  document.addEventListener("keydown", function (event) {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      save();
    }
    if (event.key === "Escape" && importModal && !importModal.hidden) {
      closeImports();
    }
  });
  window.addEventListener("beforeunload", function (event) {
    if (!state.dirty && !state.kubeDirty) return;
    event.preventDefault();
    event.returnValue = "";
  });

  load();
})();
